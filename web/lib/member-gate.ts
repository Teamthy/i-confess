/**
 * Which pages need a signed-in member.
 *
 * Owner rule (Dec 2026): the marketing home page and the section pages it
 * links to are open to everyone. Every member page (the /app product and the
 * /bible reader) needs sign-in first. Kept as one pure function so the edge
 * middleware, the client guard and the tests all use the same list.
 */

/** Member areas. Everything under these prefixes needs sign-in. */
export const MEMBER_PREFIXES = ["/app", "/bible"] as const;

/** Exceptions inside member areas: old share links that only redirect to a
 * public confession page. */
const OPEN_INSIDE_MEMBER = ["/app/shared"];

const under = (path: string, prefix: string) => path === prefix || path.startsWith(prefix + "/");

export function requiresMember(path: string): boolean {
  if (OPEN_INSIDE_MEMBER.some((p) => under(path, p))) return false;
  return MEMBER_PREFIXES.some((p) => under(path, p));
}

/** The sign-in URL that brings the visitor back to `pathAndQuery`. */
export function loginFor(pathAndQuery: string): string {
  return `/login?next=${encodeURIComponent(pathAndQuery)}`;
}
