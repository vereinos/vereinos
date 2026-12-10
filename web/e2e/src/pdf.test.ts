// Unit tests of pdfPages (node:test): `pnpm --filter @vereinos/e2e unit`.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { pdfPages } from './pdf.ts';

const pdf = (...objects: string[]) =>
  Buffer.from(`%PDF-1.4\n${objects.map((o, i) => `${i + 1} 0 obj\n${o}\nendobj`).join('\n')}\n%%EOF`, 'latin1');

test('pdfPages reads every page with its own MediaBox', () => {
  const buf = pdf(
    '<</Type /Catalog /Pages 2 0 R>>',
    '<</Type /Pages /Count 2 /Kids [3 0 R 4 0 R]>>',
    '<</Type /Page /Parent 2 0 R /MediaBox [0 0 841.92 594.96] /Resources <</Font <<>>>>>>',
    '<</Type /Page /Parent 2 0 R /MediaBox [0 0 594.96 841.92]>>',
  );
  assert.deepEqual(pdfPages(buf), [
    { width: 841.92, height: 594.96 },
    { width: 594.96, height: 841.92 },
  ]);
});

test('pdfPages takes the MediaBox of /Pages for a page without one', () => {
  const buf = pdf('<</Type /Pages /Count 1 /MediaBox [0 0 842 595] /Kids [2 0 R]>>', '<</Type /Page /Parent 1 0 R>>');
  assert.deepEqual(pdfPages(buf), [{ width: 842, height: 595 }]);
});

test('pdfPages throws on a PDF it cannot read instead of giving no pages', () => {
  assert.throws(() => pdfPages(pdf('<</Type /Catalog>>')), /no \/Type \/Page/);
  assert.throws(() => pdfPages(pdf('<</Type /Page>>')), /without \/MediaBox/);
});
