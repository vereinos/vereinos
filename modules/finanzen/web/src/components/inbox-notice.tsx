import { useQuery } from '@tanstack/react-query';
import { Inbox } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { inboxApi, inboxKeys } from '@/lib/inbox';
import { usePermissions } from '@/lib/rights';

/**
 * The line "Im Eingangskorb warten …" on the overview and the cash book,
 * for sessions that may see the inbox (finanzen.lesen). A sub cash box
 * never asks; a failed count hides the line, this page is about something
 * else.
 */
export function InboxNotice() {
  const may = usePermissions();
  if (!may.read) return null;
  return <Waiting />;
}

function Waiting() {
  const { t, i18n } = useTranslation();
  const summary = useQuery({ queryKey: inboxKeys.summary, queryFn: inboxApi.summary, retry: false, gcTime: 0 });
  const data = summary.data;
  if (!data || (data.open === 0 && data.conflicts === 0)) return null;
  const parts = [
    data.open > 0 ? t('inbox.notice.open', { count: data.open }) : '',
    data.conflicts > 0 ? t('inbox.notice.conflicts', { count: data.conflicts }) : '',
  ].filter(Boolean);
  return (
    <Alert role="status" className="flex-col" data-inbox-notice="">
      <div className="flex items-start gap-3">
        <Inbox aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
        <AlertDescription>{t('inbox.notice.text', { what: new Intl.ListFormat(i18n.language, { type: 'conjunction' }).format(parts) })}</AlertDescription>
      </div>
      <Button asChild variant="outline" className="self-start">
        <Link to="/inbox">{t('inbox.notice.link')}</Link>
      </Button>
    </Alert>
  );
}
