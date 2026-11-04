/** What a run checks: "flows" (self-test and the flows of a module), "selftest" or "core" (the core pages). */
export type Mode = 'selftest' | 'flows' | 'core';

function mode(v: string | undefined): Mode {
  return v === 'selftest' || v === 'core' ? v : 'flows';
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
  mode: m,
  /** One flow, e.g. "grundablauf" or "imkerei/grundablauf"; empty: all. */
  flow: process.env.VOS_E2E_FLOW ?? '',
  /** Start of scripts/browsercheck in seconds since the epoch. */
  started: Number(process.env.VOS_E2E_STARTED ?? '') || Math.floor(Date.now() / 1000),
};

/** The origin the flows of this run start on: the core or the module. */
export function baseURL(): string {
  return env.mode === 'core' ? env.coreURL : env.moduleURL;
}
