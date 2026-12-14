import { existsSync, readFileSync } from 'node:fs';
import path from 'node:path';

const PNG_SIGNATURE = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);

/** Width, height and whether a PNG can be transparent, from its chunks. */
export interface PngInfo {
  width: number;
  height: number;
  alpha: boolean;
}

/** Reads the IHDR of a PNG (and looks for tRNS); throws if it is no PNG. */
export function pngInfo(buf: Buffer): PngInfo {
  if (buf.length < 33 || !buf.subarray(0, 8).equals(PNG_SIGNATURE) || buf.toString('latin1', 12, 16) !== 'IHDR') {
    throw new Error('not a PNG');
  }
  const colorType = buf[25]!;
  let alpha = colorType === 4 || colorType === 6;
  for (let at = 8; at + 8 <= buf.length; ) {
    const length = buf.readUInt32BE(at);
    const type = buf.toString('latin1', at + 4, at + 8);
    if (type === 'tRNS') alpha = true;
    if (type === 'IEND') break;
    at += 12 + length;
  }
  return { width: buf.readUInt32BE(16), height: buf.readUInt32BE(20), alpha };
}

interface ManifestIcon {
  src?: string;
  sizes?: string;
  type?: string;
  purpose?: string;
}

/**
 * Problems with the icons of one web UI: `dir` holds index.html and
 * public/ with manifest.webmanifest. Empty when all is well.
 */
export function iconProblems(dir: string): string[] {
  const problems: string[] = [];
  const pub = path.join(dir, 'public');
  const file = (src: string) => path.join(pub, src.replace(/^\//, ''));
  const manifest = JSON.parse(readFileSync(path.join(pub, 'manifest.webmanifest'), 'utf8')) as { icons?: ManifestIcon[] };
  const icons = manifest.icons ?? [];
  const pngSizes = new Set<string>();
  for (const icon of icons) {
    const src = icon.src ?? '';
    if (!src.startsWith('/') || src.includes('..') || !existsSync(file(src))) {
      problems.push(`${src}: no file in public/`);
      continue;
    }
    if (icon.type !== 'image/png') continue;
    let info: PngInfo;
    try {
      info = pngInfo(readFileSync(file(src)));
    } catch {
      problems.push(`${src}: not a PNG`);
      continue;
    }
    const actual = `${info.width}x${info.height}`;
    if (icon.sizes !== actual) problems.push(`${src}: sizes ${icon.sizes ?? '(none)'}, the PNG is ${actual}`);
    else pngSizes.add(actual);
  }
  if (!icons.some((i) => (i.purpose ?? '').split(/\s+/).includes('maskable'))) problems.push('no icon with purpose maskable');
  for (const size of ['192x192', '512x512']) {
    if (!pngSizes.has(size)) problems.push(`no PNG icon of ${size}`);
  }
  const html = readFileSync(path.join(dir, 'index.html'), 'utf8');
  if (!/<link\s+rel="apple-touch-icon"\s+href="\/apple-touch-icon\.png"/.test(html)) {
    problems.push('index.html links no /apple-touch-icon.png');
  }
  const touch = file('/apple-touch-icon.png');
  if (!existsSync(touch)) {
    problems.push('apple-touch-icon.png: no file in public/');
  } else {
    try {
      const info = pngInfo(readFileSync(touch));
      if (info.width !== 180 || info.height !== 180) problems.push(`apple-touch-icon.png is ${info.width}x${info.height}, not 180x180`);
      if (info.alpha) problems.push('apple-touch-icon.png can be transparent');
    } catch {
      problems.push('apple-touch-icon.png: not a PNG');
    }
  }
  return problems;
}

/** Problems of a static SVG icon: scripts, external references, text. */
export function svgProblems(svg: string): string[] {
  const problems: string[] = [];
  if (/<script|\bon[a-z]+\s*=/i.test(svg)) problems.push('script');
  if (/\bhref\s*=|url\(|<image|<use|<foreignObject/i.test(svg)) problems.push('reference');
  if (/<text\b/i.test(svg)) problems.push('text');
  return problems;
}
