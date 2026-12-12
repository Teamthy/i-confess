/** @type {import('next').NextConfig} */
// The Go API is proxied same-origin so browser code never needs to know where
// the API runs: /api/* and signed /media/* forward to IC_API_URL. Relative URLs
// only, so the app works behind any preview or production host (same pattern as
// apps/web).
const apiOrigin = process.env.IC_API_URL || "http://127.0.0.1:8080";

const isDev = process.env.NODE_ENV !== "production";

// Content-Security-Policy. The sign-in token is kept in localStorage, so the
// policy's job is to make an injected script unable to load more code or send
// that token anywhere: scripts and API calls are same-origin only.
//   - script-src keeps 'unsafe-inline' because Next's bootstrap and the theme
//     script in app/layout.tsx are inline; a nonce would force every page to
//     render dynamically. No third-party script origin is allowed.
//   - connect-src 'self': all API traffic goes through the /api proxy.
//   - img/media allow any https origin because signed audio comes from the
//     media host (R2/CloudFront) once STORAGE_PROVIDER=s3.
//   - fonts: Google Fonts stylesheet and files.
// Dev adds 'unsafe-eval' and websockets for React refresh and HMR.
const csp = [
  "default-src 'self'",
  `script-src 'self' 'unsafe-inline'${isDev ? " 'unsafe-eval'" : ""}`,
  "style-src 'self' 'unsafe-inline' https://fonts.googleapis.com",
  "font-src 'self' data: https://fonts.gstatic.com",
  "img-src 'self' data: blob: https:",
  "media-src 'self' data: blob: https:",
  `connect-src 'self'${isDev ? " ws: wss:" : ""}`,
  "worker-src 'self' blob:",
  "manifest-src 'self'",
  "frame-src 'none'",
  "frame-ancestors 'none'",
  "object-src 'none'",
  "base-uri 'self'",
  "form-action 'self'",
].join("; ");

const nextConfig = {
  reactStrictMode: true,
  // The round "N" badge Next shows in the corner during `next dev` is not part
  // of the product and confused reviewers of the dev build; production never
  // shows it either way.
  devIndicators: false,
  // ESLint runs during `next build`: errors fail the build, warnings do not.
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
          { key: "Content-Security-Policy", value: csp },
          ...(isDev ? [] : [{ key: "Strict-Transport-Security", value: "max-age=31536000; includeSubDomains" }]),
        ],
      },
    ];
  },
};
export default nextConfig;
