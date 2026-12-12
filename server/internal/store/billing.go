package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Web checkouts and the operator's view of subscribers.
//
// The subscriptions table holds one row per account (migration 0010), so the
// admin view is a read over that table joined to users; the history behind a
// row lives in store_notifications (what a provider pushed) and
// billing_checkouts (what the listener started on the web).

// Checkout statuses, matching billing_checkouts_status_check.
const (
	CheckoutPending   = "pending"
	CheckoutCompleted = "completed"
	CheckoutFailed    = "failed"
)

// ErrCheckoutOwner means a checkout reference belongs to another account.
var ErrCheckoutOwner = errors.New("store: checkout belongs to another account")

// ErrPurchaseOwned means the provider identity is already bound to another account.
var ErrPurchaseOwned = errors.New("store: this purchase is already linked to another account")

// Checkout is one web payment attempt.
type Checkout struct {
	Reference   string `json:"reference"`
	UserID      string `json:"user_id"`
	Provider    string `json:"provider"`
	PlanID      string `json:"plan_id"`
	Currency    string `json:"currency"`
	AmountMinor int64  `json:"amount_minor"`
	PlanCode    string `json:"plan_code,omitempty"`
	Status      string `json:"status"`
	Detail      string `json:"detail,omitempty"`
	CreatedAt   string `json:"created_at"`
	CompletedAt string `json:"completed_at,omitempty"`
}

// CreateCheckout records a checkout the server has just started.
func (s *UserStore) CreateCheckout(ctx context.Context, c Checkout) error {
	if c.CreatedAt == "" {
		c.CreatedAt = now()
	}
	if c.Status == "" {
		c.Status = CheckoutPending
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO billing_checkouts
		     (reference, user_id, provider, plan_id, currency, amount_minor, plan_code, status, detail, created_at)
		 VALUES (?,?,?,?,?,?,?,?,?,?)`,
		c.Reference, c.UserID, c.Provider, c.PlanID, strings.ToUpper(c.Currency), c.AmountMinor,
		nullableString(c.PlanCode), c.Status, nullableString(c.Detail), c.CreatedAt)
	return err
}

const checkoutColumns = `reference, user_id, provider, plan_id, currency, amount_minor,
	COALESCE(plan_code,''), status, COALESCE(detail,''), created_at, COALESCE(completed_at,'')`

func scanCheckout(row interface{ Scan(...any) error }) (Checkout, error) {
	var c Checkout
	err := row.Scan(&c.Reference, &c.UserID, &c.Provider, &c.PlanID, &c.Currency, &c.AmountMinor,
		&c.PlanCode, &c.Status, &c.Detail, &c.CreatedAt, &c.CompletedAt)
	return c, err
}

// CheckoutByReference returns a checkout, or ErrNotFound.
func (s *UserStore) CheckoutByReference(ctx context.Context, reference string) (*Checkout, error) {
	c, err := scanCheckout(s.db.QueryRowContext(ctx,
		`SELECT `+checkoutColumns+` FROM billing_checkouts WHERE reference = ?`, reference))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// CheckoutsForUser returns an account's checkouts, newest first.
func (s *UserStore) CheckoutsForUser(ctx context.Context, userID string, limit int) ([]Checkout, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+checkoutColumns+` FROM billing_checkouts WHERE user_id = ? ORDER BY created_at DESC LIMIT ?`,
		userID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []Checkout{}
	for rows.Next() {
		c, err := scanCheckout(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// FailCheckout marks a pending checkout failed. A completed one is left alone:
// a late "abandoned" verdict must not undo a payment that settled.
func (s *UserStore) FailCheckout(ctx context.Context, reference, detail string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE billing_checkouts SET status = ?, detail = ?, completed_at = ?
		  WHERE reference = ? AND status = ?`,
		CheckoutFailed, nullableString(detail), now(), reference, CheckoutPending)
	return err
}

// CompleteCheckout confirms a paid checkout and writes the subscription, in
// one transaction. It is idempotent: the second confirmation of the same
// reference (the webhook racing the listener's return) reports done=false and
// writes nothing.
//
// userID must be the account that started the checkout; anything else is
// ErrCheckoutOwner. The provider identity in sub (customer code) must not be
// bound to another account; that is ErrPurchaseOwned.
func (s *UserStore) CompleteCheckout(ctx context.Context, reference, userID string, sub VerifiedSubscription) (done bool, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	var owner, status string
	err = tx.QueryRowContext(ctx,
		`SELECT user_id, status FROM billing_checkouts WHERE reference = ? FOR UPDATE`, reference).
		Scan(&owner, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, err
	}
	if owner != userID {
		return false, ErrCheckoutOwner
	}
	if status == CheckoutCompleted {
		return false, nil
	}

	if sub.OriginalTransactionID != "" {
		var bound string
		err := tx.QueryRowContext(ctx,
			`SELECT user_id FROM subscriptions WHERE provider = ? AND original_transaction_id = ?`,
			sub.Provider, sub.OriginalTransactionID).Scan(&bound)
		switch {
		case err == nil && bound != userID:
			return false, ErrPurchaseOwned
		case err != nil && !errors.Is(err, sql.ErrNoRows):
			return false, err
		}
	}

	ts := now()
	// The purchase token is replaced, not coalesced, when the provider changes:
	// a Play token left behind on a Paystack row would make a later Play
	// notification match this account.
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO subscriptions
		     (id, user_id, plan, status, started_at, ends_at, created_at, updated_at,
		      provider, provider_transaction_id, original_transaction_id, product_id,
		      store_environment, auto_renew, last_verified_at, purchase_token)
		 VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		 ON CONFLICT (user_id) DO UPDATE SET
		     plan = excluded.plan,
		     status = excluded.status,
		     ends_at = excluded.ends_at,
		     updated_at = excluded.updated_at,
		     provider_transaction_id = excluded.provider_transaction_id,
		     original_transaction_id = excluded.original_transaction_id,
		     product_id = excluded.product_id,
		     store_environment = excluded.store_environment,
		     auto_renew = excluded.auto_renew,
		     last_verified_at = excluded.last_verified_at,
		     purchase_token = CASE WHEN COALESCE(subscriptions.provider,'') <> COALESCE(excluded.provider,'')
		                           THEN excluded.purchase_token
		                           ELSE COALESCE(excluded.purchase_token, subscriptions.purchase_token) END,
		     last_store_event_at = CASE WHEN COALESCE(subscriptions.provider,'') <> COALESCE(excluded.provider,'')
		                           THEN NULL ELSE subscriptions.last_store_event_at END,
		     provider = excluded.provider,
		     started_at = COALESCE(subscriptions.started_at, excluded.started_at)`,
		newID(), userID, sub.Plan, sub.Status, ts, nullableString(sub.ExpiresAt), ts, ts,
		nullableString(sub.Provider), nullableString(sub.ProviderTransactionID),
		nullableString(sub.OriginalTransactionID), nullableString(sub.ProductID),
		nullableString(sub.StoreEnvironment), sub.AutoRenew, ts, nullableString(sub.PurchaseToken)); err != nil {
		return false, fmt.Errorf("store: write subscription for checkout: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE billing_checkouts SET status = ?, completed_at = ?, detail = NULL WHERE reference = ?`,
		CheckoutCompleted, ts, reference); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// GrantSubscription is a complimentary premium grant by an operator. endsAt
// nil means no end date. Any store identity is cleared: a grant is not a
// purchase, and leaving a store id on the row would let that store's next
// notification overwrite the grant. The caller must refuse to grant over a
// live paid subscription.
func (s *UserStore) GrantSubscription(ctx context.Context, userID string, endsAt *time.Time) error {
	var ends any
	if endsAt != nil {
		ends = endsAt.UTC().Format(time.RFC3339)
	}
	ts := now()
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO subscriptions (id, user_id, plan, status, started_at, ends_at, created_at, updated_at, provider)
		 VALUES (?,?,'premium','active',?,?,?,?,'admin')
		 ON CONFLICT (user_id) DO UPDATE SET
		     plan = 'premium', status = 'active', ends_at = excluded.ends_at,
		     started_at = excluded.started_at, updated_at = excluded.updated_at,
		     provider = 'admin', provider_transaction_id = NULL, original_transaction_id = NULL,
		     product_id = NULL, store_environment = NULL, auto_renew = NULL,
		     purchase_token = NULL, last_store_event_at = NULL`,
		newID(), userID, ts, ends, ts, ts)
	return err
}

// RevokeGrant ends an operator grant now. It only touches rows whose provider
// is admin or empty, so it cannot cancel a paid store subscription.
func (s *UserStore) RevokeGrant(ctx context.Context, userID string) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE subscriptions SET status = 'expired', ends_at = ?, updated_at = ?
		  WHERE user_id = ? AND (provider IS NULL OR provider = '' OR provider = 'admin')`,
		now(), now(), userID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// SubscriberFilter narrows the admin list.
type SubscriberFilter struct {
	Status   string // effective status; empty for all
	Provider string // apple | google | paystack | admin | none
	Query    string // email or display name substring
	Entitled bool   // only accounts entitled now
	Limit    int
	Offset   int
}

// SubscriberRow is one line of the admin subscribers list.
type SubscriberRow struct {
	UserID      string `json:"user_id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name,omitempty"`
	Plan        string `json:"plan"`
	Status      string `json:"status"` // effective
	StoredState string `json:"stored_status"`
	Provider    string `json:"provider"`
	ProductID   string `json:"product_id,omitempty"`
	Environment string `json:"environment,omitempty"`
	AutoRenew   *bool  `json:"auto_renew,omitempty"`
	StartedAt   string `json:"started_at,omitempty"`
	EndsAt      string `json:"ends_at,omitempty"`
	UpdatedAt   string `json:"updated_at,omitempty"`
	Entitled    bool   `json:"entitled"`
}

// effectiveStatusSQL mirrors models.Subscription.EffectiveStatus in SQL so the
// list can filter and paginate on what the listener actually has. ends_at is
// RFC3339 text; only values shaped like a timestamp are cast.
const effectiveStatusSQL = `CASE
	WHEN s.ends_at ~ '^\d{4}-\d{2}-\d{2}T' AND s.ends_at::timestamptz <= now()
	     AND s.status IN ('active','trial','grace','cancelled') THEN 'expired'
	ELSE s.status END`

const entitledSQL = `(s.plan = 'premium' AND (
	(s.status IN ('active','trial','grace') AND (s.ends_at IS NULL OR (s.ends_at ~ '^\d{4}-\d{2}-\d{2}T' AND s.ends_at::timestamptz > now())))
	OR (s.status = 'cancelled' AND s.ends_at ~ '^\d{4}-\d{2}-\d{2}T' AND s.ends_at::timestamptz > now())))`

// ListSubscribers returns subscription rows for the admin console.
func (s *UserStore) ListSubscribers(ctx context.Context, f SubscriberFilter) ([]SubscriberRow, int, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	where := []string{"1=1"}
	var args []any
	if f.Status != "" {
		where = append(where, "("+effectiveStatusSQL+") = ?")
		args = append(args, f.Status)
	}
	switch f.Provider {
	case "":
	case "none":
		where = append(where, "(s.provider IS NULL OR s.provider = '')")
	default:
		where = append(where, "s.provider = ?")
		args = append(args, f.Provider)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		where = append(where, "(LOWER(u.email) LIKE ? OR LOWER(COALESCE(u.display_name,'')) LIKE ? OR s.user_id = ?)")
		like := "%" + strings.ToLower(q) + "%"
		args = append(args, like, like, q)
	}
	if f.Entitled {
		where = append(where, entitledSQL)
	}
	cond := strings.Join(where, " AND ")

	var total int
	if err := s.db.QueryRowContext(ctx,
		`SELECT count(*) FROM subscriptions s JOIN users u ON u.id = s.user_id WHERE `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT s.user_id, u.email, COALESCE(u.display_name,''), s.plan, `+effectiveStatusSQL+`, s.status,
		        COALESCE(s.provider,''), COALESCE(s.product_id,''), COALESCE(s.store_environment,''),
		        s.auto_renew, COALESCE(s.started_at,''), COALESCE(s.ends_at,''), COALESCE(s.updated_at, s.created_at),
		        `+entitledSQL+`
		   FROM subscriptions s JOIN users u ON u.id = s.user_id
		  WHERE `+cond+`
		  ORDER BY COALESCE(s.updated_at, s.created_at) DESC, s.user_id
		  LIMIT ? OFFSET ?`, append(args, f.Limit, f.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	out := []SubscriberRow{}
	for rows.Next() {
		var (
			r  SubscriberRow
			ar sql.NullBool
		)
		if err := rows.Scan(&r.UserID, &r.Email, &r.DisplayName, &r.Plan, &r.Status, &r.StoredState,
			&r.Provider, &r.ProductID, &r.Environment, &ar, &r.StartedAt, &r.EndsAt, &r.UpdatedAt, &r.Entitled); err != nil {
			return nil, 0, err
		}
		if ar.Valid {
			v := ar.Bool
			r.AutoRenew = &v
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

// SubscriptionSummary is the headline numbers for the admin console.
type SubscriptionSummary struct {
	Accounts       int            `json:"accounts"`
	Entitled       int            `json:"entitled"`
	ByStatus       map[string]int `json:"by_status"`
	ByProvider     map[string]int `json:"by_provider"`
	EntitledByPlan []PlanCount    `json:"entitled_by_plan"`
	AutoRenewOff   int            `json:"auto_renew_off"`
	ExpiringIn7d   int            `json:"expiring_in_7d"`
	Checkouts30d   map[string]int `json:"checkouts_30d"`
	Webhooks7d     map[string]int `json:"webhooks_7d"`
}

// PlanCount is entitled paid accounts per provider and product.
type PlanCount struct {
	Provider  string `json:"provider"`
	ProductID string `json:"product_id"`
	Count     int    `json:"count"`
}

// SubscriptionSummary aggregates the subscriptions table.
func (s *UserStore) SubscriptionSummary(ctx context.Context) (SubscriptionSummary, error) {
	out := SubscriptionSummary{
		ByStatus: map[string]int{}, ByProvider: map[string]int{},
		Checkouts30d: map[string]int{}, Webhooks7d: map[string]int{},
		EntitledByPlan: []PlanCount{},
	}
	if err := s.db.QueryRowContext(ctx,
		`SELECT count(*),
		        count(*) FILTER (WHERE `+entitledSQL+`),
		        count(*) FILTER (WHERE `+entitledSQL+` AND s.auto_renew = FALSE),
		        count(*) FILTER (WHERE `+entitledSQL+` AND s.ends_at ~ '^\d{4}-\d{2}-\d{2}T'
		                           AND s.ends_at::timestamptz <= now() + interval '7 days')
		   FROM subscriptions s`).Scan(&out.Accounts, &out.Entitled, &out.AutoRenewOff, &out.ExpiringIn7d); err != nil {
		return out, err
	}
	if err := groupCount(ctx, s, `SELECT `+effectiveStatusSQL+`, count(*) FROM subscriptions s GROUP BY 1`, out.ByStatus); err != nil {
		return out, err
	}
	if err := groupCount(ctx, s,
		`SELECT COALESCE(NULLIF(s.provider,''),'none'), count(*) FROM subscriptions s WHERE `+entitledSQL+` GROUP BY 1`,
		out.ByProvider); err != nil {
		return out, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT COALESCE(NULLIF(s.provider,''),'none'), COALESCE(s.product_id,''), count(*)
		   FROM subscriptions s WHERE `+entitledSQL+`
		  GROUP BY 1, 2 ORDER BY 3 DESC`)
	if err != nil {
		return out, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var pc PlanCount
		if err := rows.Scan(&pc.Provider, &pc.ProductID, &pc.Count); err != nil {
			return out, err
		}
		out.EntitledByPlan = append(out.EntitledByPlan, pc)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	since30 := time.Now().UTC().AddDate(0, 0, -30).Format(time.RFC3339)
	if err := groupCount(ctx, s,
		`SELECT status, count(*) FROM billing_checkouts WHERE created_at >= ? GROUP BY 1`, out.Checkouts30d, since30); err != nil {
		return out, err
	}
	since7 := time.Now().UTC().AddDate(0, 0, -7).Format(time.RFC3339)
	if err := groupCount(ctx, s,
		`SELECT provider || ':' || status, count(*) FROM store_notifications WHERE received_at >= ? GROUP BY 1`,
		out.Webhooks7d, since7); err != nil {
		return out, err
	}
	return out, nil
}

func groupCount(ctx context.Context, s *UserStore, q string, into map[string]int, args ...any) error {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			k string
			n int
		)
		if err := rows.Scan(&k, &n); err != nil {
			return err
		}
		into[k] = n
	}
	return rows.Err()
}

// LedgerEntry is one store_notifications row, shaped for display.
type LedgerEntry struct {
	Provider       string `json:"provider"`
	NotificationID string `json:"notification_id"`
	Type           string `json:"type"`
	Subtype        string `json:"subtype,omitempty"`
	EventTime      string `json:"event_time"`
	ReceivedAt     string `json:"received_at"`
	Outcome        string `json:"outcome"`
	Detail         string `json:"detail,omitempty"`
}

// NotificationsForSubscription returns the ledger entries for an account's
// current provider identity (customer code / original transaction id, or the
// purchase token), newest first.
func (s *UserStore) NotificationsForSubscription(ctx context.Context, provider, originalTransactionID, purchaseToken string, limit int) ([]LedgerEntry, error) {
	out := []LedgerEntry{}
	if provider == "" || (originalTransactionID == "" && purchaseToken == "") {
		return out, nil
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT provider, notification_id, COALESCE(notification_type,''), COALESCE(subtype,''),
		        event_time, received_at, status, COALESCE(detail,'')
		   FROM store_notifications
		  WHERE provider = ?
		    AND ((? <> '' AND original_transaction_id = ?) OR (? <> '' AND purchase_token = ?))
		  ORDER BY event_time DESC, received_at DESC
		  LIMIT ?`,
		provider, originalTransactionID, originalTransactionID, purchaseToken, purchaseToken, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var e LedgerEntry
		if err := rows.Scan(&e.Provider, &e.NotificationID, &e.Type, &e.Subtype,
			&e.EventTime, &e.ReceivedAt, &e.Outcome, &e.Detail); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// RecentLedger returns the newest notifications across all providers, for the
// webhook health panel.
func (s *UserStore) RecentLedger(ctx context.Context, limit int) ([]LedgerEntry, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT provider, notification_id, COALESCE(notification_type,''), COALESCE(subtype,''),
		        event_time, received_at, status, COALESCE(detail,'')
		   FROM store_notifications ORDER BY received_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []LedgerEntry{}
	for rows.Next() {
		var e LedgerEntry
		if err := rows.Scan(&e.Provider, &e.NotificationID, &e.Type, &e.Subtype,
			&e.EventTime, &e.ReceivedAt, &e.Outcome, &e.Detail); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
