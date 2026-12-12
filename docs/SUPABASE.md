# Supabase as the database

I CONFESS can use a Supabase project as its PostgreSQL. Supabase provides
**only the database** here: the app keeps its own auth, storage and API, and
does not use Supabase Auth, Storage, Realtime or the Data API (PostgREST).
Redis is not provided by Supabase; see [Redis](#redis).

Never commit a Supabase connection string, password or API key. The repository
is public. Keep them in the deployment's secret store.

## Compatibility (checked 2026-12-12)

- Supabase runs PostgreSQL 17 (the project checked reports 17.11). The
  migrations are written for 16 and need nothing newer or older.
- The migrations use **no extensions** (full-text search uses the built-in
  `to_tsvector`), no `GRANT`/`REVOKE`, no `SECURITY DEFINER`, event triggers,
  `ALTER SYSTEM` or server-side `COPY FROM` file. Supabase's `postgres` user
  is not a superuser, and nothing here needs one.
- The app's SQL is unqualified, so the schema can live outside `public`.
  `TestMigrationScriptsMatchMigrate` builds the whole schema in a separate
  schema, owned by a separate role, and checks the real runner accepts it.

## Layout: a dedicated role and schema

Run [`server/ops/supabase-setup.sql`](../server/ops/supabase-setup.sql) once,
as `postgres`, before the first migration. It creates:

- **`iconfess_app`**, a login with no special attributes that owns every
  I CONFESS table. This matters because Supabase's default privileges grant
  `anon`, `authenticated` and `service_role` full access to anything the
  `postgres` user creates in `public`. Tables migrated as `postgres` would be
  readable and writable by anyone holding the project's public anon key.
  Supabase sets no such defaults for other roles, so tables owned by
  `iconfess_app` start private.
- **schema `iconfess`**, owned by `iconfess_app`, with no access for `PUBLIC`
  or Supabase's API roles. The Data API does not expose it, and it cannot
  collide with another app in the same project.
- `ALTER ROLE iconfess_app SET search_path TO iconfess`, so the app's SQL and
  connection string need no change, and `statement_timeout = 5min` for the role.
- Read access for `postgres` (the dashboard's Table Editor and SQL editor), so
  support can look at data. Remove those two grants if that is not wanted.

`iconfess_app` is not a member of `postgres` and has nothing in `auth`,
`storage`, `vault` or other Supabase schemas.

Set its password without writing it anywhere: `psql "$ADMIN_URL" -c '\password iconfess_app'`,
or `ALTER ROLE iconfess_app PASSWORD '...'` in the SQL editor with a generated value
stored straight into the secret manager.

## Connection strings

Copy the host from the dashboard (**Connect** button). With a custom role, the
pooler user is `<role>.<project-ref>`.

| Use | Endpoint | Notes |
|---|---|---|
| API server (`DATABASE_URL`) | Session pooler, `aws-…-<region>.pooler.supabase.com:5432` | IPv4. User `iconfess_app.<ref>`. For this project the host is `aws-0-eu-west-2.pooler.supabase.com` (`aws-1-…` answers "tenant/user not found"). |
| Migrations (`MIGRATION_DATABASE_URL`), Bible load (`BIBLE_DSN`) | Session pooler as above, or direct `db.<ref>.supabase.co:5432` | Direct is IPv6 unless the project has the IPv4 add-on. User `iconfess_app` on direct. |
| Never | Transaction pooler, port **6543** (shared Supavisor or dedicated PgBouncer) | Refused at startup by both the server and `--migrate`. |

```
postgres://iconfess_app.<ref>:<password>@aws-…-<region>.pooler.supabase.com:5432/postgres?sslmode=require
```

**Why not transaction mode.** The migration runner holds a session advisory
lock. lib/pq sends every parameterised query as two round trips (Parse/Describe,
then Bind/Execute), and `bible-import` uses a named prepared statement with
COPY. A transaction-mode pooler can hand each round trip to a different
backend, so these fail intermittently. `db.CheckNotTransactionPooler` rejects
port 6543 instead of letting that reach production.

**SSL.** `sslmode=require` encrypts but does not check the certificate. For
`verify-full`, download the CA from Database Settings → SSL Configuration and
add `&sslmode=verify-full&sslrootcert=/run/secrets/supabase-ca.crt`.

**Pool size.** Session-mode connections count against the project's pool size
(Database Settings → Connection pooling; small compute tiers default to around
15). The server defaults to 25 open connections per instance, so set
`DB_MAX_OPEN_CONNS` (for example 8) and `DB_MAX_IDLE_CONNS` (for example 4) so
that instances × open connections, plus the migration job and Bible load, stays
under the pool size.

**Schema mode.** For now run the API with `DB_SCHEMA_MODE=migrate` (or run
`--migrate` first and keep `migrate`, which is then a no-op) as `iconfess_app`.
`verify` mode deliberately refuses an object-owning role, and the reviewed
per-feature grant list for a separate runtime role
([MIGRATION-ROLE-SEPARATION.md](MIGRATION-ROLE-SEPARATION.md)) does not exist
yet. That split stays open (G-24).

## Applying migrations

**Preferred:** wherever a session-pooled or direct connection is possible,
run the real runner:

```bash
MIGRATION_DATABASE_URL='postgres://iconfess_app.<ref>:…@…pooler.supabase.com:5432/postgres?sslmode=require' \
  iconfess-server --migrate
```

**Without a PostgreSQL connection** (only the SQL editor, the Supabase MCP or
the Management API's HTTPS query endpoint), render each migration as a
standalone script and run them in name order as `postgres`:

```bash
make migrate-sql ROLE=iconfess_app SEARCH_PATH=iconfess MIGRATE_SQL_OUT=/tmp/iconfess-migrations
```

Each script is one transaction: `SET LOCAL ROLE iconfess_app` (so the app role
owns everything), `SET LOCAL search_path`, the same advisory lock the runner
uses, the migration, and the ledger row with the same checksum. A script for a
version already in the ledger raises and rolls back. A database built this way
is identical to one built by `--migrate`: later releases can use `--migrate`
and it continues from the ledger. Use `AFTER=0040` to render only newer
migrations.

## Bible load

`make bible-load BIBLE_DSN='postgres://iconfess_app.<ref>:…@…:5432/postgres?sslmode=require'`
fetches the texts, checks their pinned checksums and loads them with COPY. It
needs outbound HTTPS to `ebible.org` and `raw.githubusercontent.com` and a
direct or session-pooled connection. Run it from a machine that has both (a
developer laptop or the deployment's job runner); the cloud sandbox used for
development can reach neither. Peak memory was 143 MB when loading 435k verses.

## Seed users

Seed or demo accounts with known passwords do not belong in a database that
serves real users. If this Supabase project is a staging or demo database, run
the seeding command against it with the same `iconfess_app` connection string.
If it will become production, create real accounts instead.

## Redis

Supabase has no Redis. The server requires `REDIS_ADDR` in production (shared
rate limits and cache invalidation across instances). Options:

- **Upstash Redis** (managed, free tier, TLS only):
  `REDIS_ADDR=<name>.upstash.io:6379`, `REDIS_PASSWORD=<token>`, `REDIS_TLS=true`.
  Pick the region closest to the Supabase project. The free tier's request
  quota counts every rate-limit check, so watch usage.
- **Redis Cloud** or another managed Redis: same three settings; `REDIS_TLS`
  only if the endpoint requires it.
- **Redis next to the API** (for example a container on the same host or
  cluster): `REDIS_ADDR=redis:6379`, no TLS, not exposed to the internet.

`REDIS_TLS=true` verifies the server certificate against the system roots and
the host in `REDIS_ADDR`. `REDIS_ADDR` stays `host:port`, not a `rediss://` URL.

## Supabase settings worth changing

- **Data API**: the app does not use it. Turning it off (Project Settings →
  Data API) removes the public REST endpoint entirely. With the layout above
  it exposes nothing of I CONFESS either way.
- **Backups**: the free tier has no point-in-time recovery. Before real users,
  either upgrade or schedule `pg_dump --schema=iconfess` off-site.
- **Pausing**: free projects pause after a week without activity, and a paused
  project refuses connections. A paid plan avoids this.
