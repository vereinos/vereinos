import { describe, expect, it } from 'vitest';
import { RIGHT_HELP, RIGHT_READ, RIGHT_WRITE } from '@/types';
import { canEditAt, mayEdit } from './rights';

describe('canEditAt', () => {
  it.each([
    ['write, own', [RIGHT_READ, RIGHT_WRITE], 'OWNER', true],
    ['write, editor', [RIGHT_READ, RIGHT_WRITE], 'EDITOR', true],
    ['write, viewer', [RIGHT_READ, RIGHT_WRITE], 'VIEWER', false],
    ['help, editor', [RIGHT_HELP], 'EDITOR', true],
    ['help, viewer', [RIGHT_HELP], 'VIEWER', false],
    // The server lets the help right work at shared apiaries only.
    ['read and help, own', [RIGHT_READ, RIGHT_HELP], 'OWNER', false],
    ['read and help, editor', [RIGHT_READ, RIGHT_HELP], 'EDITOR', true],
    ['read only, editor', [RIGHT_READ], 'EDITOR', false],
    ['help, unknown role', [RIGHT_HELP], undefined, false],
  ])('%s', (_, rights, role, want) => {
    expect(canEditAt(rights, role)).toBe(want);
  });
});

describe('mayEdit', () => {
  it.each([
    [[RIGHT_WRITE], true],
    [[RIGHT_HELP], true],
    [[RIGHT_READ], false],
    [[], false],
  ])('%j → %s', (rights, want) => {
    expect(mayEdit(rights)).toBe(want);
  });
});
