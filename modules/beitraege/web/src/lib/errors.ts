import { ApiError } from './api';

const INVALID: Record<string, string> = {
  run: 'error.invalidPeriod',
  payment: 'error.invalidPayment',
  correct: 'error.invalidCorrect',
  offset: 'error.invalidOffset',
  refund: 'error.invalidRefund',
  mandate: 'error.invalidMandate',
  revoke: 'error.invalidRevoke',
  collectionDate: 'error.invalidCollectionDate',
  statement_checked: 'error.invalidStatementChecked',
  returned_on: 'error.invalidReturnedOn',
  fee_cents: 'error.invalidFeeCents',
  fee_member: 'error.invalidFeeMember',
};

/** Forms of the direct debit: a refusal names the right beitraege.einziehen. */
const COLLECT = new Set(['mandate', 'revoke', 'collect', 'collectionDate', 'statement_checked', 'returned_on', 'fee_cents', 'fee_member']);

/**
 * The i18n key of a failed call: a text of its own for every code the
 * server answers, by status otherwise. context names the form, for codes
 * that mean something else there (in_use when deleting or when switching
 * off the proof, invalid and insufficient for a payment, a correction, an
 * offset or a refund; their texts name the bounds the dialog passes as values;
 * forbidden in the forms of the direct debit).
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
    forbidden: COLLECT.has(context ?? '') ? 'error.forbiddenCollect' : 'error.forbidden',
    not_found: 'error.gone',
    invalid: INVALID[context ?? ''] ?? 'error.invalid',
    already_cancelled: 'error.alreadyCancelled',
    not_latest: 'error.notLatest',
    member_held: 'error.memberHeld',
    is_cancellation: 'error.isCancellation',
    different_members: 'error.differentMembers',
    insufficient: context === 'offset' ? 'error.insufficientOffset' : 'error.insufficientRefund',
    unknown_charge: 'error.unknownCharge',
    charge_in_collection: 'error.chargeInCollection',
    iban_exists: 'error.ibanExists',
    iban_outside_eea: 'error.ibanOutsideEEA',
    setup_missing: 'error.setupMissing',
    mandate_ended: 'error.mandateEnded',
    creditor_missing: 'error.creditorMissing',
    creditor_unconfirmed: 'error.creditorUnconfirmed',
    key_unavailable: 'error.keyUnavailable',
    key_changed: 'error.keyChanged',
    invalid_state: 'error.invalidState',
    invalid_transition: 'error.invalidTransition',
    file_changed: 'error.fileChanged',
    restore_unconfirmed: 'error.restoreUnconfirmed',
    not_due: 'error.notDue',
    collection_not_booked: 'error.collectionNotBooked',
    already_returned: 'error.alreadyReturned',
    return_too_late: 'error.returnTooLate',
    fee_not_confirmed: 'error.feeNotConfirmed',
    fee_not_allowed: 'error.feeNotAllowed',
    recollect_invalid: 'error.recollectInvalid',
  };
  if (specific[code]) return specific[code];
  if (error.status === 422) return 'error.unprocessable';
  if (error.status === 409) return 'error.conflict';
  if (error.status === 403) return COLLECT.has(context ?? '') ? 'error.forbiddenCollect' : 'error.forbidden';
  if (error.status === 404) return 'error.gone';
  if (error.status === 400) return 'error.invalid';
  if (error.status === 503) return 'error.coreUnavailable';
  return 'error.save';
}
