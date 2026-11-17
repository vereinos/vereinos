import { useEffect, useState } from 'react';
import { Link, useParams } from 'react-router';
import { useTranslation } from 'react-i18next';
import { ArrowLeft, Printer } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Forbidden } from '@/components/forbidden';
import { PageHeading } from '@/components/page-heading';
import { wrapButtonClass } from '@/components/wrap-button';
import { getGroupMembers, GROUPS_PATH, listGroups, type Group, type GroupMember } from '@/lib/groups';
import { formatDate } from '@/lib/members';
import { useApiError } from '@/lib/use-api-error';

type View =
  | { state: 'loading' }
  | { state: 'ready'; group: Group; on: string; members: GroupMember[] }
  | { state: 'notFound' }
  | { state: 'forbidden' }
  | { state: 'error' };

const cellClass = 'border border-outline-variant px-2 py-2 text-start align-top';

/** By family name, then given name, as people read a list. */
function byName(language: string) {
  const collator = new Intl.Collator(language, { sensitivity: 'base' });
  return (a: GroupMember, b: GroupMember) =>
    collator.compare(a.familyName, b.familyName) || collator.compare(a.givenName, b.givenName) || a.id.localeCompare(b.id);
}

/**
 * The print view of a group (/verwaltung/gruppen/:id/druck): its name, the
 * day the core counted the members for, and a table of family and given
 * name with an empty column "Signature/note", e.g. as an attendance list.
 * "Print" opens the print dialog of the browser; the print stylesheet in
 * index.css hides navigation and buttons and prints dark on light. It
 * shows what the group page shows and records nothing. The tab title
 * never names the group.
 */
export function AdminGroupPrintPage() {
  const { t, i18n } = useTranslation();
  const { id = '' } = useParams();
  const handleError = useApiError();
  const [view, setView] = useState<View>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    setView({ state: 'loading' });
    (async (): Promise<View> => {
      try {
        const group = (await listGroups(controller.signal)).find((g) => g.id === id);
        if (!group) return { state: 'notFound' };
        const { on, members } = await getGroupMembers(id, controller.signal);
        return { state: 'ready', group, on, members };
      } catch (err) {
        const p = handleError(err);
        if (p === 'forbidden') return { state: 'forbidden' };
        if (p === 'notFound') return { state: 'notFound' };
        return { state: 'error' };
      }
    })().then((v) => !controller.signal.aborted && setView(v));
    return () => controller.abort();
  }, [id, attempt, handleError]);

  if (view.state === 'forbidden') return <Forbidden />;

  const back = (
    <Button asChild variant="ghost" className={wrapButtonClass}>
      <Link to={view.state === 'ready' || view.state === 'loading' ? `${GROUPS_PATH}/${encodeURIComponent(id)}` : GROUPS_PATH}>
        <ArrowLeft aria-hidden="true" />
        {t('groups.print.back')}
      </Link>
    </Button>
  );

  if (view.state !== 'ready') {
    return (
      <div className="flex max-w-3xl flex-col items-start gap-6">
        {back}
        {view.state === 'loading' ? (
          <p role="status" className="text-body-large">
            {t('groups.loading')}
          </p>
        ) : view.state === 'notFound' ? (
          <>
            <PageHeading documentTitle={t('groups.print.title')}>{t('groups.notFoundTitle')}</PageHeading>
            <p className="text-body-large">{t('groups.notFound')}</p>
          </>
        ) : (
          <div className="flex flex-col items-start gap-3">
            <p role="alert" className="text-body-large">
              {t('groups.loadError')}
            </p>
            <Button className={wrapButtonClass} onClick={() => setAttempt((n) => n + 1)}>
              {t('groups.retry')}
            </Button>
          </div>
        )}
      </div>
    );
  }

  const members = [...view.members].sort(byName(i18n.language));

  return (
    <div className="flex max-w-3xl flex-col gap-6" data-print-group="">
      <div className="flex flex-wrap items-center gap-2 print:hidden">
        {back}
        <Button className={wrapButtonClass} onClick={() => window.print()}>
          <Printer aria-hidden="true" />
          {t('groups.print.print')}
        </Button>
      </div>
      <header className="flex flex-col gap-1">
        <PageHeading documentTitle={t('groups.print.title')}>{view.group.name}</PageHeading>
        <p className="text-body-large text-on-surface-variant">
          {t('groups.print.asOf', { date: formatDate(view.on, i18n.language), count: members.length })}
        </p>
      </header>
      {members.length === 0 ? (
        <p className="text-body-large">{t(`groups.noMembers.${view.group.kind}`)}</p>
      ) : (
        <table className="w-full table-fixed border-collapse text-body-large">
          <thead>
            <tr>
              <th scope="col" className={cn(cellClass, 'w-1/3 text-title-small')}>
                {t('groups.print.familyName')}
              </th>
              <th scope="col" className={cn(cellClass, 'w-1/3 text-title-small')}>
                {t('groups.print.givenName')}
              </th>
              <th scope="col" className={cn(cellClass, 'w-1/3 text-title-small')}>
                {t('groups.print.note')}
              </th>
            </tr>
          </thead>
          <tbody>
            {members.map((m) => (
              <tr key={m.id}>
                <td className={cn(cellClass, 'h-12 wrap-anywhere')}>{m.familyName}</td>
                <td className={cn(cellClass, 'wrap-anywhere')}>{m.givenName}</td>
                <td className={cellClass} />
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </div>
  );
}
