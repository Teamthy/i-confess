<!--
DRAFT FOR LEGAL REVIEW (updated 2026-12-12 to match the running system).
Not reviewed by a lawyer. Before launch the owner must confirm:
  1. The legal entity, its country, and who the data protection contact is.
  2. The minimum age in section 9 (13 is a placeholder; 16 is the GDPR default
     without parental consent; Nigeria's NDPA sets its own rules for children).
  3. The contact address in section 11: iconfess.app has no DNS record yet.
  4. Which processors in section 7 are actually switched on at launch
     (Postmark, R2, Firebase and ElevenLabs are configured but not live today).
  5. International transfer wording (data is stored in the UK and processed in
     Germany and the US).
This comment is not shown on the website.
-->
# I CONFESS Privacy Policy

**Last updated:** 12 December 2026

## 1. Who we are

I CONFESS ("we", "us") runs the I CONFESS website, web app and mobile apps: reviewed, Scripture-based confessions read aloud, guided sessions, a Bible reader, a private journal and reminders.

Spiritual practice, prayer and confession reveal religious belief. Under the UK and EU GDPR and Nigeria's Data Protection Act 2023 this is special category (sensitive) data, and we treat it that way.

## 2. Your consent

We process your religious and spiritual information only because you choose to give it to us, with your explicit consent, when you create an account and use the service. You can withdraw consent at any time by deleting your account (section 8). Withdrawing does not affect processing that already happened.

## 3. What we collect

- **Account:** email address, display name, a password hash (bcrypt) or the identifier from Google or Apple sign-in, time zone, and your chosen language.
- **Your practice:** categories you follow, favourites, listening history, sessions and schedules, streaks and ranks, Bible bookmarks, highlights, notes and reading plans, journal entries, memory verses, and confessions you write.
- **Community:** confessions you choose to submit for the community feed, and reports or appeals you file.
- **Devices and security:** push notification tokens, sign-in sessions, two-factor settings, and security events (for example a failed sign-in), with IP address and device type.
- **Payments:** which plan you have, its status and renewal date, and the reference the payment provider gives us. Card details go straight to Paystack, Apple or Google and never reach our servers.
- **Product events:** only if you agree, first-party events such as "session started" or "confession played". They never contain the text of anything you write.
- **Session-builder requests:** if you describe what you need in your own words, that text is used to choose categories and a length (see section 5).
- **Newsletter and contact form (no account needed):** the email address, name and message you send us.

We do not use advertising cookies or sell your data.

## 4. How we use it

To provide the service you asked for: play and build sessions, keep your history and streaks, send the reminders you set, run subscriptions, keep accounts secure, moderate community content, answer support requests, and understand (with consent) which parts of the product are used.

Your journal, notes and private confessions are never shown to other people, never used to train any model, and never read by staff unless you submit them for review or ask us for help with them.

## 5. AI assistance

If the session builder's AI option is switched on, the free-text description you type is sent to Anthropic's Claude API to interpret it. Only that description is sent, not your name, email, account identifier, history or saved confessions. If the option is off or unavailable, a keyword matcher on our own servers is used instead.

## 6. Payments

On the web, subscriptions are paid through **Paystack** (in Nigerian naira). In the mobile apps they are paid through the **Apple App Store** or **Google Play**. Each of these processes your payment under its own privacy policy. We receive the plan, status, amount and a transaction reference so we can turn Premium on or off.

## 7. Who processes data for us

| Provider | What it does | Where |
| --- | --- | --- |
| Supabase | Database that stores your account and practice data | London, UK |
| Render | Runs our API servers | Frankfurt, Germany |
| Vercel | Hosts the website and web app | Global edge network |
| Upstash | Short-lived rate-limit counters and cache signals | EU |
| Paystack | Web subscription payments | Nigeria |
| Apple, Google | In-app subscriptions; Google and Apple sign-in if you use them | US / global |
| Google Firebase Cloud Messaging, Apple Push Notification service | Delivering the reminders you schedule | US / global |
| Postmark | Account emails (verification, password reset, security notices) | US |
| Cloudflare R2 | Storing and delivering audio files | Global |
| ElevenLabs | Synthesising narration of our published confessions (no personal data) | US |
| Anthropic | Interpreting session-builder descriptions, only where enabled | US |

Where data leaves the UK, EU or Nigeria, we rely on the provider's standard contractual clauses or an equivalent safeguard.

## 8. Keeping and deleting your data

- **Delete your account** from Settings, Privacy (web) or Settings, Delete account (mobile). You will be signed out on every device at once. The account is permanently erased after a **7-day grace period**; signing in during that time lets you cancel.
- **Erased:** your profile, preferences, practice data, journal, notes, confessions, devices, sign-in methods and security records.
- **Kept, without anything that identifies you:** records we must keep by law, such as payment receipts, and a record that consent was withdrawn.
- **Journal entries and memory verses** you delete are wiped at once. An empty marker stays so your other devices know the item was deleted.
- **Newsletter and contact messages** are not linked to an account. Unsubscribe from any email, or write to us to have them erased.
- **Export:** download everything your account holds, as a file, from Settings, Privacy.

## 9. Children

I CONFESS is not intended for anyone under **13**. We do not knowingly collect data from children under that age. If you believe a child has created an account, contact us and we will delete it.

## 10. Your rights

You can ask to access, correct, export or erase your data, to restrict or object to processing, and to withdraw consent. Most of these you can do yourself in Settings. You can also complain to your data protection authority, for example the UK ICO or the Nigeria Data Protection Commission.

## 11. Contact

Email **privacy@iconfess.app**. We reply within 30 days.

We will post any change to this policy here and update the date at the top. If a change affects how we use sensitive data, we will tell you in the app before it applies.
