import { clearLocalDrafts } from './drafts';
import { goTo } from './navigate';

// A 401 sends the browser to /login once. If it comes back and still gets
// 401 within a minute, something is broken (the core refuses, a cookie is
// blocked): then it stays here and the UI offers the sign-in by hand
// instead of looping. Only a time stamp goes to sessionStorage, no data.
const KEY = 'imkerei.sign-in';
const WINDOW_MS = 60_000;

let leaving = false;

export type SignIn = 'redirecting' | 'blocked';

/**
 * Starts the sign-in after a 401; every further 401 meanwhile does nothing.
 * Every 401 (module session expired, signed out in the core, person
 * deleted) first removes the local drafts of this device.
 */
export function signIn(now = Date.now()): SignIn {
  clearLocalDrafts();
  if (leaving) return 'redirecting';
  try {
    const last = Number(window.sessionStorage.getItem(KEY));
    if (last && now - last < WINDOW_MS) return 'blocked';
    window.sessionStorage.setItem(KEY, String(now));
  } catch {
    // no sessionStorage: redirect anyway
  }
  leaving = true;
  goTo('/login');
  return 'redirecting';
}

/** The session works: a later 401 may redirect again. */
export function signedIn(): void {
  try {
    window.sessionStorage.removeItem(KEY);
  } catch {
    // nothing to clear
  }
}

/** For the tests: forget the redirect of this page. */
export function resetSignIn(): void {
  leaving = false;
}
