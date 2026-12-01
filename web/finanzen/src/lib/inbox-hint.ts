/**
 * What the wizard "Quelle anschließen" keeps in the browser of this
 * device: "Jetzt nicht" as a flag, and after "Später" the chosen module
 * ID and cutoff day – nothing else, no data of a person. Storage may be
 * off (private mode): then it holds for the page only.
 */
const NOT_NOW = 'finanzen.inbox.wizard';
const DRAFT = 'finanzen.inbox.draft';

/** Every key this file writes; no-fixed-colors.test.ts holds the list. */
export const HINT_KEYS = [NOT_NOW, DRAFT] as const;

/** Where "Später" left the wizard; '' where nothing was chosen yet. */
export interface WizardDraft {
  module: string;
  cutoff: string;
}

const memory: { notNow: boolean; draft: WizardDraft | null } = { notNow: false, draft: null };

function read(key: string): string | null {
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}

function write(key: string, value: string | null): void {
  try {
    if (value === null) window.localStorage.removeItem(key);
    else window.localStorage.setItem(key, value);
  } catch {
    // Held in memory for the page then.
  }
}

export function wizardDismissed(): boolean {
  return memory.notNow || read(NOT_NOW) === 'not-now';
}

/** "Jetzt nicht": the hint hides until the wizard is opened from the header; a draft is gone. */
export function dismissWizard(): void {
  memory.notNow = true;
  write(NOT_NOW, 'not-now');
  clearDraft();
}

/** Opened from the header: "Jetzt nicht" no longer holds. */
export function undismissWizard(): void {
  memory.notNow = false;
  write(NOT_NOW, null);
}

/** Only a module ID and a day pass, whatever the storage holds. */
function cleanDraft(v: unknown): WizardDraft | null {
  if (typeof v !== 'object' || v === null) return null;
  const { module, cutoff } = v as Record<string, unknown>;
  if (typeof module !== 'string' || typeof cutoff !== 'string') return null;
  if (module !== '' && !/^[a-z][a-z0-9-]{1,31}$/.test(module)) return null;
  if (cutoff !== '' && !/^\d{4}-\d{2}-\d{2}$/.test(cutoff)) return null;
  return { module, cutoff };
}

export function wizardDraft(): WizardDraft | null {
  if (memory.draft) return memory.draft;
  const raw = read(DRAFT);
  if (!raw) return null;
  try {
    return cleanDraft(JSON.parse(raw));
  } catch {
    return null;
  }
}

/** "Später": keeps where the wizard stands. */
export function saveDraft(d: WizardDraft): void {
  const clean = cleanDraft(d) ?? { module: '', cutoff: '' };
  memory.draft = clean;
  write(DRAFT, JSON.stringify(clean));
}

export function clearDraft(): void {
  memory.draft = null;
  write(DRAFT, null);
}

/** For tests: forgets everything this file keeps. */
export function resetWizardDismissed(): void {
  undismissWizard();
  clearDraft();
}
