# Consistency engine

Daily confession practice, streaks, a ladder of ranks, rewards and opt-in
leaderboards. The server is the source of truth: clients never send a streak,
a day or a rank.

Code: `server/internal/consistency` (rules, no I/O), `server/internal/store/consistency.go`
(ledger and profile), `server/internal/api/consistency.go` (endpoints), migration
`0042_consistency.sql`. Web: `/app/streaks` (`components/consistency.tsx`), admin
`/admin/consistency` (`components/consistency-admin.tsx`). Mobile: Activity tab card and
`/activity/consistency`, `/activity/leaderboard` (`features/activity/consistency_screen.dart`).

## What counts as a day

- Only verified listening is credited:
  - a completed session (`POST /sessions/{id}/complete`) credits the length of the items
    that count as completed, capped by the wall-clock time since playback started, so
    start-then-complete claims nothing;
  - a direct confession listen recorded with `POST /me/history` (no `session_id`) credits
    its duration, only if the confession exists and the listen was not skipped. Listens
    inside a session are credited once, at completion.
- Each listen is capped (`max_credit_per_listen_seconds`, default 45 min) and each day is
  capped (`max_credit_per_day_seconds`, 4 h).
- A day counts once it reaches `min_seconds_per_day` (default 2 min). Points are earned
  per counted day, not per listen.
- Days are in the listener's time zone, with `grace_hours` (default 3): listening before
  3 AM counts for the day before. A time-zone change is adopted at most once every
  `timezone_cooldown_days` (7), so hopping zones cannot create extra days.

## Streaks and freezes

- Missing a day uses a streak freeze automatically, up to `max_consecutive_freezes` (2)
  days in a row. Allowance: `freezes_per_month` (2), plus `premium_extra_freezes` (1) for
  Premium subscribers, plus bonus freezes from rank rewards (these never expire).
- Covered days show as `frozen` on the calendar.

## Ranks

- Thirteen ranks by default (faith-style names, owner decision 2026-12-12): Seeker 1,
  Listener 3, Believer 7, Faithful 14, Steadfast 21, Devoted 30, Watchman 45,
  Intercessor 60, Overcomer 90, Pillar 120, Elder 180, Ambassador 270, Master Confessor 365
  (best-streak days). Admins can rename, re-threshold and re-reward every rank, add up to
  20, and set an optional total-days threshold.
- A rank is reached by best streak and is never taken away when a streak breaks.

## Rewards (special access)

Granted once per rank (unique per user, rank, kind and item):

| Reward | Effect |
| --- | --- |
| Points | Added to the balance. No redemption store yet. |
| Gift (named item) | Goes to the admin gift queue; support marks it sent. |
| `premium_voices` | Free listeners can play premium minister voices (entitlements overlay). |
| `premium_days` | Complimentary Premium via the same grant as the admin console (PR 132). Extends an existing complimentary grant. Never touches a paid App Store, Google Play or Paystack subscription or a trial: those listeners get 5 points per day instead. |
| `streak_freeze` | Bonus freezes. |
| `early_access` | Flag for clients; not enforced by the server yet. |
| `profile_frame` | Gold frame on leaderboards. |

## Leaderboards

- Opt-in, by alias only (2-24 characters, no emails or phone numbers, unique). Entries
  carry alias, rank, number and frame; never user id, name, email or content.
- Boards: current streak, counted days in the last 30, points, and per category (days with
  at least a minute in that category, last 30 days). Category boards need a second opt-in,
  and admins can exclude sensitive categories.
- Eligibility: opted in, not hidden or flagged, account active, `leaderboard_min_days`
  (3) days practised, verified email (`require_verified_email`).

## Anti-gaming

Caps per listen and per day; minimum per day; points per day; time-zone cooldown;
completion credit limited to heard items and elapsed time; accounts with more than
`flag_listens_per_day` (150) listens in a day are flagged and leave the boards until
support clears them. Support can hide an account from boards or reset a manufactured
streak; every admin write needs a reason and is audited.

## API

| Route | Who |
| --- | --- |
| `GET /consistency/ladder` | public |
| `GET /me/consistency`, `PUT /me/consistency/leaderboard`, `GET /consistency/leaderboard?metric=streak\|days\|points&category=slug` | signed in |
| `GET /admin/consistency`, `/profiles`, `/gifts` | support, analytics, content admins |
| `POST /admin/consistency/profiles/{id}/moderate`, `/gifts/{id}/fulfil` | support admin |
| `PUT /admin/consistency/rules`, `/tiers` | super admin |

All also served under `/v1`. A completed session's response carries a `consistency`
block (day, qualified, streak, new ranks) for celebrations.
