// cspTileLayer in components/map-surface.tsx overrides private methods of
// Leaflet 1.9.4. This test turns red when an update of Leaflet changes the
// version or drops one of them, before the browser check finds data: GIFs.
import type * as Leaflet from 'leaflet';
import { describe, expect, it } from 'vitest';
import pkg from '../package.json';

const PINNED = '1.9.4';
const HINT = 'cspTileLayer in components/map-surface.tsx overrides private methods of Leaflet ' + PINNED;

interface LeafletLike {
  version: string;
  GridLayer: { prototype: object };
  TileLayer: { prototype: object };
}

/** What keeps cspTileLayer from working with L, each with the hint. */
function problems(L: LeafletLike, pinned: string | undefined): string[] {
  const out: string[] = [];
  if (pinned !== PINNED) out.push(`package.json pins leaflet ${pinned}, not exactly ${PINNED}: check ${HINT}`);
  if (L.version !== PINNED) out.push(`Leaflet is ${L.version}, not ${PINNED}: check ${HINT}`);
  const methods: [string, object, string][] = [
    ['L.GridLayer.prototype', L.GridLayer.prototype, '_removeTile'],
    ['L.TileLayer.prototype', L.TileLayer.prototype, '_abortLoading'],
  ];
  for (const [owner, proto, name] of methods) {
    if (typeof (proto as Record<string, unknown>)[name] !== 'function') {
      out.push(`${owner}.${name} is no function: adapt ${HINT}`);
    }
  }
  return out;
}

async function realLeaflet(): Promise<LeafletLike> {
  const mod = await import('leaflet');
  return ((mod as { default?: typeof Leaflet }).default ?? mod) as unknown as LeafletLike;
}

describe('private methods of Leaflet that cspTileLayer overrides', () => {
  it('are there in the Leaflet the module pins', async () => {
    expect(problems(await realLeaflet(), pkg.dependencies.leaflet)).toEqual([]);
  });

  describe('turn the guard red', () => {
    const double = (over: Partial<{ version: string; removeTile: unknown; abortLoading: unknown }> = {}): LeafletLike => ({
      version: over.version ?? PINNED,
      GridLayer: { prototype: { _removeTile: 'removeTile' in over ? over.removeTile : () => {} } },
      TileLayer: { prototype: { _abortLoading: 'abortLoading' in over ? over.abortLoading : () => {} } },
    });

    it('not for a double like 1.9.4', () => {
      expect(problems(double(), PINNED)).toEqual([]);
    });

    it.each([
      ['without _abortLoading', double({ abortLoading: undefined }), PINNED, 'L.TileLayer.prototype._abortLoading'],
      ['without _removeTile', double({ removeTile: undefined }), PINNED, 'L.GridLayer.prototype._removeTile'],
      ['with another version', double({ version: '1.9.5' }), PINNED, 'Leaflet is 1.9.5'],
      ['with a range in package.json', double(), '^1.9.4', 'pins leaflet ^1.9.4'],
    ])('%s', (_, L, pinned, want) => {
      const found = problems(L, pinned);
      expect(found).toHaveLength(1);
      expect(found[0]).toContain(want);
      expect(found[0]).toContain('cspTileLayer in components/map-surface.tsx');
    });
  });
});
