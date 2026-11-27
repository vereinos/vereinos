import { test } from '../../src/check.ts';

// Known bugs of the pass "Vorjahr" (docs/browserpruefung.md, "Bekannte
// Fehler und test.fail"): marked only right before their one target
// expect, so a failing set-up stays red and is never taken for the bug.
// A copy of the helpers in pruefung.spec.ts with the ticket as parameter;
// both go together once F4c-iv is merged.

/** The helpers of the known bugs of one ticket ("Finanzen F4a-iv"). */
export function known(ticket: string): {
  knownBug: (what: string, when?: boolean) => void;
  knownBugWas: (what: string, err: unknown) => void;
} {
  /** From here on the test is the known bug what (in the projects where when holds): only the expect after this may fail. */
  function knownBug(what: string, when = true): void {
    test.fail(when, `bekannter Fehler, ${ticket}: ${what}`);
  }

  /** Ends a known bug measured with attempt: marks it, then fails with the error of the target check (or passes: fixed). */
  function knownBugWas(what: string, err: unknown): void {
    knownBug(what);
    if (err !== undefined) throw err;
  }

  return { knownBug, knownBugWas };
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
