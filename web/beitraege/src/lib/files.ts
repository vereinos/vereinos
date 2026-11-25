// The file for the bank comes as Blob (lib/api.ts) and is never stored:
// it lives only in the download of the user, its object URL is revoked
// right after. Pages to print open through @vereinos/ui/lib/printout.

/** Saves blob as file name through a link with download; the object URL is revoked right after the click. */
export function saveFile(blob: Blob, name: string): void {
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = name;
  a.rel = 'noopener';
  a.hidden = true;
  document.body.append(a);
  try {
    a.click();
  } finally {
    a.remove();
    // After the click the browser has the download; a task later the URL goes.
    window.setTimeout(() => URL.revokeObjectURL(url), 0);
  }
}
