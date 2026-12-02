import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { useMe, useWaiting } from '@/api/hooks';
import { HelpLink } from '@/components/page';
import { useTitle } from '@/lib/title';
import { coreOrigin } from '@/lib/topbar';
import { ACTION_ACCOUNT_CHANGE, ACTION_CLOSE_CASH_BOX, ACTION_CLOSE_YEAR, ACTION_COUNT_DIFFERENCE, ACTION_FOUR_EYES_OFF, ACTION_OPEN_CASH_BOX, ACTION_REVERSE, ACTION_SETTING_CHANGE } from '@/types';

const KNOWN = [ACTION_REVERSE, ACTION_COUNT_DIFFERENCE, ACTION_CLOSE_YEAR, ACTION_OPEN_CASH_BOX, ACTION_CLOSE_CASH_BOX, ACTION_ACCOUNT_CHANGE, ACTION_SETTING_CHANGE, ACTION_FOUR_EYES_OFF];

/**
 * For an account with a right to decide approvals but without
 * finanzen.lesen, on every route (also the link of the notification
 * finanzen.approval): how many approvals wait by action and its own (GET
 * /api/approvals/waiting, counts only), which right is missing by its
 * name in the manifest and who gives it. Nothing to decide here, so no
 * button but the way back to the desk of the system. When the counts
 * fail, the sentence stands alone.
 */
export function MissingReadPage() {
  const { t } = useTranslation();
  const me = useMe();
  const waiting = useWaiting();
  const data = waiting.data;
  const counts = (data?.waiting ?? []).filter((w) => w.count > 0);
  const total = counts.reduce((n, w) => n + w.count, 0);
  const none = data !== undefined && total === 0;
  const title = t(none ? 'missingRead.titleNone' : 'missingRead.title');
  useTitle(title);
  const core = me.data ? coreOrigin(me.data.coreUrl) : null;
  const ordered = [...counts].sort((a, b) => rank(a.action) - rank(b.action));
  return (
    <section className="flex flex-col items-start gap-4" data-missing-read="">
      <h1 className="text-headline-small">{title}</h1>
      {total > 0 && (
        <p className="text-body-large" data-missing-read="counts">
          {ordered.map((w) => t(KNOWN.includes(w.action) ? `missingRead.action.${w.action}` : 'missingRead.action.other', { count: w.count })).join(', ')}
        </p>
      )}
      <p className="text-body-large text-on-surface-variant">{t(none ? 'missingRead.textNone' : 'missingRead.text', { right: t('missingRead.right') })}</p>
      {data !== undefined && data.mine > 0 && <p className="text-body-large text-on-surface-variant">{t('missingRead.mine', { count: data.mine })}</p>}
      <div className="flex flex-wrap items-center gap-2">
        {core && (
          <Button asChild variant="outline">
            <a href={core}>{t('missingRead.toDesk')}</a>
          </Button>
        )}
        <HelpLink href="/hilfe/finanzen-vier-augen#wer-entscheidet" label={t('missingRead.help')} />
      </div>
    </section>
  );
}

function rank(action: string): number {
  const i = KNOWN.indexOf(action);
  return i < 0 ? KNOWN.length : i;
}
