/** Loads the current page again from the server. Own module so tests can replace it. */
export function reloadPage(): void {
  window.location.reload();
}
