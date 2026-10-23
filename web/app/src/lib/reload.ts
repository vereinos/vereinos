/** Loads the current page again from the server. Own module so tests can replace it. */
export function reloadPage(): void {
  window.location.reload();
}

/** Leaves the app for a path the core serves itself (e.g. the OIDC provider). */
export function goTo(path: string): void {
  window.location.assign(path);
}
