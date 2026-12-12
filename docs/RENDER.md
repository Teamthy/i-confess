# The API on Render (login preview)

`render.yaml` at the repository root is a Render Blueprint. It creates:

- **iconfess-api**: the Go API built from `server/Dockerfile`, as
  `ENV=staging` with `STAGING_PREVIEW=true`.
- No Redis on Render: a workspace gets only one free Key Value and this one's
  is used by another app. Redis is a free **Upstash** database, passed in as
  `REDIS_URL` (`rediss://default:<password>@<host>:6379`); the server takes the
  address, password and TLS from it.

The database is the Supabase project (see [SUPABASE.md](SUPABASE.md)). The web
site on Vercel reaches the API through its same-origin `/api` proxy, so the
only change on Vercel is `IC_API_URL`.

## What the preview mode is

`STAGING_PREVIEW=true` is accepted only with `ENV=staging`; production refuses
it. It relaxes exactly two boot checks:

| Check | Normal staging/production | Preview |
|---|---|---|
| Media storage | R2 or CloudFront-signed S3 required | `STORAGE_PROVIDER=local` allowed (ephemeral: lost on every deploy or restart) |
| Email | Postmark required | `EMAIL_PROVIDER=log` allowed: verification and reset links are written to the service's logs, which only the account owner can read |

Everything else still holds: generated `JWT_SECRET` and `AUDIO_SIGN_SECRET`,
an https `PUBLIC_BASE_URL`, Redis, admin 2FA, and `BILLING_VERIFIER=disabled`
(the staging-only payments-off mode). The server logs a `WARNING:
STAGING_PREVIEW is on` line at boot.

Do not invite real users to a preview: their reset links land in logs and any
generated audio disappears on redeploy.

## First deploy

1. Render dashboard → **New** → **Blueprint** → pick the `i-confess` repo →
   branch `main`. Render reads `render.yaml`.
2. It asks for the three `sync: false` values:
   - `DATABASE_URL`: the Supabase **session pooler** string for `iconfess_app`
     (port 5432, `?sslmode=require`). Copy the host from Supabase → Connect →
     Session pooler. Never port 6543.
   - `PUBLIC_BASE_URL`: the web site's https address on Vercel.
   - `REDIS_URL`: the Upstash database's `rediss://` URL (Upstash console,
     the database, Connect). Pick a European region.
3. Apply. The first build takes a few minutes. The API migrates the schema at
   boot (`DB_SCHEMA_MODE=migrate`) and adds the canonical content
   (`seed.EnsureContent`, idempotent).
4. Check `https://<service>.onrender.com/health/ready`.
5. Vercel → project → Settings → Environment Variables: set
   `IC_API_URL=https://<service>.onrender.com` for Production and Preview,
   then redeploy (rewrites are read at build time).
6. Log in on the site with a seed account. Admin accounts are sent to set up
   two-factor first.

## Free plan notes

- The web service sleeps after 15 idle minutes; the next request wakes it in
  about a minute. The web form waits 15 s and then says the server can't be
  reached, so the first try after a sleep can fail. Upgrade the service to a
  paid instance to remove the sleep.
- Upstash's free plan caps daily commands. Losing Redis data only resets
  rate-limit counters and cache signals.

## Loading the Bible

The free plan has no shell, one-off jobs or free cron jobs, so the API can run
the importer (`iconfess-bible-import`, shipped in the same image) once at
startup:

1. Set `BIBLE_LOAD_ON_BOOT=all` on the service (or a list such as `kjv,yoruba`).
2. Let it deploy. The logs show `bible-boot-load:` lines per translation and a
   final `bible-boot-load: done; loaded=[...] failed=[...]`. Translations that
   already hold verses are skipped, so a restart only finishes what is left.
3. When `failed=[]`, delete the variable. A failure is usually an upstream file
   that changed (checksum mismatch): review it and re-pin the digest in
   `server/internal/bible/registry.go`, never skip it.

Loaded translations are written `active` with API access, which is what the
Bible page calls "approved"; nothing needs approving in the admin console.
While it runs the server pings its own `RENDER_EXTERNAL_URL` so the free
instance does not sleep mid-load. Code: `server/cmd/server/bible_boot_load.go`.

## Moving to the full setup

Set `ENV=production`, remove `STAGING_PREVIEW`, and add: R2 media
(`STORAGE_PROVIDER=s3`, `S3_ENDPOINT`, `S3_BUCKET`, `S3_REGION=auto`,
`S3_ACCESS_KEY`, `S3_SECRET_KEY`), Postmark (`EMAIL_PROVIDER=postmark`,
`POSTMARK_TOKEN`, `EMAIL_FROM`), and a real `BILLING_VERIFIER`. Run
migrations as a pre-deploy step (`./iconfess-server --migrate` with
`MIGRATION_DATABASE_URL`) with `DB_SCHEMA_MODE=verify` on the server, as
[DEPLOYMENT.md](DEPLOYMENT.md) describes. Check `TRUSTED_PROXY_HOPS` against
the `X-Forwarded-For` Render actually sends before relying on per-IP limits.
