# Handoff — Supabase as the database

**Date:** 2026-12-12 · **Branch:** `claude/project-thread-9k3s1e` · **Commits:** `e946904`… · **PR:** https://github.com/Teamthy/i-confess/pull/135

## Goal

Use Supabase as the I CONFESS database for now: check the migrations against
Supabase Postgres, add config and docs, and apply the schema to a new Supabase
project (the owner chose a new project; the existing "Teamthy's Project" holds
an unrelated app and was not touched).

## What changed

- `docs/SUPABASE.md`: runbook (connection strings, why the transaction pooler on
  6543 is refused, SSL, pool size, schema layout, migrations, Bible load, seed
  users, Redis).
- `server/ops/supabase-setup.sql`: creates a non-superuser app role that owns a
  dedicated `iconfess` schema; revokes anon/authenticated/service_role.
- `server/cmd/migrate-sql` + `server/internal/db/script.go` (`make migrate-sql`):
  renders each migration as a guarded SQL transaction with the same ledger row
  and checksum `--migrate` writes, for applying through an SQL console.
- `server/internal/db/pooler.go`: server and `--migrate` refuse port 6543.
- `REDIS_TLS` (config, rate-limit store, cache bus) so a managed TLS Redis such
  as Upstash works.

## Verification

- Local PG16 + Redis: `go vet`, `gofmt`, `go test ./... -count=1` all pass, plus
  new tests (script output matches `--migrate`, pooler check, Redis over TLS).
- Supabase project "I CONFESS" (ref `lpzsoslybuntaewctmsk`, eu-west-2, PG 17):
  setup applied, migrations 0001–0040 applied as `iconfess_app` through the
  Supabase SQL tool. Schema digest (tables 128, FKs 164, columns, constraints,
  indexes, triggers, functions, ledger, seed data) matched a local reference
  built by the real `--migrate` exactly. anon/authenticated/service_role have no
  access to the schema.
- Not run: the Go server against Supabase (no TCP route from the session), Bible
  load, seed users.

## Open items

- 0041 (billing_checkouts, PR #132) applied on Supabase after the handoff was first written (129 tables, 165 FKs, owned by iconfess_app). Migrations after 0041 are not applied.
- Redis is still needed (Supabase has none): e.g. Upstash with `REDIS_TLS=true`.
- `make bible-load` must run from a machine that reaches Supabase, ebible.org
  and raw.githubusercontent.com.
- Seed users (PR #133) need the owner's go-ahead for this database.
- Security advisor: 5 `function_search_path_mutable` warnings on bible_* trigger
  functions (pre-existing; fix needs a new migration).

## Picking it up

Apply pending migrations with `--migrate` using the session pooler URL, or with
`make migrate-sql AFTER=0041 ROLE=iconfess_app SEARCH_PATH=iconfess` and paste
the output into the Supabase SQL editor.
