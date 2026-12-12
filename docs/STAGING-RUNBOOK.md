# Staging Runbook — iCONFESS

> **Not the live setup.** As of 12 December 2026 the API runs on Render and the database on
> Supabase ([RENDER.md](RENDER.md), [SUPABASE.md](SUPABASE.md)). This document describes the
> AWS/Kubernetes path, which is kept for when the service moves there.

Operating procedures for the `iconfess-staging` environment. Staging mirrors
production as closely as possible and is the gate before any change reaches
`iconfess-prod`.

## Environment

| Item | Value |
|------|-------|
| Namespace | `iconfess-staging` |
| GitHub environment | `staging` |
| Required reviewers | See CODEOWNERS |
| Backend image | `ghcr.io/teamthy/i-confess@sha256:<digest>` |
| Database | PostgreSQL 17 (managed) |
| Cache | Redis 7 |

## Release path

Every change to staging follows the same path:

1. **PR opens** on `arena/*` or `main` branches targeting `main`.
2. **CI runs** all required checks: backend build/vet/test against PostgreSQL,
   Flutter/Dart, design tokens, container build, Kubernetes validation,
   CloudFormation lint, Trivy filesystem scan, web typecheck/build/test,
   Dart analyze/test, voice-engine tests.
3. **Required reviewers approve** (CODEOWNERS governs who must review which
   paths).
4. **PR merges to main**.
5. **Deploy workflow** runs manually against `iconfess-staging` with a
   full `sha256:` image digest (never `latest`).
6. **Post-deploy verification** (Section: Smoke tests).

Never deploy directly to production. Staging must be green first.

## Deploying to staging

The Deploy workflow is triggered manually (workflow_dispatch) or by a `v*`
tag. It requires:

- A full `sha256:` image digest (not a tag)
- The `staging` GitHub environment with its required reviewer approvals
- AWS credentials via GitHub OIDC

### Deploy workflow steps

1. **Build production image** — `docker build --tag iconfess:ci server`
2. **Assert non-root runtime** — container user must be `10001:10001`
3. **Check release ordering, credential isolation and media edge policy** —
   `python -m unittest discover -s scripts -p 'test_deploy_backend.py'`
   and `test_media_edge.py`
4. **Validate Kubernetes manifests** — `kubeconform -strict` on
   `server/k8s/`
5. **Lint CloudFormation** — `cfn-lint` on
   `infrastructure/media-cloudfront.yaml`
6. **Scan filesystem** — Trivy fs scan, severity CRITICAL/HIGH

The workflow then:
1. Runs a one-off **migration Job** against `iconfess-staging`
2. Waits for the migration to complete
3. Rolls out the backend Deployment with the approved digest
4. Verifies the rolled-out image matches the digest

### Migration gate

Before the backend rolls out, a migration Job runs first. Read
[MIGRATION-ROLE-SEPARATION.md](MIGRATION-ROLE-SEPARATION.md) for the full
procedure, including:

- Secret references and grants
- First install vs. subsequent releases
- `DB_ROLE_SPLIT_READY` flag
- Legacy replica handling
- Failure handling and safe rollback
- Never replacing the migration gate with a direct manifest apply

## Configuration

### Required environment variables

Set these in the staging environment's runtime secrets (never in Git):

| Variable | Purpose |
|----------|---------|
| `DATABASE_URL` | PostgreSQL connection string for the backend |
| `MIGRATION_DATABASE_URL` | Connection string for the migration Job only |
| `REDIS_ADDR` | Redis address for cache invalidation |
| `IC_API_URL` | Public API base URL for web/mobile clients |
| `MEDIA_BASE_URL` | CloudFront/S3 media origin |
| `CLOUDFRONT_KEY_PAIR_ID` | CloudFront trusted key group ID |
| `CLOUDFRONT_PRIVATE_KEY_PATH` | Path to mounted private key |
| `S3_BUCKET` | Media bucket name |
| `S3_REGION` | Media bucket region |
| `STORAGE_PROVIDER` | `s3` for production-like staging |
| `JWT_SECRET` | Signing key for session tokens |
| `TOKEN_TTL` | Session token lifetime |

See `server/.env.example` and `server/internal/config/config.go` for the full
list.

### Secrets

Runtime secrets are mounted as files under `/run/secrets/` and referenced in
the Kubernetes manifests. Never store secrets in environment variables that
are visible in `kubectl describe` or `kubectl get env`.

## Smoke tests (post-deploy)

After every staging deployment, verify:

1. **Health endpoints**
   ```bash
   curl https://staging.iconfess.app/healthz
   curl https://staging.iconfess.app/health/live
   curl https://staging.iconfess.app/health/ready
   ```
   All must return `200 OK`.

2. **OpenAPI spec**
   ```bash
   curl https://staging.iconfess.app/openapi.json
   ```
   Must return valid JSON with all documented routes.

3. **Auth flow**
   - Register a new account → verify email → sign in → `/me` returns the user
   - Password reset flow end-to-end

4. **Confession flow**
   - Create a personal confession → it appears in `/v1/me/confessions`
   - Read the confession → title and text match what was created

5. **Database readiness**
   - Migration Job completed successfully
   - Backend Deployment rolled out with the correct digest
   - No legacy replica pods still running

## Rollback

If a staging deployment causes a regression:

1. **Revert the backend** — redeploy the previous known-good image digest:
   ```bash
   # Via the Deploy workflow, using the previous digest
   ```
2. **Do not roll back migrations** — migrations are forward-only. If a
   migration caused the issue, fix it forward with a new migration.
3. **Investigate** — check pod logs, migration Job output, and database
   state before redeploying.

## Bible text loading

Staging does not have Bible text until loaded. Run once per environment
(and again when the registry gains an edition):

```bash
# Via the Deploy workflow, operation: load-bible
```

The Bible load Job fetches registered public-domain sources, verifies
checksums, and loads text using the migration role's Secret. It is idempotent:
re-running with the same digest skips already-loaded editions.

## Media (private playback)

Staging uses private S3 + CloudFront for media. Before enabling media
delivery in staging:

1. Follow [MEDIA-EDGE-VERIFICATION.md](MEDIA-EDGE-VERIFICATION.md) to verify
   deployed policies, private legacy objects, range reads, warm-cache
   signature enforcement, expiry, and direct S3 denial.
2. For direct-R2 mode, follow [R2-STAGING-PLAYBACK.md](R2-STAGING-PLAYBACK.md).

Neither check is a production deployment step.

## CI required checks for staging

The following CI jobs must be green before a staging deploy:

| Job | What it verifies |
|-----|------------------|
| Build, vet & test | Go build, vet, race tests against PostgreSQL |
| Flutter analyze & test | Mobile client |
| Voice engine worker | Python TTS worker tests + pip-audit |
| Container and deployment checks | Image build, non-root, k8s, CFN, Trivy |
| Typecheck & build (web) | Next.js typecheck, lint, tests, build |
| Dart test (clients/dart) | Dart SDK analyze + test |

## Related documents

- [DEPLOYMENT.md](DEPLOYMENT.md) — production release path and Bible loading
- [MIGRATION-ROLE-SEPARATION.md](MIGRATION-ROLE-SEPARATION.md) — migration gate procedure
- [MEDIA-EDGE-VERIFICATION.md](MEDIA-EDGE-VERIFICATION.md) — private media verification
- [R2-STAGING-PLAYBACK.md](R2-STAGING-PLAYBACK.md) — direct-R2 playback check
- [OPEN-WORK-RECONCILIATION.md](OPEN-WORK-RECONCILIATION.md) — open work items
