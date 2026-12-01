import { useTranslation } from 'react-i18next';
import { useMe } from '@/api/hooks';

/**
 * The sentence who learns of a waiting approval (F4d-v): notify_role
 * gets a message, or, when the core did not take it (notified false, or
 * GET /api/me approval_notice false), "Sag ihr Bescheid".
 */
export function noticeKey(reaches: boolean): 'approvalNotice.sent' | 'approvalNotice.tell' {
  return reaches ? 'approvalNotice.sent' : 'approvalNotice.tell';
}

/** The sentence by approval_notice of GET /api/me; until it is loaded the server's start value (true). */
export function useApprovalNotice(): string {
  const { t } = useTranslation();
  return t(noticeKey(useMe().data?.approval_notice !== false));
}
