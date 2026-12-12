# Who can open what

Owner rule (December 2026): the marketing home page and the section pages it
links to are open to everyone. Every member page needs sign-in first, on web and
mobile.

## Web

- Open: `/` and the marketing section pages (`/explore`, `/categories`,
  `/categories/[slug]`, `/confessions`, `/confessions/[slug]`, `/sessions`,
  `/voices`, `/premium`, `/pricing`, `/faq`, `/download`, `/how-it-works`,
  legal pages, …), the auth pages, and `/admin` (which has its own gate).
- Members only: everything under `/app` and `/bible`. The list lives in
  `web/lib/member-gate.ts` (one exception: `/app/shared/*`, old share links
  that only redirect to a public confession page).
- How it is enforced:
  1. `web/middleware.ts` redirects to `/login?next=<page>` when the
     `ic_signed_in` presence cookie is missing. The cookie is set and cleared
     with the session by `lib/auth-context.tsx`; it holds no token.
  2. `components/member-gate.tsx` wraps the `/app` and `/bible` layouts and
     redirects when there is no token (a stale cookie, an expired session).
  3. The API refuses member data without a valid session; that is the real
     boundary.
- Public pages keep their content, but member actions on them (Play, Save,
  Start session, Play mix, Start radio, private notes) send a signed-out
  visitor to sign in and back. Share links still work for anyone.
- Public confession pages stay public and read-only: they are what a shared
  link opens and what search engines index.

## API

- User data routes were already `user` level.
- Scripture text, Bible audio, plans, topics, search, verse of the day and
  cross-references are `user` level. Only `/bible/structure`, `/bible/languages`
  and `/bible/translations[/{id}]` and `/bible/registry` (catalogue and licensing metadata) stay
  public. `TestScriptureReadsNeedASession` pins this.
- The public catalogue (`/categories`, `/confessions`, `/voices`, `/search`,
  `/community/feed`) stays public because the public pages are rendered from
  it. It carries no audio; playback goes through member-only routes.

## Mobile

- `AppRoutes.openWithoutSession` is an allow-list: splash, welcome,
  onboarding, sign in/up, password reset, verification and completion. Every
  other route redirects a signed-out person to welcome. New screens are
  protected by default.
- The welcome screen no longer offers "Just look around for now".
