package bible

import (
	"strings"
	"testing"
)

func TestRegistryRightsAreExplicitAndDefaultDeny(t *testing.T) {
	for _, version := range Versions {
		if (version.Provider != SourceOpenBibles && version.Provider != SourceEBible) ||
			version.Provider != version.Source || version.ProviderTranslationID != version.ID {
			t.Errorf("%s has inconsistent source provenance: provider=%q source=%q provider id=%q",
				version.ID, version.Provider, version.Source, version.ProviderTranslationID)
		}
		if version.Status != "active" || !version.Rights.APIExposureAllowed || !version.Rights.CopyAllowed || !version.Rights.OfflineAllowed {
			t.Errorf("reviewed local translation %q lacks its explicit grants", version.ID)
		}
		if version.Rights.OfflineAllowed && version.OfflineMaxDays < 1 {
			t.Errorf("%s allows offline use with no offline window", version.ID)
		}
		if version.Rights.AudioAllowed {
			t.Errorf("audio must require a separate review for %q", version.ID)
		}
	}
}

// The user-facing promise is twenty free versions, including the Nigerian
// languages. Shrinking the list, or quietly losing Yoruba, Igbo or Hausa,
// should be a deliberate change to this test.
func TestRegistryShipsTwentyVersionsIncludingNigerianLanguages(t *testing.T) {
	if len(Versions) != 20 {
		t.Fatalf("registry has %d versions, want 20", len(Versions))
	}
	seen := map[string]bool{}
	for _, v := range Versions {
		if seen[v.ID] {
			t.Errorf("duplicate version id %q", v.ID)
		}
		seen[v.ID] = true
	}
	for _, lang := range []string{"en", "yo", "ig", "ha", "fr"} {
		found := false
		for _, v := range Versions {
			if v.Language == lang {
				found = true
			}
		}
		if !found {
			t.Errorf("no version in language %q", lang)
		}
	}
	if DefaultVersion().ID != "kjv" || Versions[0].ID != "kjv" {
		t.Errorf("KJV must stay the default and first: the confession corpus cites it")
	}
	for i, v := range Versions {
		if v.SortOrder != i+1 {
			t.Errorf("%s sort order %d, want %d", v.ID, v.SortOrder, i+1)
		}
	}
}

// Public-domain text needs no notice; every openly licensed version must carry
// the licence's required notice, or the apps would show a provenance line
// where CC BY / BY-SA require attribution.
func TestOpenlyLicensedVersionsCarryTheirNotice(t *testing.T) {
	for _, v := range Versions {
		if v.Rights.PublicDomain {
			if v.Licence != "Public Domain" || v.Rights.AttributionRequired {
				t.Errorf("%s: public-domain row with licence %q / attribution %v", v.ID, v.Licence, v.Rights.AttributionRequired)
			}
			continue
		}
		if !strings.HasPrefix(v.Licence, "CC BY") || v.LicenceURL == "" {
			t.Errorf("%s: not public domain and no open licence recorded (%q)", v.ID, v.Licence)
		}
		if !v.Rights.AttributionRequired || v.AttributionText == "" || v.AttributionNotice() != v.AttributionText {
			t.Errorf("%s: open licence without its attribution notice", v.ID)
		}
		if v.Rights.ModificationAllowed {
			t.Errorf("%s: the platform shows the text verbatim and must not claim a modification grant", v.ID)
		}
		if v.Copyright == "" {
			t.Errorf("%s: copyright line missing", v.ID)
		}
		if strings.Contains(v.Publisher, "Biblica") && !strings.Contains(v.AttributionText, "Biblica®") {
			t.Errorf("%s: Biblica Open texts must keep the Biblica® trademark in the notice", v.ID)
		}
	}
}

func TestSourceURLsMatchTheirUpstream(t *testing.T) {
	for _, v := range Versions {
		switch v.Source {
		case SourceEBible:
			if v.ArchiveMember == "" || !strings.HasSuffix(v.SourceFile, "_usfx.zip") ||
				v.FetchURL() != EBibleBase+v.SourceFile || v.FallbackURL() != "" ||
				!strings.HasPrefix(v.BlobURL(), "https://ebible.org/Scriptures/details.php?id=") {
				t.Errorf("%s: inconsistent eBible source: %+v", v.ID, v)
			}
		case SourceOpenBibles:
			if v.ArchiveMember != "" || !strings.HasSuffix(v.FetchURL(), "/"+v.SourceFile) ||
				!strings.HasSuffix(v.FallbackURL(), "/"+v.SourceFile) || v.BlobURL() != OpenBiblesBase+v.SourceFile {
				t.Errorf("%s: inconsistent open-bibles source", v.ID)
			}
		default:
			t.Errorf("%s: unknown source %q", v.ID, v.Source)
		}
		if len(v.SHA256) != 64 || v.Bytes < 64*1024 {
			t.Errorf("%s: digest or size not pinned", v.ID)
		}
	}
}

func TestEveryVersionLanguageHasARow(t *testing.T) {
	for _, v := range Versions {
		row, ok := LanguageRows[v.Language]
		if !ok || row.ID != v.Language || row.ISO6393 == "" || row.NativeName == "" {
			t.Errorf("%s: language %q has no complete bible_languages row", v.ID, v.Language)
		}
	}
}
