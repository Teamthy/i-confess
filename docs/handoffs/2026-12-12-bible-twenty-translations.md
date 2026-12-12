# Handoff — Bible engine with twenty free translations

**Date:** 2026-12-12 · **Branch:** `claude/project-thread-zdjdok` · **Commits:** see PR · **PR:** opened from this branch

## Goal

Owner asked for the Bible to support "free 20 versions and translations". Coordinator asked for
public-domain or freely licensed texts only, Nigerian languages if the licence allows, each licence
verified and recorded, with loading, picker, search and cross-version reading on web and mobile.

## What changed

- **Registry (`server/internal/bible/registry.go`)**: twenty versions in thirteen languages, all
  active. New: Darby, Yoruba, Igbo, Hausa, Kiswahili (Biblica Open, CC BY-SA 4.0), Louis Segond 1910,
  Ostervald (re-sourced), La Biblia en Español Sencillo (CC BY 4.0), Almeida RC 1911, Statenvertaling,
  Biblia Gdańska, Károli. Dropped: YLT, Almeida (removed upstream), old Swahili (changed upstream,
  ambiguous rights). Re-pinned RV1909 and Riveduta (revised upstream). Full table and reasons:
  `docs/68-BIBLE-TWENTY-TRANSLATIONS.md`.
- **Parser bug fixed (`parse.go`)**: Zefania `<CHAPTER cnumber>` was never read, so ASV/YLT/Darby
  parsed with zero chapters and could not load.
- **Importer (`cmd/bible-import`)**: eBible zips (pinned zip digest, named USFX member), raw GitHub
  fallback when the contents API 403s, mismatched downloads kept as `.unverified`, missing
  `bible_languages` rows inserted from `LanguageRows` (no migration needed), `offline_max_days`
  and the licence's attribution notice written per version.
- **Web**: selects grouped by language (`groupByLanguage` in `components/bible.tsx`, used by the reader
  toolbar too); compare chips show language; registry cards show notice, source and licence links.
  `web/lib/versions.json` regenerated with the new `make bible-registry`. The Python generator
  `scripts/gen-bible-registry.py` was removed (it parsed registry.go and cannot follow values set in
  `init`).
- **Mobile**: `translation_picker.dart` — bottom-sheet picker grouped by language with tone-insensitive
  search, used for the main translation field and for compare.
- `make bible-load` now loads all versions by default; Job and deployment docs list `ebible.org`.

## Verification

- `go vet ./...` and `go test ./...` with PostgreSQL 16 + Redis: all pass.
- Real data: fetched, verified and loaded the 14 open-bibles versions into a scratch database
  (435,438 verses); a second load is a no-op; peak memory 143 MB. API checked against it:
  `/v1/bible/translations` (14, BES with its CC BY notice), `/compare` (KJV/BES/SV/KAR), `/search`
  in Hungarian.
- eBible (6 versions): **not** run through the Go importer, because ebible.org is blocked from the
  cloud sandbox. Licence pages read and zips fetched in a browser; SHA-256, size and a
  book/chapter/verse count against the canon computed there (all 66/1189; variance ≤0.05%, LSG 0.51%).
- Web: `tsc --noEmit` clean, `eslint .` 0 errors, screenshots of translations, compare and phone reader
  against the local API (not committed). Mobile (Flutter 3.50.2): `flutter analyze` 0 errors/warnings,
  `flutter test` 254/254 including the new picker tests. `design/test_design.py` passed.
- Not run: `golangci-lint` (local binary built with Go 1.25 refuses the 1.26 module; CI runs it).

## Open items

- First real load of the six eBible versions happens in the load Job; if eBible has rebuilt a zip by
  then, fetch stops with a checksum mismatch and keeps `<file>.unverified` — verify it with
  `-skip-checksum` and re-pin in a PR.
- The load Job's egress must allow `ebible.org` and `raw.githubusercontent.com`.
- Search keeps diacritics (`simple` tsvector), so Yorùbá search needs tone marks; an `unaccent`
  config would fix it.
- Biblica Open terms: verbatim display only, trademark kept; audio stays off pending review.

## Picking it up

Run `make bible-load BIBLE_DSN=...` against staging from a host that can reach ebible.org, then open
`/bible/translations` and check twenty cards.
