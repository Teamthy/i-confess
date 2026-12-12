package api

import (
	"net/http"
	"strings"

	"github.com/Teamthy/i-confess/internal/auth"
)

// Declared protection levels.
//
// These are the only values the `auth` argument of Handler.route accepts. The
// value is not documentation: it selects the middleware that is actually
// installed. Before this existed the two were separate arguments, so a route
// could claim "user" in the generated OpenAPI spec, in design/routes.json and
// in the IA contract test while being registered with no authentication at
// all. Eight routes were in exactly that state (see audit finding IC-004):
// POST /community/posts, POST /community/posts/{id}/react, POST /ai/parse and
// POST /analytics/batch, each with a /v1/ twin.
const (
	// AuthPublic requires no credential. Rate limiting still applies where the
	// route declares it.
	AuthPublic = "public"
	// AuthUser requires a valid access token whose session is still honoured.
	AuthUser = "user"
	// AuthAdmin requires the super-admin role.
	AuthAdmin = "admin"
)

// routeAuth returns the middleware that enforces a declared auth level.
//
// A nil return means "no protection", which is only ever correct for
// AuthPublic. Callers must not treat nil as an error: Handler.route installs
// the identity wrapper in that case.
//
// Wrappers are cached per level. There are ~290 registrations and a handful of
// distinct levels; building a fresh closure for each registration would be
// harmless but wasteful, and the cache also guarantees that every route
// declaring the same level shares one enforcement object.
func (h *Handler) routeAuth(level string) func(http.Handler) http.Handler {
	key := strings.ToLower(strings.TrimSpace(level))
	if key == "" || key == AuthPublic {
		return nil
	}

	h.authMWmu.Lock()
	defer h.authMWmu.Unlock()

	if h.authMW == nil {
		h.authMW = map[string]func(http.Handler) http.Handler{}
	}
	if mw, ok := h.authMW[key]; ok {
		return mw
	}

	// The session validator is the enforcement point for "the backend is the
	// ultimate authority": logout, suspension and demotion take effect on the
	// next request rather than when the token expires (PRD S3, S54).
	sv := sessionValidator{h: h}

	var mw func(http.Handler) http.Handler
	switch {
	case key == AuthUser:
		mw = auth.MiddlewareWithSessions(h.cfg.JWTSecret, sv)
	default:
		// Anything that is not "public" or "user" is a role list. "admin"
		// deliberately names no additional role, which admits super admins
		// only; RequireRoleWithSessions always admits RoleSuperAdmin.
		mw = auth.RequireLevel(h.cfg.JWTSecret, sv, levelRule(key))
	}

	h.authMW[key] = mw
	return mw
}

// levelPermissions is the custom-role half of the rulebook: for each role
// level, the permission that admits a custom role there (any one of the list;
// read for GET/HEAD, write for everything else).
//
// Built-in roles are still admitted by the names in the level, exactly as
// before. A custom role a super admin defines in the console is admitted where
// its permissions match this table, so "Moderation decisions" ticked on a
// custom role really does open the moderation queue, and nothing else.
//
// Rules the tests hold this table to (TestCustomRoleRulebook):
//   - every role level in the route table has an entry, so a new level cannot
//     ship without saying what a custom role needs (startup refuses it too);
//   - every built-in role a level names holds its read permission, so a custom
//     role with the same permissions as a built-in role can open at least the
//     pages that role reads;
//   - "admin" (super admin only) admits no custom role, ever.
var levelPermissions = map[string]struct{ read, write []auth.Permission }{
	"analytics_admin":         {anyOf(auth.PermSystemHealth), anyOf(auth.PermSystemHealth)},
	"auditor,analytics_admin": {anyOf(auth.PermSystemMetrics), anyOf(auth.PermSystemMetrics)},

	"audio_producer,voice_manager":                                   {anyOf(auth.PermAudioWrite), anyOf(auth.PermAudioWrite)},
	"audio_producer,voice_manager,content_admin":                     {anyOf(auth.PermAudioRead), anyOf(auth.PermAudioWrite)},
	"audio_producer,voice_manager,ml_engineer,auditor":               {anyOf(auth.PermVoiceRead), anyOf(auth.PermVoiceWrite)},
	"audio_producer,voice_manager,ml_engineer,auditor,content_admin": {anyOf(auth.PermAudioRead), anyOf(auth.PermAudioRead)},
	"auditor,voice_manager":                                          {anyOf(auth.PermVoiceRightsRead), anyOf(auth.PermVoiceRightsManage)},
	"voice_manager":                                                  {anyOf(auth.PermVoiceRightsManage), anyOf(auth.PermVoiceRightsManage)},
	"ml_engineer,voice_manager":                                      {anyOf(auth.PermVoiceTrain), anyOf(auth.PermVoiceTrain)},

	"bible_admin":                                    {anyOf(auth.PermBiblePublish), anyOf(auth.PermBiblePublish)},
	"bible_admin,content_admin":                      {anyOf(auth.PermBibleWrite), anyOf(auth.PermBibleWrite)},
	"content_admin,bible_admin":                      {anyOf(auth.PermBibleWrite), anyOf(auth.PermBibleWrite)},
	"bible_admin,content_admin,theological_reviewer": {anyOf(auth.PermBibleRead), anyOf(auth.PermBibleWrite)},
	"bible_admin,theological_reviewer":               {anyOf(auth.PermBibleReview), anyOf(auth.PermBibleReview)},
	"content_admin":                                  {anyOf(auth.PermContentPublish), anyOf(auth.PermContentPublish)},
	"content_admin,bible_admin,theological_reviewer": {anyOf(auth.PermContentRead), anyOf(auth.PermContentWrite, auth.PermContentReview)},

	"support_admin":                               {anyOf(auth.PermUserRead), anyOf(auth.PermUserWrite)},
	"support_admin,analytics_admin":               {anyOf(auth.PermBillingRead, auth.PermUserRead), anyOf(auth.PermBillingWrite)},
	"support_admin,analytics_admin,content_admin": {anyOf(auth.PermUserRead, auth.PermContentWrite), anyOf(auth.PermUserWrite)},
	"support_admin,moderator":                     {anyOf(auth.PermModerationDecide), anyOf(auth.PermModerationDecide)},
	"support_admin,moderator,content_admin":       {anyOf(auth.PermModerationRead), anyOf(auth.PermModerationDecide)},
}

func anyOf(perms ...auth.Permission) []auth.Permission { return perms }

// levelRule is the full rulebook entry for a declared level.
func levelRule(level string) auth.LevelRule {
	rule := auth.LevelRule{Roles: rolesFor(level)}
	if level == AuthAdmin {
		return rule
	}
	if perms, ok := levelPermissions[level]; ok {
		rule.Read, rule.Write = perms.read, perms.write
	}
	return rule
}

// rolesFor expands a declared level into the roles admitted besides
// super_admin. "admin" expands to nothing on purpose: the platform's ordinary
// administrative surface is super-admin only, and the narrower operational
// roles are named explicitly on the routes that need them
// ("voice_manager", "audio_producer,voice_manager").
func rolesFor(level string) []string {
	if level == AuthAdmin {
		return nil
	}
	parts := strings.Split(level, ",")
	roles := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" && p != auth.RoleSuperAdmin {
			roles = append(roles, p)
		}
	}
	return roles
}

// AuthLevels returns every distinct protection level in the route table,
// sorted. Used by the authorisation sweep so a level that appears nowhere is
// reported rather than silently untested.
func (h *Handler) AuthLevels() []string {
	routes := h.RouteTable()
	seen := map[string]bool{}
	var out []string
	for _, r := range routes {
		key := strings.ToLower(strings.TrimSpace(r.Auth))
		if key == "" {
			key = AuthPublic
		}
		if !seen[key] {
			seen[key] = true
			out = append(out, key)
		}
	}
	return out
}

// knownRole reports whether a role named in a route level is a built-in role.
// A typo ("voice_manger") would otherwise admit nobody but super admins and
// look like a deliberate restriction.
func knownRole(role string) bool {
	_, ok := auth.SystemRoles[role]
	return ok
}
