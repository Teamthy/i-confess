// Package mediaupload holds the rules for admin media uploads: which formats
// each purpose accepts, how large a file may be, how it is split into parts,
// how its bytes are checked against its name, and how it is processed once it
// lands in object storage.
//
// The rules live here, not in the handlers, so the web client can be given the
// same table the server enforces (GET /admin/media/config) and so every rule is
// testable without a database.
package mediaupload

import (
	"bytes"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
)

// Kind is the broad type of a file.
type Kind string

// Kinds.
const (
	KindAudio    Kind = "audio"
	KindVideo    Kind = "video"
	KindImage    Kind = "image"
	KindDocument Kind = "document"
)

// Purpose says what an upload is for. It decides the accepted formats, the
// size limit, where the file is stored and what processing it gets.
type Purpose string

// Purposes.
const (
	// PurposeVoiceRecording is licensed source media for a minister voice:
	// studio masters or the rights holder's own existing media. Rights
	// metadata and the source attestation are required.
	PurposeVoiceRecording Purpose = "voice_recording"
	// PurposeAudio is audio for the media library (narration, music beds).
	PurposeAudio Purpose = "audio"
	// PurposeImage is an image for the media library (covers, artwork).
	PurposeImage Purpose = "image"
	// PurposeRightsDocument is a signed licence (or release, amendment,
	// termination) for a minister voice. It is filed against the voice once
	// verified, with the SHA-256 the server computed.
	PurposeRightsDocument Purpose = "rights_document"
)

// Format is one accepted file extension.
type Format struct {
	Ext      string `json:"ext"`
	Kind     Kind   `json:"kind"`
	MIME     string `json:"mime"`
	Family   string `json:"family"` // container family, checked against the file's bytes
	Lossless bool   `json:"lossless,omitempty"`
}

var formats = map[string]Format{
	".wav":  {".wav", KindAudio, "audio/wav", "wav", true},
	".flac": {".flac", KindAudio, "audio/flac", "flac", true},
	".mp3":  {".mp3", KindAudio, "audio/mpeg", "mp3", false},
	".m4a":  {".m4a", KindAudio, "audio/mp4", "isobmff", false},
	".aac":  {".aac", KindAudio, "audio/aac", "aac", false},
	".ogg":  {".ogg", KindAudio, "audio/ogg", "ogg", false},
	".opus": {".opus", KindAudio, "audio/ogg", "ogg", false},
	".webm": {".webm", KindVideo, "video/webm", "matroska", false},
	".mp4":  {".mp4", KindVideo, "video/mp4", "isobmff", false},
	".mov":  {".mov", KindVideo, "video/quicktime", "isobmff", false},
	".mkv":  {".mkv", KindVideo, "video/x-matroska", "matroska", false},
	".jpg":  {".jpg", KindImage, "image/jpeg", "jpeg", false},
	".jpeg": {".jpeg", KindImage, "image/jpeg", "jpeg", false},
	".png":  {".png", KindImage, "image/png", "png", true},
	".webp": {".webp", KindImage, "image/webp", "webp", false},
	".pdf":  {".pdf", KindDocument, "application/pdf", "pdf", true},
}

// Rule is what one purpose accepts.
type Rule struct {
	Purpose  Purpose  `json:"purpose"`
	Label    string   `json:"label"`
	Exts     []string `json:"exts"`
	MaxBytes int64    `json:"maxBytes"`
	Note     string   `json:"note"`
}

const (
	gib = int64(1) << 30
	mib = int64(1) << 20
)

var rules = map[Purpose]Rule{
	PurposeVoiceRecording: {
		Purpose: PurposeVoiceRecording, Label: "Minister voice source media",
		Exts:     []string{".wav", ".flac", ".mp3", ".m4a", ".aac", ".ogg", ".opus", ".webm", ".mp4", ".mov", ".mkv"},
		MaxBytes: 4 * gib,
		Note: "Studio WAV or FLAC is best. The rights holder's own existing media (sermon videos, podcasts, broadcasts) " +
			"is accepted: the audio track is extracted. Must come from the rights holder, never a platform download.",
	},
	PurposeAudio: {
		Purpose: PurposeAudio, Label: "Audio",
		Exts:     []string{".wav", ".flac", ".mp3", ".m4a", ".aac", ".ogg", ".opus"},
		MaxBytes: 1 * gib,
		Note:     "WAV or FLAC masters preferred. A loudness-normalised AAC copy is made for playback.",
	},
	PurposeRightsDocument: {
		Purpose: PurposeRightsDocument, Label: "Voice rights document",
		Exts:     []string{".pdf", ".jpg", ".jpeg", ".png"},
		MaxBytes: 25 * mib,
		Note:     "The signed licence as a PDF (or a clear scan). Stored privately; its SHA-256 is recorded with the grant.",
	},
	PurposeImage: {
		Purpose: PurposeImage, Label: "Image",
		Exts:     []string{".jpg", ".jpeg", ".png", ".webp"},
		MaxBytes: 25 * mib,
		Note:     "JPEG, PNG or WebP. Metadata (including location) is removed; display and thumbnail sizes are made.",
	},
}

// Errors returned by validation. They are shown to the uploader as written.
var (
	ErrUnknownPurpose = errors.New("unknown upload purpose")
	ErrFormat         = errors.New("this file type is not accepted for this upload")
	ErrTooLarge       = errors.New("file is larger than this upload allows")
	ErrEmpty          = errors.New("file is empty")
	ErrContentFormat  = errors.New("file contents do not match its extension")
)

// RuleFor returns the rule for a purpose.
func RuleFor(p Purpose) (Rule, error) {
	r, ok := rules[p]
	if !ok {
		return Rule{}, fmt.Errorf("%w %q", ErrUnknownPurpose, p)
	}
	return r, nil
}

// Rules lists every purpose's rule, sorted by purpose.
func Rules() []Rule {
	out := make([]Rule, 0, len(rules))
	for _, r := range rules {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Purpose < out[j].Purpose })
	return out
}

// FormatFor looks up an extension.
func FormatFor(ext string) (Format, bool) {
	f, ok := formats[strings.ToLower(ext)]
	return f, ok
}

// Check validates a proposed upload before any bytes are sent.
func Check(p Purpose, filename string, size int64) (Format, error) {
	r, err := RuleFor(p)
	if err != nil {
		return Format{}, err
	}
	ext := strings.ToLower(path.Ext(strings.TrimSpace(filename)))
	f, ok := formats[ext]
	allowed := false
	for _, e := range r.Exts {
		allowed = allowed || e == ext
	}
	if !ok || !allowed {
		return Format{}, fmt.Errorf("%w (accepted: %s)", ErrFormat, strings.Join(r.Exts, ", "))
	}
	if size <= 0 {
		return Format{}, ErrEmpty
	}
	if size > r.MaxBytes {
		return Format{}, fmt.Errorf("%w (limit %s)", ErrTooLarge, HumanBytes(r.MaxBytes))
	}
	return f, nil
}

// PartPlan picks the part size and count for a file. direct is true when the
// browser uploads to the bucket itself; the API-hosted fallback uses smaller
// parts so each request stays well inside proxy body limits.
func PartPlan(size int64, direct bool) (partSize int64, parts int) {
	partSize = 16 * mib
	if !direct {
		partSize = 4 * mib
	}
	// Never more than 10,000 parts: grow the part size, in whole MiB.
	if need := (size + 9999) / 10000; need > partSize {
		partSize = ((need + mib - 1) / mib) * mib
	}
	parts = int((size + partSize - 1) / partSize)
	if parts < 1 {
		parts = 1
	}
	return partSize, parts
}

// Sniff names the container family of a file from its first bytes. An empty
// result means the bytes match none of the accepted formats.
func Sniff(h []byte) string {
	switch {
	case len(h) >= 12 && bytes.Equal(h[0:4], []byte("RIFF")) && bytes.Equal(h[8:12], []byte("WAVE")):
		return "wav"
	case len(h) >= 12 && bytes.Equal(h[0:4], []byte("RIFF")) && bytes.Equal(h[8:12], []byte("WEBP")):
		return "webp"
	case len(h) >= 4 && bytes.Equal(h[0:4], []byte("fLaC")):
		return "flac"
	case len(h) >= 4 && bytes.Equal(h[0:4], []byte("OggS")):
		return "ogg"
	case len(h) >= 12 && bytes.Equal(h[4:8], []byte("ftyp")):
		return "isobmff"
	case len(h) >= 4 && bytes.Equal(h[0:4], []byte{0x1A, 0x45, 0xDF, 0xA3}):
		return "matroska"
	case len(h) >= 3 && bytes.Equal(h[0:3], []byte{0xFF, 0xD8, 0xFF}):
		return "jpeg"
	case len(h) >= 8 && bytes.Equal(h[0:8], []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}):
		return "png"
	case len(h) >= 5 && bytes.Equal(h[0:5], []byte("%PDF-")):
		return "pdf"
	case len(h) >= 3 && bytes.Equal(h[0:3], []byte("ID3")):
		return "mp3"
	case len(h) >= 2 && h[0] == 0xFF && h[1]&0xF6 == 0xF0:
		return "aac" // ADTS sync word with layer bits 00
	case len(h) >= 2 && h[0] == 0xFF && h[1]&0xE0 == 0xE0:
		return "mp3" // MPEG audio frame sync
	}
	return ""
}

// MatchContent checks a file's first bytes against its declared format.
// ADTS AAC and MPEG audio share a sync word, so an .aac whose first frame
// reads as MPEG audio (or the reverse) is accepted; ffprobe settles it.
func MatchContent(f Format, head []byte) error {
	got := Sniff(head)
	if got == f.Family || (f.Family == "aac" && got == "mp3") || (f.Family == "mp3" && got == "aac") {
		return nil
	}
	if got == "" {
		return fmt.Errorf("%w: expected %s, found unrecognised data", ErrContentFormat, f.Family)
	}
	return fmt.Errorf("%w: expected %s, found %s", ErrContentFormat, f.Family, got)
}

// HumanBytes renders a size for messages.
func HumanBytes(n int64) string {
	switch {
	case n >= gib:
		return fmt.Sprintf("%.1f GB", float64(n)/float64(gib))
	case n >= mib:
		return fmt.Sprintf("%.0f MB", float64(n)/float64(mib))
	default:
		return fmt.Sprintf("%d KB", n>>10)
	}
}
