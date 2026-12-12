# Seed users (development logins)

`make seed-users` gives you a working sign-in for every kind of account, on a
local or development database. It never runs in staging or production: the
command refuses any `ENV` other than `development` or `test`.

## Run it

```bash
# Same database the API uses:
export DATABASE_URL='host=127.0.0.1 port=5432 user=iconfess password=iconfess-dev-password dbname=iconfess sslmode=disable'
make seed-users
```

It prints a table of email, password, account type, favourites and streak.
Copy it somewhere safe; the passwords are not stored anywhere else.

| Option | What it does |
|---|---|
| `SEED_PASSWORD=...` | Use one password for every account instead of random ones. It must pass the normal password policy. |
| `ARGS=-with-2fa` | Also enrol an authenticator (TOTP) for every admin and print each secret, `otpauth://` link and recovery codes. |
| `ARGS="-out .seed-logins.txt"` | Also write the table to that file (mode 0600). `.seed-logins*.txt` is git-ignored. |

Running it again **resets** the same accounts: new passwords, old sessions
signed out, listening history rebuilt. It never creates duplicates.

## Accounts

All addresses are `@iconfess.dev`.

| Email | Account | Sample data |
|---|---|---|
| `free@` | Free listener | 4 favourites, 3-day streak |
| `premium@` | Premium listener (active plan, no expiry) | 8 favourites, 12-day streak |
| `super-admin@` | `super_admin` | 2 favourites, 1-day streak |
| `voice-manager@` | `voice_manager` | same |
| `content-admin@` | `content_admin` | same |
| `bible-admin@` | `bible_admin` | same |
| `audio-producer@` | `audio_producer` | same |
| `theological-reviewer@` | `theological_reviewer` | same |
| `ml-engineer@` | `ml_engineer` | same |
| `support-admin@` | `support_admin` | same |
| `moderator@` | `moderator` | same |
| `analytics-admin@` | `analytics_admin` | same |
| `auditor@` | `auditor` | same |

The admin list is built from `auth.SystemRoles`, so a new system role gets a
seed account automatically (`TestSeedAccountPlansCoverEverySystemRole` checks
this). Every account also gets three category interests and a verified email.
Streaks come from listening history: one completed play per day, ending a few
minutes before the run.

## Admin 2FA

`ADMIN_MFA_REQUIRED` is off by default in development, so seeded admins sign in
with email and password and the admin console opens.

To test the production sign-in, start the API with `ADMIN_MFA_REQUIRED=true` and
run `make seed-users ARGS=-with-2fa`. The factor is encrypted with the API's
`JWT_SECRET`, so both must see the same value (the development default is used
when neither sets it). Sign in with email, password, then the 6-digit code.
Running without `-with-2fa` removes the seeded admins' factor again.

There is no 2FA bypass: the seed only enrols real factors, and production
behaviour is unchanged.

## The older demo accounts

The API's first-boot demo seed (`internal/seed/seed.go`, development only)
still creates `admin@iconfess.dev` (super admin) and `demo@iconfess.dev`, but
since December 2026 their passwords are random per database and printed once in
the API log. They used to be fixed strings in this public repository. Prefer the
seed users above; `seed-users` does not touch those two accounts.
