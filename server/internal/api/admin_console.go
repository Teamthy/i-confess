package api

import (
	"context"
	"errors"
	"net/http"
	"os"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Teamthy/i-confess/internal/auth"
	"github.com/Teamthy/i-confess/internal/featureflags"
	"github.com/Teamthy/i-confess/internal/httpx"
	"github.com/Teamthy/i-confess/internal/ratelimit"
	"github.com/Teamthy/i-confess/internal/store"
	"github.com/Teamthy/i-confess/internal/workers"
)

// Admin and DevOps console endpoints.
//
// The web console used to work out "who am I" by searching the user list for
// its own email address, which needed a support_admin role just to ask, and it
// had no view of the running service beyond a database ping. These endpoints
// give it one honest answer for access (including why access is refused) and
// one read of how this process is doing.

// Build identity. Set at link time:
//
//	-ldflags "-X github.com/Teamthy/i-confess/internal/api.buildCommit=$GIT_SHA -X ...buildTime=$BUILD_TIME"
//
// When unset, GIT_SHA / BUILD_TIME from the environment and then the VCS stamp
// Go embeds are used, so a local build still says what it is.
var (
	buildCommit  = ""
	buildTime    = ""
	buildVersion = ""
)

type buildIdentity struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuiltAt   string `json:"built_at"`
	GoVersion string `json:"go_version"`
	Modified  bool   `json:"modified"`
}

func currentBuild() buildIdentity {
	b := buildIdentity{
		Version:   firstNonEmpty(buildVersion, os.Getenv("RELEASE_VERSION")),
		Commit:    firstNonEmpty(buildCommit, os.Getenv("GIT_SHA")),
		BuiltAt:   firstNonEmpty(buildTime, os.Getenv("BUILD_TIME")),
		GoVersion: runtime.Version(),
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				if b.Commit == "" {
					b.Commit = s.Value
				}
			case "vcs.time":
				if b.BuiltAt == "" {
					b.BuiltAt = s.Value
				}
			case "vcs.modified":
				b.Modified = s.Value == "true"
			}
		}
	}
	if b.Version == "" {
		b.Version = "dev"
	}
	return b
}

// ---------------------------------------------------------- recent errors

// errorEntry is one server error. It carries the path but never the query
// string, headers or body, so nothing a listener typed ends up on a screen.
type errorEntry struct {
	At        string `json:"at"`
	Method    string `json:"method"`
	Path      string `json:"path"`
	Status    int    `json:"status"`
	RequestID string `json:"request_id,omitempty"`
	Millis    int64  `json:"duration_ms"`
}

// errorRing keeps the last N 5xx responses of this process.
type errorRing struct {
	mu    sync.Mutex
	items []errorEntry
	next  int
	full  bool
	total int64
}

func newErrorRing(n int) *errorRing { return &errorRing{items: make([]errorEntry, n)} }

func (e *errorRing) add(entry errorEntry) {
	if e == nil || len(e.items) == 0 {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.items[e.next] = entry
	e.next = (e.next + 1) % len(e.items)
	if e.next == 0 {
		e.full = true
	}
	e.total++
}

// snapshot returns entries newest first and the count since start.
func (e *errorRing) snapshot() ([]errorEntry, int64) {
	if e == nil {
		return []errorEntry{}, 0
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	n := e.next
	if e.full {
		n = len(e.items)
	}
	out := make([]errorEntry, 0, n)
	for i := 1; i <= n; i++ {
		out = append(out, e.items[(e.next-i+len(e.items))%len(e.items)])
	}
	return out, e.total
}

// ---------------------------------------------------------------- /admin/me

// adminMe tells the console who is signed in and, when admin access will be
// refused, exactly why: no admin role, no second factor enrolled, or a session
// that has not passed the factor yet. It is a user route on purpose, because
// the people who most need the answer are the ones admin routes turn away.
func (h *Handler) adminMe(w http.ResponseWriter, r *http.Request) {
	c := auth.FromContext(r)
	if c == nil {
		httpx.WriteError(w, http.StatusUnauthorized, "sign in first")
		return
	}
	ctx := r.Context()
	state := sessionValidator{h: h}.ValidateSession(ctx, c.Sub, c.SessionID)
	role := state.Role

	enrolled, pending := false, false
	if e, err := h.getMFAEnrolment(ctx, c.Sub); err == nil {
		enrolled = e.Enabled
		pending = !e.Enabled && e.Secret != ""
	} else if !errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, http.StatusInternalServerError, "could not read two-factor status")
		return
	}

	roles := []string{}
	if role != "" {
		roles = append(roles, role)
	}
	if custom, err := h.rbac.GetUserRoles(ctx, c.Sub); err == nil {
		for _, cr := range custom {
			if cr.Name != "" && cr.Name != role {
				roles = append(roles, cr.Name)
			}
		}
	}
	perms := []string{}
	for _, p := range auth.GetPermissionsForRole(role) {
		perms = append(perms, string(p))
	}
	if extra, err := h.rbac.GetUserEffectivePermissions(ctx, c.Sub); err == nil {
		perms = mergeSorted(perms, extra)
	}

	// Custom roles open the console too: they are admitted route by route
	// from the permissions they grant (levelPermissions in route_auth.go).
	custom := sessionValidator{h: h}.CustomPermissions(ctx, c.Sub)

	access := "granted"
	reason := ""
	switch {
	case role == "" && len(custom) == 0:
		access, reason = "no_role", "This account does not hold an admin role."
	case !state.MFAVerified && !enrolled:
		access, reason = "mfa_enrol", "Admin roles need two-factor authentication. Set it up now: it takes a minute, and you go straight to the console afterwards."
	case !state.MFAVerified:
		access, reason = "mfa_signin", "This sign-in did not use your two-factor code. Sign in again and enter the code."
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"user_id":     c.Sub,
		"email":       c.Email,
		"role":        role,
		"roles":       roles,
		"super_admin": role == auth.RoleSuperAdmin,
		"custom_role": role == "" && len(custom) > 0,
		// What custom roles alone grant: the console uses it to show the
		// sections a custom role opens (a built-in role's own permissions do
		// not open other roles' pages; the level names decide those).
		"custom_permissions": permissionStrings(custom),
		"permissions":        perms,
		"mfa": map[string]any{
			"enrolled":         enrolled,
			"pending":          pending,
			"session_verified": state.MFAVerified,
			"required":         h.adminMFARequired,
		},
		"access": access,
		"reason": reason,
	})
}

// consoleRole is the admin routing hint for sign-in and /me: the built-in
// role, or "custom" for an account whose only admin access comes from custom
// roles. A hint only; every admin route decides for itself.
func (h *Handler) consoleRole(ctx context.Context, userID string) string {
	if role, err := h.users.AdminRole(ctx, userID); err == nil && role != "" {
		return role
	}
	if len(sessionValidator{h: h}.CustomPermissions(ctx, userID)) > 0 {
		return "custom"
	}
	return ""
}

func permissionStrings(perms []auth.Permission) []string {
	out := make([]string, 0, len(perms))
	for _, p := range perms {
		out = append(out, string(p))
	}
	sort.Strings(out)
	return out
}

func mergeSorted(a, b []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, list := range [][]string{a, b} {
		for _, s := range list {
			if s != "" && !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
	sort.Strings(out)
	return out
}

// ------------------------------------------------------- /admin/ops/overview

type dependencyCheck struct {
	Name     string `json:"name"`
	Status   string `json:"status"` // ok | degraded | down | off
	Detail   string `json:"detail"`
	Millis   int64  `json:"latency_ms,omitempty"`
	Critical bool   `json:"critical"`
}

type rateRule struct {
	Name   string `json:"name"`
	Scope  string `json:"scope"`
	Burst  int    `json:"burst"`
	Window string `json:"window"`
}

// rateRules is the catalogue of named limits this server enforces. Kept next
// to the console rather than generated, because a rule's scope (per IP, per
// account) lives at the call site, not in the Rule value.
func rateRules() []rateRule {
	r := func(name, scope string, rule ratelimit.Rule) rateRule {
		return rateRule{Name: name, Scope: scope, Burst: rule.Burst, Window: rule.Window.String()}
	}
	return []rateRule{
		r("Sign-in", "per IP", ratelimit.LoginPerIP),
		r("Sign-in", "per account", ratelimit.LoginPerAccount),
		r("Registration", "per IP", ratelimit.Registration),
		r("Email send", "per address", ratelimit.EmailSend),
		r("Public forms", "per IP", ratelimit.PublicForm),
		r("Bible search", "per IP", ratelimit.BibleSearch),
		r("Reports", "per account", ratelimit.ReportSubmission),
		r("Two-factor attempts", "per account", mfaAttemptRule),
		r("Voice generation", "per account", VoiceGenerationRule),
	}
}

type failedJob struct {
	ID        string `json:"id"`
	Type      string `json:"type"`
	Status    string `json:"status"`
	Attempts  int    `json:"attempts"`
	MaxTries  int    `json:"max_attempts"`
	LastError string `json:"last_error"`
	UpdatedAt string `json:"updated_at"`
}

// adminOpsOverview is the DevOps console's one read: build, process, the
// services this instance depends on, the queue, recent errors, latency, rate
// limits and the feature-flag snapshot.
func (h *Handler) adminOpsOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	deps := h.dependencyChecks(ctx)
	overall := "ok"
	for _, d := range deps {
		if d.Status == "down" && d.Critical {
			overall = "down"
			break
		}
		if d.Status == "down" || d.Status == "degraded" {
			overall = "degraded"
		}
	}

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	host, _ := os.Hostname()

	queue := map[string]any{"configured": h.queue != nil, "durable": h.queueDurable, "types": workers.AllTypes()}
	if h.queue != nil {
		if st, err := h.queue.Stats(ctx); err == nil {
			queue["stats"] = st
		} else {
			queue["error"] = "could not read queue statistics"
		}
	}
	queue["recent_failures"] = h.recentFailedJobs(ctx)

	errs, errTotal := h.recentErrors.snapshot()

	limiter := map[string]any{"backend": "memory", "degraded": false}
	if d, ok := h.limiter.(*ratelimit.Distributed); ok {
		limiter["backend"] = "redis"
		limiter["degraded"] = d.Degraded()
	}
	limiter["rules"] = rateRules()

	var latency any
	if h.latency != nil {
		latency = h.latency.Snapshot()
	}
	var cacheOut any
	if h.cacheStats != nil {
		cs := h.cacheStats()
		cacheOut = map[string]any{"hits": cs.Hits, "misses": cs.Misses, "stale": cs.Stale, "hit_rate": cs.HitRate(), "invalidations": cs.Invalidations}
	}

	env := "development"
	if h.isProd {
		env = "production"
	} else if v := os.Getenv("ENV"); v != "" {
		env = strings.ToLower(v)
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"status": overall,
		"build":  currentBuild(),
		"process": map[string]any{
			"host":           host,
			"started_at":     h.startedAt.UTC().Format(time.RFC3339),
			"uptime_seconds": int64(time.Since(h.startedAt).Seconds()),
			"goroutines":     runtime.NumGoroutine(),
			"heap_mb":        float64(mem.HeapAlloc) / (1 << 20),
			"cpus":           runtime.NumCPU(),
		},
		"environment": map[string]any{
			"name":               env,
			"production":         h.isProd,
			"admin_mfa_required": h.adminMFARequired,
			"trusted_proxy_hops": trustedProxyHops.Load(),
			"cors_origins":       len(h.corsOrigins),
		},
		"dependencies": deps,
		"queue":        queue,
		"errors": map[string]any{
			"since_start": errTotal,
			"recent":      errs,
		},
		"latency":     latency,
		"cache":       cacheOut,
		"rate_limits": limiter,
		"counters":    h.metrics.Snapshot(),
		"flags":       h.flagRows(ctx),
	})
}

func (h *Handler) dependencyChecks(ctx context.Context) []dependencyCheck {
	out := make([]dependencyCheck, 0, 6)

	start := time.Now()
	pctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	err := h.db.PingContext(pctx)
	cancel()
	db := dependencyCheck{Name: "PostgreSQL", Status: "ok", Detail: "reachable", Millis: time.Since(start).Milliseconds(), Critical: true}
	if err != nil {
		db.Status, db.Detail = "down", "ping failed"
	}
	out = append(out, db)

	redis := dependencyCheck{Name: "Redis", Status: "off", Detail: "not configured; limits and caches are per instance"}
	if d, ok := h.limiter.(*ratelimit.Distributed); ok {
		redis.Status, redis.Detail = "ok", "rate limits shared across instances"
		if d.Degraded() {
			redis.Status, redis.Detail = "degraded", "unreachable; rate limits fell back to per instance"
		}
	} else if h.redisConfigured {
		redis.Status, redis.Detail = "degraded", "configured but rate limits are not using it"
	}
	out = append(out, redis)

	q := dependencyCheck{Name: "Job queue", Status: "ok", Detail: "durable (PostgreSQL)", Critical: true}
	switch {
	case h.queue == nil:
		q.Status, q.Detail = "down", "no queue"
	case !h.queueDurable:
		q.Status, q.Detail = "degraded", "in memory; queued work is lost on restart"
	}
	out = append(out, q)

	mail := dependencyCheck{Name: "Email", Status: "ok", Detail: "delivery queue running"}
	if h.mail == nil {
		mail.Status, mail.Detail = "off", "not configured; sign-in emails are not sent"
	}
	out = append(out, mail)

	storage := dependencyCheck{Name: "Media signing", Status: "ok", Detail: "signed audio URLs"}
	if h.signer == nil {
		storage.Status, storage.Detail = "off", "no signer; audio URLs cannot be issued"
	}
	out = append(out, storage)

	bus := dependencyCheck{Name: "Cache bus", Status: "off", Detail: "single instance; writes invalidate this instance only"}
	if h.cacheBus != nil {
		bus.Status, bus.Detail = "ok", "invalidations reach other instances"
	}
	out = append(out, bus)
	return out
}

func (h *Handler) recentFailedJobs(ctx context.Context) []failedJob {
	out := []failedJob{}
	if !h.queueDurable || h.db == nil {
		return out
	}
	rows, err := h.db.QueryContext(ctx,
		`SELECT id, type, status, attempts, max_attempts, COALESCE(last_error, ''), updated_at
		   FROM jobs WHERE status IN ('failed', 'dead_letter')
		  ORDER BY updated_at DESC LIMIT 20`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var j failedJob
		if rows.Scan(&j.ID, &j.Type, &j.Status, &j.Attempts, &j.MaxTries, &j.LastError, &j.UpdatedAt) == nil {
			if len(j.LastError) > 300 {
				j.LastError = j.LastError[:300] + "…"
			}
			out = append(out, j)
		}
	}
	return out
}

// ------------------------------------------------------------ feature flags

type flagRow struct {
	Key            string `json:"key"`
	Enabled        bool   `json:"enabled"`
	RolloutPercent int    `json:"rollout_percent"`
	Platforms      string `json:"platforms"`
	MinVersion     string `json:"min_version"`
	UpdatedAt      string `json:"updated_at"`
	// Live is what this process is serving. The register is loaded at start,
	// so a saved change is pending until the instances restart.
	Live    bool `json:"live"`
	Pending bool `json:"pending_restart"`
}

func (h *Handler) flagRows(ctx context.Context) []flagRow {
	out := []flagRow{}
	rows, err := h.db.QueryContext(ctx,
		`SELECT key, enabled, rollout_percent, platforms, COALESCE(min_version, ''), updated_at
		   FROM feature_flags WHERE deleted_at IS NULL ORDER BY key`)
	if err != nil {
		return out
	}
	defer rows.Close()
	live := map[string]featureflags.Feature{}
	if s, ok := h.features.(*featureflags.DBStore); ok {
		live = s.All()
	}
	for rows.Next() {
		var f flagRow
		var enabled int
		if rows.Scan(&f.Key, &enabled, &f.RolloutPercent, &f.Platforms, &f.MinVersion, &f.UpdatedAt) != nil {
			continue
		}
		f.Enabled = enabled == 1
		on, _ := h.features.IsEnabled(ctx, f.Key)
		f.Live = on
		if l, ok := live[f.Key]; ok {
			f.Pending = l.Enabled != f.Enabled || l.RolloutPercent != f.RolloutPercent || l.Platforms != f.Platforms
		} else {
			f.Pending = f.Enabled
		}
		out = append(out, f)
	}
	return out
}

func (h *Handler) adminListFlags(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"flags": h.flagRows(r.Context()),
		"note":  "Flags are read when an instance starts. A saved change takes effect after the next restart or deploy.",
	})
}

// adminSetFlag saves a flag. Super admin only and audited: a flag can switch
// a whole feature on for every listener.
func (h *Handler) adminSetFlag(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.PathValue("key"))
	var req struct {
		Enabled        *bool  `json:"enabled"`
		RolloutPercent *int   `json:"rollout_percent"`
		Platforms      string `json:"platforms"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.Enabled == nil {
		httpx.WriteError(w, http.StatusBadRequest, "enabled is required")
		return
	}
	rollout := 0
	if *req.Enabled {
		rollout = 100
	}
	if req.RolloutPercent != nil {
		rollout = *req.RolloutPercent
	}
	if rollout < 0 || rollout > 100 {
		httpx.WriteError(w, http.StatusBadRequest, "rollout_percent must be between 0 and 100")
		return
	}
	enabled := 0
	if *req.Enabled {
		enabled = 1
	}
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := h.db.ExecContext(r.Context(),
		`UPDATE feature_flags SET enabled = ?, rollout_percent = ?, platforms = ?, updated_at = ?
		  WHERE key = ? AND deleted_at IS NULL`,
		enabled, rollout, strings.TrimSpace(req.Platforms), now, key)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "could not save the flag")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeCode(w, http.StatusNotFound, "NOT_FOUND", "no such flag")
		return
	}
	state := "off"
	if *req.Enabled {
		state = "on"
	}
	h.recordAudit(r, "feature_flag_set", "feature_flag", key, state+" rollout="+itoa64(int64(rollout)), "ok")
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"flags": h.flagRows(r.Context()),
		"note":  "Saved. Instances pick this up on their next restart or deploy.",
	})
}

// ------------------------------------------------------------------ routes

// lvlOpsRead is who can read DevOps state: auditors and analytics admins
// (system:read and system:metrics). Changing anything stays super admin.
const lvlOpsRead = "auditor,analytics_admin"

func (h *Handler) registerAdminConsoleRoutes(mux *http.ServeMux) {
	for _, pfx := range []string{"", "/v1"} {
		h.route(mux, "GET "+pfx+"/admin/me", AuthUser, "admin-ops", "Who is signed in, their admin roles, and why admin access would be refused", nil, h.adminMe)
		h.route(mux, "GET "+pfx+"/admin/ops/overview", lvlOpsRead, "admin-ops", "DevOps overview: build, dependencies, queue, recent errors, latency, rate limits, flags", nil, h.adminOpsOverview)
		h.route(mux, "GET "+pfx+"/admin/ops/flags", lvlOpsRead, "admin-ops", "Feature flags with the value each instance is serving", nil, h.adminListFlags)
		h.route(mux, "PUT "+pfx+"/admin/ops/flags/{key}", AuthAdmin, "admin-ops", "Save a feature flag (super admin, audited; applies on restart)", nil, h.adminSetFlag)
	}
}
