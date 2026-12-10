/** Width and height of a page of a PDF in points. */
export interface PdfPage {
  width: number;
  height: number;
}

const MEDIA_BOX = /\/MediaBox\s*\[\s*(-?[\d.]+)\s+(-?[\d.]+)\s+(-?[\d.]+)\s+(-?[\d.]+)\s*\]/;

/**
 * The pages of a PDF as Chromium (Skia) writes it with page.pdf: every
 * object /Type /Page with its /MediaBox, or the one of /Pages it inherits.
 * Skia writes these dictionaries uncompressed, so no PDF library is needed;
 * a PDF this cannot read throws instead of giving 0 pages.
 */
export function pdfPages(buf: Buffer): PdfPage[] {
  const text = buf.toString('latin1');
  const objects = [...text.matchAll(/\d+\s+\d+\s+obj\b([\s\S]*?)\bendobj/g)].map((m) => m[1]!);
  const box = (body: string): PdfPage | undefined => {
    const m = MEDIA_BOX.exec(body);
    if (!m) return undefined;
    const [x0, y0, x1, y1] = m.slice(1, 5).map(Number) as [number, number, number, number];
    return { width: Math.abs(x1 - x0), height: Math.abs(y1 - y0) };
  };
  const inherited = objects.filter((o) => /\/Type\s*\/Pages\b/.test(o)).map(box).find(Boolean);
  const pages = objects
    .filter((o) => /\/Type\s*\/Page(?![A-Za-z])/.test(o))
    .map((o) => {
      const b = box(o) ?? inherited;
      if (!b) throw new Error('PDF page without /MediaBox');
      return b;
    });
  if (pages.length === 0) throw new Error('no /Type /Page in the PDF');
  return pages;
}
