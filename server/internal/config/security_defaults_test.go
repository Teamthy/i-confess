package config

import (
	"strings"
	"testing"
)

// The published default for JWT_SECRET. If this ever reaches a non-development
// process, anyone who has read this repository can forge a session token for
// any user, including an administrator.
const publishedJWTSecret = "dev-only-change-me"

// TestUnsafeSecretsRefusedOutsideDevelopment is the regression test for a gate
// that was inverted the wrong way.
//
// Validate used to begin with "if !c.IsProduction() { return nil }", so every
// check ran only when ENV was exactly "production". Verified against the running
// code, these all booted with the published default secret:
//
//	ENV unset        -> Env "development"
//	ENV=staging      -> Env "staging"
//	ENV=prod         -> Env "prod"
//	ENV=Production   -> Env "Production"
//
// Forgetting or misspelling one environment variable is not an exotic mistake,
// and the consequence is total account takeover. The gate is now an allowlist:
// unsafe defaults are permitted only in development and test, and an
// unrecognised ENV is rejected rather than treated as permissive.
func TestUnsafeSecretsRefusedOutsideDevelopment(t *testing.T) {
	cases := []struct {
		env       string
		wantError bool
		why       string
	}{
		{"development", false, "local development is the one place a default secret is acceptable"},
		{"test", false, "the suite needs to boot without secrets"},
		{"staging", true, "staging is reachable and holds real data"},
		{"production", true, "obviously"},
		{"Production", true, "case must not change the answer"},
		{"PRODUCTION", true, "case must not change the answer"},
		{"prod", true, "a natural abbreviation must not silently mean 'no checks'"},
		{"prod ", true, "trailing whitespace must not smuggle past the allowlist"},
		{"qa", true, "unrecognised means refuse, not permit"},
		{"", false, "unset falls back to development, which is the documented default"},
	}

	for _, tc := range cases {
		t.Run("ENV="+tc.env, func(t *testing.T) {
			t.Setenv("ENV", tc.env)
			t.Setenv("JWT_SECRET", "")
			t.Setenv("AUDIO_SIGN_SECRET", "")

			c := Load()
			err := c.Validate()

			if tc.wantError && err == nil {
				t.Fatalf("ENV=%q booted with JWT_SECRET=%q and no error - %s",
					tc.env, c.JWTSecret, tc.why)
			}
			if !tc.wantError && err != nil {
				t.Fatalf("ENV=%q rejected, but it should be allowed: %v", tc.env, err)
			}
			// Note: c.JWTSecret still holds the default here. That is not the
			// vulnerability - Load() populates the struct and Validate() then
			// refuses to boot, and cmd/server/main.go aborts on that error. The
			// assertion that matters is the one above: the error must exist.
			_ = c
		})
	}
}

// TestEnvIsNormalised covers the specific failure where "Production" and
// "production" took different paths through a safety check.
func TestEnvIsNormalised(t *testing.T) {
	for _, in := range []string{"production", "Production", "PRODUCTION", "pRoDuCtIoN"} {
		t.Setenv("ENV", in)
		if got := Load().Env; got != "production" {
			t.Errorf("ENV=%q normalised to %q, want production", in, got)
		}
	}
}

// TestUnrecognisedEnvIsRejectedRatherThanPermissive pins the direction of the
// gate. The tempting fix for a typo is to treat the unknown value as
// development, which is exactly backwards.
func TestUnrecognisedEnvIsRejectedRatherThanPermissive(t *testing.T) {
	t.Setenv("ENV", "productionn") // one character off
	t.Setenv("JWT_SECRET", "a-genuinely-random-secret-value")
	t.Setenv("AUDIO_SIGN_SECRET", "another-genuinely-random-value")

	err := Load().Validate()
	if err == nil {
		t.Fatal("a misspelled ENV was accepted")
	}
	if !strings.Contains(err.Error(), "not a recognised environment") {
		t.Errorf("error does not explain the problem: %v", err)
	}
}

// TestTokenTTLDefaultIsShort guards the other half of this phase's finding. The
// previous default was 720h: a stolen access token stayed valid for 30 days.
func TestTokenTTLDefaultIsShort(t *testing.T) {
	t.Setenv("TOKEN_TTL", "")
	ttl := Load().TokenTTL
	if ttl != "24h" {
		t.Errorf("TOKEN_TTL default = %q, want 24h", ttl)
	}
}

// TestValidProductionConfigPasses is the counterpart: hardening that makes a
// correct deployment fail to boot gets reverted within a week.
func TestValidProductionConfigPasses(t *testing.T) {
	t.Setenv("ENV", "production")
	t.Setenv("DATABASE_URL", "host=db user=app dbname=test sslmode=require")
	t.Setenv("JWT_SECRET", "a-genuinely-random-secret-value")
	t.Setenv("AUDIO_SIGN_SECRET", "another-genuinely-random-value")
	t.Setenv("EMAIL_PROVIDER", "postmark")
	t.Setenv("POSTMARK_TOKEN", "pm-token")
	t.Setenv("PUBLIC_BASE_URL", "https://iconfess.app")
	t.Setenv("REDIS_ADDR", "redis:6379")
	t.Setenv("MEDIA_BASE_URL", "https://media.iconfess.app")
	t.Setenv("CLOUDFRONT_KEY_PAIR_ID", "KTEST")
	t.Setenv("CLOUDFRONT_PRIVATE_KEY_PATH", "/run/secrets/cloudfront-key.pem")
	// Production audio must live in object storage (§6). STORAGE_PROVIDER
	// defaults to "local", which Validate now refuses outside development.
	t.Setenv("STORAGE_PROVIDER", "s3")
	t.Setenv("S3_BUCKET", "iconfess-audio")
	t.Setenv("S3_REGION", "eu-west-1")

	if err := Load().Validate(); err != nil {
		t.Errorf("a correctly configured production deployment was rejected: %v", err)
	}
}

func TestProductionCloudFrontRequiresRootMediaOrigin(t *testing.T) {
	productionBase(t)
	t.Setenv("STORAGE_PROVIDER", "s3")
	t.Setenv("S3_BUCKET", "test-bucket")
	t.Setenv("S3_REGION", "eu-west-1")
	for _, base := range []string{"https://media.example.test/", "https://media.example.test"} {
		t.Setenv("MEDIA_BASE_URL", base)
		if err := Load().Validate(); err != nil {
			t.Fatalf("valid distribution origin: %v", err)
		}
	}
	for _, base := range []string{"https://media.example.test/prefix", "https://user@media.example.test", "https://media.example.test?", "https://media.example.test/#fragment"} {
		t.Setenv("MEDIA_BASE_URL", base)
		if err := Load().Validate(); err == nil {
			t.Errorf("accepted a base that doesn't name a bare HTTPS origin: %s", base)
		}
	}
}

func TestProductionSupportsPrivateR2WithoutCloudFrontKeys(t *testing.T) {
	productionBase(t)
	t.Setenv("STORAGE_PROVIDER", "s3")
	t.Setenv("S3_BUCKET", "private-bible-media")
	t.Setenv("S3_REGION", "auto")
	t.Setenv("S3_ENDPOINT", "https://abcdef0123456789.r2.cloudflarestorage.com")
	t.Setenv("S3_ACCESS_KEY", "test-r2-access")
	t.Setenv("S3_SECRET_KEY", "test-r2-secret")
	t.Setenv("MEDIA_BASE_URL", "")
	t.Setenv("CLOUDFRONT_KEY_PAIR_ID", "")
	t.Setenv("CLOUDFRONT_PRIVATE_KEY_PATH", "")
	if err := Load().Validate(); err != nil {
		t.Fatalf("valid private R2 deployment rejected: %v", err)
	}
	for _, endpoint := range []string{
		"http://abcdef0123456789.r2.cloudflarestorage.com",
		"https://abcdef0123456789.r2.cloudflarestorage.com.evil.test",
		"https://example.test/media",
		"https://user:pass@abcdef0123456789.r2.cloudflarestorage.com",
	} {
		t.Run(endpoint, func(t *testing.T) {
			t.Setenv("S3_ENDPOINT", endpoint)
			if err := Load().Validate(); err == nil {
				t.Fatalf("unsafe or unsupported R2 origin accepted: %s", endpoint)
			}
		})
	}
	t.Setenv("S3_ACCESS_KEY", "")
	if err := Load().Validate(); err == nil || !strings.Contains(err.Error(), "S3_ACCESS_KEY") {
		t.Fatalf("missing R2 credential was accepted or misreported: %v", err)
	}
}

// TestDevelopmentDefaultIsThePublishedSecret is what makes the gate above
// matter. The development default is a literal in this repository, so anyone
// who has read the source can sign a valid token with it. If the default ever
// changes, this test fails and whoever changed it has to confirm the tests
// still describe reality.
func TestDevelopmentDefaultIsThePublishedSecret(t *testing.T) {
	t.Setenv("ENV", "")
	t.Setenv("JWT_SECRET", "")

	if got := Load().JWTSecret; got != publishedJWTSecret {
		t.Errorf("development default JWT_SECRET = %q, want %q - update the tests above if this changed intentionally",
			got, publishedJWTSecret)
	}
}

// productionBase sets every variable a valid production deployment needs, so
// the storage tests below isolate the one variable each is about.
func productionBase(t *testing.T) {
	t.Helper()
	t.Setenv("ENV", "production")
	t.Setenv("DATABASE_URL", "host=db user=app dbname=test sslmode=require")
	t.Setenv("JWT_SECRET", "a-genuinely-random-secret-value")
	t.Setenv("AUDIO_SIGN_SECRET", "another-genuinely-random-value")
	t.Setenv("EMAIL_PROVIDER", "postmark")
	t.Setenv("POSTMARK_TOKEN", "pm-token")
	t.Setenv("PUBLIC_BASE_URL", "https://iconfess.app")
	t.Setenv("REDIS_ADDR", "redis:6379")
	t.Setenv("MEDIA_BASE_URL", "https://media.iconfess.app")
	t.Setenv("CLOUDFRONT_KEY_PAIR_ID", "KTEST")
	t.Setenv("CLOUDFRONT_PRIVATE_KEY_PATH", "/run/secrets/cloudfront-key.pem")
}

// TestProductionRefusesLocalStorage covers the PHASE 13 boot guard.
//
// This is the failure the guard exists to prevent: STORAGE_PROVIDER defaulted
// to "local" and main.go hard-coded it, so a production deployment booted
// healthy and served audio from the container filesystem indefinitely. Nothing
// on that path complained. But the bytes die on restart and are invisible to
// every other replica, so audio generated on one instance is unreachable from
// the next — precisely what §6 forbids.
func TestProductionRefusesLocalStorage(t *testing.T) {
	productionBase(t)
	t.Setenv("STORAGE_PROVIDER", "local")

	err := Load().Validate()
	if err == nil {
		t.Fatal("production booted with STORAGE_PROVIDER=local")
	}
	if !strings.Contains(err.Error(), "local") {
		t.Errorf("error should name the rejected provider, got: %v", err)
	}
}

func TestStagingAlsoRefusesEphemeralBibleStorage(t *testing.T) {
	productionBase(t)
	t.Setenv("ENV", "staging")
	t.Setenv("STORAGE_PROVIDER", "local")
	if err := Load().Validate(); err == nil || !strings.Contains(err.Error(), "local") {
		t.Fatalf("staging accepted local media: %v", err)
	}
}

// TestProductionRejectsHalfConfiguredS3 covers the other silent failure: naming
// S3 without a bucket, which would otherwise fail at the first upload rather
// than at boot.
func TestProductionRejectsHalfConfiguredS3(t *testing.T) {
	productionBase(t)
	t.Setenv("STORAGE_PROVIDER", "s3")
	t.Setenv("S3_BUCKET", "")

	if err := Load().Validate(); err == nil {
		t.Fatal("production accepted STORAGE_PROVIDER=s3 with no S3_BUCKET")
	}
}

// TestUnimplementedProvidersAreRefusedAtBoot covers gcs and azure, which are
// named in the schema but have no implementation. Their previous stub methods
// satisfied the interface, so the provider constructed successfully and the
// failure surfaced at the first upload instead.
func TestUnimplementedProvidersAreRefusedAtBoot(t *testing.T) {
	for _, provider := range []string{"gcs", "azure"} {
		productionBase(t)
		t.Setenv("STORAGE_PROVIDER", provider)

		if err := Load().Validate(); err == nil {
			t.Errorf("production accepted STORAGE_PROVIDER=%s", provider)
		}
	}
}

// TestDevelopmentMayUseLocalStorage keeps the guard from breaking local work.
func TestDevelopmentMayUseLocalStorage(t *testing.T) {
	t.Setenv("ENV", "development")
	t.Setenv("STORAGE_PROVIDER", "local")

	if err := Load().Validate(); err != nil {
		t.Errorf("development rejected local storage: %v", err)
	}
}

// A missing or empty runtime secret must not silently connect to a local DB
// with development credentials. POSTGRES_DSN was never read by the server.
func TestExplicitDatabaseURLRequiredOutsideDevelopment(t *testing.T) {
	for _, env := range []string{"staging", "production"} {
		t.Run(env, func(t *testing.T) {
			t.Setenv("ENV", env)
			t.Setenv("DATABASE_URL", "")
			t.Setenv("POSTGRES_DSN", "host=unused")
			c := Load()
			if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
				t.Fatalf("missing runtime DSN accepted or misreported: %v", err)
			}
		})
	}
}

// TestStagingPreviewAllowsLocalMediaAndLogEmailOnly covers the login-only
// preview: staging may boot without object storage or an email provider when
// STAGING_PREVIEW is on, but every secret, HTTPS and Redis check still holds.
func TestStagingPreviewAllowsLocalMediaAndLogEmailOnly(t *testing.T) {
	productionBase(t)
	t.Setenv("ENV", "staging")
	t.Setenv("STAGING_PREVIEW", "true")
	t.Setenv("STORAGE_PROVIDER", "local")
	t.Setenv("EMAIL_PROVIDER", "log")
	t.Setenv("MEDIA_BASE_URL", "")
	t.Setenv("CLOUDFRONT_KEY_PAIR_ID", "")
	t.Setenv("CLOUDFRONT_PRIVATE_KEY_PATH", "")
	if err := Load().Validate(); err != nil {
		t.Fatalf("staging preview with local media and log email was refused: %v", err)
	}

	for name, env := range map[string][2]string{
		"published JWT secret": {"JWT_SECRET", publishedJWTSecret},
		"http links":           {"PUBLIC_BASE_URL", "http://iconfess.onrender.com"},
		"no redis":             {"REDIS_ADDR", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(env[0], env[1])
			if err := Load().Validate(); err == nil {
				t.Fatalf("staging preview booted with %s=%q", env[0], env[1])
			}
		})
	}
}

func TestStagingPreviewIsRefusedOutsideStaging(t *testing.T) {
	productionBase(t)
	t.Setenv("STAGING_PREVIEW", "true")
	t.Setenv("STORAGE_PROVIDER", "local")
	err := Load().Validate()
	if err == nil || !strings.Contains(err.Error(), "STAGING_PREVIEW") {
		t.Fatalf("production accepted STAGING_PREVIEW: %v", err)
	}
}

// TestRedisTLSIsReadFromEnv: REDIS_TLS was documented and honoured by the
// Redis clients but never loaded, so Upstash (TLS-only) could not connect.
func TestRedisTLSIsReadFromEnv(t *testing.T) {
	t.Setenv("REDIS_TLS", "true")
	if !Load().RedisTLS {
		t.Fatal("REDIS_TLS=true did not set Config.RedisTLS")
	}
	t.Setenv("REDIS_TLS", "")
	if Load().RedisTLS {
		t.Fatal("RedisTLS is on without REDIS_TLS")
	}
}
