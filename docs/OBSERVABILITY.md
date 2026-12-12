# Observability — §66

> **Live service (Render, 12 Dec 2026):** none of the production items below (OTel exporter, Sentry, Grafana) are set up, and there is no uptime alert. Render's own logs and metrics are the only signal. Minimum before launch: an uptime check on `/health/ready` and an error tracker.

**Request:** `RequestIDMiddleware`+`tracing.Middleware` (W3C traceparent) → `X-Request-Id`+`traceparent`+`X-Trace-Id` on every response; `logRequests` logs `req_id`.
**Metrics:** `GET /metrics` Prom or JSON `{counters, cache{hit_rate}, trace_id}` (`AuthMetrics`+`cache.Meter`), `GET /v1/admin/metrics` counters, `GET /healthz|/health/live|/health/ready` subsystems.
**Traces:** `tracing.TraceIDFromContext`, `StartSpan` for jobs; prod TODO OTel SDK exporter + Sentry + Grafana dashboards (request/DB/Redis/queue, cache hit-rate >85%, failures).
**Analytics:** `POST /v1/analytics/batch` (user, allowlist 13 `app_opened→subscription_cancelled`, strips PII, `202 {accepted}`), mobile `Analytics.I.track` debug log, web `sitemap`/`robots`+JSON-LD, `next.config` Server-Timing.
