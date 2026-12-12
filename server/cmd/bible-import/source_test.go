package main

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Teamthy/i-confess/internal/bible"
)

const tinyUSFX = `<?xml version="1.0" encoding="utf-8"?>
<usfx><book id="JHN"><c id="3"/><p><v id="16"/>Nítorí Ọlọ́run fẹ́ aráyé<ve/></p></book></usfx>`

func writeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, body); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// eBible ships a zip; the text is the member the registry names, and nothing
// else in the archive (copyright pages, other files) is read.
func TestOpenSourceReadsTheNamedZipMember(t *testing.T) {
	v, ok := bible.VersionByID("yoruba")
	if !ok {
		t.Fatal("yoruba missing from registry")
	}
	path := filepath.Join(t.TempDir(), v.SourceFile)
	writeZip(t, path, map[string]string{
		"copr.htm":      "<html>copyright</html>",
		v.ArchiveMember: tinyUSFX,
	})
	rc, err := openSource(path, v)
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	tr, err := bible.Parse(rc, v.Format, v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := tr.Text("John", 3, 16); !ok || got != "Nítorí Ọlọ́run fẹ́ aráyé" {
		t.Fatalf("John 3:16 = %q, %v", got, ok)
	}
}

func TestOpenSourceRefusesAZipWithoutTheMember(t *testing.T) {
	v, _ := bible.VersionByID("igbo")
	path := filepath.Join(t.TempDir(), v.SourceFile)
	writeZip(t, path, map[string]string{"other_usfx.xml": tinyUSFX})
	if _, err := openSource(path, v); err == nil || !strings.Contains(err.Error(), v.ArchiveMember) {
		t.Fatalf("missing member: %v", err)
	}
}
