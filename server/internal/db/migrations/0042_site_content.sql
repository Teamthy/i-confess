-- 0042_site_content.sql — the website's editorial content lives on the server.
--
-- Until now the web client bundled its own copy of the journal essays, the
-- FAQ, the "moments" and "packs" rails and the featured guided sessions, and
-- read category taglines from a JSON file. None of that could be changed
-- without a web release, and the bundled copy could drift from what the API
-- served. Everything the clients show as content is now read from the API.
--
-- categories.tagline: the short second-person line on category cards. The
-- canonical list (internal/seed/categories_canonical.go) has always carried
-- it; the table did not.
--
-- site_content: one row per editorial item, keyed by (kind, slug). The body
-- is JSONB because each kind has a different shape (an essay has paragraphs,
-- an FAQ entry has a question and an answer, a pack has category slugs, a
-- curation is a named category list such as the morning "Today" pool). The
-- API validates the shape when it serves it. Rows are seeded at boot by
-- seed.EnsureSiteContent with ON CONFLICT DO NOTHING, so an editor's change
-- is never overwritten by a deploy.

ALTER TABLE categories ADD COLUMN IF NOT EXISTS tagline TEXT NOT NULL DEFAULT '';

-- Backfill the canonical taglines on databases that already hold the
-- categories. A fresh database gets them from seed.EnsureContent instead.
-- Only empty taglines are filled, so the statement is safe to re-run.
UPDATE categories AS c SET tagline = t.tagline
FROM (VALUES
    ('healing', 'Speak life over your health.'),
    ('health', 'Honour the body you have been given.'),
    ('finance', 'Steward what is in your hands.'),
    ('wealth', 'Declare God''s provision and wisdom.'),
    ('breakthrough', 'Name the wall, then speak through it.'),
    ('marriage', 'Speak covenant over your home.'),
    ('relationships', 'Truth spoken over the people near you.'),
    ('faith', 'Say what you believe before you see it.'),
    ('peace', 'Quiet the noise with a settled word.'),
    ('family', 'Cover the people you love in prayer and truth.'),
    ('purpose', 'Speak with clarity about where you are going.'),
    ('identity', 'Answer the question of who you are.'),
    ('wisdom', 'Ask, then speak what you were given.'),
    ('protection', 'Stand under a covering you did not build.'),
    ('career', 'Work as one who is sent.'),
    ('business', 'Build with integrity and courage.'),
    ('leadership', 'Carry weight without losing your soul.'),
    ('favor', 'Walk into rooms already prepared for you.'),
    ('provision', 'Name your need, then name your Provider.'),
    ('confidence', 'Speak from who you are, not what you have done.'),
    ('discipline', 'Choose today what tomorrow will thank you for.'),
    ('joy', 'Rejoice before the answer arrives.'),
    ('hope', 'Hold the promise when the room is quiet.'),
    ('freedom', 'Speak over the chains that still feel real.'),
    ('spiritual-growth', 'Grow on purpose, not by accident.'),
    ('prayer', 'Learn to speak to God, and out loud.'),
    ('children', 'Speak destiny over the next generation.'),
    ('parenting', 'Lead your home with patience and truth.'),
    ('direction', 'Ask for the next step, then take it.'),
    ('creativity', 'Make things with what you were given.'),
    ('productivity', 'Finish what matters most first.'),
    ('emotional-strength', 'Stand steady when you feel unsteady.'),
    ('rest', 'Stop striving long enough to receive.'),
    ('gratitude', 'Name the good before you ask for more.'),
    ('forgiveness', 'Release what you were never meant to carry.'),
    ('love', 'Speak love until it becomes ordinary.'),
    ('overcoming-fear', 'Say it out loud until fear loses its voice.'),
    ('success', 'Succeed without losing your soul.'),
    ('destiny', 'Speak the future you are walking into.')
) AS t(slug, tagline)
WHERE c.slug = t.slug AND c.tagline = '';

CREATE TABLE IF NOT EXISTS site_content (
    kind        TEXT        NOT NULL CHECK (kind IN ('article', 'faq', 'moment', 'pack', 'session', 'curation', 'mood')),
    slug        TEXT        NOT NULL CHECK (slug ~ '^[a-z0-9][a-z0-9-]*$'),
    position    INTEGER     NOT NULL DEFAULT 0,
    body        JSONB       NOT NULL,
    published   BOOLEAN     NOT NULL DEFAULT TRUE,
    created_at  TEXT        NOT NULL,
    updated_at  TEXT        NOT NULL,
    deleted_at  TEXT,
    row_version INTEGER     NOT NULL DEFAULT 1,
    PRIMARY KEY (kind, slug)
);

CREATE INDEX IF NOT EXISTS idx_site_content_published
    ON site_content (kind, position)
    WHERE published AND deleted_at IS NULL;
