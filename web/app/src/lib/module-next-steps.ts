// What is left to do after adding a module, and the install a reload has
// to pick up again. Both live in this browser only, so the core keeps no
// new data: localStorage holds per module its state ("later" or
// "dismissed"), the IDs of the roles taken over and whether "Open" was
// clicked; sessionStorage holds the running install with the IDs of the
// roles chosen for it. No account IDs, names or other personal data.
import type { ModuleInfo } from './modules';

const NEXT_PREFIX = 'vos.modules.next.';
const INSTALL_KEY = 'vos.modules.install';

/** "later": the card shows the steps; "dismissed": only the page of the module does. */
export type NextStepsState = 'later' | 'dismissed';

export interface NextStepsEntry {
  state: NextStepsState;
  /** IDs of the roles taken over with the module. */
  roles: string[];
  /** "Open" was clicked. */
  opened: boolean;
}

export type NextStepKind = 'setup' | 'roles' | 'open';

export interface NextStep {
  kind: NextStepKind;
  /** null: this account cannot tell (roles without core.roles.read); not counted. */
  done: boolean | null;
}

const isStrings = (v: unknown): v is string[] => Array.isArray(v) && v.every((s) => typeof s === 'string');

function store(kind: 'localStorage' | 'sessionStorage'): Storage | undefined {
  try {
    return window[kind];
  } catch {
    return undefined; // blocked, e.g. by privacy settings
  }
}

/** The steps kept for module id in this browser; null without a valid entry. */
export function readNextSteps(id: string): NextStepsEntry | null {
  try {
    const raw = store('localStorage')?.getItem(NEXT_PREFIX + id);
    if (!raw) return null;
    const v = JSON.parse(raw) as Record<string, unknown>;
    if ((v.state !== 'later' && v.state !== 'dismissed') || !isStrings(v.roles) || typeof v.opened !== 'boolean') return null;
    return { state: v.state, roles: v.roles, opened: v.opened };
  } catch {
    return null;
  }
}

export function writeNextSteps(id: string, entry: NextStepsEntry): void {
  try {
    store('localStorage')?.setItem(
      NEXT_PREFIX + id,
      JSON.stringify({ state: entry.state, roles: entry.roles, opened: entry.opened }),
    );
  } catch {
    // full or blocked: the steps are simply not kept
  }
}

/** Changes the entry of module id, if there is one. */
export function updateNextSteps(id: string, change: Partial<NextStepsEntry>): void {
  const entry = readNextSteps(id);
  if (entry) writeNextSteps(id, { ...entry, ...change });
}

export function clearNextSteps(id: string): void {
  try {
    store('localStorage')?.removeItem(NEXT_PREFIX + id);
  } catch {
    // blocked: nothing was kept either
  }
}

/** The modules with steps kept in this browser. */
export function nextStepsModules(): string[] {
  const s = store('localStorage');
  if (!s) return [];
  const ids: string[] = [];
  try {
    for (let i = 0; i < s.length; i++) {
      const key = s.key(i);
      if (key?.startsWith(NEXT_PREFIX)) ids.push(key.slice(NEXT_PREFIX.length));
    }
  } catch {
    return [];
  }
  return ids;
}

/**
 * The next steps of module m: its settings (only with a setup wizard,
 * done when finished), giving the roles taken over to people (only with
 * roles; done when each has a person or group, holders[role]; unknown
 * without holders) and opening it (only with a surface; done once clicked).
 */
export function nextSteps(
  m: Pick<ModuleInfo, 'setup' | 'url'>,
  entry: Pick<NextStepsEntry, 'roles' | 'opened'>,
  holders: Readonly<Record<string, boolean>> | null,
): NextStep[] {
  const steps: NextStep[] = [];
  if (m.setup) steps.push({ kind: 'setup', done: m.setup.state === 'done' });
  if (entry.roles.length > 0) {
    steps.push({ kind: 'roles', done: holders === null ? null : entry.roles.every((r) => holders[r] === true) });
  }
  if (m.url) steps.push({ kind: 'open', done: entry.opened });
  return steps;
}

/** k of m done, counting only steps this account can tell. */
export function stepsDone(steps: readonly NextStep[]): { done: number; total: number } {
  const counted = steps.filter((s) => s.done !== null);
  return { done: counted.filter((s) => s.done).length, total: counted.length };
}

/** The install a reload picks up: its job, its module and the IDs of the roles chosen. */
export interface PendingInstall {
  jobId: string;
  module: string;
  choices: string[];
}

export function readPendingInstall(): PendingInstall | null {
  try {
    const raw = store('sessionStorage')?.getItem(INSTALL_KEY);
    if (!raw) return null;
    const v = JSON.parse(raw) as Record<string, unknown>;
    if (typeof v.jobId !== 'string' || typeof v.module !== 'string' || !isStrings(v.choices)) return null;
    return { jobId: v.jobId, module: v.module, choices: v.choices };
  } catch {
    return null;
  }
}

export function writePendingInstall(p: PendingInstall): void {
  try {
    store('sessionStorage')?.setItem(INSTALL_KEY, JSON.stringify({ jobId: p.jobId, module: p.module, choices: p.choices }));
  } catch {
    // full or blocked: after a reload the roles are not taken over
  }
}

export function clearPendingInstall(): void {
  try {
    store('sessionStorage')?.removeItem(INSTALL_KEY);
  } catch {
    // blocked: nothing was kept either
  }
}
