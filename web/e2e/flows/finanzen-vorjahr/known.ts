import { test } from '../../src/check.ts';

// Known bugs of a test (docs/browserpruefung.md, "Bekannte Fehler und
// test.fail"): marked only right before their one target expect, so a
// failing set-up stays red and is never taken for the known bug.

/** From here on the test is the known bug what of ticket (in the projects where when holds): only the expect after this may fail. */
export function knownBug(ticket: string, what: string, when = true): void {
  test.fail(when, `bekannter Fehler, ${ticket}: ${what}`);
}

/** Runs the target check of a known bug without throwing: its error, or undefined when it held. */
export async function attempt(check: () => Promise<unknown>): Promise<unknown> {
  try {
    await check();
    return undefined;
  } catch (err) {
    return err;
  }
}

/** Ends a known bug measured with attempt: marks it, then fails with the error of the target check (or passes: fixed). */
export function knownBugWas(ticket: string, what: string, err: unknown): void {
  knownBug(ticket, what);
  if (err !== undefined) throw err;
}
