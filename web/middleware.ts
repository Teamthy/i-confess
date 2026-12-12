import { NextResponse, type NextRequest } from "next/server";
import { loginFor, requiresMember } from "@/lib/member-gate";

/**
 * Send a signed-out visitor to /login before a member page renders.
 *
 * The check is the `ic_signed_in` presence cookie that AuthProvider sets with
 * the session (lib/auth-context.tsx). It is not a credential: the access token
 * never leaves the browser's storage, so this cannot prove who someone is.
 * It only keeps signed-out visitors out of member pages without a flash of
 * them. The API refuses member data without a valid token, and the client
 * guard in AppShell catches a stale flag.
 */
export function middleware(req: NextRequest) {
  if (process.env.NEXT_PUBLIC_STATIC_DEMO === "1") return NextResponse.next();
  const { pathname, search } = req.nextUrl;
  if (!requiresMember(pathname)) return NextResponse.next();
  if (req.cookies.get("ic_signed_in")?.value === "1") return NextResponse.next();
  const url = req.nextUrl.clone();
  const target = new URL(loginFor(pathname + search), req.nextUrl.origin);
  url.pathname = target.pathname;
  url.search = target.search;
  return NextResponse.redirect(url);
}

export const config = { matcher: ["/app/:path*", "/bible/:path*", "/app", "/bible"] };
