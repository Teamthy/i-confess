package bible

import (
	"strings"
	"testing"
)

// Zefania numbers chapters with a cnumber attribute and no osisID. Before this
// was handled every Zefania file (ASV, Darby, Statenvertaling) parsed to books
// with zero chapters, so `bible-import verify` failed them all.
func TestParseZefaniaChapterNumbers(t *testing.T) {
	src := "\xef\xbb\xbf" + `<?xml version="1.0" encoding="utf-8"?>
<XMLBIBLE biblename="Test">
  <INFORMATION><title>Test</title></INFORMATION>
  <BIBLEBOOK bnumber="43" bname="John">
    <CHAPTER cnumber="3">
      <VERS vnumber="16">For God so loved the world</VERS>
      <VERS vnumber="17">For God sent not his Son</VERS>
    </CHAPTER>
    <CHAPTER cnumber="4">
      <VERS vnumber="1">When therefore the Lord knew</VERS>
    </CHAPTER>
  </BIBLEBOOK>
</XMLBIBLE>`
	tr, err := Parse(strings.NewReader(src), FormatZefania, "test")
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := tr.Text("John", 3, 16); !ok || got != "For God so loved the world" {
		t.Fatalf("John 3:16 = %q, %v", got, ok)
	}
	if got, ok := tr.Text("John", 4, 1); !ok || !strings.HasPrefix(got, "When therefore") {
		t.Fatalf("John 4:1 = %q, %v", got, ok)
	}
	if tr.VerseCount() != 3 {
		t.Fatalf("parsed %d verses, want 3", tr.VerseCount())
	}
}
