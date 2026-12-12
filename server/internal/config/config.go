package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Teamthy/i-confess/internal/storage"
)

// Config holds runtime configuration sourced from environment variables.
type Config struct {
	Port string
	// DatabaseURL is a lib/pq connection string. PostgreSQL is the only
	// supported dialect; there is no fallback.
	DatabaseURL string
	JWTSecret   string
	TokenTTL    string
	// SessionTTL is how long a sign-in without "Remember me" lasts, counted
	// from sign-in. Refreshing does not extend it.
	SessionTTL string
	// RememberTTL is how long a "Remember me" sign-in lasts unused. Each
	// refresh moves the end forward by this much.
	RememberTTL string
	// TrustedDeviceTTL is how long "Trust this device" skips the 2FA code.
	TrustedDeviceTTL string
	Env              string
	MediaDir         string
	RedisAddr        string
	QueueWorkers     int

	// MediaBaseURL is the local handler prefix in development. With CloudFront
	// it must be the distribution's bare HTTPS origin so paths match cache rules.
	MediaBaseURL             string
	CloudFrontKeyPairID      string
	CloudFrontPrivateKeyPath string
	// AudioSignSecret signs audio URLs. Distinct from JWTSecret so either can
	// be rotated without invalidating the other. MUST be set in production.
	AudioSignSecret string
	// ElevenLabsAPIKey enables synthesis. Server-side only; never sent to a
	// client (PRD S14).
	ElevenLabsAPIKey string
	// TTSProvider selects which synthesis adapter to use when more than one
	// is configured: "elevenlabs", "google" or "azure". Empty means
	// "whichever is configured, elevenlabs first".
	TTSProvider string
	// GoogleTTSAPIKey enables Google Cloud Text-to-Speech. Server-side only.
	GoogleTTSAPIKey string
	// AzureSpeechKey and AzureSpeechRegion enable Azure AI Speech. Both are
	// required: the region forms the endpoint host.
	AzureSpeechKey    string
	AzureSpeechRegion string

	// --- Session builder NLU (§43) ---
	// AIProvider selects how POST /ai/parse maps free text to categories:
	// "keyword" (default, no network) or "anthropic" (Claude, falling back to
	// keyword on an outage). Only the utterance is sent to the provider.
	AIProvider string
	// AnthropicAPIKey authenticates with the Claude API. Server-side only.
	AnthropicAPIKey string
	// AIModel overrides the Claude model. Empty means ai.DefaultModel.
	AIModel string

	// --- Object storage (§6) ---
	// StorageProvider selects where audio binaries live. "s3" in production,
	// "local" for development. "gcs" and "azure" are named in the schema but
	// not implemented, and boot refuses them rather than failing at the first
	// upload.
	StorageProvider string
	S3Bucket        string
	S3Region        string
	S3AccessKey     string
	S3SecretKey     string
	// S3Endpoint points at an S3-compatible service (MinIO, R2, Ceph). Leave
	// empty for AWS itself.
	S3Endpoint string

	// --- Email (PRD S57, S58) ---
	// EmailProvider selects the transactional sender: "postmark" or "log".
	EmailProvider string
	// PostmarkToken authenticates with Postmark. Server-side only.
	PostmarkToken string
	// EmailFrom is the envelope sender for authentication mail.
	EmailFrom string
	// EmailSupport is offered as a reply path in security mail.
	EmailSupport string
	// PublicBaseURL is the origin used to build verification and reset links.
	PublicBaseURL string
	// AppName appears in email subjects and bodies.
	AppName string

	// CORSAllowedOrigins (CORS_ALLOWED_ORIGINS, comma-separated) are the only
	// browser origins allowed to call the API cross-origin in production, in
	// addition to PublicBaseURL. The web app uses a same-origin proxy and the
	// mobile apps send no Origin, so this is normally empty.
	CORSAllowedOrigins []string
	// TrustedProxyHops (TRUSTED_PROXY_HOPS) is how many reverse proxies append
	// to X-Forwarded-For in front of the API. Default 1 (ingress-nginx); 0
	// ignores the header.
	TrustedProxyHops int
	// AdminMFARequired (ADMIN_MFA_REQUIRED) makes every admin role need an
	// enrolled, satisfied second factor. When off, an account with no factor
	// enrolled gets an MFA-verified session (there is nothing to satisfy).
	// Defaults to on everywhere except development and test.
	AdminMFARequired bool
	// StagingPreview (STAGING_PREVIEW=true, ENV=staging only) boots a
	// login-and-browse preview before media storage and email exist: local,
	// ephemeral media is accepted and the log email sender is allowed, so
	// verification and reset links appear in the host's private logs. Every
	// other staging check (secrets, HTTPS links, Redis, billing) still holds,
	// and production refuses the flag outright.
	StagingPreview bool

	// RedisPassword authenticates with Redis when required.
	RedisPassword string
	// RedisTLS dials Redis over TLS. Managed Redis (Upstash, Redis Cloud
	// with TLS, ElastiCache in-transit encryption) needs it; an in-cluster
	// Redis does not.
	RedisTLS bool

	// --- Social sign-in (PRD S36, S37) ---
	// GoogleClientID is the audience social tokens must be issued for. Empty
	// disables Google sign-in rather than accepting tokens for any audience.
	GoogleClientID string
	// AppleClientID is the Services ID / bundle id for Sign in with Apple.
	AppleClientID string

	// --- Push notifications (PRD S47) ---
	// APNsKeyPath is the .p8 signing key. Token auth rather than certificates:
	// one key serves every environment and does not expire annually.
	APNsKeyPath    string
	APNsKeyID      string
	APNsTeamID     string
	APNsTopic      string
	APNsProduction bool
	// FCMServiceAccountPath is a Google service-account JSON key. The server
	// mints and refreshes its own OAuth2 tokens from it; the project id is
	// read from the key so it cannot be misconfigured separately.
	FCMServiceAccountPath string
}

func Load() Config {
	cfg := Config{
		Port:        getenv("PORT", "8080"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		JWTSecret:   getenv("JWT_SECRET", "dev-only-change-me"),
		// An access token, not a session. 720h (30 days) was the previous default:
		// a stolen token stayed valid for a month, and nothing in the client needs
		// a token that outlives a working day. Refresh covers longer sessions.
		TokenTTL: getenv("TOKEN_TTL", "24h"),
		// Sign-in lifetimes ("Remember me"). See SessionLifetime.
		SessionTTL:  getenv("SESSION_TTL", "12h"),
		RememberTTL: getenv("REMEMBER_TTL", "720h"),
		// "Trust this device" after a correct 2FA code.
		TrustedDeviceTTL: getenv("MFA_TRUSTED_DEVICE_TTL", "168h"),
		// Lower-cased, because a safety check keyed on an exact string is a
		// safety check that a capital letter defeats.
		Env:          strings.ToLower(getenv("ENV", "development")),
		MediaDir:     getenv("MEDIA_DIR", "data/media"),
		RedisAddr:    getenv("REDIS_ADDR", ""),
		QueueWorkers: intEnv("QUEUE_WORKERS", 4),

		MediaBaseURL:             getenv("MEDIA_BASE_URL", "/media"),
		CloudFrontKeyPairID:      os.Getenv("CLOUDFRONT_KEY_PAIR_ID"),
		CloudFrontPrivateKeyPath: os.Getenv("CLOUDFRONT_PRIVATE_KEY_PATH"),
		AudioSignSecret:          getenv("AUDIO_SIGN_SECRET", "dev-only-audio-secret"),
		ElevenLabsAPIKey:         os.Getenv("ELEVENLABS_API_KEY"),
		TTSProvider:              strings.ToLower(strings.TrimSpace(os.Getenv("TTS_PROVIDER"))),
		GoogleTTSAPIKey:          os.Getenv("GOOGLE_TTS_API_KEY"),
		AzureSpeechKey:           os.Getenv("AZURE_SPEECH_KEY"),
		AzureSpeechRegion:        os.Getenv("AZURE_SPEECH_REGION"),

		AIProvider:      strings.ToLower(strings.TrimSpace(os.Getenv("AI_PROVIDER"))),
		AnthropicAPIKey: os.Getenv("ANTHROPIC_API_KEY"),
		AIModel:         strings.TrimSpace(os.Getenv("AI_MODEL")),

		StorageProvider: strings.ToLower(getenv("STORAGE_PROVIDER", "local")),
		S3Bucket:        os.Getenv("S3_BUCKET"),
		// AWS_REGION is the SDK's own variable; honour it so deployments that
		// already set it do not have to set S3_REGION too.
		S3Region:    getenv("S3_REGION", os.Getenv("AWS_REGION")),
		S3AccessKey: os.Getenv("S3_ACCESS_KEY"),
		S3SecretKey: os.Getenv("S3_SECRET_KEY"),
		S3Endpoint:  os.Getenv("S3_ENDPOINT"),

		EmailProvider: getenv("EMAIL_PROVIDER", "log"),
		PostmarkToken: os.Getenv("POSTMARK_TOKEN"),
		EmailFrom:     getenv("EMAIL_FROM", "no-reply@iconfess.local"),
		EmailSupport:  getenv("EMAIL_SUPPORT", "support@iconfess.local"),
		PublicBaseURL: getenv("PUBLIC_BASE_URL", "http://localhost:8080"),
		AppName:       getenv("APP_NAME", "I CONFESS"),

		CORSAllowedOrigins: append(splitList(os.Getenv("CORS_ALLOWED_ORIGINS")), getenv("PUBLIC_BASE_URL", "http://localhost:8080")),
		TrustedProxyHops:   nonNegEnv("TRUSTED_PROXY_HOPS", 1),
		RedisPassword:      os.Getenv("REDIS_PASSWORD"),

		GoogleClientID: os.Getenv("GOOGLE_CLIENT_ID"),
		AppleClientID:  os.Getenv("APPLE_CLIENT_ID"),

		APNsKeyPath:           os.Getenv("APNS_KEY_PATH"),
		APNsKeyID:             os.Getenv("APNS_KEY_ID"),
		APNsTeamID:            os.Getenv("APNS_TEAM_ID"),
		APNsTopic:             getenv("APNS_TOPIC", "app.iconfess"),
		APNsProduction:        os.Getenv("APNS_PRODUCTION") == "true",
		FCMServiceAccountPath: os.Getenv("FCM_SERVICE_ACCOUNT"),
	}
	cfg.StagingPreview = boolEnv("STAGING_PREVIEW", false)
	cfg.RedisTLS = boolEnv("REDIS_TLS", false)
	if cfg.RedisAddr == "" {
		applyRedisURL(&cfg, os.Getenv("REDIS_URL"))
	}
	cfg.AdminMFARequired = boolEnv("ADMIN_MFA_REQUIRED", !cfg.unsafeDefaultsAllowed())
	if cfg.DatabaseURL == "" && cfg.unsafeDefaultsAllowed() {
		cfg.DatabaseURL = "host=127.0.0.1 port=5432 user=iconfess password=iconfess dbname=iconfess sslmode=disable"
	}
	return cfg
}

// IsProduction reports whether unsafe defaults must be rejected at boot.
func (c Config) IsProduction() bool { return c.Env == "production" }

// knownEnvironments is the complete set of accepted ENV values. Anything else
// is a typo, and a typo must not silently select a more permissive mode.
var knownEnvironments = map[string]bool{
	"development": true,
	"test":        true,
	"staging":     true,
	"production":  true,
}

// unsafeDefaultsAllowed reports whether this environment may run with
// development secrets. Only development and test qualify.
//
// This used to be "IsProduction()", which meant every check below ran only when
// ENV was exactly "production". Verified against the running code, that let
// ENV=prod, ENV=staging, ENV=Production and an unset ENV all boot with
// JWT_SECRET=dev-only-change-me - a value published in this repository. Anyone
// holding it can forge a session token for any user, including an admin.
// Forgetting one environment variable is not a rare mistake, so the gate is
// inverted: unsafe defaults are refused everywhere unless the environment is
// explicitly one that is allowed to have them.
func (c Config) unsafeDefaultsAllowed() bool {
	return c.Env == "development" || c.Env == "test"
}

// Validate refuses to start with development secrets unless the environment is
// explicitly one that may have them.
//
// Failing loudly at boot is far better than silently signing tokens or audio
// with a publicly known default.
func (c Config) Validate() error {
	if !knownEnvironments[c.Env] {
		return fmt.Errorf(
			"ENV=%q is not a recognised environment (want development, test, staging or production); "+
				"refusing to guess which safety checks apply", c.Env)
	}
	if c.StagingPreview && c.Env != "staging" {
		return fmt.Errorf("STAGING_PREVIEW is only accepted with ENV=staging, not ENV=%q", c.Env)
	}
	if c.unsafeDefaultsAllowed() {
		return nil
	}
	// previewMedia: a staging preview that has not set up object storage yet.
	previewMedia := c.StagingPreview && c.StorageProvider == "local"
	if strings.TrimSpace(c.DatabaseURL) == "" {
		return errors.New("DATABASE_URL is required outside development and test")
	}
	if c.JWTSecret == "" || c.JWTSecret == "dev-only-change-me" {
		return errors.New("JWT_SECRET must be set to a non-default value in production")
	}
	// A malformed TOKEN_TTL silently fell back to 30 days at runtime in three
	// separate places. Validating it here means the process refuses to start
	// instead, and the runtime fallback is now 15 minutes.
	if _, err := time.ParseDuration(c.TokenTTL); err != nil {
		return fmt.Errorf("TOKEN_TTL=%q is not a valid Go duration: %w", c.TokenTTL, err)
	}
	if d, err := time.ParseDuration(c.TokenTTL); err == nil && d > 24*time.Hour {
		return fmt.Errorf(
			"TOKEN_TTL=%s exceeds 24h: an access token that outlives a working day "+
				"stays usable long after it is stolen; use refresh for longer sessions", c.TokenTTL)
	}
	for name, v := range map[string]string{"SESSION_TTL": c.SessionTTL, "REMEMBER_TTL": c.RememberTTL, "MFA_TRUSTED_DEVICE_TTL": c.TrustedDeviceTTL} {
		if d, err := time.ParseDuration(v); err != nil || d <= 0 {
			return fmt.Errorf("%s=%q is not a positive Go duration", name, v)
		}
	}
	if d, _ := time.ParseDuration(c.TrustedDeviceTTL); d > 30*24*time.Hour {
		return fmt.Errorf("MFA_TRUSTED_DEVICE_TTL=%s exceeds 30 days", c.TrustedDeviceTTL)
	}
	if d, _ := time.ParseDuration(c.RememberTTL); d > 90*24*time.Hour {
		return fmt.Errorf("REMEMBER_TTL=%s exceeds 90 days", c.RememberTTL)
	}
	if c.AudioSignSecret == "" || c.AudioSignSecret == "dev-only-audio-secret" {
		return errors.New("AUDIO_SIGN_SECRET must be set to a non-default value in production")
	}

	// Synthesis configuration is validated at boot because a wrong provider
	// name is otherwise silent: the server would start with no pipeline and
	// every generation endpoint would report 503 until somebody read the logs.
	switch c.TTSProvider {
	case "", "elevenlabs", "google", "azure":
	default:
		return fmt.Errorf("TTS_PROVIDER=%q is not one of elevenlabs, google, azure", c.TTSProvider)
	}
	if c.TTSProvider == "elevenlabs" && c.ElevenLabsAPIKey == "" {
		return errors.New("TTS_PROVIDER=elevenlabs requires ELEVENLABS_API_KEY")
	}
	if c.TTSProvider == "google" && c.GoogleTTSAPIKey == "" {
		return errors.New("TTS_PROVIDER=google requires GOOGLE_TTS_API_KEY")
	}
	if c.TTSProvider == "azure" && c.AzureSpeechKey == "" {
		return errors.New("TTS_PROVIDER=azure requires AZURE_SPEECH_KEY and AZURE_SPEECH_REGION")
	}
	// AI_PROVIDER used to accept "openai" and "anthropic" and silently run the
	// keyword parser for both. A provider that cannot run now stops the boot.
	switch c.AIProvider {
	case "", "keyword":
	case "anthropic":
		if c.AnthropicAPIKey == "" {
			return errors.New("AI_PROVIDER=anthropic requires ANTHROPIC_API_KEY")
		}
	default:
		return fmt.Errorf("AI_PROVIDER=%q is not one of keyword, anthropic", c.AIProvider)
	}
	// Half a credential is worse than none: the region forms the endpoint
	// host, so without a key the failure is a clean 401, and without a region
	// it is a DNS error the queue would retry for an hour.
	if c.AzureSpeechKey != "" && c.AzureSpeechRegion == "" {
		return errors.New("AZURE_SPEECH_KEY is set but AZURE_SPEECH_REGION is not; the region forms the endpoint host")
	}
	if c.AzureSpeechRegion != "" && c.AzureSpeechKey == "" {
		return errors.New("AZURE_SPEECH_REGION is set but AZURE_SPEECH_KEY is not")
	}
	if err := storage.ValidateProvider(&storage.StorageConfig{
		Provider:      c.StorageProvider,
		S3Bucket:      c.S3Bucket,
		S3Region:      c.S3Region,
		LocalRootPath: c.MediaDir,
	}, !c.unsafeDefaultsAllowed() && !previewMedia); err != nil {
		return fmt.Errorf("object storage: %w", err)
	}
	var directR2 bool
	if c.S3Endpoint != "" {
		endpoint, err := url.Parse(c.S3Endpoint)
		if err != nil || endpoint.Scheme != "https" || endpoint.Host == "" ||
			endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" ||
			(endpoint.Path != "" && endpoint.Path != "/") {
			return errors.New("S3_ENDPOINT must be an absolute HTTPS storage origin")
		}
		directR2 = strings.HasSuffix(strings.ToLower(endpoint.Hostname()), ".r2.cloudflarestorage.com") &&
			endpoint.Port() == "" && c.StorageProvider == "s3"
	}
	if c.CloudFrontKeyPairID != "" || c.CloudFrontPrivateKeyPath != "" {
		if _, err := storage.CloudFrontOrigin(c.MediaBaseURL); err != nil {
			return err
		}
		if c.CloudFrontKeyPairID == "" || c.CloudFrontPrivateKeyPath == "" {
			return errors.New("CloudFront signing requires an HTTPS MEDIA_BASE_URL and both CLOUDFRONT signing settings")
		}
	} else if directR2 {
		// R2 private buckets use the S3-compatible presigner, not an AWS
		// CloudFront key. Render has no AWS instance role, so require explicit
		// bucket-scoped R2 credentials before accepting this deployment mode.
		if c.S3AccessKey == "" || c.S3SecretKey == "" {
			return errors.New("R2 direct signing requires S3_ACCESS_KEY and S3_SECRET_KEY")
		}
	} else if !previewMedia {
		return errors.New("configure CloudFront signed HTTPS media or an HTTPS Cloudflare R2 endpoint with private presigned URLs")
	}
	// The log sender prints verification and reset links. In production that
	// would write working credentials to the log stream, so it is refused.
	if c.EmailProvider == "log" && !c.StagingPreview {
		return errors.New("EMAIL_PROVIDER must not be \"log\" in production: it writes reset links to logs")
	}
	if c.EmailProvider == "postmark" && c.PostmarkToken == "" {
		return errors.New("POSTMARK_TOKEN is required when EMAIL_PROVIDER=postmark")
	}
	if strings.HasPrefix(c.PublicBaseURL, "http://") {
		return errors.New("PUBLIC_BASE_URL must be https in production: links carry one-time tokens")
	}
	// Without Redis, each replica enforces its own limits, so N replicas allow
	// N times the intended rate, and the content caches have no way to tell
	// each other that an admin write happened (G-10) - a published confession
	// would stay invisible on the other replicas for ttl+swr.
	if c.RedisAddr == "" {
		return errors.New("REDIS_ADDR is required in production so rate limits hold and cache invalidations reach every replica")
	}
	return nil
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func intEnv(k string, def int) int {
	v := getenv(k, "")
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return def
	}
	return n
}

func nonNegEnv(k string, def int) int {
	n, err := strconv.Atoi(getenv(k, ""))
	if err != nil || n < 0 {
		return def
	}
	return n
}

func splitList(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// boolEnv reads a true/false variable. Anything unparseable keeps the default,
// so a typo cannot quietly turn a safety switch off.
func boolEnv(k string, def bool) bool {
	b, err := strconv.ParseBool(strings.TrimSpace(getenv(k, "")))
	if err != nil {
		return def
	}
	return b
}

// applyRedisURL fills the Redis settings from a redis:// or rediss:// URL
// (REDIS_URL), the form hosts such as Render Key Value hand out. REDIS_ADDR
// wins when both are set; an explicit REDIS_PASSWORD or REDIS_TLS=true is kept.
func applyRedisURL(cfg *Config, raw string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "redis" && u.Scheme != "rediss") {
		return
	}
	cfg.RedisAddr = u.Host
	if u.Port() == "" {
		cfg.RedisAddr = u.Host + ":6379"
	}
	if pw, ok := u.User.Password(); ok && cfg.RedisPassword == "" {
		cfg.RedisPassword = pw
	}
	if u.Scheme == "rediss" {
		cfg.RedisTLS = true
	}
}
