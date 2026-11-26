/**
 * basis in whole percent of limit, rounded down, as the page to print
 * (sharePercent in printout/overview.go): basis divided by a hundredth of
 * limit, in BigInt, so no basis is too large. null for a limit below 100
 * cents or a value that is no whole number.
 */
export function sharePercent(basis: number, limit: number): bigint | null {
  if (!Number.isInteger(basis) || !Number.isInteger(limit) || limit < 100) return null;
  const b = BigInt(basis);
  const d = BigInt(limit) / 100n;
  let q = b / d;
  if (b % d !== 0n && b < 0n) q -= 1n;
  return q;
}
