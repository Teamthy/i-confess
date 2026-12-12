/**
 * "Trust this device" for the two-factor step at sign-in.
 *
 * After a correct code with the box ticked, the API returns a random device
 * token once (it keeps only a hash). The browser keeps it here, keyed by
 * email, and sends it with the next sign-in for that account; while it is
 * live (7 days by default) the password alone completes the sign-in. The
 * server forgets every trusted device when the password changes or is reset,
 * when two-factor is turned off or reset, or from "Forget trusted devices".
 */
const KEY = "ic_mfa_devices";

function read(): Record<string, string> {
  try {
    return JSON.parse(localStorage.getItem(KEY) || "{}") as Record<string, string>;
  } catch {
    return {};
  }
}

export function deviceTokenFor(email: string): string | undefined {
  return read()[email.trim().toLowerCase()];
}

export function rememberDeviceToken(email: string, token: string) {
  try {
    const all = read();
    all[email.trim().toLowerCase()] = token;
    localStorage.setItem(KEY, JSON.stringify(all));
  } catch {
    // storage unavailable: the code will simply be asked for next time
  }
}

/** Drops this browser's device token for one account, or for all. */
export function forgetDeviceToken(email?: string) {
  try {
    if (!email) { localStorage.removeItem(KEY); return; }
    const all = read();
    delete all[email.trim().toLowerCase()];
    localStorage.setItem(KEY, JSON.stringify(all));
  } catch {
    // ignore
  }
}
