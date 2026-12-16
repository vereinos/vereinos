// Unit tests of the app icons of every web UI (node:test, no browser):
// `pnpm --filter @vereinos/e2e unit`, run by scripts/check. The icons come
// from docs/marke/symbol.svg via scripts/brand-icons.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { copyFileSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, existsSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { iconProblems, pngInfo, svgProblems } from './icons.ts';

const WEB = fileURLToPath(new URL('../../', import.meta.url));
const ROOT = path.join(WEB, '..');
const withManifest = (dir: string) => existsSync(path.join(dir, 'public', 'manifest.webmanifest'));
// The web UIs by their folder from the root: the core under web/, the
// modules under modules/<id>/web.
const SURFACES = [
  ...readdirSync(WEB).map((d) => path.join('web', d)),
  ...readdirSync(path.join(ROOT, 'modules')).map((id) => path.join('modules', id, 'web')),
]
  .filter((d) => withManifest(path.join(ROOT, d)))
  .map((d) => d.split(path.sep).join('/'))
  .sort();

test('every web UI with a manifest is checked', () => {
  const modules = ['beitraege', 'chat', 'finanzen', 'imkerei', 'spenden'].map((id) => `modules/${id}/web`);
  assert.deepEqual(SURFACES, [...modules, 'web/app']);
});

for (const surface of SURFACES) {
  test(`${surface}: every icon exists, PNG sizes match, maskable and apple-touch-icon are there`, () => {
    assert.deepEqual(iconProblems(path.join(ROOT, surface)), []);
  });
}

test('the icon.svg of all web UIs are the same file as docs/marke/symbol.svg', () => {
  const symbol = readFileSync(path.join(ROOT, 'docs', 'marke', 'symbol.svg'));
  for (const surface of SURFACES) {
    assert.ok(readFileSync(path.join(ROOT, surface, 'public', 'icon.svg')).equals(symbol), `${surface}/public/icon.svg differs`);
  }
  assert.deepEqual(svgProblems(symbol.toString('utf8')), []);
});

test('svgProblems finds scripts, external references and text', () => {
  assert.deepEqual(svgProblems('<svg><script>x</script></svg>'), ['script']);
  assert.deepEqual(svgProblems('<svg><rect onload="x"/></svg>'), ['script']);
  assert.deepEqual(svgProblems('<svg><image href="https://x.example/a.png"/></svg>'), ['reference']);
  assert.deepEqual(svgProblems('<svg><text>VereinOS</text></svg>'), ['text']);
  assert.deepEqual(svgProblems('<svg><path stroke-linejoin="round" d="M0 0"/></svg>'), []);
});

test('pngInfo reads the IHDR and refuses other files', () => {
  const app = path.join(WEB, 'app', 'public');
  assert.deepEqual(pngInfo(readFileSync(path.join(app, 'icon-192.png'))), { width: 192, height: 192, alpha: false });
  assert.throws(() => pngInfo(Buffer.from('<svg/>')), /not a PNG/);
  // Only the signature and an IHDR of 180x180 with colour type 6 (RGBA).
  const ihdr = Buffer.alloc(33);
  Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]).copy(ihdr);
  ihdr.writeUInt32BE(13, 8);
  ihdr.write('IHDR', 12, 'latin1');
  ihdr.writeUInt32BE(180, 16);
  ihdr.writeUInt32BE(180, 20);
  ihdr[24] = 8;
  ihdr[25] = 6;
  assert.deepEqual(pngInfo(ihdr), { width: 180, height: 180, alpha: true });
});

/** A copy of web/app with only index.html and public/, to break on purpose. */
function fixture(): string {
  const dir = mkdtempSync(path.join(tmpdir(), 'vos-icons-'));
  const src = path.join(WEB, 'app');
  mkdirSync(path.join(dir, 'public'));
  copyFileSync(path.join(src, 'index.html'), path.join(dir, 'index.html'));
  for (const f of readdirSync(path.join(src, 'public'))) copyFileSync(path.join(src, 'public', f), path.join(dir, 'public', f));
  return dir;
}

test('the fixture passes before it is broken', () => {
  const dir = fixture();
  try {
    assert.deepEqual(iconProblems(dir), []);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});

test('a missing file, wrong sizes and a missing apple-touch-icon fail', () => {
  const dir = fixture();
  try {
    rmSync(path.join(dir, 'public', 'icon-maskable-512.png'));
    copyFileSync(path.join(dir, 'public', 'icon-192.png'), path.join(dir, 'public', 'icon-512.png'));
    rmSync(path.join(dir, 'public', 'apple-touch-icon.png'));
    assert.deepEqual(iconProblems(dir), [
      '/icon-512.png: sizes 512x512, the PNG is 192x192',
      '/icon-maskable-512.png: no file in public/',
      'no PNG icon of 512x512',
      'apple-touch-icon.png: no file in public/',
    ]);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});

test('a manifest without maskable icon and an index.html without apple-touch-icon fail', () => {
  const dir = fixture();
  try {
    const manifest = path.join(dir, 'public', 'manifest.webmanifest');
    writeFileSync(manifest, readFileSync(manifest, 'utf8').replace('"maskable"', '"any"'));
    const html = path.join(dir, 'index.html');
    writeFileSync(html, readFileSync(html, 'utf8').replace(/\s*<link rel="apple-touch-icon"[^>]*>/, ''));
    assert.deepEqual(iconProblems(dir), ['no icon with purpose maskable', 'index.html links no /apple-touch-icon.png']);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});
