-- 0041: web checkouts (Paystack).
--
-- The App Store and Google Play hand the app a receipt the server verifies.
-- A web checkout is the other way round: the server starts the payment
-- (POST /subscriptions/checkout), the listener pays on Paystack's page, and the
-- server confirms it either when the listener returns or when Paystack's
-- webhook arrives, whichever is first.
--
-- This table is what ties those steps together:
--
--   * Ownership. The reference is created for one account. Confirming it from
--     another account is refused, so a reference copied out of a URL cannot be
--     used to take someone else's payment.
--   * Idempotency. The webhook and the return can both confirm the same
--     reference; the second sees status 'completed' and changes nothing.
--   * Funnel. Started vs completed vs abandoned checkouts are what the admin
--     subscribers view reports, and a payment that settled at Paystack but
--     never reached a subscription is findable here.
CREATE TABLE IF NOT EXISTS billing_checkouts (
    reference     TEXT PRIMARY KEY,
    user_id       TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider      TEXT NOT NULL,              -- paystack
    plan_id       TEXT NOT NULL,              -- catalogue plan: monthly | annual
    currency      TEXT NOT NULL,
    amount_minor  BIGINT NOT NULL DEFAULT 0,  -- catalogue price at checkout time
    plan_code     TEXT,                       -- provider plan code (PLN_...)
    -- pending   - created, listener sent to the provider
    -- completed - payment confirmed and the subscription written
    -- failed    - the provider reported the payment failed or was abandoned
    status        TEXT NOT NULL DEFAULT 'pending',
    detail        TEXT,
    created_at    TEXT NOT NULL,
    completed_at  TEXT,
    deleted_at    TEXT,
    row_version   INTEGER NOT NULL DEFAULT 1,
    CONSTRAINT billing_checkouts_status_check CHECK (status IN ('pending','completed','failed'))
);

CREATE INDEX IF NOT EXISTS billing_checkouts_user_idx ON billing_checkouts (user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS billing_checkouts_created_idx ON billing_checkouts (created_at DESC);
