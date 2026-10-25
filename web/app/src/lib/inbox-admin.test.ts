import { describe, expect, it } from 'vitest';
import { checkFile, MAX_FILE_SIZE, parseDocuments, parsePrintList, uploadFilename } from './inbox-admin';

describe('checkFile', () => {
  it.each([
    [{ name: 'a.pdf', size: 1 }, undefined],
    [{ name: 'A.PDF', size: MAX_FILE_SIZE }, undefined],
    [{ name: 'a.pdf', size: MAX_FILE_SIZE + 1 }, 'size'],
    [{ name: 'a.pdf', size: 0 }, 'empty'],
    [{ name: 'a.pdf.exe', size: 1 }, 'type'],
  ])('%j → %s', (file, want) => {
    expect(checkFile(file)).toBe(want);
  });
});

describe('uploadFilename', () => {
  it('keeps short names and shortens long ones to 100 characters ending in .pdf', () => {
    expect(uploadFilename('Einladung.pdf')).toBe('Einladung.pdf');
    const long = uploadFilename(`${'ä'.repeat(150)}.pdf`);
    expect([...long]).toHaveLength(100);
    expect(long.endsWith('.pdf')).toBe(true);
    expect(uploadFilename('a/b\\c.pdf')).toBe('a_b_c.pdf');
  });
});

describe('parsers', () => {
  it('leave out entries that do not fit', () => {
    expect(parsePrintList({ items: [{ id: 'x' }, { id: 'd', documentId: 'doc', deliveredAt: '2026-10-20T08:00:00Z', reason: 'odd' }] })).toEqual([
      expect.objectContaining({ id: 'd', documentId: 'doc', givenName: '' }),
    ]);
    expect(parsePrintList({ items: [{ id: 'd', documentId: 'doc', deliveredAt: '2026-10-20T08:00:00Z', reason: 'odd' }] })[0]).not.toHaveProperty('reason');
    expect(parseDocuments({ items: [{ id: 'doc', source: 'core.board', createdAt: '2026-10-20T08:00:00Z', digital: -1 }] })[0]).toMatchObject({
      digital: 0,
      recipients: 0,
    });
    expect(() => parseDocuments({})).toThrow();
  });
});
