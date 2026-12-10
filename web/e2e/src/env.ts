/**
 * What a run checks: "flows" (self-test and the flows of a module),
 * "selftest", "core" (the core pages) or "vorjahr" (the second pass of the
 * treasury with a fresh module database, flows/finanzen-vorjahr).
 */
export type Mode = 'selftest' | 'flows' | 'core' | 'vorjahr';

function mode(v: string | undefined): Mode {
  return v === 'selftest' || v === 'core' || v === 'vorjahr' ? v : 'flows';
}

const m = mode(process.env.VOS_E2E_MODE);

/** Settings scripts/browsercheck hands the runner. */
export const env = {
  /** Output directory (report, screenshots, traces). */
  out: process.env.VOS_E2E_OUT ?? 'out',
  /** The same directory as the caller of scripts/browsercheck named it, for report.md. */
  outHost: process.env.VOS_E2E_OUT_HOST ?? '',
  /** The module whose flows run; "core" for the core pages. */
  module: m === 'core' ? 'core' : (process.env.VOS_E2E_MODULE ?? 'imkerei'),
  moduleURL: process.env.VOS_E2E_MODULE_URL ?? 'http://imkerei-test2345.localhost:8399',
  selftestURL: process.env.VOS_E2E_SELFTEST_URL ?? 'http://selftest-test2345.localhost:8399',
  /** The real vos-core of scripts/browsercheck --core (its VOS_PUBLIC_URL). */
  coreURL: process.env.VOS_E2E_CORE_URL ?? 'http://localhost:8300',
  /**
   * The one-time setup code of that core, from its log. A secret: the
   * reporter blacks it out of everything it writes (src/redact.ts).
   */
  setupCode: process.env.VOS_E2E_SETUP_CODE ?? '',
  /**
   * Two throwaway backup identities of --core (vos-core backup keygen in
   * scripts/browsercheck): the one of the core backup the flow
   * core/backup-wiederherstellen restores, and another one that does not
   * open it. Secrets like the setup code (src/redact.ts).
   */
  restoreIdentity: process.env.VOS_E2E_RESTORE_IDENTITY ?? '',
  restoreOther: process.env.VOS_E2E_RESTORE_OTHER ?? '',
  mode: m,
  /** One flow, e.g. "grundablauf" or "imkerei/grundablauf"; empty: all. */
  flow: process.env.VOS_E2E_FLOW ?? '',
  /** Start of scripts/browsercheck in seconds since the epoch. */
  started: Number(process.env.VOS_E2E_STARTED ?? '') || Math.floor(Date.now() / 1000),
  /** Start of this pass (the second of the treasury), else of the whole check. */
  partStarted: Number(process.env.VOS_E2E_PART_STARTED ?? '') || Number(process.env.VOS_E2E_STARTED ?? '') || Math.floor(Date.now() / 1000),
  /** Mode vorjahr: the directory of the report of both passes; empty: none. */
  top: process.env.VOS_E2E_TOP ?? '',
  /** The same directory as the caller named it. */
  topHost: process.env.VOS_E2E_TOP_HOST ?? '',
  /** Mode vorjahr: report.json of the first pass of this check; empty when only the second runs. */
  first: process.env.VOS_E2E_FIRST ?? '',
};

/** The origin the flows of this run start on: the core or the module. */
export function baseURL(): string {
  return env.mode === 'core' ? env.coreURL : env.moduleURL;
}
