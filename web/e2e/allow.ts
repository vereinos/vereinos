import type { Kind } from './src/findings.ts';

/**
 * Accepted findings: the only way to keep a finding out of the report.
 * Every entry needs a comment with the reason and, if it is meant to go
 * away, the job or backlog line that removes it. Starts empty on purpose.
 */
export interface Allowance {
  kind: Kind;
  /** Matches the detail of the finding. */
  detail: RegExp;
  /** Optionally only on pages whose path matches. */
  page?: RegExp;
  reason: string;
}

export const allow: Allowance[] = [];
