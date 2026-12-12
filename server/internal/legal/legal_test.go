package legal

import (
	"strings"
	"testing"
)

func TestDocumentsLoadWithoutReviewNotes(t *testing.T) {
	for _, kind := range Kinds {
		doc, ok := Get(kind)
		if !ok {
			t.Fatalf("%s: missing", kind)
		}
		if doc.Title == "" || doc.Updated == "" {
			t.Errorf("%s: title %q updated %q", kind, doc.Title, doc.Updated)
		}
		if strings.Contains(doc.Markdown, "<!--") || strings.Contains(doc.Markdown, "DRAFT FOR LEGAL REVIEW") {
			t.Errorf("%s: review notes leaked into the served text", kind)
		}
		if !strings.HasPrefix(doc.Markdown, "# ") {
			t.Errorf("%s: served text should start at the title, got %q", kind, doc.Markdown[:20])
		}
	}
	if _, ok := Get("../go.mod"); ok {
		t.Fatal("path outside the embedded set was served")
	}
	if _, ok := Get("cookies"); ok {
		t.Fatal("unknown kind was served")
	}
}

// The privacy policy must keep naming every processor the running system
// sends personal data to. Removing one here should be a deliberate change.
func TestPrivacyNamesTheProcessors(t *testing.T) {
	doc, _ := Get("privacy")
	for _, name := range []string{"Supabase", "Render", "Vercel", "Upstash", "Paystack", "Apple", "Google", "Postmark", "Anthropic", "7-day grace period"} {
		if !strings.Contains(doc.Markdown, name) {
			t.Errorf("privacy policy no longer mentions %q", name)
		}
	}
}
