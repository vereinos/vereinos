// Copied from modules/imkerei/web/src/lib/navigate.ts.
/** Leaves the app for a server page (sign-in). A module of its own, so tests can replace it. */
export function goTo(url: string): void {
  window.location.assign(url);
}
