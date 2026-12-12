package api

import (
	"net/http"

	"github.com/Teamthy/i-confess/internal/storage"

	"github.com/Teamthy/i-confess/internal/auth"
	"github.com/Teamthy/i-confess/internal/ratelimit"
	"github.com/Teamthy/i-confess/internal/tracing"
)

// Routes builds the full HTTP handler with all routes registered.
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()

	// Every authenticated route validates the session server-side, so logout,
	// suspension and password changes take effect immediately rather than when
	// the token happens to expire (PRD S3, S54).
	sv := sessionValidator{h: h}
	authed := auth.MiddlewareWithSessions(h.cfg.JWTSecret, sv)
	// Admin routes pass no wrapper of their own: the declared level (the
	// third argument of h.route) is the policy and is what gets enforced, so
	// the route table, the OpenAPI spec and the authorization sweep tests all
	// describe exactly what runs. Handler.route refuses a role-level route
	// that also passes a wrapper. super_admin is admitted to every role level.

	// Authentication endpoints are the highest-value attack surface, so they
	// are throttled by client address before any database work happens (S20).
	perIP := func(rule ratelimit.Rule, name string) func(http.Handler) http.Handler {
		return ratelimit.MiddlewareFor(h.limiter, rule, name, clientIP)
	}
	loginLimit := perIP(ratelimit.LoginPerIP, "login")
	registerLimit := perIP(ratelimit.Registration, "register")
	emailLimit := perIP(ratelimit.EmailSend, "email")
	tokenLimit := perIP(ratelimit.TokenRedeem, "token")
	passwordCheckLimit := perIP(ratelimit.PasswordCheck, "password-check")

	// Health probes (PRD S85). Liveness and readiness are separate on purpose:
	// a liveness probe that fails on a database blip makes the orchestrator
	// restart a healthy process and turns an outage into a crash loop.
	h.route(mux, "GET /healthz", "public", "ops", "Liveness", nil, h.livez)
	h.route(mux, "GET /health/live", "public", "ops", "Liveness", nil, h.livez)
	h.route(mux, "GET /health/ready", "public", "ops", "Readiness with subsystem detail", nil, h.readyz)

	// Machine-readable API description, generated from the route table above.
	h.route(mux, "GET /metrics", "admin", "admin-ops", "Prometheus metrics", nil, h.promMetrics)
	h.route(mux, "GET /openapi.json", "public", "ops", "OpenAPI JSON specification", nil, h.serveOpenAPI)

	// This binary is the API. The public site, the signed-in app and the admin
	// console are the Next.js app in web/; the Go server used to embed older,
	// differently designed copies of both at "/" and "/admin/", and its "/"
	// catch-all answered every unknown GET with that HTML page instead of 404.
	mux.HandleFunc("GET /{$}", serviceInfo)
	mux.HandleFunc("GET /", notFoundJSON)

	// Placeholder/dev audio assets (generated locally; replaced by CDN in production).
	// Development audio origin. Previously this served the media directory
	// with an unguarded http.FileServer, which handed out every audio file to
	// anyone who could guess a path. It now enforces the same signature and
	// expiry rules as the production CDN (PRD S11).
	if h.mediaHandler != nil {
		mux.Handle("GET /media/", h.mediaHandler)
	}
	if h.mediaUploadMW != nil {
		mux.Handle("PUT "+storage.LocalUploadPrefix+"/", h.mediaUploadMW)
	}

	// The website's public forms, each rate-limited per address in its own
	// bucket; both answer the same way for known and unknown addresses.
	h.route(mux, "POST /newsletter", "public", "site", "Subscribe an address to the newsletter", perIP(ratelimit.PublicForm, "newsletter"), h.newsletterSubscribe)
	h.route(mux, "POST /newsletter/unsubscribe", "public", "site", "Unsubscribe from the newsletter with the token from its link", perIP(ratelimit.PublicForm, "newsletter-unsubscribe"), h.newsletterUnsubscribe)
	h.route(mux, "POST /contact", "public", "site", "Send a message to support", perIP(ratelimit.PublicForm, "contact"), h.contactMessage)

	// Public auth
	h.route(mux, "POST /auth/register", "public", "auth", "Create an account and send a verification email", registerLimit, h.register)
	h.route(mux, "POST /auth/login", "public", "auth", "Sign in; returns mfa_required when a second factor is enrolled", loginLimit, h.login)
	h.route(mux, "POST /auth/verify-email", "public", "auth", "Verify an email address with a one-time token", tokenLimit, h.verifyEmail)
	h.route(mux, "POST /auth/resend-verification", "public", "auth", "Resend the verification email", emailLimit, h.resendVerification)
	h.route(mux, "POST /auth/request-password-reset", "public", "auth", "Request a password reset link", emailLimit, h.requestPasswordReset)
	h.route(mux, "POST /auth/reset-password", "public", "auth", "Set a new password using a reset token", tokenLimit, h.resetPassword)
	h.route(mux, "POST /auth/password/strength", "public", "auth", "Score a candidate password for the strength meter", passwordCheckLimit, h.passwordStrength)

	// Public content (read-only, published only)
	h.route(mux, "GET /collections", "public", "content", "Published collections", nil, h.listCollections)
	h.route(mux, "GET /categories", "public", "content", "Published categories (cached SWR 5m)", nil, h.cachedListCategories)
	h.route(mux, "GET /categories/{id}/confessions", "public", "content", "Confessions in a category (cached SWR 2m)", nil, h.cachedCategoryConfessions)
	h.route(mux, "GET /confessions", "public", "content", "Library index: every published confession with its slug and text", nil, h.libraryIndex)
	h.route(mux, "GET /confessions/{id}", "public", "content", "One confession", nil, h.getConfession)
	h.route(mux, "GET /voices", "public", "content", "Available voices (cached SWR 5m)", nil, h.cachedListVoices)
	h.route(mux, "GET /site/catalogue", "public", "content", "Everything the website shows as content: categories, library, voices, plans, journal, FAQ, rails, featured sessions", nil, h.siteCatalogueHandler)
	h.route(mux, "GET /site/legal/{kind}", "public", "content", "The privacy policy or terms of service, as Markdown", nil, h.siteLegal)
	h.route(mux, "GET /sessions/options", "public", "sessions", "Session builder duration presets, strategies and limits", nil, h.sessionOptions)

	// Authenticated user routes
	// Every authenticated route validates the session server-side, so logout,
	// suspension and password changes take effect immediately rather than when
	// the token happens to expire (PRD S3, S54).
	h.route(mux, "GET /me", "user", "profile", "Account summary", authed, h.me)
	h.route(mux, "GET /home", "user", "home", "Home sections", authed, h.home)

	// Profile domain (PRD S51, S56). Separate resources rather than one giant
	// document, plus a bootstrap aggregate for cold start.
	h.route(mux, "GET /me/bootstrap", "user", "profile", "Everything needed to start the app", authed, h.bootstrap)
	h.route(mux, "GET /me/profile", "user", "profile", "Read profile", authed, h.getProfile)
	h.route(mux, "PATCH /me/profile", "user", "profile", "Update profile", authed, h.updateProfile)
	// Avatar upload is throttled: image processing is the most CPU-expensive
	// thing an authenticated user can trigger.
	h.route(mux, "POST /me/avatar", "user", "profile", "Upload an avatar; EXIF is stripped", func(n http.Handler) http.Handler { return registerLimit(authed(n)) }, h.uploadAvatar)
	h.route(mux, "DELETE /me/avatar", "user", "profile", "Remove the avatar", authed, h.deleteAvatar)
	h.route(mux, "GET /me/preferences", "user", "profile", "Read preferences", authed, h.getPreferences)
	h.route(mux, "PATCH /me/preferences", "user", "profile", "Update preferences", authed, h.updatePreferences)
	// User collections (PRD S53).
	h.route(mux, "GET /me/collections", "user", "library", "List collections", authed, h.listCollections2)
	h.route(mux, "POST /me/collections", "user", "library", "Create a collection (private by default)", authed, h.createCollection)
	h.route(mux, "GET /me/collections/{id}", "user", "library", "Read a collection", authed, h.getCollection)
	h.route(mux, "PATCH /me/collections/{id}", "user", "library", "Update a collection", authed, h.updateCollection)
	h.route(mux, "DELETE /me/collections/{id}", "user", "library", "Delete a collection", authed, h.deleteCollection)
	h.route(mux, "POST /me/collections/{id}/items", "user", "library", "Add a confession to a collection", authed, h.addCollectionItem)
	h.route(mux, "DELETE /me/collections/{id}/items/{confessionId}", "user", "library", "Remove an item", authed, h.removeCollectionItem)
	h.route(mux, "PATCH /me/collections/{id}/reorder", "user", "library", "Reorder items", authed, h.reorderCollection)

	// Devices and notifications (PRD S45, S46).
	h.route(mux, "POST /me/devices", "user", "devices", "Register a device and its push token", authed, h.registerDevice)
	h.route(mux, "GET /me/devices", "user", "devices", "List devices", authed, h.listDevices)
	h.route(mux, "DELETE /me/devices/{id}", "user", "devices", "Remove a device", authed, h.revokeDevice)
	h.route(mux, "GET /me/notifications", "user", "devices", "Notification preferences", authed, h.getNotificationPreferences)
	h.route(mux, "PATCH /me/notifications", "user", "devices", "Update notification preferences", authed, h.updateNotificationPreferences)

	// Account deletion (PRD S40, S50). Requesting is throttled and requires
	// re-authentication; cancelling deliberately is not, so a user racing to
	// save their account from an attacker is not slowed down.
	h.route(mux, "GET /me/deletion", "user", "account", "Preview what deletion removes and retains", authed, h.deletionPreview)
	h.route(mux, "POST /me/deletion", "user", "account", "Schedule account deletion", func(n http.Handler) http.Handler { return registerLimit(authed(n)) }, h.requestDeletion)
	h.route(mux, "DELETE /me/deletion", "user", "account", "Cancel a scheduled deletion", authed, h.cancelDeletion)

	// Offline downloads (PRD S28).
	h.route(mux, "GET /me/downloads", "user", "downloads", "List offline licences", authed, h.listDownloads)
	h.route(mux, "POST /me/downloads", "user", "downloads", "Take a confession offline (premium)", authed, h.createDownload)
	h.route(mux, "POST /me/downloads/{id}/refresh", "user", "downloads", "Renew an offline licence", authed, h.refreshDownload)
	h.route(mux, "DELETE /me/downloads/{id}", "user", "downloads", "Release an offline licence", authed, h.deleteDownload)

	// Data export (PRD S49).
	h.route(mux, "GET /me/export", "user", "account", "Download all personal data", authed, h.exportData)

	h.route(mux, "GET /me/interests", "user", "profile", "Interests, split into explicit and inferred", authed, h.getInterests)
	h.route(mux, "PUT /me/interests", "user", "profile", "Replace explicitly chosen interests", authed, h.putInterests)
	h.route(mux, "POST /auth/change-password", "user", "auth", "Change password and revoke other sessions", authed, h.changePassword)
	h.route(mux, "POST /auth/refresh", "user", "auth", "Rotate the session and issue a new access token", h.refreshAuthed(authed), h.refreshToken)
	h.route(mux, "POST /auth/logout", "user", "auth", "End this session", authed, h.logout)
	// Social sign-in (PRD S36, S37). Throttled like password login: an identity
	// token is a credential and the endpoint is equally attackable.
	h.route(mux, "POST /auth/social/{provider}", "public", "auth", "Exchange a provider identity token for a session", loginLimit, h.socialSignIn)

	// Linking requires an authenticated session, which is what proves the user
	// owns the account a new credential is being attached to (S38).
	h.route(mux, "GET /auth/identities", "user", "auth", "List linked sign-in providers", authed, h.listIdentities)
	h.route(mux, "POST /auth/identities/{provider}", "user", "auth", "Link a provider to this account", authed, h.linkIdentity)
	h.route(mux, "DELETE /auth/identities/{provider}", "user", "auth", "Unlink a provider", authed, h.unlinkIdentity)

	// Two-factor authentication (PRD S41, S81).
	h.route(mux, "GET /auth/mfa", "user", "mfa", "Two-factor status", authed, h.mfaStatus)
	h.route(mux, "POST /auth/mfa/begin", "user", "mfa", "Start enrolment; returns a server-generated secret", authed, h.beginMFAEnrolment)
	h.route(mux, "POST /auth/mfa/confirm", "user", "mfa", "Confirm enrolment and receive recovery codes", authed, h.confirmMFAEnrolment)
	h.route(mux, "POST /auth/mfa/disable", "user", "mfa", "Disable two-factor authentication", authed, h.disableMFA)
	h.route(mux, "POST /auth/mfa/recovery-codes", "user", "mfa", "Replace every recovery code with a new set (needs a current code)", authed, h.regenerateRecoveryCodes)
	h.route(mux, "DELETE /auth/mfa/trusted-devices", "user", "mfa", "Forget every trusted device; each asks for a code again", authed, h.forgetTrustedDevices)

	h.route(mux, "GET /auth/sessions", "user", "auth", "List live sign-ins", authed, h.listAuthSessions)
	h.route(mux, "DELETE /auth/sessions/{id}", "user", "auth", "Sign out one device", authed, h.revokeAuthSession)
	h.route(mux, "POST /auth/logout-all", "user", "auth", "End every session for this account", authed, h.logoutAll)
	h.route(mux, "POST /auth/consent", "user", "auth", "Record a consent decision", authed, h.recordConsent)
	h.route(mux, "POST /auth/security-events", "user", "auth", "Record a client-side security event", authed, h.securityEvent)

	h.route(mux, "POST /sessions", "user", "sessions", "Compose a session; audio URLs are signed", authed, h.createSession)
	h.route(mux, "GET /sessions/{id}", "user", "sessions", "Read a session with freshly signed audio", authed, h.getSession)
	h.route(mux, "PATCH /sessions/{id}", "user", "sessions", "Update session status", authed, h.updateSessionStatus)
	h.route(mux, "DELETE /sessions/{id}", "user", "sessions", "Remove a session from history", authed, h.deleteSession)
	idempotent := h.idempotencyMiddleware

	h.route(mux, "GET /sessions", "user", "sessions", "List sessions", authed, h.listMySessions)

	h.route(mux, "GET /schedules", "user", "schedules", "List schedules", authed, h.listSchedules)
	h.route(mux, "POST /schedules", "user", "schedules", "Create a schedule", authed, func(w http.ResponseWriter, r *http.Request) {
		idempotent(http.HandlerFunc(h.createSchedule)).ServeHTTP(w, r)
	})
	h.route(mux, "PATCH /schedules/{id}", "user", "schedules", "Update a schedule", authed, h.updateSchedule)
	h.route(mux, "DELETE /schedules/{id}", "user", "schedules", "Delete a schedule", authed, h.deleteSchedule)
	h.route(mux, "POST /schedules/{id}/start", "user", "schedules", "Trigger a schedule — builds a session", authed, func(w http.ResponseWriter, r *http.Request) {
		idempotent(http.HandlerFunc(h.triggerSchedule)).ServeHTTP(w, r)
	})
	h.route(mux, "POST /sessions/preview", "user", "sessions", "Preview a session (dry-run)", authed, h.previewSession)
	h.route(mux, "POST /templates", "user", "templates", "Create a template", authed, h.createTemplate)
	h.route(mux, "GET /templates", "user", "templates", "List templates", authed, h.listTemplates)
	h.route(mux, "GET /templates/{id}", "user", "templates", "Read a template", authed, h.getTemplate)
	h.route(mux, "GET /t/{token}", "public", "templates", "Resolve shareable template", nil, h.getTemplateByShareToken)

	h.route(mux, "POST /me/favorites", "user", "library", "Add a favourite", authed, h.addFavorite)
	h.route(mux, "DELETE /me/favorites", "user", "library", "Remove a favourite", authed, h.removeFavorite)
	h.route(mux, "GET /me/favorites", "user", "library", "List favourites", authed, h.listFavorites)

	h.route(mux, "GET /me/history", "user", "library", "Listening history", authed, h.history)
	h.route(mux, "POST /me/history", "user", "library", "Record playback", authed, h.recordPlayback)

	h.route(mux, "POST /me/confessions", "user", "library", "Create a personal confession", authed, h.createUserConfession)
	h.route(mux, "POST /me/confessions/{id}/submit", "user", "moderation", "Offer a personal confession for moderation review", authed, h.submitUserConfession)
	h.route(mux, "POST /reports", "user", "moderation", "Report a person, published confession, or community post", authed, h.createReport)
	// Blocking and appeals (PHASE 42). A block is a listener's own boundary; an
	// appeal is a listener's answer to a decision made about them.
	h.route(mux, "GET /me/blocks", "user", "moderation", "Accounts you have blocked", authed, h.listBlocks)
	h.route(mux, "POST /me/blocks", "user", "moderation", "Block an account", authed, h.createBlock)
	h.route(mux, "DELETE /me/blocks/{userId}", "user", "moderation", "Unblock an account", authed, h.deleteBlock)
	h.route(mux, "GET /me/appeals", "user", "moderation", "Your appeals and their outcomes", authed, h.listAppeals)
	h.route(mux, "POST /me/appeals", "user", "moderation", "Appeal a dismissed report or a rejected confession", authed, h.createAppeal)
	h.route(mux, "GET /recommendations", "user", "home", "Personalized recommendations", authed, h.recommendations)
	h.route(mux, "GET /me/confessions", "user", "library", "List personal confessions", authed, h.listUserConfessions)

	// Admin routes — now RBAC-aware: content routes admit content_admin, bible_admin, theological_reviewer, etc.
	// Super admin is admitted everywhere by RequireRoleWithSessions.
	h.route(mux, "GET /admin/stats", "analytics_admin", "admin-ops", "Platform totals", nil, h.adminStats)

	h.route(mux, "POST /admin/categories", "content_admin,bible_admin,theological_reviewer", "admin-content", "Create a category", nil, h.adminCreateCategory)
	h.route(mux, "GET /admin/categories", "content_admin,bible_admin,theological_reviewer", "admin-content", "List all categories including drafts", nil, h.adminListCategories)

	h.route(mux, "POST /admin/confessions", "content_admin,bible_admin,theological_reviewer", "admin-content", "Create a confession", nil, h.adminCreateConfession)
	h.route(mux, "GET /admin/confessions", "content_admin,bible_admin,theological_reviewer", "admin-content", "List all confessions including drafts", nil, h.adminListConfessions)
	h.route(mux, "GET /admin/confessions/{id}", "content_admin,bible_admin,theological_reviewer", "admin-content", "Read a confession with variants", nil, h.adminGetConfession)
	h.route(mux, "PATCH /admin/confessions/{id}", "content_admin,bible_admin,theological_reviewer", "admin-content", "Update or publish a confession", nil, h.adminUpdateConfessionStatus)
	h.route(mux, "POST /admin/confessions/{id}/qa", "content_admin", "admin-content", "Run Audio QA checklist (§75) before APPROVED", nil, h.adminQAConfession)

	h.route(mux, "GET /admin/moderation/queue", "support_admin,moderator,content_admin", "admin-content", "Moderation queue (UGC + editorial pending)", nil, h.adminListModerationQueue)
	h.route(mux, "POST /admin/moderation/user-confessions/{id}/review", "support_admin,moderator,content_admin", "admin-content", "Review a user confession (approved|rejected)", nil, h.adminReviewUserConfession)
	h.route(mux, "POST /admin/moderation/reports/{id}/decision", "support_admin,moderator,content_admin", "admin-content", "Close an open report (resolved|dismissed)", nil, h.adminDecideReport)
	h.route(mux, "POST /admin/moderation/appeals/{id}/decision", "support_admin,moderator", "admin-content", "Decide an appeal (upheld|overturned)", nil, h.adminDecideAppeal)

	h.route(mux, "POST /admin/voices", "audio_producer,voice_manager", "admin-voice", "Create a voice", nil, h.adminCreateVoice)
	h.route(mux, "GET /admin/voices", "audio_producer,voice_manager", "admin-voice", "List voices", nil, h.adminListVoices)

	h.route(mux, "POST /admin/audio", "audio_producer,voice_manager", "admin-audio", "Attach an audio asset to a confession", nil, h.adminUpsertAudio)

	h.route(mux, "POST /admin/users/role", "admin", "admin-users", "Grant an admin role (legacy)", nil, h.adminSetUserRole)
	h.route(mux, "DELETE /admin/users/role", "admin", "admin-users", "Revoke an admin role (legacy)", nil, h.adminRemoveUserRole)
	h.route(mux, "GET /admin/users/admins", "support_admin", "admin-users", "List admin accounts", nil, h.adminListAdmins)
	h.route(mux, "POST /admin/users/status", "support_admin", "admin-users", "Suspend or restore an account", nil, h.adminSetUserStatus)
	h.route(mux, "POST /admin/users/subscription", "admin", "admin-users", "Set a subscription plan", nil, h.adminSetSubscription)

	// Enhanced user management — reads allow support_admin, writes super_admin only except status
	h.route(mux, "GET /admin/users", "support_admin", "admin-users", "List users with roles (super + support)", nil, h.adminListUsers)
	h.route(mux, "GET /admin/users/{id}", "support_admin", "admin-users", "Get user detail with roles and permissions", nil, h.adminGetUserDetail)
	h.route(mux, "GET /admin/users/{id}/roles", "support_admin", "admin-users", "Get user roles and permissions", nil, h.adminGetUserRoles)
	h.route(mux, "POST /admin/users/{id}/roles", "admin", "admin-users", "Assign a role to a user (super only)", nil, h.adminAssignUserRole)
	h.route(mux, "DELETE /admin/users/{id}/roles", "admin", "admin-users", "Remove a role from a user (super only)", nil, h.adminRemoveUserRoleAssignment)
	h.route(mux, "GET /admin/users/{id}/sessions", "support_admin", "admin-users", "List user sessions", nil, h.adminListUserSessions)
	h.route(mux, "POST /admin/users/{id}/sessions/revoke", "support_admin", "admin-users", "Revoke all user sessions", nil, h.adminRevokeUserSessions)
	h.route(mux, "POST /admin/users/{id}/mfa/reset", "admin", "admin-users", "Reset a user's two-factor (super admin only, reason required, audited)", nil, h.adminResetMFA)
	h.route(mux, "POST /admin/users/{id}/impersonate", "admin", "admin-users", "Impersonate a user for support (super admin only, audited)", nil, h.adminImpersonateUser)

	// RBAC management - super admin only (admin wrapper admits super_admin only)
	h.route(mux, "GET /admin/rbac/roles", "admin", "admin-rbac", "List all roles with permissions", nil, h.adminListRoles)
	h.route(mux, "GET /admin/rbac/roles/{name}", "admin", "admin-rbac", "Get role by name", nil, h.adminGetRole)
	h.route(mux, "POST /admin/rbac/roles", "admin", "admin-rbac", "Create custom role", nil, h.adminCreateRole)
	h.route(mux, "PUT /admin/rbac/roles/{name}", "admin", "admin-rbac", "Update custom role", nil, h.adminUpdateRole)
	h.route(mux, "DELETE /admin/rbac/roles/{name}", "admin", "admin-rbac", "Delete custom role", nil, h.adminDeleteRole)
	h.route(mux, "GET /admin/rbac/permissions", "admin", "admin-rbac", "List all permissions grouped by category", nil, h.adminListPermissions)

	// System & security for super admin
	h.route(mux, "GET /admin/system/health", "analytics_admin", "admin-ops", "System health and inventory", nil, h.adminSystemHealth)
	h.route(mux, "GET /admin/security/overview", "analytics_admin", "admin-ops", "Security overview and recent events", nil, h.adminSecurityOverview)
	h.route(mux, "GET /admin/audit/export", "analytics_admin", "admin-ops", "Export audit logs", nil, h.adminAuditExport)

	// Bible platform (first reader/API slice). Reads are served only by the
	// normalized BibleProvider boundary; client apps never call a source provider.
	// Scripture text, audio, plans and search need a signed-in session (the
	// reader is a member surface, Dec 2026 owner decision). Only catalogue and
	// licensing metadata (structure, languages, translations) stay public.
	bibleSearchLimit := perIP(ratelimit.BibleSearch, "bible-search")
	h.route(mux, "GET /v1/bible/structure", "public", "bible", "Canonical Bible structure: testaments, sections, books, chapters and reference verse counts", nil, h.bibleStructure)
	h.route(mux, "GET /v1/bible/languages", "public", "bible", "Available Bible languages", nil, h.bibleLanguages)
	h.route(mux, "GET /v1/bible/registry", "public", "bible", "Every reviewed Bible edition with its source file, digest and licence", nil, h.bibleRegistry)
	h.route(mux, "GET /v1/bible/translations", "public", "bible", "Approved Bible translations with provenance and rights", nil, h.bibleTranslations)
	h.route(mux, "GET /v1/bible/translations/{id}", "public", "bible", "One translation and its licensing metadata", nil, h.bibleTranslation)
	h.route(mux, "GET /v1/bible/books", "user", "bible", "Books available in a translation", nil, h.bibleBooks)
	h.route(mux, "GET /v1/bible/books/{id}", "user", "bible", "Book metadata in a translation", nil, h.bibleBook)
	h.route(mux, "GET /v1/bible/books/{id}/chapters", "user", "bible", "Chapters available in a translation book", nil, h.bibleBookChapters)
	h.route(mux, "GET /v1/bible/passage", "user", "bible", "Read a normalized Bible passage", nil, h.biblePassage)
	h.route(mux, "GET /v1/bible/search", "user", "bible", "Search scripture or resolve a Bible reference", func(next http.Handler) http.Handler { return authed(bibleSearchLimit(next)) }, h.bibleSearch)
	h.route(mux, "GET /v1/bible/cross-references", "user", "bible", "Cross references for a canonical passage", nil, h.bibleCrossReferences)
	h.route(mux, "GET /v1/bible/topics", "user", "bible", "Bible topics drawn from the reviewed confession corpus", nil, h.bibleTopics)
	h.route(mux, "GET /v1/bible/topics/{slug}", "user", "bible", "One Bible topic and the passages it stands on", nil, h.bibleTopic)
	h.route(mux, "GET /v1/bible/random", "user", "bible", "A random passage from the reviewed corpus", nil, h.bibleRandom)
	h.route(mux, "GET /v1/bible/compare", "user", "bible", "Compare a canonical passage across licensed translations", nil, h.bibleCompare)
	h.route(mux, "GET /v1/bible/verse-of-day", "user", "bible", "Get the reviewed verse of the day", nil, h.bibleVerseOfDay)
	h.route(mux, "GET /v1/bible/plans", "user", "bible", "List curated Bible reading plans", nil, h.biblePlans)
	h.route(mux, "GET /v1/bible/plans/{slug}", "user", "bible", "Read a curated Bible reading plan", nil, h.biblePlan)
	h.route(mux, "GET /v1/bible/audio", "user", "bible-audio", "Get a signed, rights-gated Bible audio URL", nil, h.bibleAudio)
	h.route(mux, "GET /v1/bible/{translation}/{book}/{chapter}", "user", "bible", "Read a Bible chapter", nil, h.bibleChapter)
	h.route(mux, "GET /v1/bible/{translation}/{book}/{chapter}/{verse}", "user", "bible", "Read a Bible verse", nil, h.bibleVerse)
	// Compatibility aliases are kept in parity with the unversioned mobile
	// client contract; browser /api/v1/* is reverse-proxied to the v1 routes.

	// Bible rights, catalog and operations administration. Discovery metadata is
	// separated from approved application content; every permission decision is audited.
	h.route(mux, "GET /admin/bible/overview", "content_admin,bible_admin", "admin-bible", "Bible catalog and operations overview", nil, h.adminBibleOverview)
	h.route(mux, "GET /admin/bible/health", "content_admin,bible_admin", "admin-bible", "Bible database and provider health", nil, h.adminBibleHealth)
	h.route(mux, "GET /admin/bible/catalog", "content_admin,bible_admin", "admin-bible", "Discover HelloAO translations for review", nil, h.adminBibleCatalog)
	h.route(mux, "POST /admin/bible/catalog/sync", "bible_admin", "admin-bible", "Synchronize HelloAO catalog metadata without granting rights", nil, h.adminSyncBibleCatalog)
	h.route(mux, "POST /admin/bible/translations/{id}/rights", "bible_admin", "admin-bible", "Review independent Bible translation rights", nil, h.adminReviewBibleRights)
	h.route(mux, "GET /admin/bible/metrics", "bible_admin,content_admin", "admin-bible", "Sanitized Bible operation metrics without private study payloads", nil, h.adminBibleMetrics)
	h.route(mux, "GET /admin/bible/plans", "bible_admin,content_admin,theological_reviewer", "admin-bible", "List Bible plans across editorial statuses", nil, h.adminListBiblePlans)
	h.route(mux, "GET /admin/bible/plans/{id}", "bible_admin,content_admin,theological_reviewer", "admin-bible", "Load a Bible plan and its unpublished day references", nil, h.adminGetBiblePlan)
	h.route(mux, "POST /admin/bible/plans", "bible_admin,content_admin", "admin-bible", "Create a draft Bible reading plan", nil, h.adminCreateBiblePlan)
	h.route(mux, "PATCH /admin/bible/plans/{id}", "bible_admin", "admin-bible", "Review or publish a Bible reading plan", nil, h.adminUpdateBiblePlan)
	h.route(mux, "PUT /admin/bible/plans/{id}/days/{day}", "bible_admin,content_admin", "admin-bible", "Edit an unpublished Bible plan day", nil, h.adminAddBiblePlanDay)
	h.route(mux, "GET /admin/bible/verse-of-day", "bible_admin,content_admin,theological_reviewer", "admin-bible", "List reviewed Bible verses of the day", nil, h.adminListBibleVerseOfDay)
	h.route(mux, "PUT /admin/bible/verse-of-day/{day}", "bible_admin", "admin-bible", "Review a verse-of-day reference", nil, h.adminSetBibleVerseOfDay)
	h.route(mux, "GET /admin/bible/cross-references", "bible_admin,content_admin,theological_reviewer", "admin-bible", "List proposed and reviewed cross-references", nil, h.adminListBibleCrossReferences)
	h.route(mux, "POST /admin/bible/cross-references", "bible_admin,content_admin,theological_reviewer", "admin-bible", "Propose a cross-reference for review", nil, h.adminCreateBibleCrossReference)
	h.route(mux, "PATCH /admin/bible/cross-references/{id}", "bible_admin,theological_reviewer", "admin-bible", "Approve or withdraw a cross-reference", nil, h.adminReviewBibleCrossReference)
	h.route(mux, "GET /admin/bible/audio", "bible_admin", "admin-bible", "List Bible audio rights-review assets", nil, h.adminBibleAudioList)
	h.route(mux, "POST /admin/bible/audio", "bible_admin", "admin-bible", "Register a checksum-verified Bible audio manifest", nil, h.adminRegisterBibleAudio)
	h.route(mux, "POST /admin/bible/audio/{id}/review", "bible_admin", "admin-bible", "Approve or withdraw rights-cleared Bible audio", nil, h.adminReviewBibleAudio)

	// Private Bible study data is always scoped to the authenticated account.
	h.route(mux, "GET /v1/me/bible/collections", "user", "bible", "List private Bible collections and canonical references", authed, h.listMyBibleCollections)
	h.route(mux, "POST /v1/me/bible/collections", "user", "bible", "Create a private Bible collection", authed, h.createMyBibleCollection)
	h.route(mux, "PATCH /v1/me/bible/collections/{id}", "user", "bible", "Rename or edit a private Bible collection", authed, h.patchMyBibleCollection)
	h.route(mux, "DELETE /v1/me/bible/collections/{id}", "user", "bible", "Delete a private Bible collection", authed, h.deleteMyBibleCollection)
	h.route(mux, "POST /v1/me/bible/collections/{id}/items", "user", "bible", "Add a canonical Bible reference to a collection", authed, h.addMyBibleCollectionItem)
	h.route(mux, "DELETE /v1/me/bible/collections/{id}/items/{itemID}", "user", "bible", "Remove a Bible reference from a collection", authed, h.deleteMyBibleCollectionItem)
	h.route(mux, "GET /v1/me/bible/bookmarks", "user", "bible", "List private Bible bookmarks", authed, h.listMyBibleBookmarks)
	h.route(mux, "POST /v1/me/bible/bookmarks", "user", "bible", "Create or update a private Bible bookmark", authed, h.saveMyBibleBookmark)
	h.route(mux, "DELETE /v1/me/bible/bookmarks/{id}", "user", "bible", "Delete a private Bible bookmark", authed, h.deleteMyBibleBookmark)
	h.route(mux, "GET /v1/me/bible/highlights", "user", "bible", "List private Bible highlights", authed, h.listMyBibleHighlights)
	h.route(mux, "POST /v1/me/bible/highlights", "user", "bible", "Create or update a private Bible highlight", authed, h.saveMyBibleHighlight)
	h.route(mux, "DELETE /v1/me/bible/highlights/{id}", "user", "bible", "Delete a private Bible highlight", authed, h.deleteMyBibleHighlight)
	h.route(mux, "GET /v1/me/bible/notes", "user", "bible", "List private Bible notes", authed, h.listMyBibleNotes)
	h.route(mux, "POST /v1/me/bible/notes", "user", "bible", "Create a private Bible note", authed, h.createMyBibleNote)
	h.route(mux, "PATCH /v1/me/bible/notes/{id}", "user", "bible", "Update a private Bible note with row-version conflict protection", authed, h.patchMyBibleNote)
	h.route(mux, "DELETE /v1/me/bible/notes/{id}", "user", "bible", "Delete a private Bible note", authed, h.deleteMyBibleNote)
	h.route(mux, "GET /v1/me/bible/preferences", "user", "bible", "Read private Bible preferences", authed, h.getBiblePreferences)
	h.route(mux, "PUT /v1/me/bible/preferences", "user", "bible", "Save private Bible preferences", authed, h.putBiblePreferences)
	h.route(mux, "GET /v1/me/bible/history", "user", "bible", "Read private Bible history", authed, h.getBibleHistory)
	h.route(mux, "POST /v1/me/bible/history", "user", "bible", "Save private Bible reading position", authed, h.recordBibleHistory)
	h.route(mux, "GET /v1/me/bible/progress", "user", "bible", "Read private Bible reading progress", authed, h.getBibleProgress)
	h.route(mux, "POST /v1/me/bible/progress", "user", "bible", "Mark a Bible chapter complete", authed, h.completeBibleChapter)
	h.route(mux, "POST /v1/me/bible/sync", "user", "bible", "Synchronize private Bible study data", authed, h.syncBibleData)
	h.route(mux, "GET /v1/me/bible/offline", "user", "bible", "List personal Bible offline licenses", authed, h.listBibleOfflineLicenses)
	h.route(mux, "POST /v1/me/bible/offline", "user", "bible", "Build and license an offline Bible book package", authed, h.requestOfflineBiblePackage)
	h.route(mux, "DELETE /v1/me/bible/offline/{id}", "user", "bible", "Revoke a personal offline license", authed, h.revokeBibleOfflineLicense)
	h.route(mux, "GET /v1/me/bible/plans", "user", "bible", "List personal reading plan enrollments", authed, h.myBiblePlans)
	h.route(mux, "POST /v1/me/bible/plans/{id}/enroll", "user", "bible", "Enroll in a curated Bible reading plan", authed, h.enrollBiblePlan)
	h.route(mux, "POST /v1/me/bible/plans/{id}/days/{day}", "user", "bible", "Complete a reading-plan day", authed, h.completeBiblePlanDay)

	// Operational surfaces. Admin-only: failure counts reveal whether an attack
	// is landing, which is what an attacker most wants to know (S83).
	h.route(mux, "GET /admin/metrics", "auditor,analytics_admin", "admin-ops", "Security event counters", nil, h.metricsHandler)
	h.route(mux, "GET /admin/audit", "auditor,analytics_admin", "admin-ops", "Recent privileged actions", nil, h.adminAuditTrail)

	// Voice rights and synthesis (PRD S13, S14, S61).
	//
	// Restricted to the voice manager rather than any admin: a mistake here can
	// mean synthesizing a person's voice without permission. SUPER_ADMIN is
	// admitted by RoleBasedMiddleware.
	h.route(mux, "GET /admin/voices/{id}/rights", "voice_manager", "admin-voice", "Rights record with a live evaluation", nil, h.adminGetVoiceRights)
	h.route(mux, "PUT /admin/voices/{id}/rights", "voice_manager", "admin-voice", "Set rights; AI grants require an attestation", nil, h.adminUpsertVoiceRights)
	h.route(mux, "POST /admin/voices/{id}/rights/revoke", "voice_manager", "admin-voice", "Revoke every use of a voice", nil, h.adminRevokeVoiceRights)

	// Generation is an audio-team operation but consumes voice rights, so both
	// roles may run it.
	// Immediate erasure is SUPER_ADMIN only: RequireRoleWithSessions admits
	// super admins everywhere, and naming no other role keeps it to them.
	h.route(mux, "POST /admin/users/{id}/erase", "admin", "admin-users", "Immediate account erasure (super-admin only)", nil, h.adminEraseUser)

	h.route(mux, "POST /admin/audio/generate", "audio_producer,voice_manager", "admin-audio", "Generate audio; refused 451 when voice rights disallow it", nil, h.adminGenerateAudio)

	// Generation requests and their outcomes. These are what make a generation
	// observable: until now a render was a synchronous call with no record, so
	// there was nothing to poll and nothing to retry.
	h.route(mux, "GET /admin/queue", "analytics_admin", "admin-queue", "Background queue: counts by status and the job types this server runs", nil, h.adminQueueStats)
	h.route(mux, "POST /admin/queue/requeue", "admin", "admin-queue", "Release dead-lettered jobs back into the queue", nil, h.adminQueueRequeue)
	h.route(mux, "GET /admin/audio/jobs", "audio_producer,voice_manager", "admin-audio", "List generation requests, newest first", nil, h.adminListAudioJobs)
	h.route(mux, "GET /admin/audio/jobs/{id}", "audio_producer,voice_manager", "admin-audio", "One generation request with its outcome", nil, h.adminGetAudioJob)

	// Asset QA. Generated audio enters 'processing'; nothing could previously
	// move it out, because the codebase had no UPDATE audio_assets at all.
	// Approving is what makes a render servable, and rejecting records who
	// decided and why.
	h.route(mux, "POST /admin/audio/{id}/qa/approve", "audio_producer,voice_manager", "admin-audio", "Approve a render for listeners", nil, h.adminApproveAudio)
	h.route(mux, "POST /admin/audio/{id}/qa/reject", "audio_producer,voice_manager", "admin-audio", "Reject a render; a note is required", nil, h.adminRejectAudio)
	h.route(mux, "POST /admin/audio/{id}/publish", "audio_producer,voice_manager", "admin-audio", "Surface an approved render in discovery", nil, h.adminPublishAudio)
	h.route(mux, "POST /admin/audio/{id}/archive", "audio_producer,voice_manager", "admin-audio", "Withdraw a render, including from existing sessions", nil, h.adminArchiveAudio)

	// Audio generation service endpoints (Phase 1).
	// These provide the new async generation pipeline with job management.
	h.route(mux, "POST /admin/audio/generate/job", "audio_producer,voice_manager", "admin-audio", "Queue a new audio generation job", nil, h.adminCreateAudioGeneration)
	h.route(mux, "GET /admin/audio/generate/job/{id}", "audio_producer,voice_manager", "admin-audio", "Get status of a generation job", nil, h.adminGetAudioGeneration)
	h.route(mux, "GET /admin/audio/generate/jobs", "audio_producer,voice_manager", "admin-audio", "List all generation jobs", nil, h.adminListAudioGenerations)
	h.route(mux, "POST /admin/audio/generate/job/{id}/retry", "audio_producer,voice_manager", "admin-audio", "Retry a failed generation job", nil, h.adminRetryAudioGeneration)
	h.route(mux, "POST /admin/audio/generate/job/{id}/cancel", "audio_producer,voice_manager", "admin-audio", "Cancel a pending generation job", nil, h.adminCancelAudioGeneration)
	h.route(mux, "GET /admin/audio/generate/stats", "audio_producer,voice_manager", "admin-audio", "Get generation statistics", nil, h.adminGetAudioGenerationStats)
	h.route(mux, "POST /admin/audio/generate/batch", "audio_producer,voice_manager", "admin-audio", "Queue generation for each confession; already-rendered items are reused; 422 when the batch would exceed the GPU budget; 503 when no durable queue is configured", nil, h.adminTriggerBatchGeneration)
	h.route(mux, "GET /admin/audio/providers", "audio_producer,voice_manager", "admin-audio", "List available TTS providers", nil, h.adminGetAudioGenerationProviders)

	// ─────────────────────────────────────────────────────────────────
	// Routes that existed only under /v1/. The comment below promises every
	// API route is served under both prefixes; these had drifted, so a client
	// using the documented unprefixed paths got a 404 on the entire playback
	// surface. TestRouteParityBetweenPrefixes keeps the two sets aligned.
	h.route(mux, "POST /sessions/{id}/start", "user", "sessions", "Start a session (DRAFT→ACTIVE)", authed, func(w http.ResponseWriter, r *http.Request) {
		idempotent(http.HandlerFunc(h.startSession)).ServeHTTP(w, r)
	})
	h.route(mux, "POST /sessions/{id}/pause", "user", "sessions", "Pause a session", authed, h.pauseSession)
	h.route(mux, "POST /sessions/{id}/resume", "user", "sessions", "Resume a paused session", authed, h.resumeSession)
	h.route(mux, "POST /sessions/{id}/interrupt", "user", "sessions", "Interrupt a session", authed, h.interruptSession)
	h.route(mux, "POST /sessions/{id}/complete", "user", "sessions", "Complete a session", authed, func(w http.ResponseWriter, r *http.Request) {
		idempotent(http.HandlerFunc(h.completeSession)).ServeHTTP(w, r)
	})
	h.route(mux, "GET /sessions/{id}/queue", "user", "sessions", "Queue for a session", authed, h.getSessionQueue)
	h.route(mux, "POST /sessions/{id}/progress", "user", "sessions", "Sync playback progress", authed, func(w http.ResponseWriter, r *http.Request) {
		idempotent(http.HandlerFunc(h.syncProgress)).ServeHTTP(w, r)
	})
	h.route(mux, "POST /sessions/{id}/skip", "user", "sessions", "Skip queue item", authed, h.skipSessionItem)
	h.route(mux, "PATCH /templates/{id}", "user", "templates", "Update a template", authed, h.updateTemplate)
	h.route(mux, "DELETE /templates/{id}", "user", "templates", "Delete a template", authed, h.deleteTemplate)
	h.route(mux, "POST /templates/{id}/start", "user", "templates", "Start a template — builds a session", authed, func(w http.ResponseWriter, r *http.Request) {
		idempotent(http.HandlerFunc(h.startTemplate)).ServeHTTP(w, r)
	})
	h.route(mux, "GET /subscription", "user", "subscription", "Current plan and entitlements", authed, h.getSubscription)
	h.route(mux, "GET /entitlements", "user", "subscription", "Entitlement flags", authed, h.getEntitlements)
	h.route(mux, "GET /subscriptions/trial", "user", "subscription", "Trial journey (Day1..Day7)", authed, h.getTrial)
	h.route(mux, "POST /subscriptions/trial", "user", "subscription", "Start the one-time Premium trial", authed, func(w http.ResponseWriter, r *http.Request) {
		idempotent(http.HandlerFunc(h.startTrial)).ServeHTTP(w, r)
	})
	h.route(mux, "GET /subscriptions/trial/status", "user", "subscription", "Current trial lifecycle state", authed, h.getTrialStatus)
	h.route(mux, "GET /subscriptions/trial/engagement", "user", "subscription", "Measured trial journey: completed days and funnel", authed, h.getTrialEngagement)
	h.route(mux, "POST /subscriptions/trial/today", "user", "subscription", "Build today's trial-journey session(s); idempotent per day", authed, h.startTrialToday)
	h.route(mux, "POST /subscriptions/trial/convert", "user", "subscription", "Finish the trial before store verification", authed, func(w http.ResponseWriter, r *http.Request) {
		idempotent(http.HandlerFunc(h.convertTrial)).ServeHTTP(w, r)
	})
	h.route(mux, "POST /subscriptions/verify", "user", "subscription", "Verify store receipt (server-side, billing.Verifier)", authed, func(w http.ResponseWriter, r *http.Request) {
		idempotent(http.HandlerFunc(h.verifySubscriptionV2)).ServeHTTP(w, r)
	})
	// Store notification webhooks (IC-003, PR B). Public by construction:
	// the caller is a store, not a user, and the authentication is the
	// signature on the payload - Apple's certificate chain, and Google's OIDC
	// token plus a signed API call. Neither endpoint reads anything from the
	// request that a client could assert.
	h.route(mux, "POST /subscriptions/webhooks/apple", "public", "subscription",
		"App Store Server Notifications V2 (JWS verified against the pinned Apple root)", nil, h.appleStoreWebhook)
	h.route(mux, "POST /subscriptions/webhooks/google", "public", "subscription",
		"Play real-time developer notification via Pub/Sub push (OIDC verified)", nil, h.googleStoreWebhook)
	h.route(mux, "GET /me/journal", "user", "study", "List your private journal entries", authed, h.listJournal)
	h.route(mux, "POST /me/journal", "user", "study", "Add a private journal entry", authed, h.createJournal)
	h.route(mux, "PATCH /me/journal/{id}", "user", "study", "Edit a journal entry (row_version conflict protected)", authed, h.updateJournal)
	h.route(mux, "DELETE /me/journal/{id}", "user", "study", "Delete a journal entry", authed, h.deleteJournal)
	h.route(mux, "GET /me/memory", "user", "study", "List verses in Scripture-memory practice", authed, h.listMemory)
	h.route(mux, "POST /me/memory", "user", "study", "Put a verse into memory practice", authed, h.addMemory)
	h.route(mux, "POST /me/memory/{id}/review", "user", "study", "Record one recall; the server schedules the next", authed, h.gradeMemory)
	h.route(mux, "DELETE /me/memory/{id}", "user", "study", "Take a verse out of practice", authed, h.deleteMemory)
	h.route(mux, "GET /me/community/posts", "user", "community", "List your own community posts in every status", authed, h.myCommunityPosts)
	h.route(mux, "POST /community/posts", "user", "community", "Create community post (moderated, never auto-publish)", authed, h.createCommunityPost)
	h.route(mux, "GET /community/feed", "public", "community", "Approved community feed", nil, h.feedCommunity)
	h.route(mux, "GET /community/confessions", "public", "community", "Published user confessions (public UGC reader, anonymous)", nil, h.feedUserConfessions)
	h.route(mux, "POST /community/posts/{id}/react", "user", "community", "React amen/heart/pray", authed, h.reactCommunity)
	h.route(mux, "POST /community/posts/{id}/block-author", "user", "community", "Block an anonymous community post author", authed, h.blockCommunityAuthor)
	h.route(mux, "POST /ai/parse", "user", "ai", "AI NLU → categories/duration (never invents theology)", authed, h.aiParse)
	h.route(mux, "POST /analytics/batch", "user", "analytics", "Batch analytics events (no PII)", authed, h.analyticsBatch)
	h.route(mux, "GET /search", "public", "content", "Search confessions, categories, voices, Scripture", registerLimit, h.searchAll)
	h.route(mux, "GET /admin/plans", "analytics_admin", "admin-content", "List pricing plans (admin-editable)", nil, h.adminListPlans)
	// Subscription engine: web checkout (Paystack), manage, and the admin
	// subscribers console. Both prefixes are registered from one list so they
	// cannot drift.
	// Subscriber reads: support answers "why am I not premium?", analytics
	// reports on revenue; both match the console's nav roles.
	for _, p := range []string{"", "/v1"} {
		h.route(mux, "POST "+p+"/subscriptions/checkout", "user", "subscription", "Start a web (Paystack) subscription checkout", authed, h.startCheckout)
		h.route(mux, "POST "+p+"/subscriptions/checkout/{reference}/confirm", "user", "subscription", "Confirm a web checkout with Paystack; idempotent", authed, h.confirmCheckout)
		h.route(mux, "GET "+p+"/subscription/manage", "user", "subscription", "Where to manage billing (store page or Paystack link)", authed, h.manageSubscription)
		h.route(mux, "POST "+p+"/subscriptions/webhooks/paystack", "public", "subscription",
			"Paystack webhook (HMAC-SHA512 signed; idempotent and ordered)", nil, h.paystackWebhook)
		h.route(mux, "GET "+p+"/admin/subscriptions", "support_admin,analytics_admin", "admin-billing", "List subscribers with filters", nil, h.adminListSubscribers)
		h.route(mux, "GET "+p+"/admin/subscriptions/summary", "support_admin,analytics_admin", "admin-billing", "Subscriber counts, revenue estimate and payment setup", nil, h.adminSubscriptionSummary)
		h.route(mux, "GET "+p+"/admin/subscriptions/webhooks", "support_admin,analytics_admin", "admin-billing", "Recent store and Paystack notifications", nil, h.adminSubscriptionWebhooks)
		h.route(mux, "GET "+p+"/admin/subscriptions/{userID}", "support_admin,analytics_admin", "admin-billing", "One subscriber: record, notifications, checkouts", nil, h.adminGetSubscriber)
		h.route(mux, "POST "+p+"/admin/subscriptions/{userID}/grant", "admin", "admin-billing", "Complimentary premium grant (audited)", nil, h.adminGrantSubscription)
		h.route(mux, "POST "+p+"/admin/subscriptions/{userID}/revoke", "admin", "admin-billing", "Revoke a complimentary grant (audited)", nil, h.adminRevokeSubscription)
		h.route(mux, "DELETE "+p+"/admin/plans/{id}", "admin", "admin-content", "Archive a pricing plan", nil, h.adminArchivePlan)
	}

	h.route(mux, "PUT /admin/plans", "admin", "admin-content", "Create or update a pricing plan", nil, h.adminUpsertPlan)
	// Consistency engine: practice streaks, ranks, rewards, leaderboards.
	// Reads in the console are open to support, analytics and content admins;
	// support can clear flags, hide abusers and mark gifts sent; only super
	// admins change the ladder or the rules. Every write is audited.
	for _, p := range []string{"", "/v1"} {
		h.route(mux, "GET "+p+"/consistency/ladder", "public", "consistency", "The rank ladder: thresholds, rewards and the practice rules", nil, h.getLadder)
		h.route(mux, "GET "+p+"/consistency/leaderboard", "user", "consistency", "Opt-in leaderboard by streak, days or points, overall or per category", authed, h.getLeaderboard)
		h.route(mux, "GET "+p+"/me/consistency", "user", "consistency", "My streak, rank, progress, calendar, points, freezes and rewards", authed, h.getMyConsistency)
		h.route(mux, "PUT "+p+"/me/consistency/leaderboard", "user", "consistency", "Opt in or out of leaderboards and set my alias", authed, h.putMyLeaderboard)
		h.route(mux, "GET "+p+"/admin/consistency", "support_admin,analytics_admin,content_admin", "admin-consistency", "Consistency engine summary, rules and ladder", nil, h.adminGetConsistency)
		h.route(mux, "PUT "+p+"/admin/consistency/rules", "admin", "admin-consistency", "Update practice rules (audited)", nil, h.adminPutConsistencyRules)
		h.route(mux, "PUT "+p+"/admin/consistency/tiers", "admin", "admin-consistency", "Replace the rank ladder (audited)", nil, h.adminPutConsistencyTiers)
		h.route(mux, "GET "+p+"/admin/consistency/profiles", "support_admin,analytics_admin,content_admin", "admin-consistency", "Search consistency profiles; flagged and hidden lists", nil, h.adminListConsistencyProfiles)
		h.route(mux, "POST "+p+"/admin/consistency/profiles/{userID}/moderate", "support_admin", "admin-consistency", "Hide from boards, clear a flag or reset a streak (audited)", nil, h.adminModerateConsistency)
		h.route(mux, "GET "+p+"/admin/consistency/gifts", "support_admin,analytics_admin,content_admin", "admin-consistency", "Gift rewards waiting to be sent, or sent", nil, h.adminListConsistencyGifts)
		h.route(mux, "POST "+p+"/admin/consistency/gifts/{id}/fulfil", "support_admin", "admin-consistency", "Mark a gift reward sent (audited)", nil, h.adminFulfilConsistencyGift)
	}
	// Versioned aliases — §46, §110-§112.
	// Every API route is also served under /v1/* for versioned clients.
	// Legacy without prefix is kept for backward compat until minVersion forces upgrade.
	// Idempotency (§47) is enforced on mutating session/progress/subscription/download endpoints.
	// Public auth (v1)
	h.route(mux, "POST /v1/newsletter", "public", "site", "Subscribe an address to the newsletter", perIP(ratelimit.PublicForm, "newsletter"), h.newsletterSubscribe)
	h.route(mux, "POST /v1/newsletter/unsubscribe", "public", "site", "Unsubscribe from the newsletter with the token from its link", perIP(ratelimit.PublicForm, "newsletter-unsubscribe"), h.newsletterUnsubscribe)
	h.route(mux, "POST /v1/contact", "public", "site", "Send a message to support", perIP(ratelimit.PublicForm, "contact"), h.contactMessage)
	h.route(mux, "POST /v1/auth/register", "public", "auth", "Create an account and send a verification email", registerLimit, h.register)
	h.route(mux, "POST /v1/auth/login", "public", "auth", "Sign in; returns mfa_required when a second factor is enrolled", loginLimit, h.login)
	h.route(mux, "POST /v1/auth/verify-email", "public", "auth", "Verify an email address with a one-time token", tokenLimit, h.verifyEmail)
	h.route(mux, "POST /v1/auth/resend-verification", "public", "auth", "Resend the verification email", emailLimit, h.resendVerification)
	h.route(mux, "POST /v1/auth/request-password-reset", "public", "auth", "Request a password reset link", emailLimit, h.requestPasswordReset)
	h.route(mux, "POST /v1/auth/reset-password", "public", "auth", "Set a new password using a reset token", tokenLimit, h.resetPassword)
	h.route(mux, "POST /v1/auth/password/strength", "public", "auth", "Score a candidate password for the strength meter", passwordCheckLimit, h.passwordStrength)
	h.route(mux, "POST /v1/auth/social/{provider}", "public", "auth", "Exchange a provider identity token for a session", loginLimit, h.socialSignIn)
	// Public content (v1) — 39 categories, backend-controlled taxonomy
	h.route(mux, "GET /v1/collections", "public", "content", "Published collections", nil, h.listCollections)
	h.route(mux, "GET /v1/categories", "public", "content", "Published categories (cached SWR 5m)", nil, h.cachedListCategories)
	h.route(mux, "GET /v1/categories/{id}/confessions", "public", "content", "Confessions in a category (cached SWR 2m)", nil, h.cachedCategoryConfessions)
	h.route(mux, "GET /v1/confessions", "public", "content", "Library index: every published confession with its slug and text", nil, h.libraryIndex)
	h.route(mux, "GET /v1/confessions/{id}", "public", "content", "One confession", nil, h.getConfession)
	h.route(mux, "GET /v1/voices", "public", "content", "Available voices (cached SWR 5m)", nil, h.cachedListVoices)
	h.route(mux, "GET /v1/site/catalogue", "public", "content", "Everything the website shows as content: categories, library, voices, plans, journal, FAQ, rails, featured sessions", nil, h.siteCatalogueHandler)
	h.route(mux, "GET /v1/site/legal/{kind}", "public", "content", "The privacy policy or terms of service, as Markdown", nil, h.siteLegal)
	h.route(mux, "GET /v1/sessions/options", "public", "sessions", "Session builder duration presets, strategies and limits", nil, h.sessionOptions)
	// Health versioned
	h.route(mux, "GET /v1/healthz", "public", "ops", "Liveness", nil, h.livez)
	h.route(mux, "GET /v1/health/live", "public", "ops", "Liveness", nil, h.livez)
	h.route(mux, "GET /v1/health/ready", "public", "ops", "Readiness with subsystem detail", nil, h.readyz)
	h.route(mux, "GET /v1/metrics", "admin", "admin-ops", "Prometheus metrics", nil, h.promMetrics)
	h.route(mux, "GET /v1/openapi.json", "public", "ops", "OpenAPI JSON specification", nil, h.serveOpenAPI)
	// Authenticated user (v1) — all with server-side session validation
	h.route(mux, "GET /v1/me", "user", "profile", "Account summary", authed, h.me)
	h.route(mux, "GET /v1/me/bootstrap", "user", "profile", "Everything needed to start the app", authed, h.bootstrap)
	h.route(mux, "GET /v1/home", "user", "home", "Home sections (feature-flagged)", authed, h.home)
	h.route(mux, "GET /v1/me/profile", "user", "profile", "Read profile", authed, h.getProfile)
	h.route(mux, "PATCH /v1/me/profile", "user", "profile", "Update profile", authed, h.updateProfile)
	h.route(mux, "POST /v1/me/avatar", "user", "profile", "Upload an avatar; EXIF is stripped", func(n http.Handler) http.Handler { return registerLimit(authed(n)) }, h.uploadAvatar)
	h.route(mux, "DELETE /v1/me/avatar", "user", "profile", "Remove the avatar", authed, h.deleteAvatar)
	h.route(mux, "GET /v1/me/preferences", "user", "profile", "Read preferences", authed, h.getPreferences)
	h.route(mux, "PATCH /v1/me/preferences", "user", "profile", "Update preferences", authed, h.updatePreferences)
	h.route(mux, "GET /v1/me/collections", "user", "library", "List collections", authed, h.listCollections2)
	h.route(mux, "POST /v1/me/collections", "user", "library", "Create a collection (private by default)", authed, h.createCollection)
	h.route(mux, "GET /v1/me/collections/{id}", "user", "library", "Read a collection", authed, h.getCollection)
	h.route(mux, "PATCH /v1/me/collections/{id}", "user", "library", "Update a collection", authed, h.updateCollection)
	h.route(mux, "DELETE /v1/me/collections/{id}", "user", "library", "Delete a collection", authed, h.deleteCollection)
	h.route(mux, "POST /v1/me/collections/{id}/items", "user", "library", "Add a confession to a collection", authed, h.addCollectionItem)
	h.route(mux, "DELETE /v1/me/collections/{id}/items/{confessionId}", "user", "library", "Remove an item", authed, h.removeCollectionItem)
	h.route(mux, "PATCH /v1/me/collections/{id}/reorder", "user", "library", "Reorder items", authed, h.reorderCollection)
	h.route(mux, "POST /v1/me/devices", "user", "devices", "Register a device and its push token", authed, h.registerDevice)
	h.route(mux, "GET /v1/me/devices", "user", "devices", "List devices", authed, h.listDevices)
	h.route(mux, "DELETE /v1/me/devices/{id}", "user", "devices", "Remove a device", authed, h.revokeDevice)
	h.route(mux, "GET /v1/me/notifications", "user", "devices", "Notification preferences", authed, h.getNotificationPreferences)
	h.route(mux, "PATCH /v1/me/notifications", "user", "devices", "Update notification preferences", authed, h.updateNotificationPreferences)
	h.route(mux, "GET /v1/me/deletion", "user", "account", "Preview what deletion removes and retains", authed, h.deletionPreview)
	h.route(mux, "POST /v1/me/deletion", "user", "account", "Schedule account deletion", func(n http.Handler) http.Handler { return registerLimit(authed(n)) }, h.requestDeletion)
	h.route(mux, "DELETE /v1/me/deletion", "user", "account", "Cancel a scheduled deletion", authed, h.cancelDeletion)
	h.route(mux, "GET /v1/me/downloads", "user", "downloads", "List offline licences", authed, h.listDownloads)
	h.route(mux, "POST /v1/me/downloads", "user", "downloads", "Take a confession offline (premium)", func(n http.Handler) http.Handler { return authed(idempotent(n)) }, h.createDownload)
	h.route(mux, "POST /v1/me/downloads/{id}/refresh", "user", "downloads", "Renew an offline licence", authed, h.refreshDownload)
	h.route(mux, "DELETE /v1/me/downloads/{id}", "user", "downloads", "Release an offline licence", authed, h.deleteDownload)
	h.route(mux, "GET /v1/me/export", "user", "account", "Download all personal data", authed, h.exportData)
	h.route(mux, "GET /v1/me/interests", "user", "profile", "Interests, split into explicit and inferred", authed, h.getInterests)
	h.route(mux, "PUT /v1/me/interests", "user", "profile", "Replace explicitly chosen interests", authed, h.putInterests)
	h.route(mux, "POST /v1/auth/change-password", "user", "auth", "Change password and revoke other sessions", authed, h.changePassword)
	h.route(mux, "POST /v1/auth/refresh", "user", "auth", "Rotate the session and issue a new access token", h.refreshAuthed(authed), h.refreshToken)
	h.route(mux, "POST /v1/auth/logout", "user", "auth", "End this session", authed, h.logout)
	h.route(mux, "GET /v1/auth/identities", "user", "auth", "List linked sign-in providers", authed, h.listIdentities)
	h.route(mux, "POST /v1/auth/identities/{provider}", "user", "auth", "Link a provider to this account", authed, h.linkIdentity)
	h.route(mux, "DELETE /v1/auth/identities/{provider}", "user", "auth", "Unlink a provider", authed, h.unlinkIdentity)
	h.route(mux, "GET /v1/auth/mfa", "user", "mfa", "Two-factor status", authed, h.mfaStatus)
	h.route(mux, "POST /v1/auth/mfa/begin", "user", "mfa", "Start enrolment; returns a server-generated secret", authed, h.beginMFAEnrolment)
	h.route(mux, "POST /v1/auth/mfa/confirm", "user", "mfa", "Confirm enrolment and receive recovery codes", authed, h.confirmMFAEnrolment)
	h.route(mux, "POST /v1/auth/mfa/disable", "user", "mfa", "Disable two-factor authentication", authed, h.disableMFA)
	h.route(mux, "POST /v1/auth/mfa/recovery-codes", "user", "mfa", "Replace every recovery code with a new set (needs a current code)", authed, h.regenerateRecoveryCodes)
	h.route(mux, "DELETE /v1/auth/mfa/trusted-devices", "user", "mfa", "Forget every trusted device; each asks for a code again", authed, h.forgetTrustedDevices)
	h.route(mux, "GET /v1/auth/sessions", "user", "auth", "List live sign-ins", authed, h.listAuthSessions)
	h.route(mux, "DELETE /v1/auth/sessions/{id}", "user", "auth", "Sign out one device", authed, h.revokeAuthSession)
	h.route(mux, "POST /v1/auth/logout-all", "user", "auth", "End every session for this account", authed, h.logoutAll)
	h.route(mux, "POST /v1/auth/consent", "user", "auth", "Record a consent decision", authed, h.recordConsent)
	h.route(mux, "POST /v1/auth/security-events", "user", "auth", "Record a client-side security event", authed, h.securityEvent)
	// Sessions (v1) — idempotent on create/complete/progress
	h.route(mux, "POST /v1/sessions", "user", "sessions", "Compose a session; audio URLs are signed", authed, func(w http.ResponseWriter, r *http.Request) {
		idempotent(http.HandlerFunc(h.createSession)).ServeHTTP(w, r)
	})
	h.route(mux, "POST /v1/sessions/preview", "user", "sessions", "Preview a session (dry-run, no persistence)", authed, h.previewSession)
	h.route(mux, "GET /v1/sessions/{id}", "user", "sessions", "Read a session with freshly signed audio", authed, h.getSession)
	h.route(mux, "PATCH /v1/sessions/{id}", "user", "sessions", "Update session status", authed, h.updateSessionStatus)
	h.route(mux, "DELETE /v1/sessions/{id}", "user", "sessions", "Remove a session from history", authed, h.deleteSession)
	h.route(mux, "GET /v1/sessions", "user", "sessions", "List sessions", authed, h.listMySessions)
	// New §15 statuses: start/pause/resume/complete with state machine enforcement
	h.route(mux, "POST /v1/sessions/{id}/start", "user", "sessions", "Start a session (DRAFT→ACTIVE)", authed, func(w http.ResponseWriter, r *http.Request) {
		idempotent(http.HandlerFunc(h.startSession)).ServeHTTP(w, r)
	})
	h.route(mux, "POST /v1/sessions/{id}/pause", "user", "sessions", "Pause a session", authed, h.pauseSession)
	h.route(mux, "POST /v1/sessions/{id}/resume", "user", "sessions", "Resume a paused session", authed, h.resumeSession)
	h.route(mux, "POST /v1/sessions/{id}/interrupt", "user", "sessions", "Interrupt a session", authed, h.interruptSession)
	h.route(mux, "POST /v1/sessions/{id}/complete", "user", "sessions", "Complete a session", authed, func(w http.ResponseWriter, r *http.Request) {
		idempotent(http.HandlerFunc(h.completeSession)).ServeHTTP(w, r)
	})
	h.route(mux, "GET /v1/sessions/{id}/queue", "user", "sessions", "Queue for a session", authed, h.getSessionQueue)
	h.route(mux, "POST /v1/sessions/{id}/progress", "user", "sessions", "Sync playback progress", authed, func(w http.ResponseWriter, r *http.Request) {
		idempotent(http.HandlerFunc(h.syncProgress)).ServeHTTP(w, r)
	})
	h.route(mux, "POST /v1/sessions/{id}/skip", "user", "sessions", "Skip queue item", authed, h.skipSessionItem)
	h.route(mux, "GET /v1/schedules", "user", "schedules", "List schedules", authed, h.listSchedules)
	h.route(mux, "POST /v1/schedules", "user", "schedules", "Create a schedule", authed, func(w http.ResponseWriter, r *http.Request) {
		idempotent(http.HandlerFunc(h.createSchedule)).ServeHTTP(w, r)
	})
	h.route(mux, "PATCH /v1/schedules/{id}", "user", "schedules", "Update a schedule", authed, h.updateSchedule)
	h.route(mux, "DELETE /v1/schedules/{id}", "user", "schedules", "Delete a schedule", authed, h.deleteSchedule)
	h.route(mux, "POST /v1/schedules/{id}/start", "user", "schedules", "Trigger a schedule — builds a session (deep link target)", authed, func(w http.ResponseWriter, r *http.Request) {
		idempotent(http.HandlerFunc(h.triggerSchedule)).ServeHTTP(w, r)
	})
	// Templates — custom sessions + shareable URLs
	h.route(mux, "POST /v1/templates", "user", "templates", "Create a template", authed, h.createTemplate)
	h.route(mux, "GET /v1/templates", "user", "templates", "List templates", authed, h.listTemplates)
	h.route(mux, "GET /v1/templates/{id}", "user", "templates", "Read a template", authed, h.getTemplate)
	h.route(mux, "PATCH /v1/templates/{id}", "user", "templates", "Update a template", authed, h.updateTemplate)
	h.route(mux, "DELETE /v1/templates/{id}", "user", "templates", "Delete a template", authed, h.deleteTemplate)
	h.route(mux, "POST /v1/templates/{id}/start", "user", "templates", "Start a template — builds a session", authed, func(w http.ResponseWriter, r *http.Request) {
		idempotent(http.HandlerFunc(h.startTemplate)).ServeHTTP(w, r)
	})
	h.route(mux, "GET /v1/t/{token}", "public", "templates", "Resolve a shareable template", nil, h.getTemplateByShareToken)
	h.route(mux, "POST /v1/me/favorites", "user", "library", "Add a favourite", authed, h.addFavorite)
	h.route(mux, "DELETE /v1/me/favorites", "user", "library", "Remove a favourite", authed, h.removeFavorite)
	h.route(mux, "GET /v1/me/favorites", "user", "library", "List favourites", authed, h.listFavorites)
	h.route(mux, "GET /v1/me/history", "user", "library", "Listening history", authed, h.history)
	h.route(mux, "POST /v1/me/history", "user", "library", "Record playback", authed, h.recordPlayback)
	h.route(mux, "POST /v1/me/confessions", "user", "library", "Create a personal confession", authed, h.createUserConfession)
	h.route(mux, "POST /v1/me/confessions/{id}/submit", "user", "moderation", "Offer a personal confession for moderation review", authed, h.submitUserConfession)
	h.route(mux, "POST /v1/reports", "user", "moderation", "Report a person, published confession, or community post", authed, h.createReport)
	h.route(mux, "GET /v1/me/blocks", "user", "moderation", "Accounts you have blocked", authed, h.listBlocks)
	h.route(mux, "POST /v1/me/blocks", "user", "moderation", "Block an account", authed, h.createBlock)
	h.route(mux, "DELETE /v1/me/blocks/{userId}", "user", "moderation", "Unblock an account", authed, h.deleteBlock)
	h.route(mux, "GET /v1/me/appeals", "user", "moderation", "Your appeals and their outcomes", authed, h.listAppeals)
	h.route(mux, "POST /v1/me/appeals", "user", "moderation", "Appeal a dismissed report or a rejected confession", authed, h.createAppeal)
	h.route(mux, "GET /v1/me/confessions", "user", "library", "List personal confessions", authed, h.listUserConfessions)
	h.route(mux, "GET /v1/recommendations", "user", "home", "Personalized recommendations (deterministic v1)", authed, h.recommendations)
	// Subscription & entitlements (v1)
	h.route(mux, "GET /v1/subscription", "user", "subscription", "Current plan and entitlements", authed, h.getSubscription)
	h.route(mux, "GET /v1/entitlements", "user", "subscription", "Entitlement flags", authed, h.getEntitlements)
	h.route(mux, "GET /v1/subscriptions/plans", "public", "subscription", "List plans with regional pricing (NGN/USD/GBP/EUR/PHP)", nil, h.listPlans)
	h.route(mux, "GET /v1/subscriptions/trial", "user", "subscription", "Trial journey (Day1..Day7)", authed, h.getTrial)
	h.route(mux, "POST /v1/subscriptions/trial", "user", "subscription", "Start the one-time Premium trial", authed, func(w http.ResponseWriter, r *http.Request) {
		idempotent(http.HandlerFunc(h.startTrial)).ServeHTTP(w, r)
	})
	h.route(mux, "GET /v1/subscriptions/trial/status", "user", "subscription", "Current trial lifecycle state", authed, h.getTrialStatus)
	h.route(mux, "GET /v1/subscriptions/trial/engagement", "user", "subscription", "Measured trial journey: completed days and funnel", authed, h.getTrialEngagement)
	h.route(mux, "POST /v1/subscriptions/trial/today", "user", "subscription", "Build today's trial-journey session(s); idempotent per day", authed, h.startTrialToday)
	h.route(mux, "POST /v1/subscriptions/trial/convert", "user", "subscription", "Finish the trial before store verification", authed, func(w http.ResponseWriter, r *http.Request) {
		idempotent(http.HandlerFunc(h.convertTrial)).ServeHTTP(w, r)
	})
	h.route(mux, "POST /v1/subscriptions/verify", "user", "subscription", "Verify store receipt (server-side, billing.Verifier)", authed, func(w http.ResponseWriter, r *http.Request) {
		idempotent(http.HandlerFunc(h.verifySubscriptionV2)).ServeHTTP(w, r)
	})
	// Search (§41)
	h.route(mux, "POST /v1/subscriptions/webhooks/apple", "public", "subscription",
		"App Store Server Notifications V2 (JWS verified against the pinned Apple root)", nil, h.appleStoreWebhook)
	h.route(mux, "POST /v1/subscriptions/webhooks/google", "public", "subscription",
		"Play real-time developer notification via Pub/Sub push (OIDC verified)", nil, h.googleStoreWebhook)
	h.route(mux, "GET /v1/me/journal", "user", "study", "List your private journal entries", authed, h.listJournal)
	h.route(mux, "POST /v1/me/journal", "user", "study", "Add a private journal entry", authed, h.createJournal)
	h.route(mux, "PATCH /v1/me/journal/{id}", "user", "study", "Edit a journal entry (row_version conflict protected)", authed, h.updateJournal)
	h.route(mux, "DELETE /v1/me/journal/{id}", "user", "study", "Delete a journal entry", authed, h.deleteJournal)
	h.route(mux, "GET /v1/me/memory", "user", "study", "List verses in Scripture-memory practice", authed, h.listMemory)
	h.route(mux, "POST /v1/me/memory", "user", "study", "Put a verse into memory practice", authed, h.addMemory)
	h.route(mux, "POST /v1/me/memory/{id}/review", "user", "study", "Record one recall; the server schedules the next", authed, h.gradeMemory)
	h.route(mux, "DELETE /v1/me/memory/{id}", "user", "study", "Take a verse out of practice", authed, h.deleteMemory)
	h.route(mux, "GET /v1/me/community/posts", "user", "community", "List your own community posts in every status", authed, h.myCommunityPosts)
	h.route(mux, "POST /v1/community/posts", "user", "community", "Create community post (moderated, never auto-publish)", authed, h.createCommunityPost)
	h.route(mux, "GET /v1/community/feed", "public", "community", "Approved community feed", nil, h.feedCommunity)
	h.route(mux, "GET /v1/community/confessions", "public", "community", "Published user confessions (public UGC reader, anonymous)", nil, h.feedUserConfessions)
	h.route(mux, "POST /v1/community/posts/{id}/react", "user", "community", "React amen/heart/pray", authed, h.reactCommunity)
	h.route(mux, "POST /v1/community/posts/{id}/block-author", "user", "community", "Block an anonymous community post author", authed, h.blockCommunityAuthor)
	h.route(mux, "POST /v1/ai/parse", "user", "ai", "AI NLU → categories/duration (never invents theology)", authed, h.aiParse)
	h.route(mux, "POST /v1/analytics/batch", "user", "analytics", "Batch analytics events (no PII)", authed, h.analyticsBatch)
	h.route(mux, "GET /v1/search", "public", "content", "Search confessions, categories, voices, Scripture", registerLimit, h.searchAll)
	// Admin (v1) — mirrors main admin routes with same RBAC wrappers
	h.route(mux, "GET /v1/admin/stats", "analytics_admin", "admin-ops", "Platform totals", nil, h.adminStats)
	h.route(mux, "POST /v1/admin/users/{id}/mfa/reset", "admin", "admin-users", "Reset a user's two-factor (super admin only, reason required, audited)", nil, h.adminResetMFA)
	h.route(mux, "POST /v1/admin/users/{id}/erase", "admin", "admin-users", "Immediate account erasure (super-admin only)", nil, h.adminEraseUser)
	h.route(mux, "POST /v1/admin/categories", "content_admin,bible_admin,theological_reviewer", "admin-content", "Create a category", nil, h.adminCreateCategory)
	h.route(mux, "GET /v1/admin/categories", "content_admin,bible_admin,theological_reviewer", "admin-content", "List all categories including drafts", nil, h.adminListCategories)
	h.route(mux, "POST /v1/admin/confessions", "content_admin,bible_admin,theological_reviewer", "admin-content", "Create a confession", nil, h.adminCreateConfession)
	h.route(mux, "GET /v1/admin/confessions", "content_admin,bible_admin,theological_reviewer", "admin-content", "List all confessions including drafts", nil, h.adminListConfessions)
	h.route(mux, "GET /v1/admin/confessions/{id}", "content_admin,bible_admin,theological_reviewer", "admin-content", "Read a confession with variants", nil, h.adminGetConfession)
	h.route(mux, "PATCH /v1/admin/confessions/{id}", "content_admin,bible_admin,theological_reviewer", "admin-content", "Update or publish a confession", nil, h.adminUpdateConfessionStatus)
	h.route(mux, "POST /v1/admin/confessions/{id}/qa", "content_admin", "admin-content", "Run Audio QA checklist (§75) before APPROVED", nil, h.adminQAConfession)
	h.route(mux, "GET /v1/admin/moderation/queue", "support_admin,moderator,content_admin", "admin-content", "Moderation queue (UGC + editorial pending)", nil, h.adminListModerationQueue)
	h.route(mux, "POST /v1/admin/moderation/user-confessions/{id}/review", "support_admin,moderator,content_admin", "admin-content", "Review a user confession (approved|rejected)", nil, h.adminReviewUserConfession)
	h.route(mux, "POST /v1/admin/moderation/reports/{id}/decision", "support_admin,moderator,content_admin", "admin-content", "Close an open report (resolved|dismissed)", nil, h.adminDecideReport)
	h.route(mux, "POST /v1/admin/moderation/appeals/{id}/decision", "support_admin,moderator", "admin-content", "Decide an appeal (upheld|overturned)", nil, h.adminDecideAppeal)
	h.route(mux, "POST /v1/admin/voices", "audio_producer,voice_manager", "admin-voice", "Create a voice", nil, h.adminCreateVoice)
	h.route(mux, "GET /v1/admin/voices", "audio_producer,voice_manager", "admin-voice", "List voices", nil, h.adminListVoices)
	h.route(mux, "POST /v1/admin/audio", "audio_producer,voice_manager", "admin-audio", "Attach an audio asset to a confession", nil, h.adminUpsertAudio)
	h.route(mux, "POST /v1/admin/users/role", "admin", "admin-users", "Grant an admin role", nil, h.adminSetUserRole)
	h.route(mux, "DELETE /v1/admin/users/role", "admin", "admin-users", "Revoke an admin role", nil, h.adminRemoveUserRole)
	h.route(mux, "GET /v1/admin/users/admins", "support_admin", "admin-users", "List admin accounts", nil, h.adminListAdmins)
	h.route(mux, "POST /v1/admin/users/status", "support_admin", "admin-users", "Suspend or restore an account", nil, h.adminSetUserStatus)
	h.route(mux, "GET /subscriptions/plans", "public", "subscription", "List plans", nil, h.listPlans)
	h.route(mux, "POST /v1/admin/users/subscription", "admin", "admin-users", "Set a subscription plan", nil, h.adminSetSubscription)
	h.route(mux, "GET /v1/admin/plans", "analytics_admin", "admin-content", "List pricing plans (admin-editable)", nil, h.adminListPlans)
	h.route(mux, "PUT /v1/admin/plans", "admin", "admin-content", "Create or update a pricing plan", nil, h.adminUpsertPlan)
	h.route(mux, "GET /v1/admin/metrics", "auditor,analytics_admin", "admin-ops", "Security event counters", nil, h.metricsHandler)
	h.route(mux, "GET /v1/admin/audit", "auditor,analytics_admin", "admin-ops", "Recent privileged actions", nil, h.adminAuditTrail)
	h.route(mux, "GET /v1/admin/voices/{id}/rights", "voice_manager", "admin-voice", "Rights record with a live evaluation", nil, h.adminGetVoiceRights)
	h.route(mux, "PUT /v1/admin/voices/{id}/rights", "voice_manager", "admin-voice", "Set rights; AI grants require an attestation", nil, h.adminUpsertVoiceRights)
	h.route(mux, "POST /v1/admin/voices/{id}/rights/revoke", "voice_manager", "admin-voice", "Revoke every use of a voice", nil, h.adminRevokeVoiceRights)
	h.route(mux, "POST /v1/admin/audio/generate", "audio_producer,voice_manager", "admin-audio", "Generate audio; refused 451 when voice rights disallow it", nil, h.adminGenerateAudio)
	h.route(mux, "GET /v1/admin/queue", "analytics_admin", "admin-queue", "Background queue: counts by status and the job types this server runs", nil, h.adminQueueStats)
	h.route(mux, "POST /v1/admin/queue/requeue", "admin", "admin-queue", "Release dead-lettered jobs back into the queue", nil, h.adminQueueRequeue)
	h.route(mux, "GET /v1/admin/audio/jobs", "audio_producer,voice_manager", "admin-audio", "List generation requests, newest first", nil, h.adminListAudioJobs)
	h.route(mux, "GET /v1/admin/audio/jobs/{id}", "audio_producer,voice_manager", "admin-audio", "One generation request with its outcome", nil, h.adminGetAudioJob)
	h.route(mux, "POST /v1/admin/audio/{id}/qa/approve", "audio_producer,voice_manager", "admin-audio", "Approve a render for listeners", nil, h.adminApproveAudio)
	h.route(mux, "POST /v1/admin/audio/{id}/qa/reject", "audio_producer,voice_manager", "admin-audio", "Reject a render; a note is required", nil, h.adminRejectAudio)
	h.route(mux, "POST /v1/admin/audio/{id}/publish", "audio_producer,voice_manager", "admin-audio", "Surface an approved render in discovery", nil, h.adminPublishAudio)
	h.route(mux, "POST /v1/admin/audio/{id}/archive", "audio_producer,voice_manager", "admin-audio", "Withdraw a render, including from existing sessions", nil, h.adminArchiveAudio)

	// Audio generation service endpoints (Phase 1) - v1 prefix.
	h.route(mux, "POST /v1/admin/audio/generate/job", "audio_producer,voice_manager", "admin-audio", "Queue a new audio generation job", nil, h.adminCreateAudioGeneration)
	h.route(mux, "GET /v1/admin/audio/generate/job/{id}", "audio_producer,voice_manager", "admin-audio", "Get status of a generation job", nil, h.adminGetAudioGeneration)
	h.route(mux, "GET /v1/admin/audio/generate/jobs", "audio_producer,voice_manager", "admin-audio", "List all generation jobs", nil, h.adminListAudioGenerations)
	h.route(mux, "POST /v1/admin/audio/generate/job/{id}/retry", "audio_producer,voice_manager", "admin-audio", "Retry a failed generation job", nil, h.adminRetryAudioGeneration)
	h.route(mux, "POST /v1/admin/audio/generate/job/{id}/cancel", "audio_producer,voice_manager", "admin-audio", "Cancel a pending generation job", nil, h.adminCancelAudioGeneration)
	h.route(mux, "GET /v1/admin/audio/generate/stats", "audio_producer,voice_manager", "admin-audio", "Get generation statistics", nil, h.adminGetAudioGenerationStats)
	h.route(mux, "POST /v1/admin/audio/generate/batch", "audio_producer,voice_manager", "admin-audio", "Queue generation for each confession; already-rendered items are reused; 422 when the batch would exceed the GPU budget; 503 when no durable queue is configured", nil, h.adminTriggerBatchGeneration)
	h.route(mux, "GET /v1/admin/audio/providers", "audio_producer,voice_manager", "admin-audio", "List available TTS providers", nil, h.adminGetAudioGenerationProviders)

	// RBAC & enhanced user management (v1)
	h.route(mux, "GET /v1/admin/users", "support_admin", "admin-users", "List users with roles (super + support)", nil, h.adminListUsers)
	h.route(mux, "GET /v1/admin/users/{id}", "support_admin", "admin-users", "Get user detail with roles", nil, h.adminGetUserDetail)
	h.route(mux, "GET /v1/admin/users/{id}/roles", "support_admin", "admin-users", "Get user roles and permissions", nil, h.adminGetUserRoles)
	h.route(mux, "POST /v1/admin/users/{id}/roles", "admin", "admin-users", "Assign a role to a user", nil, h.adminAssignUserRole)
	h.route(mux, "DELETE /v1/admin/users/{id}/roles", "admin", "admin-users", "Remove a role from a user", nil, h.adminRemoveUserRoleAssignment)
	h.route(mux, "GET /v1/admin/users/{id}/sessions", "support_admin", "admin-users", "List user sessions", nil, h.adminListUserSessions)
	h.route(mux, "POST /v1/admin/users/{id}/sessions/revoke", "support_admin", "admin-users", "Revoke all user sessions", nil, h.adminRevokeUserSessions)
	h.route(mux, "POST /v1/admin/users/{id}/impersonate", "admin", "admin-users", "Impersonate a user for support (super admin only, audited)", nil, h.adminImpersonateUser)
	h.route(mux, "GET /v1/admin/rbac/roles", "admin", "admin-rbac", "List all roles with permissions", nil, h.adminListRoles)
	h.route(mux, "GET /v1/admin/rbac/roles/{name}", "admin", "admin-rbac", "Get role by name", nil, h.adminGetRole)
	h.route(mux, "POST /v1/admin/rbac/roles", "admin", "admin-rbac", "Create custom role", nil, h.adminCreateRole)
	h.route(mux, "PUT /v1/admin/rbac/roles/{name}", "admin", "admin-rbac", "Update custom role", nil, h.adminUpdateRole)
	h.route(mux, "DELETE /v1/admin/rbac/roles/{name}", "admin", "admin-rbac", "Delete custom role", nil, h.adminDeleteRole)
	h.route(mux, "GET /v1/admin/rbac/permissions", "admin", "admin-rbac", "List all permissions grouped by category", nil, h.adminListPermissions)
	h.route(mux, "GET /v1/admin/system/health", "analytics_admin", "admin-ops", "System health and inventory", nil, h.adminSystemHealth)
	h.route(mux, "GET /v1/admin/security/overview", "analytics_admin", "admin-ops", "Security overview and recent events", nil, h.adminSecurityOverview)
	h.route(mux, "GET /v1/admin/audit/export", "analytics_admin", "admin-ops", "Export audit logs", nil, h.adminAuditExport)

	// Licensed minister voice platform (bare and /v1).
	h.registerVoicePlatformRoutes(mux, authed)
	h.registerVoiceIntakeRoutes(mux, authed)
	h.registerMediaUploadRoutes(mux)
	h.registerVoiceOpsRoutes(mux)
	h.registerVoiceFeederRoutes(mux)
	h.registerAdminConsoleRoutes(mux)

	if h.latency == nil {
		h.latency = NewRequestLatency()
	}
	if h.recentErrors == nil {
		h.recentErrors = newErrorRing(50)
	}
	return RequestIDMiddleware(tracing.Middleware(SecurityHeadersMiddleware(logRequests(mux, h.latency, h.recentErrors), h.isProd, h.corsOrigins)))
}
