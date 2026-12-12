package mediaupload

import (
	"errors"
	"testing"
)

func TestCheckAcceptsEachPurposesFormatsAndRefusesOthers(t *testing.T) {
	cases := []struct {
		p    Purpose
		name string
		size int64
		want error
	}{
		{PurposeVoiceRecording, "sermon.MP4", 10 << 20, nil},
		{PurposeVoiceRecording, "master.flac", 1, nil},
		{PurposeVoiceRecording, "notes.pdf", 1, ErrFormat},
		{PurposeVoiceRecording, "huge.wav", 5 * gib, ErrTooLarge},
		{PurposeAudio, "clip.mp4", 1, ErrFormat}, // video is voice intake only
		{PurposeAudio, "empty.wav", 0, ErrEmpty},
		{PurposeImage, "cover.webp", 1 << 20, nil},
		{PurposeImage, "cover.gif", 1, ErrFormat},
		{PurposeRightsDocument, "licence.pdf", 1 << 20, nil},
		{PurposeRightsDocument, "licence.docx", 1, ErrFormat},
		{"podcast", "x.mp3", 1, ErrUnknownPurpose},
	}
	for _, c := range cases {
		_, err := Check(c.p, c.name, c.size)
		if (c.want == nil) != (err == nil) || (c.want != nil && !errors.Is(err, c.want)) {
			t.Errorf("Check(%s, %s, %d) = %v, want %v", c.p, c.name, c.size, err, c.want)
		}
	}
}

func TestPartPlanStaysWithinS3Limits(t *testing.T) {
	for _, size := range []int64{1, 5 << 20, 16 << 20, 16<<20 + 1, 4 * gib, 200 * gib} {
		for _, direct := range []bool{true, false} {
			ps, n := PartPlan(size, direct)
			if n < 1 || n > 10000 {
				t.Errorf("size %d: %d parts", size, n)
			}
			if direct && n > 1 && ps < 5<<20 {
				t.Errorf("size %d: part size %d below the S3 minimum", size, ps)
			}
			if int64(n)*ps < size || int64(n-1)*ps >= size {
				t.Errorf("size %d: %d x %d does not cover the file exactly", size, n, ps)
			}
		}
	}
	if ps, _ := PartPlan(100<<20, false); ps != 4<<20 {
		t.Errorf("API-hosted parts should be 4 MiB, got %d", ps)
	}
}

func TestSniffAndMatchContent(t *testing.T) {
	wav := append([]byte("RIFF\x00\x00\x00\x00WAVEfmt "), make([]byte, 20)...)
	mp4 := []byte("\x00\x00\x00\x20ftypisom\x00\x00\x02\x00")
	cases := []struct {
		ext  string
		head []byte
		ok   bool
	}{
		{".wav", wav, true},
		{".mp4", mp4, true},
		{".m4a", mp4, true},
		{".mov", mp4, true},
		{".wav", mp4, false},
		{".mp3", []byte("ID3\x04\x00"), true},
		{".mp3", []byte{0xFF, 0xFB, 0x90, 0x00}, true},
		{".aac", []byte{0xFF, 0xF1, 0x50, 0x80}, true},
		{".flac", []byte("fLaC\x00\x00"), true},
		{".ogg", []byte("OggS\x00"), true},
		{".mkv", []byte{0x1A, 0x45, 0xDF, 0xA3, 0x01}, true},
		{".png", []byte("\x89PNG\r\n\x1a\n...."), true},
		{".jpg", []byte{0xFF, 0xD8, 0xFF, 0xE0}, true},
		{".webp", []byte("RIFF\x00\x00\x00\x00WEBPVP8 "), true},
		{".pdf", []byte("%PDF-1.7\n"), true},
		{".pdf", []byte("<html>"), false},
		{".jpg", []byte("<?php echo 1; ?>"), false},
	}
	for _, c := range cases {
		f, _ := FormatFor(c.ext)
		if err := MatchContent(f, c.head); (err == nil) != c.ok {
			t.Errorf("%s with %q: err=%v, want ok=%v", c.ext, c.head, err, c.ok)
		}
	}
}
