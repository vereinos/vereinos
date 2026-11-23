import { ApiError } from './api';

/**
 * The i18n key of a failed call: a text of its own for every code the
 * server answers, by status otherwise. context names the form, for codes
 * that mean something else there (in_use when deleting or when switching
 * off the proof).
 */
export function errorKey(error: unknown, context?: string): string {
  if (!(error instanceof ApiError)) return 'error.save';
  if (error.status === 0) return 'error.offline';
  const code = error.code ?? '';
  const specific: Record<string, string> = {
    preview_changed: 'error.previewChanged',
    pseudonyms_unresolved: 'error.pseudonymsUnresolved',
    core_unavailable: 'error.coreUnavailable',
    payer_chain: 'error.payerChain',
    overlap: 'error.overlap',
    conflict: context === 'rate' ? 'error.rateConflict' : 'error.conflict',
    in_use: context === 'reductionProof' ? 'error.inUseProof' : 'error.inUse',
    unknown_fee_type: 'error.unknownFeeType',
    unknown_member: 'error.unknownMember',
    unknown_reduction: 'error.unknownReduction',
    forbidden: 'error.forbidden',
    not_found: 'error.gone',
    invalid: context === 'run' ? 'error.invalidPeriod' : 'error.invalid',
  };
  if (specific[code]) return specific[code];
  if (error.status === 422) return 'error.unprocessable';
  if (error.status === 409) return 'error.conflict';
  if (error.status === 403) return 'error.forbidden';
  if (error.status === 404) return 'error.gone';
  if (error.status === 400) return 'error.invalid';
  if (error.status === 503) return 'error.coreUnavailable';
  return 'error.save';
}
