import { useMemo } from 'react';

/** Modules of quiet zone around the code, as the QR standard asks. */
const QUIET = 4;

interface QRCodeProps {
  size: number;
  /** base64 bit field, row by row, first module in the highest bit */
  modules: string;
  label: string;
}

/**
 * Draws a QR code the core encoded. Always dark on light (--vos-qr-fg on
 * --vos-qr-bg), also in dark mode, because not every app reads inverted
 * codes.
 */
export function QRCode({ size, modules, label }: QRCodeProps) {
  const path = useMemo(() => {
    let bits: string;
    try {
      bits = atob(modules);
    } catch {
      return '';
    }
    let d = '';
    for (let y = 0; y < size; y++) {
      for (let x = 0; x < size; x++) {
        const i = y * size + x;
        if (bits.charCodeAt(i >> 3) & (0x80 >> (i & 7))) d += `M${x + QUIET} ${y + QUIET}h1v1h-1z`;
      }
    }
    return d;
  }, [size, modules]);
  const full = size + 2 * QUIET;
  return (
    <svg
      role="img"
      aria-label={label}
      viewBox={`0 0 ${full} ${full}`}
      shapeRendering="crispEdges"
      className="size-64 max-w-full rounded-small bg-qr-bg"
    >
      <rect width={full} height={full} className="fill-qr-bg" />
      <path d={path} className="fill-qr-fg" />
    </svg>
  );
}
