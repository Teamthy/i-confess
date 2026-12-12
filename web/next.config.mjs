/** @type {import('next').NextConfig} */
// The Go API is proxied same-origin so browser code never needs to know where
// the API runs: /api/* and signed /media/* forward to IC_API_URL. Relative URLs
// only, so the app works behind any preview or production host (same pattern as
// apps/web).
const apiOrigin = process.env.IC_API_URL || "http://127.0.0.1:8080";

const nextConfig = {
  reactStrictMode: true,
  // The dev server's floating "N" badge sat over the account row in the app
  // sidebar (and in every preview screenshot). Build errors still show in the
  // dev overlay; only the idle badge is hidden. Production never had it.
  devIndicators: false,
  // ESLint is newly introduced; pre-existing issues in the codebase are
  // reported by `npm run lint` but do not block the build. Follow-up work
  // will address them incrementally. New code should be ESLint-clean.
  eslint: {
    ignoreDuringBuilds: true,
  },
  // Development only: the sandbox preview serves the dev server through a
  // proxied host, and Next refuses cross-origin dev asset requests it has not
  // been told about. Production builds are unaffected.
  allowedDevOrigins: ["*.e2b.app", "*.app.github.dev", "localhost", "127.0.0.1"],
  async rewrites() {
    return [
      { source: "/500", destination: "/sys500" },
      { source: "/api/:path*", destination: `${apiOrigin}/:path*` },
      { source: "/media/:path*", destination: `${apiOrigin}/media/:path*` },
    ];
  },
  async headers() {
    return [
      {
        source: "/(.*)",
        headers: [
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "X-Frame-Options", value: "DENY" },
          { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
          { key: "Permissions-Policy", value: "camera=(), geolocation=()" },
        ],
      },
    ];
  },
};
export default nextConfig;
