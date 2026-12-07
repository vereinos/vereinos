import { describe, expect, it } from 'vitest';
import {
  clearNextSteps,
  clearPendingInstall,
  nextSteps,
  nextStepsModules,
  readNextSteps,
  readPendingInstall,
  onlyOpenLeft,
  stepsDone,
  updateNextSteps,
  writeNextSteps,
  writePendingInstall,
} from './module-next-steps';
import type { ModuleSetup } from './modules';

const setup = (state: ModuleSetup['state']): ModuleSetup => ({ state, url: '/einrichten', allowed: true });
const URL = 'https://kasse.verein.example/';

describe('nextSteps', () => {
  it.each<[string, { setup?: ModuleSetup; url: string | null }, string[], boolean, Record<string, boolean> | null, string]>([
    ['nothing to do', { url: null }, [], false, {}, ''],
    ['settings only with a setup wizard', { setup: setup('open'), url: null }, [], false, {}, 'setup:false'],
    ['settings done', { setup: setup('done'), url: null }, [], false, {}, 'setup:true'],
    ['settings put off are not done', { setup: setup('dismissed'), url: null }, [], false, {}, 'setup:false'],
    ['roles only when taken over', { url: null }, ['a', 'b'], false, { a: true }, 'roles:false'],
    ['roles done when each has someone', { url: null }, ['a', 'b'], false, { a: true, b: true }, 'roles:true'],
    ['roles unknown without core.roles.read', { url: null }, ['a'], false, null, 'roles:null'],
    ['open only with a surface', { url: URL }, [], false, {}, 'open:false'],
    ['open done once clicked', { url: URL }, [], true, {}, 'open:true'],
    ['all three in order', { setup: setup('later'), url: URL }, ['a'], true, { a: false }, 'setup:false roles:false open:true'],
  ])('%s', (_, m, roles, opened, holders, want) => {
    const got = nextSteps(m, { roles, opened }, holders);
    expect(got.map((s) => `${s.kind}:${s.done}`).join(' ')).toBe(want);
  });

  it('counts only the steps this account can tell', () => {
    expect(stepsDone([{ kind: 'setup', done: true }, { kind: 'roles', done: null }, { kind: 'open', done: false }])).toEqual({ done: 1, total: 2 });
    expect(stepsDone([])).toEqual({ done: 0, total: 0 });
  });

  it.each([
    [[{ kind: 'open', done: false }], true],
    [[{ kind: 'setup', done: true }, { kind: 'open', done: false }], true],
    [[{ kind: 'setup', done: false }, { kind: 'open', done: false }], false],
    // Roles this account cannot tell are not "done": the list stays.
    [[{ kind: 'roles', done: null }, { kind: 'open', done: false }], false],
    [[], true],
  ] as const)('onlyOpenLeft(%j) is %s', (steps, want) => {
    expect(onlyOpenLeft(steps)).toBe(want);
  });
});

describe('the next steps kept in this browser', () => {
  it('keeps state, role IDs and "opened" per module, and nothing else', () => {
    writeNextSteps('kasse', { state: 'later', roles: ['kasse-lesen'], opened: false });
    expect(JSON.parse(window.localStorage.getItem('vos.modules.next.kasse')!)).toEqual({ state: 'later', roles: ['kasse-lesen'], opened: false });
    updateNextSteps('kasse', { opened: true });
    expect(readNextSteps('kasse')).toEqual({ state: 'later', roles: ['kasse-lesen'], opened: true });
    // Without an entry nothing is created.
    updateNextSteps('imkerei', { state: 'dismissed' });
    expect(readNextSteps('imkerei')).toBeNull();
    expect(nextStepsModules()).toEqual(['kasse']);
    clearNextSteps('kasse');
    expect(readNextSteps('kasse')).toBeNull();
    expect(nextStepsModules()).toEqual([]);
  });

  it.each([
    ['not JSON', '{'],
    ['an unknown state', JSON.stringify({ state: 'soon', roles: [], opened: false })],
    ['roles that are not IDs', JSON.stringify({ state: 'later', roles: [1], opened: false })],
    ['no "opened"', JSON.stringify({ state: 'later', roles: [] })],
  ])('ignores an entry with %s', (_, raw) => {
    window.localStorage.setItem('vos.modules.next.kasse', raw);
    expect(readNextSteps('kasse')).toBeNull();
  });

  it('keeps the running install in sessionStorage with module and role IDs only', () => {
    const p = { account: 'a1', jobId: 'j1', module: 'kasse', choices: ['kasse-lesen'], fromRights: { vorstand: ['core.members.read'] } };
    writePendingInstall(p);
    expect(JSON.parse(window.sessionStorage.getItem('vos.modules.install')!)).toEqual(p);
    expect(readPendingInstall('a1')).toEqual(p);
    clearPendingInstall();
    expect(readPendingInstall('a1')).toBeNull();
  });

  it.each([
    ['roles that are not IDs', { account: 'a1', jobId: 'j1', module: 'kasse', choices: [{ role: 'x' }], fromRights: {} }],
    ['no account', { jobId: 'j1', module: 'kasse', choices: [], fromRights: {} }],
    ['rights that are not IDs', { account: 'a1', jobId: 'j1', module: 'kasse', choices: [], fromRights: { r: [1] } }],
  ])('drops a running install with %s', (_, v) => {
    window.sessionStorage.setItem('vos.modules.install', JSON.stringify(v));
    expect(readPendingInstall('a1')).toBeNull();
    expect(window.sessionStorage.getItem('vos.modules.install')).toBeNull();
  });

  it.each([
    ['another account', 'b2'],
    ['no account', undefined],
  ])('drops the running install for %s', (_, account) => {
    writePendingInstall({ account: 'a1', jobId: 'j1', module: 'kasse', choices: ['kasse-lesen'], fromRights: {} });
    expect(readPendingInstall(account)).toBeNull();
    expect(window.sessionStorage.getItem('vos.modules.install')).toBeNull();
  });
});
