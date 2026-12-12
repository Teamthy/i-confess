-- One-time Supabase preparation for I CONFESS. See docs/SUPABASE.md.
--
-- Run as the project's `postgres` user, BEFORE the first migration:
--   psql "$SUPABASE_ADMIN_URL" -X -1 -v ON_ERROR_STOP=1 \
--     -v app_role=iconfess_app -v app_schema=iconfess -f server/ops/supabase-setup.sql
-- then set the role's password without putting it in a file or shell history:
--   psql "$SUPABASE_ADMIN_URL" -c '\password iconfess_app'
--
-- What it does and why:
--  * A dedicated login owns every I CONFESS table. Supabase's default
--    privileges grant anon/authenticated/service_role ALL on anything the
--    `postgres` user creates in public (that is how the Data API works), so
--    tables migrated as `postgres` would be readable and writable with the
--    project's public anon key. Supabase sets no such defaults for other
--    roles, so tables owned by app_role start private.
--  * The tables live in their own schema, which the Data API does not expose
--    and which other apps in the same project cannot collide with.
--  * The role's search_path points at that schema, so the app's unqualified
--    SQL needs no change and the connection string needs no extra options.
--  * The role is not a member of postgres and gets nothing in auth, storage,
--    vault or other Supabase schemas.

-- Never point this at public: it would take public away from anything else in
-- the project and from Supabase's own API roles.
SELECT :'app_schema' = 'public' AS app_schema_is_public \gset
\if :app_schema_is_public
  \echo 'app_schema must be a dedicated schema, not public'
  SELECT 1/0;
\endif

SELECT format('CREATE ROLE %I LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS', :'app_role')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = :'app_role') \gexec

SELECT current_user AS admin_role \gset

-- The admin running this (postgres) may SET ROLE to the app role, so it can
-- create the schema for it and run migration scripts as it (SET LOCAL ROLE)
-- from the SQL editor. INHERIT FALSE: the admin does not silently use the app
-- role's privileges. The reverse, app role in postgres, is never granted.
SELECT format('GRANT %I TO %I WITH SET TRUE, INHERIT FALSE', :'app_role', :'admin_role') \gexec
SELECT format('CREATE SCHEMA IF NOT EXISTS %I AUTHORIZATION %I', :'app_schema', :'app_role') \gexec

SELECT format('ALTER ROLE %I SET search_path TO %I', :'app_role', :'app_schema') \gexec
-- Long migrations and the Bible load stay within this; API queries are
-- bounded by request contexts.
SELECT format('ALTER ROLE %I SET statement_timeout TO %L', :'app_role', '5min') \gexec

-- Schema ACLs are the owner's to change, so act as the app role.
SELECT format('SET ROLE %I', :'app_role') \gexec
SELECT format('REVOKE ALL ON SCHEMA %I FROM PUBLIC', :'app_schema') \gexec
SELECT format('REVOKE ALL ON SCHEMA %I FROM %I', :'app_schema', r.rolname)
FROM pg_roles r WHERE r.rolname IN ('anon', 'authenticated', 'service_role') \gexec
-- Lets the Supabase dashboard (Table Editor, SQL editor as postgres) read the
-- data for support. Remove these two if the dashboard should not see app data.
SELECT format('GRANT USAGE ON SCHEMA %I TO %I', :'app_schema', :'admin_role') \gexec
SELECT format('ALTER DEFAULT PRIVILEGES IN SCHEMA %I GRANT SELECT ON TABLES TO %I', :'app_schema', :'admin_role') \gexec
RESET ROLE;
