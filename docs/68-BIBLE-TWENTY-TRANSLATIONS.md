# Ledger 68 — Twenty free Bible translations, including Yoruba, Igbo and Hausa

**Date:** 2026-12-12
**Supersedes:** the version table in `docs/51-BIBLE.md` section 3 (that ledger's verification rules
still apply unchanged).
**Code:** `server/internal/bible/registry.go`, `server/cmd/bible-import`, `GET /v1/bible/registry`,
`apps/mobile/lib/src/features/bible/translation_picker.dart`.

## 1. What was asked

"The Bible should be able to use free 20 versions and translations." Free here means the platform can
store, serve, copy and work offline with the text without a publisher licence, so only public-domain
text or open licences that allow commercial verbatim redistribution (CC BY 4.0, CC BY-SA 4.0) qualify.

## 2. What was wrong before

- **The Zefania parser never read chapter numbers.** Zefania marks chapters `<CHAPTER cnumber="3">`;
  the collector only understood OSIS `osisID`. Every Zefania file (ASV, YLT) parsed to 66 books with
  zero chapters and failed verification, so `make bible-load` could not have loaded them. Fixed in
  `parse.go`, pinned by `TestParseZefaniaChapterNumbers`.
- **Five of the twelve registered sources had moved upstream.** `seven1m/open-bibles` removed
  `eng-ylt.zefania.xml`, `fra-ostervald.osis.xml` and `por-almeida.usfx.xml` (all now 404) and revised
  `spa-rv1909.usfx.xml`, `ita-riveduta.osis.xml` and `swa-swahili.osis.xml`. The importer refused all
  six, correctly. Nothing had been loaded in any environment, so no highlight or bookmark is stranded.
- **The GitHub contents API rate-limits anonymous callers** (403 from this sandbox). The fetcher now
  falls back to `raw.githubusercontent.com` for the same file.

## 3. The twenty

| ID | Version | Lang | Licence | Source | Verses | Checked by |
|---|---|---|---|---|---|---|
| `kjv` | King James Version | en | PD | open-bibles | 31102 | importer, loaded |
| `web` | World English Bible | en | PD | open-bibles | 31098 | importer, loaded |
| `asv` | American Standard Version | en | PD | open-bibles | 31102 | importer, loaded |
| `webbe` | World English Bible, British | en | PD | open-bibles | 31098 | importer, loaded |
| `bsb` | Berean Standard Bible | en | PD | open-bibles | 31085 | importer, loaded |
| `darby` | Darby Bible (1890) | en | PD | open-bibles | 31102 | importer, loaded |
| `yoruba` | Open Yoruba Contemporary Bible | yo | CC BY-SA 4.0 (Biblica) | eBible `yor` | 31087 | browser structure check |
| `igbo` | Open Igbo Contemporary Bible | ig | CC BY-SA 4.0 (Biblica) | eBible `ibo` | 31103 | browser structure check |
| `hausa` | Open Hausa Contemporary Bible | ha | CC BY-SA 4.0 (Biblica) | eBible `hausa` | 31087 | browser structure check |
| `kiswahili` | Open Kiswahili Contemporary Version (Neno) | sw | CC BY-SA 4.0 (Biblica) | eBible `swhonen` | 31103 | browser structure check |
| `rv1909` | Reina Valera 1909 | es | PD | open-bibles | 31087 | importer, loaded |
| `bes` | La Biblia en Español Sencillo | es | CC BY 4.0 | open-bibles | 31102 | importer, loaded |
| `arc1911` | Almeida Revista e Corrigida 1911 | pt | PD | open-bibles | 31104 | importer, loaded |
| `lsg` | Louis Segond 1910 | fr | PD | eBible `fraLSG` | 31170 | browser structure check |
| `ostervald` | La Sainte Bible (Ostervald) | fr | PD | eBible `fra_fob` | 31107 | browser structure check |
| `riveduta` | Italian Riveduta | it | PD | open-bibles | 31102 | importer, loaded |
| `statenvertaling` | Statenvertaling (1637) | nl | PD | open-bibles | 31080 | importer, loaded |
| `gdanska` | Biblia Gdańska | pl | PD | open-bibles | 31103 | importer, loaded |
| `karoli` | Károli Biblia (1908) | hu | PD | open-bibles | 31171 | importer, loaded |
| `tagalog` | Ang Dating Biblia | tl | PD | open-bibles | 31102 | importer, loaded |

All twenty are complete 66-book Bibles. The picker order is the slice order: English, then the
Nigerian languages, then the rest. KJV stays the default because the confession corpus cites it.

**Licences** were read from the source on 2026-12-12: the open-bibles README licence column, and each
eBible.org details page (`https://ebible.org/Scriptures/details.php?id=<id>`). The Biblica Open
licence lets anyone copy and redistribute the unmodified text, commercially too, provided the
copyright notice and the Biblica® trademark stay intact; derivatives must drop the trademark and stay
CC BY-SA. The platform shows the text verbatim, so the registry grants copy, share, offline, search and
API use, sets `attribution_required` with the exact notice, and does **not** claim the modification
grant. Audio stays off for every version until a separate review (as before).

**"Browser structure check"**: ebible.org is not reachable from the cloud sandbox, so the four Biblica
and two French zips were fetched in a browser, unzipped there, and every `<book>/<c>/<v>` counted
against the canon. All six have 66 books and 1,189 chapters; variance against the KJV distribution is
0.00–0.05% except Louis Segond at 0.51% (French versification numbers Exodus 7:26–29 as 8:1–4, with
similar shifts in Leviticus and Numbers), under the 1% limit. The Go importer's own `verify` has not
run on these six; the load job runs it before writing anything and refuses on failure.

## 4. Considered and not shipped

Recorded in `ExcludedSources` in the registry: the Chinese Union Version (passes verification, but
search uses PostgreSQL's `simple` configuration, which cannot split unspaced Chinese), the Japanese
Kougo (fails verification), the Russian Synodal (different versification), and the removed or replaced
open-bibles files. Romanian (Corrected Cornilescu), Korean (1961 Revised) and Vietnamese (Cadman 1934)
parse cleanly but were left out because their public-domain status rests on a single upstream label
and twenty was reached with sources whose terms are unambiguous.

## 5. Importer changes

- `Version.Source` (`open-bibles` or `ebible`), `ArchiveMember` (the USFX file inside an eBible zip),
  `SourcePage`, `AttributionText`. The pinned SHA-256 is of the zip as downloaded.
- New languages no longer need a migration: `LanguageRows` in the registry, and the loader inserts a
  missing `bible_languages` row before the version (never overwriting one).
- `offline_max_days` is now written for every version that allows offline use (30), instead of only
  for the original eleven named in migration 0022.
- A fetched file whose digest does not match is kept as `<file>.unverified` for review instead of
  deleted. eBible rebuilds its zips (the current ones are dated 2026-12-07/08), so a mismatch there is
  expected over time: run `verify -skip-checksum` on the renamed copy and, if it passes, re-pin the
  digest and size in a reviewed change.
- `init` panics if any version lacks a reviewed rights row, so a new version cannot silently ship
  with every permission denied.

## 6. Clients

- **Web:** the translation selects (reader toolbar, search, settings, audio) group versions under
  language headings; compare chips show the language next to the abbreviation; the reviewed registry
  shows each licence's required notice and links the source page and licence.
- **Mobile:** the translation dropdown is replaced by a bottom-sheet picker grouped by language, with
  a search that ignores case and tone marks ("yoruba" finds "Yorùbá"). Compare uses the same picker.

## 7. Known limits

- Search uses `to_tsvector('simple', …)`, which keeps diacritics: a Yorùbá search must match the tone
  marks in the text. An `unaccent`-based configuration would fix this; not done here.
- Book names are the canon's English names in every translation (unchanged behaviour).
- `/v1/bible/compare` still takes two to four translations at once.
