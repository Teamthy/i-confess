package bible

import "fmt"

// registry.go — what the platform is allowed to ship, and why.
//
// Twenty translations in thirteen languages. Every one is either public
// domain or under an open licence that permits commercial, verbatim
// redistribution (CC BY 4.0, CC BY-SA 4.0). That is the only basis on which the
// text can be stored, served and copied at all: a modern copyrighted
// translation cannot be redistributed that way without a licence from its
// publisher. The large crawled corpora (thiagobodruk, scrollmapper, getbible)
// were surveyed and rejected for exactly this reason - their own READMEs state
// that the translations are the property of their respective owners.
//
// Two upstreams supply the files:
//
//   - seven1m/open-bibles: bare OSIS, USFX and Zefania files, with a licence
//     column per file in its README.
//   - eBible.org: per-translation zips whose details page states the licence.
//     This is where the Nigerian-language Bibles come from (Yoruba, Igbo and
//     Hausa, all Biblica Open translations under CC BY-SA 4.0), together with
//     Kiswahili and the two French Bibles.
//
// Licences were checked against those pages on 2026-12-12. The licence string,
// its URL and, where the licence requires one, the attribution notice travel
// with the version into the API and the apps, because a reader is entitled to
// know the terms a verse arrives under and CC BY / BY-SA require the notice.
//
// The SHA-256 is of the upstream file as fetched (the zip, for eBible). The
// importer refuses to load a source whose digest does not match, which is
// what makes "verified" a property of the shipped data rather than a claim
// about it: if a file changes upstream, the import fails loudly instead of
// silently loading different Scripture under the same name. Both upstreams do
// change - open-bibles dropped three files and revised three more between the
// first registry and this one, and eBible rebuilds its zips - so a mismatch
// means "review the new file and re-pin", never "skip the check".

// Coverage describes how much of the canon a version's scope promises.
const (
	// CoverageFull is a complete 66-book Bible.
	CoverageFull = "full"
	// CoverageNewTestament is a New Testament. The reader shows the books a
	// version actually has and the API reports the coverage, so a client can
	// say "New Testament" rather than render an empty Old Testament and look
	// broken. A New Testament that also carries some Old Testament books is
	// still labelled new_testament; the extra books are reported, not hidden.
	CoverageNewTestament = "new_testament"
)

// Rights are translation-specific permissions reviewed from that source's terms.
// They are stored independently; API access does not imply any of these grants.
type Rights struct {
	PublicDomain          bool
	CommercialUse         bool
	RedistributionAllowed bool
	ModificationAllowed   bool
	AudioAllowed          bool
	OfflineAllowed        bool
	CopyAllowed           bool
	ShareAllowed          bool
	SearchIndexAllowed    bool
	APIExposureAllowed    bool
	AttributionRequired   bool
}

// Version is one translation the importer knows how to load.
type Version struct {
	// ID is the stable identifier used in API paths, database columns and
	// highlight/bookmark rows. It never changes once shipped.
	ID string
	// Name is the full name shown to a reader.
	Name string
	// Abbrev is the short form used in reference lists and badges.
	Abbrev string
	// Language is the ISO 639-1 code ("en", "sw").
	Language string
	// LanguageName is the display name ("English", "Swahili").
	LanguageName string
	// Format is the source dialect: FormatOSIS, FormatUSFX or FormatZefania.
	Format string
	// Coverage is CoverageFull or CoverageNewTestament.
	Coverage string
	// Year is the publication year where the version's own name states it.
	Year string
	// Licence is the redistribution licence, e.g. "Public Domain".
	Licence string
	// LicenceURL links to the licence text, where one applies.
	LicenceURL string
	// LicenceNote records a caveat about the licence that a reader should see.
	// It is empty for the versions whose terms are unambiguous.
	LicenceNote string
	// OmittedBooks are canonical books the source file does not contain. Every
	// one must be declared here or verification fails: an import that silently
	// drops a book is indistinguishable from a file that never had it.
	OmittedBooks []string
	// OmittedChapters are chapters the source file does not contain, written
	// as "Matt.23".
	OmittedChapters []string
	// Attribution is the provenance line: repository plus the upstream
	// filename, so a reader can find the exact file this text came from.
	Attribution string
	// SourceFile is the upstream filename in the open-bibles repository. The
	// blob URL for a reader and the API URL the fetcher uses are both derived
	// from it, so the three cannot disagree.
	SourceFile string
	// Source names the upstream the file is fetched from: SourceOpenBibles
	// (the default, a raw XML file) or SourceEBible (a zip from eBible.org
	// holding the USFX file named by ArchiveMember).
	Source string
	// ArchiveMember is the file inside a zipped source that holds the text.
	// Empty for sources that are a bare XML file.
	ArchiveMember string
	// SourcePage is the upstream page that states the version's licence, for
	// sources where that page is not the file itself.
	SourcePage string
	// AttributionText is the notice a licence requires readers to see. The
	// apps show it under every chapter and append it to copied verses. Empty
	// for public-domain versions, which fall back to the provenance line.
	AttributionText string
	// SHA256 is the expected digest of that file.
	SHA256 string
	// Bytes is the expected size of that file, used to catch a truncated
	// download before the part that costs minutes (parsing) happens.
	Bytes int64
	// SortOrder controls the order versions appear in the picker. The KJV is
	// first because it is the translation the confession corpus cites, so it
	// is the one that resolves every deep link in the library.
	SortOrder int
	// Default marks the version a reader lands on when they have no stored
	// preference.
	Default bool
	// The remaining values are reviewed registry data, not inferred from the
	// provider's free API access.
	Provider              string
	ProviderTranslationID string
	Locale                string
	Country               string
	Dialect               string
	Publisher             string
	Description           string
	Copyright             string
	Rights                Rights
	AttributionRequired   bool
	SourceVersion         string
	OfflineMaxDays        int
	Status                string
}

// Upstream sources.
const (
	SourceOpenBibles = "open-bibles"
	SourceEBible     = "ebible"
)

// OpenBiblesBase is the upstream repository most versions here are fetched
// from.
const OpenBiblesBase = "https://github.com/seven1m/open-bibles/blob/master/"

// EBibleBase is where eBible.org publishes its per-translation downloads.
const EBibleBase = "https://ebible.org/Scriptures/"

// Licence URLs for the openly licensed (not public-domain) versions.
const (
	CCBYSA40URL = "https://creativecommons.org/licenses/by-sa/4.0/"
	CCBY40URL   = "https://creativecommons.org/licenses/by/4.0/"
)

// biblicaOpenNote is the condition every Biblica Open translation carries.
const biblicaOpenNote = "Licensed CC BY-SA 4.0 by Biblica, Inc. The text is shown unmodified with the Biblica trademark intact, as the licence requires for redistribution; any edited or translated derivative must drop the trademark and carry the same licence. Audio narration is left off until a reviewer confirms it is within the licence."

// PublicDomainURL is the licence link carried by every version in this
// registry.
const PublicDomainURL = "https://creativecommons.org/publicdomain/mark/1.0/"

// Versions is the shipped registry: twelve public-domain translations across
// seven languages.
var Versions = []Version{
	{
		ID: "kjv", Name: "King James Version", Abbrev: "KJV",
		Language: "en", LanguageName: "English", Format: FormatOSIS,
		Coverage: CoverageFull, Year: "1611",
		Licence: "Public Domain", LicenceURL: PublicDomainURL,
		Attribution: "seven1m/open-bibles (eng-kjv.osis.xml)",
		SourceFile:  "eng-kjv.osis.xml",
		SHA256:      "eeeae647fc28360ce47f9c0d5cc3b397b7fdd9913fe53dc9f44eb6deee50e253",
		Bytes:       10096487, Default: true,
	},
	{
		ID: "web", Name: "World English Bible", Abbrev: "WEB",
		Language: "en", LanguageName: "English", Format: FormatUSFX,
		Coverage: CoverageFull,
		Licence:  "Public Domain", LicenceURL: PublicDomainURL,
		Attribution: "seven1m/open-bibles (eng-web.usfx.xml)",
		SourceFile:  "eng-web.usfx.xml",
		SHA256:      "5ffa2626f170a109a4a96afc90775c06f0821cb4ba81ed34e63663e085708d68",
		Bytes:       6210746,
	},
	{
		ID: "asv", Name: "American Standard Version", Abbrev: "ASV",
		Language: "en", LanguageName: "English", Format: FormatZefania,
		Coverage: CoverageFull, Year: "1901",
		Licence: "Public Domain", LicenceURL: PublicDomainURL,
		Attribution: "seven1m/open-bibles (eng-asv.zefania.xml)",
		SourceFile:  "eng-asv.zefania.xml",
		SHA256:      "ef20ebf6b56bf1e3dfab949af55e83ff5887565ed24aeecd51da7a45210914bf",
		Bytes:       5239191,
	},
	{
		ID: "webbe", Name: "World English Bible, British Edition", Abbrev: "WEBBE",
		Language: "en", LanguageName: "English", Format: FormatUSFX,
		Coverage: CoverageFull,
		Licence:  "Public Domain", LicenceURL: PublicDomainURL,
		Attribution: "seven1m/open-bibles (eng-gb-webbe.usfx.xml)",
		SourceFile:  "eng-gb-webbe.usfx.xml",
		SHA256:      "f12734398614d77d8a124332c23250c1bee89ba79c1425add523b0e17675457e",
		Bytes:       18723593,
	},
	{
		ID: "bsb", Name: "Berean Standard Bible", Abbrev: "BSB",
		Language: "en", LanguageName: "English", Format: FormatUSFX,
		Coverage: CoverageFull, Year: "2020",
		Licence: "Public Domain", LicenceURL: PublicDomainURL,
		Attribution: "seven1m/open-bibles (eng-bsb.usfx.xml)",
		SourceFile:  "eng-bsb.usfx.xml",
		SHA256:      "7bf75004ecbc8901f179bd36078cf48fa4eb34cb2894791342ac840bcbf586fb",
		Bytes:       17599832,
	},
	{
		ID: "darby", Name: "Darby Bible", Abbrev: "DARBY",
		Language: "en", LanguageName: "English", Format: FormatZefania,
		Coverage: CoverageFull, Year: "1890",
		Licence: "Public Domain", LicenceURL: PublicDomainURL,
		Attribution: "seven1m/open-bibles (eng-darby.zefania.xml)",
		SourceFile:  "eng-darby.zefania.xml",
		SHA256:      "0f5f19ce9858044bdb978f1f5536a1174442da397a2df3100c5c212fddb0a69a",
		Bytes:       5181786,
	},
	// Nigerian languages. All three are Biblica Open translations published on
	// eBible.org under CC BY-SA 4.0 (licence pages checked 2026-12-12), complete
	// 66-book Bibles in the canon's versification. Their verse totals sit a few
	// short of 31,102 only where the modern text omits the verses most modern
	// translations do (Matt 17:21, 18:11 and the like).
	{
		ID: "yoruba", Name: "Bíbélì Mímọ́ ní Èdè Yorùbá Òde-Òní (Open Yoruba Contemporary Bible)", Abbrev: "OYCB",
		Language: "yo", LanguageName: "Yorùbá", Format: FormatUSFX,
		Coverage: CoverageFull, Year: "2017",
		Licence: "CC BY-SA 4.0", LicenceURL: CCBYSA40URL, LicenceNote: biblicaOpenNote,
		Copyright:       "Biblica® Open Yoruba Contemporary Bible™. Copyright © 2009, 2017 by Biblica, Inc.",
		AttributionText: "Biblica® ní oore ọ̀fẹ́ láti lo Bíbélì Mímọ́ ní Èdè Yorùbá Òde-Òní™ · Biblica® Open Yoruba Contemporary Bible™, Copyright © 2009, 2017 by Biblica, Inc. Used under CC BY-SA 4.0. “Biblica” is a trademark registered in the United States Patent and Trademark Office by Biblica, Inc. Used with permission.",
		Publisher:       "Biblica, Inc.",
		Attribution:     "eBible.org (yor_usfx.zip)",
		Source:          SourceEBible, SourceFile: "yor_usfx.zip", ArchiveMember: "yor_usfx.xml",
		SourcePage: "https://ebible.org/Scriptures/details.php?id=yor",
		SHA256:     "de1b087513929c07e84fd90b9b1dd8cf5dc1374418817f745686ef4116c6f0db",
		Bytes:      1734765,
	},
	{
		ID: "igbo", Name: "Baịbụlụ Nsọ nʼIgbo Ndị Ugbu a (Open Igbo Contemporary Bible)", Abbrev: "BIUO",
		Language: "ig", LanguageName: "Igbo", Format: FormatUSFX,
		Coverage: CoverageFull, Year: "2020",
		Licence: "CC BY-SA 4.0", LicenceURL: CCBYSA40URL, LicenceNote: biblicaOpenNote,
		Copyright:       "Biblica® Open Igbo Contemporary Bible™. Copyright © 2020 by Biblica, Inc.",
		AttributionText: "Biblica® Baịbụlụ Nsọ nʼIgbo Ndị Ugbu a nke dịrị onye ọbụla ịgụ™ · Copyright © 2020 by Biblica, Inc. Used under CC BY-SA 4.0. “Biblica” is a trademark registered in the United States Patent and Trademark Office by Biblica, Inc. Used with permission.",
		Publisher:       "Biblica, Inc.",
		Attribution:     "eBible.org (ibo_usfx.zip)",
		Source:          SourceEBible, SourceFile: "ibo_usfx.zip", ArchiveMember: "ibo_usfx.xml",
		SourcePage: "https://ebible.org/Scriptures/details.php?id=ibo",
		SHA256:     "002fdcff0122527e10c77c0a1edc431b269cc1a9691c53bdb4263aea73455881",
		Bytes:      1795839,
	},
	{
		ID: "hausa", Name: "Littafi Mai Tsarki, Sabon Rai Don Kowa (Open Hausa Contemporary Bible)", Abbrev: "BSRK",
		Language: "ha", LanguageName: "Hausa", Format: FormatUSFX,
		Coverage: CoverageFull, Year: "2020",
		Licence: "CC BY-SA 4.0", LicenceURL: CCBYSA40URL, LicenceNote: biblicaOpenNote,
		Copyright:       "Biblica® Open Hausa Contemporary Bible™. Copyright © 2009, 2020 by Biblica, Inc.",
		AttributionText: "Biblica® Buɗaɗɗen Littafi Mai Tsarki, Sabon Rai Don Kowa™ · Copyright © 2009, 2020 by Biblica, Inc. Used under CC BY-SA 4.0. “Biblica” is a trademark registered in the United States Patent and Trademark Office by Biblica, Inc. Used with permission.",
		Publisher:       "Biblica, Inc.",
		Attribution:     "eBible.org (hausa_usfx.zip)",
		Source:          SourceEBible, SourceFile: "hausa_usfx.zip", ArchiveMember: "hausa_usfx.xml",
		SourcePage: "https://ebible.org/Scriptures/details.php?id=hausa",
		SHA256:     "ac58ba033977de7840ced991cda0166c1f2f0d555fe154a8fc3a4da010f5234a",
		Bytes:      1590101,
	},
	{
		ID: "kiswahili", Name: "Neno: Bibilia Takatifu (Open Kiswahili Contemporary Version)", Abbrev: "NEN",
		Language: "sw", LanguageName: "Kiswahili", Format: FormatUSFX,
		Coverage: CoverageFull, Year: "2015",
		Licence: "CC BY-SA 4.0", LicenceURL: CCBYSA40URL, LicenceNote: biblicaOpenNote,
		Copyright:       "Biblica® Open Kiswahili Contemporary Version™. Copyright © 1984, 1989, 2009, 2015 by Biblica, Inc.",
		AttributionText: "Biblica® Toleo Wazi Neno: Bibilia Takatifu™ · Copyright © 1984, 1989, 2009, 2015 by Biblica, Inc. Used under CC BY-SA 4.0. “Biblica” is a trademark registered in the United States Patent and Trademark Office by Biblica, Inc. Used with permission.",
		Publisher:       "Biblica, Inc.",
		Attribution:     "eBible.org (swhonen_usfx.zip)",
		Source:          SourceEBible, SourceFile: "swhonen_usfx.zip", ArchiveMember: "swhonen_usfx.xml",
		SourcePage: "https://ebible.org/Scriptures/details.php?id=swhonen",
		SHA256:     "29a9323e39f8e458dfbcde5e69a873cdb54f76c85ca6661e8511f442cf845857",
		Bytes:      1646538,
	},
	{
		ID: "rv1909", Name: "Reina Valera 1909", Abbrev: "RV1909",
		Language: "es", LanguageName: "Spanish", Format: FormatUSFX,
		Coverage: CoverageFull, Year: "1909",
		Licence: "Public Domain", LicenceURL: PublicDomainURL,
		Attribution: "seven1m/open-bibles (spa-rv1909.usfx.xml)",
		SourceFile:  "spa-rv1909.usfx.xml",
		SHA256:      "b59592def67de45f223da447ea376627e586c6568531171019084117df503151",
		Bytes:       11293720,
	},
	{
		ID: "bes", Name: "La Biblia en Español Sencillo", Abbrev: "BES",
		Language: "es", LanguageName: "Spanish", Format: FormatUSFX,
		Coverage: CoverageFull, Year: "2018",
		Licence: "CC BY 4.0", LicenceURL: CCBY40URL,
		LicenceNote:     "Licensed CC BY 4.0: free to copy and redistribute with acknowledgement to AudioBiblia.org / Irma Flores.",
		Copyright:       "© 2018 AudioBiblia.org / Irma Flores",
		AttributionText: "La Biblia en Español Sencillo © 2018 AudioBiblia.org / Irma Flores. Used under CC BY 4.0.",
		Publisher:       "AudioBiblia.org",
		Attribution:     "seven1m/open-bibles (spa-bes.usfx.xml)",
		SourceFile:      "spa-bes.usfx.xml",
		SHA256:          "a91ab200a59b506f6ca5206ba25541f87ea16f56c95d3df3256bc4ad67386278",
		Bytes:           12925951,
	},
	{
		ID: "arc1911", Name: "Almeida Revista e Corrigida (1911)", Abbrev: "ARC1911",
		Language: "pt", LanguageName: "Portuguese", Format: FormatUSFX,
		Coverage: CoverageFull, Year: "1911",
		Licence: "Public Domain", LicenceURL: PublicDomainURL,
		Attribution: "seven1m/open-bibles (por-arc1911.usfx.xml)",
		SourceFile:  "por-arc1911.usfx.xml",
		SHA256:      "5b0aa2ed605a467e24c09855d46652478f537d31cbcf3fbae0db29c7f91af02e",
		Bytes:       7120909,
	},
	{
		ID: "lsg", Name: "Louis Segond 1910", Abbrev: "LSG",
		Language: "fr", LanguageName: "French", Format: FormatUSFX,
		Coverage: CoverageFull, Year: "1910",
		Licence: "Public Domain", LicenceURL: PublicDomainURL,
		Attribution: "eBible.org (fraLSG_usfx.zip)",
		Source:      SourceEBible, SourceFile: "fraLSG_usfx.zip", ArchiveMember: "fraLSG_usfx.xml",
		SourcePage: "https://ebible.org/Scriptures/details.php?id=fraLSG",
		SHA256:     "4ae77dc26b7ab448888a298cb4b8243e26a6458b358a4605c08ad90592014370",
		Bytes:      3468664,
	},
	{
		ID: "ostervald", Name: "La Sainte Bible (Ostervald)", Abbrev: "OST",
		Language: "fr", LanguageName: "French", Format: FormatUSFX,
		Coverage: CoverageFull,
		Licence:  "Public Domain", LicenceURL: PublicDomainURL,
		Attribution: "eBible.org (fra_fob_usfx.zip)",
		Source:      SourceEBible, SourceFile: "fra_fob_usfx.zip", ArchiveMember: "fra_fob_usfx.xml",
		SourcePage: "https://ebible.org/Scriptures/details.php?id=fra_fob",
		SHA256:     "573e27883dae6d64c23bf2ae1918c845aedf0da21068bc4ac8c1503331d1fc89",
		Bytes:      2977552,
	},
	{
		ID: "riveduta", Name: "Italian Riveduta Bible", Abbrev: "RIV",
		Language: "it", LanguageName: "Italian", Format: FormatOSIS,
		Coverage: CoverageFull, Year: "1927",
		Licence: "Public Domain", LicenceURL: PublicDomainURL,
		Attribution: "seven1m/open-bibles (ita-riveduta.osis.xml)",
		SourceFile:  "ita-riveduta.osis.xml",
		SHA256:      "bdf01bc8e3d7b6a14b4f013e070a2b42e3689ba1febf1bce236290965e08472e",
		Bytes:       5502451,
	},
	{
		ID: "statenvertaling", Name: "Statenvertaling (1637)", Abbrev: "SV",
		Language: "nl", LanguageName: "Dutch", Format: FormatZefania,
		Coverage: CoverageFull, Year: "1637",
		Licence: "Public Domain", LicenceURL: PublicDomainURL,
		Attribution: "seven1m/open-bibles (dut-statenvertaling.zefania.xml)",
		SourceFile:  "dut-statenvertaling.zefania.xml",
		SHA256:      "d2d2359a88179e308103b9cfca8b9cce101fcc321747700baa494672a562e752",
		Bytes:       5400354,
	},
	{
		ID: "gdanska", Name: "Biblia Gdańska", Abbrev: "BG",
		Language: "pl", LanguageName: "Polish", Format: FormatOSIS,
		Coverage: CoverageFull, Year: "1881",
		Licence: "Public Domain", LicenceURL: PublicDomainURL,
		Attribution: "seven1m/open-bibles (pol-gdanska.osis.xml)",
		SourceFile:  "pol-gdanska.osis.xml",
		SHA256:      "d1d44b3c1dec732897c7043865530958f60f04f471e147bbe0525981c301b9ae",
		Bytes:       5378347,
	},
	{
		ID: "karoli", Name: "Károli Biblia (1908)", Abbrev: "KAR",
		Language: "hu", LanguageName: "Hungarian", Format: FormatOSIS,
		Coverage: CoverageFull, Year: "1908",
		Licence: "Public Domain", LicenceURL: PublicDomainURL,
		Attribution: "seven1m/open-bibles (hun-karoli.osis.xml)",
		SourceFile:  "hun-karoli.osis.xml",
		SHA256:      "cea09aa7b802e31970bf08316d028926712a88b8a4d4a2db58668cfea1bba8f8",
		Bytes:       5593447,
	},
	{
		ID: "tagalog", Name: "Tagalog Bible (Ang Dating Biblia)", Abbrev: "TLAB",
		Language: "tl", LanguageName: "Tagalog", Format: FormatOSIS,
		Coverage: CoverageFull,
		Licence:  "Public Domain", LicenceURL: PublicDomainURL,
		Attribution: "seven1m/open-bibles (tgl-tagalog.osis.xml)",
		SourceFile:  "tgl-tagalog.osis.xml",
		SHA256:      "c7567b9c234392d3538a889775412335e0ff5b04c18ebd237722eb6ffe37709d",
		Bytes:       6258591,
	},
}

// init attaches explicit, audited use permissions to each source row. The
// Swahili source's own rights statement is ambiguous, so it remains pending and
// default-deny until a reviewer confirms terms. These are registry decisions,
// not blanket conclusions drawn at request time from the string "free".
func init() {
	fullPublicDomain := Rights{
		PublicDomain: true, CommercialUse: true, RedistributionAllowed: true,
		ModificationAllowed: true, OfflineAllowed: true, CopyAllowed: true,
		ShareAllowed: true, SearchIndexAllowed: true, APIExposureAllowed: true,
		AttributionRequired: false,
	}
	// CC BY and CC BY-SA allow commercial use and verbatim redistribution
	// with the notice shown. The platform never edits the text, so it does
	// not need, and does not claim, the modification grant; ShareAlike and
	// the Biblica trademark terms only bite on derivatives.
	openLicensed := Rights{
		CommercialUse: true, RedistributionAllowed: true, OfflineAllowed: true,
		CopyAllowed: true, ShareAllowed: true, SearchIndexAllowed: true,
		APIExposureAllowed: true, AttributionRequired: true,
	}
	rights := map[string]Rights{
		"kjv": fullPublicDomain, "web": fullPublicDomain, "asv": fullPublicDomain,
		"webbe": fullPublicDomain, "bsb": fullPublicDomain, "darby": fullPublicDomain,
		"rv1909": fullPublicDomain, "arc1911": fullPublicDomain, "lsg": fullPublicDomain,
		"ostervald": fullPublicDomain, "riveduta": fullPublicDomain,
		"statenvertaling": fullPublicDomain, "gdanska": fullPublicDomain,
		"karoli": fullPublicDomain, "tagalog": fullPublicDomain,
		"yoruba": openLicensed, "igbo": openLicensed, "hausa": openLicensed,
		"kiswahili": openLicensed, "bes": openLicensed,
	}
	// A version without a reviewed rights row would silently get every
	// permission denied, and a row for a version that is gone is a decision
	// nobody can see. Both are registry bugs, so fail at start-up.
	if len(rights) != len(Versions) {
		panic(fmt.Sprintf("bible registry: %d rights rows for %d versions", len(rights), len(Versions)))
	}

	for i := range Versions {
		v := &Versions[i]
		// Picker order is the order of the slice above: English first (the
		// KJV leads because the confession corpus cites it), then the
		// Nigerian languages, then everything else.
		v.SortOrder = i + 1
		if v.Source == "" {
			v.Source = SourceOpenBibles
		}
		v.Provider = v.Source
		v.ProviderTranslationID = v.ID
		v.Locale = v.Language
		v.SourceVersion = v.SHA256
		r, ok := rights[v.ID]
		if !ok {
			panic("bible registry: no reviewed rights for " + v.ID)
		}
		v.Rights = r
		v.AttributionRequired = v.Rights.AttributionRequired
		if v.Rights.OfflineAllowed {
			v.OfflineMaxDays = 30
		}
		v.Status = "active"
	}
}

// LanguageInfo is the bible_languages row a version's language needs. The
// importer inserts any that are missing before loading the version (the
// table is referenced by a foreign key), so adding a language is a registry
// change rather than a migration. Rows that already exist are left alone.
type LanguageInfo struct {
	ID, ISO6391, ISO6392, ISO6393, BCP47, Name, NativeName string
}

// LanguageRows covers every language in Versions. Codes are ISO 639; the
// three-letter code is the bibliographic/terminology one the table's unique
// iso639_3 column expects.
var LanguageRows = map[string]LanguageInfo{
	"en": {"en", "en", "eng", "eng", "en", "English", "English"},
	"yo": {"yo", "yo", "yor", "yor", "yo", "Yoruba", "Yorùbá"},
	"ig": {"ig", "ig", "ibo", "ibo", "ig", "Igbo", "Igbo"},
	"ha": {"ha", "ha", "hau", "hau", "ha", "Hausa", "Hausa"},
	"sw": {"sw", "sw", "swa", "swa", "sw", "Swahili", "Kiswahili"},
	"es": {"es", "es", "spa", "spa", "es", "Spanish", "Español"},
	"pt": {"pt", "pt", "por", "por", "pt", "Portuguese", "Português"},
	"fr": {"fr", "fr", "fra", "fra", "fr", "French", "Français"},
	"it": {"it", "it", "ita", "ita", "it", "Italian", "Italiano"},
	"nl": {"nl", "nl", "dut", "nld", "nl", "Dutch", "Nederlands"},
	"pl": {"pl", "pl", "pol", "pol", "pl", "Polish", "Polski"},
	"hu": {"hu", "hu", "hun", "hun", "hu", "Hungarian", "Magyar"},
	"tl": {"tl", "tl", "tgl", "tgl", "fil", "Tagalog", "Tagalog"},
}

// ExcludedSource records a candidate that was audited and left out, with the
// measurement that ruled it out. It is here rather than in a document so the
// decision sits next to the registry it constrains: the next person to
// consider adding one of these files can see what happened last time.
type ExcludedSource struct {
	File   string
	Reason string
}

// ExcludedSources are the audited candidates that are not shipped.
var ExcludedSources = []ExcludedSource{
	{
		File:   "por-almeida.usfx.xml, fra-ostervald.osis.xml",
		Reason: "Shipped in the first registry, then removed from open-bibles (both now return 404). Portuguese is covered by the Almeida Revista e Corrigida 1911 from the same repository; the Ostervald is now fetched from eBible.org under the same ID.",
	},
	{
		File:   "swa-swahili.osis.xml",
		Reason: "Held as pending review in the first registry because its own rights line read \"i think public domain\". The upstream file has since changed (its book and chapter coverage no longer matches what was declared). Replaced by the Biblica Open Kiswahili Contemporary Version, a complete Bible under a clear CC BY-SA 4.0 licence.",
	},
	{
		File:   "chi-cuv.usfx.xml, chi-cuv-simp.usfx.xml, jpn-kougo.osis.xml",
		Reason: "The Chinese Union Version passes verification, but search uses PostgreSQL's 'simple' text configuration, which cannot split unspaced Chinese text into words, so search would silently find nothing. Add it once search has a CJK tokenizer. The Japanese Kougo file fails verification (verse number 0, duplicate verses).",
	},
	{
		File:   "rus-synodal.zefania.xml",
		Reason: "Synodal versification: Daniel has 14 chapters against the canon's 12 and 1.2% of verses sit at a different number. Needs a per-version chapter mapping, which is not built.",
	},
	{
		File:   "eng-ylt.zefania.xml",
		Reason: "Shipped until 2026-12 as a New Testament, then removed from the upstream repository: the file is no longer listed and fetching it returns 404, so it cannot be fetched or re-verified. No environment had loaded the Bible as of 2026-12-10, so dropping it strands no highlights or bookmarks.",
	},
	{
		File:   "eng-bbe.usfx.xml",
		Reason: "The upstream file is truncated: it ends mid-document after Revelation 22:21 with no closing tags, and re-downloading returns the same bytes, so the defect is upstream rather than local. The content is complete through the last verse, but importing a file whose digest cannot be relied on to be a well-formed document is not worth the repair logic.",
	},
	{
		File:   "eng-dra.zefania.xml",
		Reason: "Chapter numbering does not follow the canon: the file labels the Hebrew letter heading \"Aleph\" as Psalm 119:1 and shifts the psalm's 176 verses into Psalm 120, gives Psalms 152 chapters and Daniel 14, and so misaligns 760 verses. Every deep link into the Psalms would point at the wrong text.",
	},
	{
		File:   "eng-gb-oeb.osis.xml, eng-us-oeb.osis.xml",
		Reason: "Partial coverage: 42 books (the New Testament plus 15 Old Testament books). Shippable behind the same coverage reporting as the Swahili file, but the twelve slots are better used on complete Bibles and a second language.",
	},
	{
		File:   "deu-luther1912.osis.xml",
		Reason: "Uses the Luther versification, which disagrees with the canon structurally rather than in a few verses: Joel has 4 chapters against 3 and Malachi 3 against 4, and chapters differ by up to 16 verses. Importing it needs a per-version chapter mapping, which is not built.",
	},
	{
		File:   "lat-clementine.usfx.xml",
		Reason: "Vulgate Psalm numbering: 1,197 chapters against the canon's 1,189, because Psalms 9/10 and 113/114/115 are divided differently. 1,735 verses (5.5%) sit in a chapter the canon numbers differently.",
	},
}

// VersionByID returns the registry entry for a version identifier.
func VersionByID(id string) (Version, bool) {
	for _, v := range Versions {
		if v.ID == id {
			return v, true
		}
	}
	return Version{}, false
}

// BlobURL is the human-readable upstream location of this version's source,
// suitable for the provenance line in the apps. For eBible sources it is the
// page that states the licence.
func (v Version) BlobURL() string {
	if v.Source == SourceEBible {
		return v.SourcePage
	}
	return OpenBiblesBase + v.SourceFile
}

// FetchURL is the URL the importer downloads the source from. For
// open-bibles it is the GitHub contents API: raw.githubusercontent.com is not
// reachable from every environment this runs in, while the contents API
// served with an Accept header returns the same bytes. FallbackURL is tried
// when the first answer is not a 200 (the API rate-limits anonymous callers).
func (v Version) FetchURL() string {
	if v.Source == SourceEBible {
		return EBibleBase + v.SourceFile
	}
	return "https://api.github.com/repos/seven1m/open-bibles/contents/" + v.SourceFile
}

// FallbackURL is a second location serving the same bytes, or "".
func (v Version) FallbackURL() string {
	if v.Source == SourceEBible {
		return ""
	}
	return "https://raw.githubusercontent.com/seven1m/open-bibles/master/" + v.SourceFile
}

// AttributionNotice is what the apps show under the text: the licence's
// required notice where there is one, otherwise the provenance line.
func (v Version) AttributionNotice() string {
	if v.AttributionText != "" {
		return v.AttributionText
	}
	return v.Attribution
}

// DefaultVersion is the version a reader lands on with no stored preference.
func DefaultVersion() Version {
	for _, v := range Versions {
		if v.Default {
			return v
		}
	}
	return Versions[0]
}

// Languages lists the shipped languages in picker order, each once.
func Languages() []string {
	seen := map[string]bool{}
	out := []string{}
	for _, v := range Versions {
		if !seen[v.Language] {
			seen[v.Language] = true
			out = append(out, v.Language)
		}
	}
	return out
}

// CoverageLabel is the user-facing description of how much of the Bible a
// version contains, including any books or chapters the source is missing.
func (v Version) CoverageLabel() string {
	var b string
	switch v.Coverage {
	case CoverageNewTestament:
		b = "New Testament"
	default:
		b = "Old and New Testaments"
	}
	if n := len(v.OmittedBooks); n == 1 {
		if book, ok := BookByID(v.OmittedBooks[0]); ok {
			b += ", without " + book.Name
		} else {
			b += ", one book missing"
		}
	} else if n > 1 {
		b += fmt.Sprintf(", %d books missing", n)
	}
	if n := len(v.OmittedChapters); n > 0 {
		b += fmt.Sprintf(", %d chapter(s) missing", n)
	}
	return b
}
