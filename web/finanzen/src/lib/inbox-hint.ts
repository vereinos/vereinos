/**
 * "Jetzt nicht" of the wizard without a source: only this flag, no data
 * of the club, stays in the browser; the hint becomes a line. Storage may
 * be off (private mode): then it holds for the page only.
 */
const NOT_NOW = 'finanzen.inbox.wizard';
let notNowInMemory = false;

export function wizardDismissed(): boolean {
  try {
    return notNowInMemory || window.localStorage.getItem(NOT_NOW) === 'not-now';
  } catch {
    return notNowInMemory;
  }
}

export function dismissWizard(): void {
  notNowInMemory = true;
  try {
    window.localStorage.setItem(NOT_NOW, 'not-now');
  } catch {
    // The flag holds for the page then.
  }
}

/** For tests: forgets "Jetzt nicht". */
export function resetWizardDismissed(): void {
  notNowInMemory = false;
  try {
    window.localStorage.removeItem(NOT_NOW);
  } catch {
    // Nothing kept.
  }
}
