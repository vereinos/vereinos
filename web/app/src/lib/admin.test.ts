import { describe, expect, it } from 'vitest';
import { ADMIN_RIGHTS, hasAnyRight, isAdminPath } from './admin';
import { CORE_RIGHTS } from './roles';

describe('admin area', () => {
  it('opens with any core right, never with module rights', () => {
    const g = (admin: boolean, ...rights: string[]) => ({ admin, rights: new Set(rights) });
    expect(hasAnyRight(g(false), ADMIN_RIGHTS)).toBe(false);
    expect(hasAnyRight(g(false, 'imkerei.staende.lesen'), ADMIN_RIGHTS)).toBe(false);
    expect(hasAnyRight(g(false, 'core.system.read'), ADMIN_RIGHTS)).toBe(true);
    expect(hasAnyRight(g(true), ADMIN_RIGHTS)).toBe(true);
    // Every administration right is a core right (access.AdminRights in the core).
    for (const r of ADMIN_RIGHTS) expect(CORE_RIGHTS).toContain(r);
  });

  it.each([
    ['/verwaltung', true],
    ['/verwaltung/konten', true],
    ['/verwaltungen', false],
    ['/', false],
    ['/benachrichtigungen', false],
  ])('%s lies in the administration: %s', (path, want) => {
    expect(isAdminPath(path)).toBe(want);
  });
});
