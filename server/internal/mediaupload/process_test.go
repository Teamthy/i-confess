package mediaupload

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"io"
	"math"
	"os"
	"os/exec"
	"strings"
	"testing"
)

type memStore struct{ objects map[string][]byte }

func (m *memStore) Open(_ context.Context, key string) (io.ReadCloser, error) {
	b, ok := m.objects[key]
	if !ok {
		return nil, io.ErrUnexpectedEOF
	}
	return io.NopCloser(bytes.NewReader(b)), nil
}

func (m *memStore) Upload(_ context.Context, key string, data []byte, _ map[string]string) error {
	m.objects[key] = append([]byte(nil), data...)
	return nil
}

// tone is a valid 16-bit mono WAV.
func tone(seconds int) []byte {
	rate := 16000
	n := rate * seconds
	var b bytes.Buffer
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, uint32(36+n*2))
	b.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(rate), uint32(rate * 2), uint16(2), uint16(16)} {
		_ = binary.Write(&b, binary.LittleEndian, v)
	}
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, uint32(n*2))
	for i := 0; i < n; i++ {
		_ = binary.Write(&b, binary.LittleEndian, int16(8000*math.Sin(2*math.Pi*220*float64(i)/float64(rate))))
	}
	return b.Bytes()
}

func run(t *testing.T, tools Tools, data []byte, in Input) (*Result, []Step, error) {
	t.Helper()
	st := &memStore{objects: map[string][]byte{in.Key: data}}
	var steps []Step
	p := &Processor{Store: st, Tools: tools, TempDir: t.TempDir(), OnStep: func(s Step) { steps = append(steps, s) }}
	res, err := p.Run(context.Background(), in)
	return res, steps, err
}

func wavInput(data []byte) Input {
	f, _ := FormatFor(".wav")
	return Input{Purpose: PurposeAudio, Format: f, Key: "media/audio/x/original.wav", DeclaredSize: int64(len(data)), DerivedPrefix: "media/audio/x"}
}

func TestVerifyHashesAndRecordsSkippedStepsWithoutFFmpeg(t *testing.T) {
	data := tone(1)
	sum := sha256.Sum256(data)
	in := wavInput(data)
	in.DeclaredSHA256 = hex.EncodeToString(sum[:])
	res, steps, err := run(t, Tools{}, data, in)
	if err != nil {
		t.Fatal(err)
	}
	if res.SHA256 != in.DeclaredSHA256 || res.Size != int64(len(data)) {
		t.Fatalf("result %+v", res)
	}
	last := map[string]string{}
	for _, s := range steps {
		last[s.Name] = s.Status
	}
	if last[StepVerify] != StepDone || last[StepProbe] != StepSkipped || last[StepTranscode] != StepSkipped {
		t.Fatalf("steps %v", last)
	}
}

func TestVerifyRefusesTamperedOrMislabelledFiles(t *testing.T) {
	data := tone(1)
	in := wavInput(data)

	short := in
	short.DeclaredSize++
	if _, _, err := run(t, Tools{}, data, short); !IsValidation(err) || !strings.Contains(err.Error(), "declared") {
		t.Fatalf("size mismatch: %v", err)
	}
	bad := in
	bad.DeclaredSHA256 = strings.Repeat("0", 64)
	if _, _, err := run(t, Tools{}, data, bad); !IsValidation(err) || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("checksum mismatch: %v", err)
	}
	junk := bytes.Repeat([]byte{0x42}, 4096)
	if _, _, err := run(t, Tools{}, junk, wavInput(junk)); !IsValidation(err) || !strings.Contains(err.Error(), "do not match") {
		t.Fatalf("mislabelled: %v", err)
	}
}

func TestProbeAndTranscodeWithFFmpeg(t *testing.T) {
	tools := DetectTools("")
	if tools.FFmpeg == "" || tools.FFprobe == "" {
		t.Skip("ffmpeg/ffprobe not installed; the no-ffmpeg path is covered above")
	}
	data := tone(2)
	res, _, err := run(t, tools, data, wavInput(data))
	if err != nil {
		t.Fatal(err)
	}
	if res.Probe == nil || !res.Probe.HasAudio || res.Probe.DurationMs < 1900 || res.Probe.SampleRate != 16000 {
		t.Fatalf("probe %+v", res.Probe)
	}
	if len(res.Derivatives) != 1 || res.Derivatives[0].Role != "playback" || res.Derivatives[0].Key != "media/audio/x/playback.m4a" {
		t.Fatalf("derivatives %+v", res.Derivatives)
	}
	// A video file without an audio track cannot feed voice intake.
	silent := t.TempDir() + "/v.mp4"
	if out, err := exec.Command(tools.FFmpeg, "-loglevel", "error", "-f", "lavfi", "-i", "testsrc=size=64x64:rate=5", "-t", "1",
		"-pix_fmt", "yuv420p", silent).CombinedOutput(); err != nil {
		t.Skipf("cannot make a test video: %v %s", err, out)
	}
	vid, _ := readFile(silent)
	f, _ := FormatFor(".mp4")
	_, _, err = run(t, tools, vid, Input{Purpose: PurposeVoiceRecording, Format: f, Key: "voice-private/v/original.mp4", DeclaredSize: int64(len(vid)), DerivedPrefix: "voice-private/v"})
	if !IsValidation(err) || !strings.Contains(err.Error(), "no audio track") {
		t.Fatalf("silent video: %v", err)
	}
}

func TestRightsDocumentsAreNeverReencoded(t *testing.T) {
	data := []byte("%PDF-1.4\n%%EOF\n")
	f, _ := FormatFor(".pdf")
	res, steps, err := run(t, DetectTools(""), data, Input{Purpose: PurposeRightsDocument, Format: f, Key: "voice-private/r/original.pdf",
		DeclaredSize: int64(len(data)), DerivedPrefix: "voice-private/r"})
	if err != nil || len(res.Derivatives) != 0 {
		t.Fatalf("err=%v derivatives=%v", err, res)
	}
	for _, s := range steps {
		if s.Name == StepTranscode && s.Status == StepDone {
			t.Fatal("a legal document was transcoded")
		}
	}
}

func readFile(p string) ([]byte, error) { return osReadFile(p) }

var osReadFile = os.ReadFile
