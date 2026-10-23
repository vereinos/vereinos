// What the person chose in the second-factor notice, kept in this browser
// until the next sign-in (logins_left changes) or sign-out.

/** Holds only the account UUID, a number and the choice; no plain text. */
export const NOTICE_KEY = 'vereinos.secondFactorNotice';

export type NoticeChoice = 'later' | 'notNow';

export interface NoticeRecord {
  account: string;
  loginsLeft: number;
  choice: NoticeChoice;
}

function storage(): Storage | undefined {
  try {
    return window.localStorage;
  } catch {
    return undefined; // blocked, e.g. by privacy settings
  }
}

export function loadNotice(): NoticeRecord | null {
  try {
    const raw = storage()?.getItem(NOTICE_KEY);
    if (!raw) return null;
    const v = JSON.parse(raw) as Record<string, unknown> | null;
    if (
      typeof v?.account === 'string' &&
      typeof v.loginsLeft === 'number' &&
      (v.choice === 'later' || v.choice === 'notNow')
    ) {
      return { account: v.account, loginsLeft: v.loginsLeft, choice: v.choice };
    }
  } catch {
    // unreadable: as if nothing was chosen
  }
  return null;
}

export function saveNotice(record: NoticeRecord): void {
  try {
    storage()?.setItem(NOTICE_KEY, JSON.stringify(record));
  } catch {
    // full or blocked: the notice simply comes again
  }
}

export function clearNotice(): void {
  try {
    storage()?.removeItem(NOTICE_KEY);
  } catch {
    // blocked: nothing stored either
  }
}

/** The choice that still applies to this account and sign-in, if any. */
export function currentChoice(record: NoticeRecord | null, account: string, loginsLeft: number): NoticeChoice | null {
  return record && record.account === account && record.loginsLeft === loginsLeft ? record.choice : null;
}
