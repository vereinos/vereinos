/**
 * basis in whole percent of limit, rounded down, as the page to print
 * (sharePercent in printout/overview.go): basis divided by a hundredth of
 * limit, in BigInt, so no basis is too large. null for a limit below 100
 * cents, a negative basis or a value that is no whole number.
 */
export function sharePercent(basis: number, limit: number): bigint | null {
  if (!Number.isInteger(basis) || !Number.isInteger(limit) || limit < 100 || basis < 0) return null;
  return BigInt(basis) / (BigInt(limit) / 100n);
}
