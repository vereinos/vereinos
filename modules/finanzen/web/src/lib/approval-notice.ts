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

/**
 * The same for a request of the role for notifications (F4d-ix): the
 * general sentence would read as if the new role got the message, so it
 * names the current one, or the second person and where the request stands.
 */
export function settingNoticeKey(reaches: boolean): 'settingChange.notice.sent' | 'settingChange.notice.tell' {
  return reaches ? 'settingChange.notice.sent' : 'settingChange.notice.tell';
}

/** Whether a message about an approval reaches anyone, by approval_notice of GET /api/me; until it is loaded the server's start value (true). */
export function useApprovalReaches(): boolean {
  return useMe().data?.approval_notice !== false;
}

/** The sentence by approval_notice of GET /api/me. */
export function useApprovalNotice(): string {
  const { t } = useTranslation();
  return t(noticeKey(useApprovalReaches()));
}
