package mediaupload

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // DecodeConfig for the no-ffprobe image check
	_ "image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Step names, in pipeline order.
const (
	StepVerify    = "verify"
	StepProbe     = "probe"
	StepTranscode = "transcode"
	StepPublish   = "publish"
)

// StepNames is the pipeline order the UI draws.
var StepNames = []string{StepVerify, StepProbe, StepTranscode, StepPublish}

// Step statuses.
const (
	StepPending = "pending"
	StepRunning = "running"
	StepDone    = "done"
	StepSkipped = "skipped"
	StepFailed  = "failed"
)

// Step is one stage of processing as the queue UI shows it.
type Step struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
	At     string `json:"at,omitempty"`
}

// Probe is what ffprobe (or the image decoder) found in the file.
type Probe struct {
	Container  string `json:"container,omitempty"`
	DurationMs int64  `json:"durationMs,omitempty"`
	AudioCodec string `json:"audioCodec,omitempty"`
	SampleRate int    `json:"sampleRate,omitempty"`
	Channels   int    `json:"channels,omitempty"`
	BitRate    int64  `json:"bitRate,omitempty"`
	VideoCodec string `json:"videoCodec,omitempty"`
	Width      int    `json:"width,omitempty"`
	Height     int    `json:"height,omitempty"`
	HasAudio   bool   `json:"hasAudio"`
	HasVideo   bool   `json:"hasVideo"`
}

// Derivative is a processed copy stored beside the original.
type Derivative struct {
	Role        string `json:"role"` // playback | display | thumb
	Key         string `json:"key"`
	ContentType string `json:"contentType"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
}

// Input describes one uploaded object to process.
type Input struct {
	Purpose        Purpose
	Format         Format
	Key            string // the original, as uploaded
	DeclaredSize   int64
	DeclaredSHA256 string // optional; checked when present
	DerivedPrefix  string // derivatives are written under this prefix
}

// Result is the outcome of the verify, probe and transcode steps.
type Result struct {
	SHA256      string       `json:"sha256"`
	Size        int64        `json:"size"`
	Probe       *Probe       `json:"probe,omitempty"`
	Derivatives []Derivative `json:"derivatives,omitempty"`
}

// ObjectIO is the storage the processor needs: a streaming read of the
// original and a write for derivatives.
type ObjectIO interface {
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	Upload(ctx context.Context, key string, data []byte, metadata map[string]string) error
}

// Tools are the media binaries found on this host. Empty means unavailable:
// the probe and transcode steps are then recorded as skipped, not failed, so
// an upload still completes on a host without ffmpeg.
type Tools struct {
	FFmpeg  string `json:"ffmpeg,omitempty"`
	FFprobe string `json:"ffprobe,omitempty"`
}

// DetectTools finds ffmpeg and ffprobe. mode "none" disables them.
func DetectTools(mode string) Tools {
	if strings.EqualFold(strings.TrimSpace(mode), "none") {
		return Tools{}
	}
	var t Tools
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		t.FFmpeg = p
	}
	if p, err := exec.LookPath("ffprobe"); err == nil {
		t.FFprobe = p
	}
	return t
}

// ValidationError is a fault in the file itself. Retrying cannot fix it.
type ValidationError struct{ Err error }

func (e *ValidationError) Error() string { return e.Err.Error() }
func (e *ValidationError) Unwrap() error { return e.Err }

// IsValidation reports whether err is a fault in the file.
func IsValidation(err error) bool {
	var v *ValidationError
	return errors.As(err, &v)
}

func invalid(format string, a ...any) error { return &ValidationError{Err: fmt.Errorf(format, a...)} }

// MaxImagePixels bounds an image's dimensions (a small file can declare a
// huge canvas and exhaust memory when decoded).
const MaxImagePixels = 60_000_000

// Processor runs verify, probe and transcode for one upload.
type Processor struct {
	Store   ObjectIO
	Tools   Tools
	TempDir string
	// OnStep is called as each step starts and ends, so progress is visible
	// while a long transcode runs.
	OnStep func(Step)
}

func (p *Processor) step(name, status, detail string) {
	if p.OnStep != nil {
		p.OnStep(Step{Name: name, Status: status, Detail: detail, At: time.Now().UTC().Format(time.RFC3339)})
	}
}

// Run processes the upload. A *ValidationError means the file is bad; any
// other error is a fault that a retry may clear.
func (p *Processor) Run(ctx context.Context, in Input) (*Result, error) {
	dir, err := os.MkdirTemp(p.TempDir, "media-*")
	if err != nil {
		return nil, fmt.Errorf("temp dir: %w", err)
	}
	defer os.RemoveAll(dir) //nolint:errcheck

	// ---- verify: stream the object once, hash it, check size and magic.
	p.step(StepVerify, StepRunning, "Reading the stored file")
	src := filepath.Join(dir, "original"+in.Format.Ext)
	res, err := p.verify(ctx, in, src)
	if err != nil {
		p.step(StepVerify, StepFailed, err.Error())
		return nil, err
	}
	p.step(StepVerify, StepDone, fmt.Sprintf("%s, SHA-256 %s…, contents match %s", HumanBytes(res.Size), res.SHA256[:12], strings.TrimPrefix(in.Format.Ext, ".")))

	// ---- probe
	p.step(StepProbe, StepRunning, "Inspecting streams")
	probe, detail, err := p.probe(ctx, in, src)
	if err != nil {
		p.step(StepProbe, StepFailed, err.Error())
		return nil, err
	}
	res.Probe = probe
	if probe == nil {
		p.step(StepProbe, StepSkipped, detail)
	} else {
		p.step(StepProbe, StepDone, detail)
	}

	// ---- transcode
	p.step(StepTranscode, StepRunning, "Making playback copies")
	ders, detail, err := p.transcode(ctx, in, src, dir)
	if err != nil {
		p.step(StepTranscode, StepFailed, err.Error())
		return nil, err
	}
	res.Derivatives = ders
	if len(ders) == 0 {
		p.step(StepTranscode, StepSkipped, detail)
	} else {
		p.step(StepTranscode, StepDone, detail)
	}
	return res, nil
}

func (p *Processor) verify(ctx context.Context, in Input, dst string) (*Result, error) {
	rc, err := p.Store.Open(ctx, in.Key)
	if err != nil {
		return nil, fmt.Errorf("open stored file: %w", err)
	}
	defer rc.Close() //nolint:errcheck
	f, err := os.Create(dst)
	if err != nil {
		return nil, fmt.Errorf("temp file: %w", err)
	}
	h := sha256.New()
	head := &headBuffer{max: 512}
	n, cerr := io.Copy(io.MultiWriter(f, h, head), rc)
	if err := f.Close(); err != nil && cerr == nil {
		cerr = err
	}
	if cerr != nil {
		return nil, fmt.Errorf("read stored file: %w", cerr)
	}
	if n != in.DeclaredSize {
		return nil, invalid("stored file is %d bytes but %d were declared: the upload is incomplete or was altered", n, in.DeclaredSize)
	}
	if err := MatchContent(in.Format, head.Bytes()); err != nil {
		return nil, &ValidationError{Err: err}
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if d := strings.ToLower(strings.TrimSpace(in.DeclaredSHA256)); d != "" && d != sum {
		return nil, invalid("checksum mismatch: the browser computed SHA-256 %s… but storage holds %s…", short(d), short(sum))
	}
	return &Result{SHA256: sum, Size: n}, nil
}

func short(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}

type headBuffer struct {
	buf bytes.Buffer
	max int
}

func (b *headBuffer) Write(p []byte) (int, error) {
	if room := b.max - b.buf.Len(); room > 0 {
		if len(p) < room {
			room = len(p)
		}
		b.buf.Write(p[:room])
	}
	return len(p), nil
}

func (b *headBuffer) Bytes() []byte { return b.buf.Bytes() }

type ffprobeOut struct {
	Format struct {
		FormatName string `json:"format_name"`
		Duration   string `json:"duration"`
		BitRate    string `json:"bit_rate"`
	} `json:"format"`
	Streams []struct {
		CodecType  string `json:"codec_type"`
		CodecName  string `json:"codec_name"`
		SampleRate string `json:"sample_rate"`
		Channels   int    `json:"channels"`
		Width      int    `json:"width"`
		Height     int    `json:"height"`
		Duration   string `json:"duration"`
	} `json:"streams"`
}

func (p *Processor) probe(ctx context.Context, in Input, src string) (*Probe, string, error) {
	if in.Format.Kind == KindDocument {
		return nil, "documents are stored as uploaded", nil
	}
	if p.Tools.FFprobe == "" {
		if in.Format.Kind == KindImage {
			return imageProbe(src)
		}
		return nil, "ffprobe is not installed on this server; duration and codecs not checked", nil
	}
	cctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(cctx, p.Tools.FFprobe, "-v", "error", "-print_format", "json", //nolint:gosec // fixed binary, temp path
		"-show_format", "-show_streams", src).Output()
	if err != nil {
		if cctx.Err() != nil {
			return nil, "", fmt.Errorf("ffprobe timed out")
		}
		return nil, "", invalid("the file could not be read as media (ffprobe: %v)", err)
	}
	var fo ffprobeOut
	if err := json.Unmarshal(out, &fo); err != nil {
		return nil, "", invalid("ffprobe returned unreadable output")
	}
	pr := &Probe{Container: fo.Format.FormatName}
	if d, err := strconv.ParseFloat(fo.Format.Duration, 64); err == nil {
		pr.DurationMs = int64(d * 1000)
	}
	pr.BitRate, _ = strconv.ParseInt(fo.Format.BitRate, 10, 64)
	for _, s := range fo.Streams {
		switch s.CodecType {
		case "audio":
			if !pr.HasAudio {
				pr.HasAudio, pr.AudioCodec, pr.Channels = true, s.CodecName, s.Channels
				pr.SampleRate, _ = strconv.Atoi(s.SampleRate)
			}
		case "video":
			// Cover art in an audio file is a one-frame "video" stream.
			isArt := s.CodecName == "mjpeg" || s.CodecName == "png"
			if !pr.HasVideo && (in.Format.Kind == KindImage || !isArt) {
				pr.HasVideo, pr.VideoCodec, pr.Width, pr.Height = true, s.CodecName, s.Width, s.Height
			}
		}
	}
	switch in.Format.Kind {
	case KindAudio, KindVideo:
		if !pr.HasAudio {
			return nil, "", invalid("no audio track found in this file")
		}
		if pr.DurationMs <= 0 {
			return nil, "", invalid("the audio has no measurable duration")
		}
		d := fmt.Sprintf("%s, %s %d Hz %dch", fmtDuration(pr.DurationMs), pr.AudioCodec, pr.SampleRate, pr.Channels)
		if pr.HasVideo {
			d += fmt.Sprintf(", video %s %dx%d (audio will be extracted)", pr.VideoCodec, pr.Width, pr.Height)
		}
		return pr, d, nil
	default:
		if pr.Width <= 0 || pr.Height <= 0 {
			return nil, "", invalid("the image has no dimensions")
		}
		if int64(pr.Width)*int64(pr.Height) > MaxImagePixels {
			return nil, "", invalid("image is %dx%d, larger than the %d MP limit", pr.Width, pr.Height, MaxImagePixels/1_000_000)
		}
		return pr, fmt.Sprintf("%s %dx%d", pr.VideoCodec, pr.Width, pr.Height), nil
	}
}

func imageProbe(src string) (*Probe, string, error) {
	f, err := os.Open(src)
	if err != nil {
		return nil, "", err
	}
	defer f.Close() //nolint:errcheck
	cfg, format, err := image.DecodeConfig(f)
	if err != nil {
		// WebP has no decoder in the standard library; the magic bytes were
		// already checked, so record the probe as skipped.
		return nil, "image dimensions not checked (ffprobe not installed)", nil //nolint:nilerr
	}
	if int64(cfg.Width)*int64(cfg.Height) > MaxImagePixels {
		return nil, "", invalid("image is %dx%d, larger than the %d MP limit", cfg.Width, cfg.Height, MaxImagePixels/1_000_000)
	}
	return &Probe{Container: format, Width: cfg.Width, Height: cfg.Height, HasVideo: true, VideoCodec: format},
		fmt.Sprintf("%s %dx%d", format, cfg.Width, cfg.Height), nil
}

func fmtDuration(ms int64) string {
	d := time.Duration(ms) * time.Millisecond
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	s := int(d.Seconds()) % 60
	if h > 0 {
		return fmt.Sprintf("%dh%02dm%02ds", h, m, s)
	}
	return fmt.Sprintf("%dm%02ds", m, s)
}

// Loudness target for playback copies: -16 LUFS integrated, -1.5 dBTP, the
// common target for spoken-word streaming.
const loudnorm = "loudnorm=I=-16:TP=-1.5:LRA=11"

func (p *Processor) transcode(ctx context.Context, in Input, src, dir string) ([]Derivative, string, error) {
	if in.Format.Kind == KindDocument || in.Purpose == PurposeRightsDocument {
		return nil, "kept exactly as signed: legal documents are never re-encoded", nil
	}
	if p.Tools.FFmpeg == "" {
		return nil, "ffmpeg is not installed on this server; the original is stored as uploaded", nil
	}
	type spec struct {
		role, name, ctype string
		args              []string
	}
	var specs []spec
	switch in.Format.Kind {
	case KindAudio, KindVideo:
		// Voice source media keeps its original for the intake worker; the
		// copy here is for listening in the console, so a lower bitrate is
		// enough. Library audio gets a full-quality playback copy.
		br := "96k"
		if in.Purpose == PurposeVoiceRecording {
			br = "64k"
		}
		specs = append(specs, spec{"playback", "playback.m4a", "audio/mp4", []string{
			"-vn", "-map", "0:a:0", "-af", loudnorm, "-ac", "1", "-ar", "48000",
			"-c:a", "aac", "-b:a", br, "-movflags", "+faststart", "-map_metadata", "-1"}})
	case KindImage:
		specs = append(specs,
			spec{"display", "display.jpg", "image/jpeg", []string{"-frames:v", "1", "-map_metadata", "-1",
				"-vf", "scale='min(1600,iw)':'min(1600,ih)':force_original_aspect_ratio=decrease", "-q:v", "3"}},
			spec{"thumb", "thumb.jpg", "image/jpeg", []string{"-frames:v", "1", "-map_metadata", "-1",
				"-vf", "scale='min(480,iw)':'min(480,ih)':force_original_aspect_ratio=decrease", "-q:v", "4"}})
	}
	var out []Derivative
	var notes []string
	for _, s := range specs {
		dst := filepath.Join(dir, s.name)
		args := append([]string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y", "-i", src}, s.args...)
		args = append(args, dst)
		cctx, cancel := context.WithTimeout(ctx, 45*time.Minute)
		var stderr bytes.Buffer
		cmd := exec.CommandContext(cctx, p.Tools.FFmpeg, args...) //nolint:gosec // fixed binary and arguments
		cmd.Stderr = &stderr
		err := cmd.Run()
		timedOut := cctx.Err() != nil
		cancel()
		if err != nil {
			if timedOut {
				return nil, "", fmt.Errorf("ffmpeg timed out making %s", s.name)
			}
			msg := strings.TrimSpace(stderr.String())
			if len(msg) > 300 {
				msg = msg[:300]
			}
			return nil, "", invalid("ffmpeg could not process the file (%s): %s", s.name, msg)
		}
		data, err := os.ReadFile(dst)
		if err != nil {
			return nil, "", err
		}
		sum := sha256.Sum256(data)
		key := strings.TrimSuffix(in.DerivedPrefix, "/") + "/" + s.name
		if err := p.Store.Upload(ctx, key, data, map[string]string{"derived_from": in.Key, "role": s.role}); err != nil {
			return nil, "", fmt.Errorf("store %s: %w", s.name, err)
		}
		out = append(out, Derivative{Role: s.role, Key: key, ContentType: s.ctype, Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])})
		notes = append(notes, fmt.Sprintf("%s (%s)", s.name, HumanBytes(int64(len(data)))))
	}
	detail := strings.Join(notes, ", ")
	if in.Format.Kind != KindImage {
		detail += ", loudness normalised to -16 LUFS"
	}
	return out, detail, nil
}
