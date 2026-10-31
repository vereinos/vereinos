/** Settings scripts/browsercheck hands the runner. */
export const env = {
  /** Output directory (report, screenshots, traces). */
  out: process.env.VOS_E2E_OUT ?? 'out',
  /** The same directory as the caller of scripts/browsercheck named it, for report.md. */
  outHost: process.env.VOS_E2E_OUT_HOST ?? '',
  module: process.env.VOS_E2E_MODULE ?? 'imkerei',
  moduleURL: process.env.VOS_E2E_MODULE_URL ?? 'http://imkerei-test2345.localhost:8399',
  selftestURL: process.env.VOS_E2E_SELFTEST_URL ?? 'http://selftest-test2345.localhost:8399',
  /** "selftest" runs the self-test only, "flows" the self-test and the flows. */
  mode: process.env.VOS_E2E_MODE === 'selftest' ? 'selftest' : 'flows',
  /** One flow, e.g. "grundablauf" or "imkerei/grundablauf"; empty: all. */
  flow: process.env.VOS_E2E_FLOW ?? '',
  /** Start of scripts/browsercheck in seconds since the epoch. */
  started: Number(process.env.VOS_E2E_STARTED ?? '') || Math.floor(Date.now() / 1000),
};
