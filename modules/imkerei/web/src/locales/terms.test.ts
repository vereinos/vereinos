import { describe, expect, it } from 'vitest';
import de from './de.json';
import en from './en.json';

// Glossary (W6): honey from harvests is a honey batch (Honigcharge), a
// veterinary medicine has a medicine batch (Charge des Mittels), finished
// goods in stock count per lot (Los). The bare word must not come back.

function values(node: unknown, path = ''): [string, string][] {
  if (typeof node === 'string') return [[path, node]];
  if (node && typeof node === 'object') {
    return Object.entries(node).flatMap(([k, v]) => values(v, path ? `${path}.${k}` : k));
  }
  return [];
}

describe('imkerei terms', () => {
  it('de says "Charge" only for the medicine', () => {
    const wrong = values(de).filter(([, v]) =>
      [...v.matchAll(/\bChargen?\b/g)].some((m) => !/^Chargen? (des Mittels|der Mittel)\b/.test(v.slice(m.index))),
    );
    expect(wrong).toEqual([]);
  });

  it('de calls honey a Honigcharge and stock of finished goods a Los', () => {
    const flat = Object.fromEntries(values(de));
    expect(flat['honey.create.button']).toBe('Neue Honigcharge');
    expect(flat['honey.field.lotNumber']).toBe('Losnummer');
    expect(flat['inventory.honeyLots.title']).toContain('Lose');
  });

  it('en says "batch" only as honey batch, medicine batch or batch inspection', () => {
    const wrong = values(en).filter(([, v]) => {
      // The short heading form "Batch" (with the number) where space is tight.
      if (/^Batch( \{\{lot\}\})?$/.test(v)) return false;
      return [...v.matchAll(/\bbatch(es)?\b/gi)].some((m) => {
        const before = v.slice(0, m.index).toLowerCase();
        const rest = v.slice(m.index).toLowerCase();
        return !before.endsWith('honey ') && !before.endsWith('medicine ') && !/^batch inspections?\b/.test(rest);
      });
    });
    expect(wrong).toEqual([]);
  });
});
