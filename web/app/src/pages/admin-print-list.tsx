import { useEffect, useId, useMemo, useRef, useState } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Download, MailCheck, Printer } from 'lucide-react';
import { Button, buttonVariants } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Dialog } from '@/components/dialog';
import { Forbidden } from '@/components/forbidden';
import { PageHeading } from '@/components/page-heading';
import { wrapButtonClass } from '@/components/wrap-button';
import { ApiError } from '@/lib/auth';
import { documentFileUrl, getPrintList, INBOX_ADMIN_PATH, markPostal, type AdminDelivery } from '@/lib/inbox-admin';
import { inLang } from '@/lib/notifications';
import { useApiError } from '@/lib/use-api-error';
import { LoadError, useAdminErrorText, useLoad, useMemberName } from './admin-inbox';

interface Group {
  documentId: string;
  title: string;
  filename: string;
  items: AdminDelivery[];
}

/** The entries by document, in the order of the list (oldest first). */
function groupByDocument(items: AdminDelivery[], lang: string): Group[] {
  const groups = new Map<string, Group>();
  for (const it of items) {
    let g = groups.get(it.documentId);
    if (!g) {
      g = { documentId: it.documentId, title: inLang(it.title, lang), filename: it.filename, items: [] };
      groups.set(it.documentId, g);
    }
    g.items.push(it);
  }
  return [...groups.values()];
}

/**
 * The print list (/verwaltung/postfach/druckliste): the open entries by
 * document, with name and reason in everyday words, the PDF to print and
 * "Mark as sent by post" for the chosen entries, one after the other. An
 * entry that fails keeps its message; the others go on. Marking cannot be
 * taken back, so it asks once more with the number of letters. "Print
 * list" prints names, documents and reasons only.
 */
export function AdminPrintListPage() {
  const { t, i18n } = useTranslation();
  const handleError = useApiError();
  const errorText = useAdminErrorText();
  const [list, retry, setList] = useLoad(getPrintList, []);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [failed, setFailed] = useState<Record<string, string>>({});
  const [status, setStatus] = useState('');
  const [busy, setBusy] = useState(false);
  const [asking, setAsking] = useState(0);
  const cancel = useRef<HTMLButtonElement>(null);
  const inFlight = useRef(false);
  const items = useMemo(() => (list.state === 'ready' ? list.value : []), [list]);
  const groups = useMemo(() => groupByDocument(items, i18n.language), [items, i18n.language]);

  // Runs after Dialog has focused its heading: Cancel has the focus.
  useEffect(() => {
    if (asking > 0) cancel.current?.focus();
  }, [asking]);

  if (list.state === 'forbidden') return <Forbidden />;

  const allSelected = items.length > 0 && items.every((it) => selected.has(it.id));

  function toggle(id: string, on: boolean) {
    setSelected((prev) => {
      const next = new Set(prev);
      if (on) next.add(id);
      else next.delete(id);
      return next;
    });
  }

  function ask() {
    if (inFlight.current) return;
    const count = items.filter((it) => selected.has(it.id)).length;
    if (count === 0) {
      setStatus(t('inboxAdmin.printList.noneSelected'));
      return;
    }
    setStatus('');
    setAsking(count);
  }

  async function markSelected() {
    setAsking(0);
    if (inFlight.current) return;
    const chosen = items.filter((it) => selected.has(it.id));
    if (chosen.length === 0) return;
    inFlight.current = true;
    setBusy(true);
    setStatus('');
    const done = new Set<string>();
    const errors: Record<string, string> = {};
    for (const it of chosen) {
      try {
        await markPostal(it.id);
        done.add(it.id);
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) {
          handleError(err);
          break;
        }
        errors[it.id] = errorText(err);
      }
    }
    setList(items.filter((it) => !done.has(it.id)));
    setSelected((prev) => new Set([...prev].filter((id) => !done.has(id))));
    setFailed(errors);
    const failedCount = Object.keys(errors).length;
    setStatus(
      failedCount > 0
        ? t('inboxAdmin.printList.partly', { count: done.size, failed: failedCount })
        : t('inboxAdmin.printList.marked', { count: done.size }),
    );
    inFlight.current = false;
    setBusy(false);
  }

  return (
    <div className="flex max-w-3xl flex-col gap-6" data-print-list="">
      <header className="flex flex-col gap-2">
        <PageHeading>{t('inboxAdmin.printList.title')}</PageHeading>
        <p className="text-body-large text-on-surface-variant print:hidden">{t('inboxAdmin.printList.intro')}</p>
      </header>

      <div role="status" aria-live="polite" aria-atomic="true" className="text-body-large empty:hidden print:hidden">
        {status}
      </div>

      {list.state === 'loading' && (
        <p role="status" className="text-body-large">
          {t('inboxAdmin.printList.loading')}
        </p>
      )}
      {list.state === 'error' && <LoadError text={t('inboxAdmin.printList.loadError')} onRetry={retry} />}
      {list.state === 'ready' && items.length === 0 && (
        <p className="text-body-large text-on-surface-variant">{t('inboxAdmin.printList.empty')}</p>
      )}

      {items.length > 0 && (
        <>
          <div className="flex flex-wrap items-center gap-2 print:hidden">
            <label className="flex min-h-12 cursor-pointer items-center gap-3 rounded-full px-3 text-label-large hover:bg-on-surface/8">
              <input
                type="checkbox"
                className="size-5 accent-primary"
                checked={allSelected}
                onChange={(e) => setSelected(e.target.checked ? new Set(items.map((it) => it.id)) : new Set())}
              />
              {t('inboxAdmin.printList.selectAll')}
            </label>
            <Button className={wrapButtonClass} aria-disabled={busy || undefined} onClick={ask}>
              <MailCheck aria-hidden="true" />
              {t('inboxAdmin.printList.mark')}
            </Button>
            <Button variant="outline" className={wrapButtonClass} onClick={() => window.print()}>
              <Printer aria-hidden="true" />
              {t('inboxAdmin.printList.print')}
            </Button>
          </div>

          {groups.map((g) => (
            <DocumentGroup key={g.documentId} group={g} selected={selected} failed={failed} onToggle={toggle} />
          ))}
        </>
      )}

      <Button asChild variant="ghost" className={cn('self-start print:hidden', wrapButtonClass)}>
        <Link to={INBOX_ADMIN_PATH}>{t('inboxAdmin.back')}</Link>
      </Button>

      <Dialog open={asking > 0} title={t('inboxAdmin.printList.confirmTitle')} onClose={() => setAsking(0)}>
        <p className="text-body-large">{t('inboxAdmin.printList.confirmText', { count: asking })}</p>
        <div className="flex flex-wrap justify-end gap-2">
          <Button ref={cancel} variant="ghost" className={wrapButtonClass} onClick={() => setAsking(0)}>
            {t('inboxAdmin.printList.confirmCancel')}
          </Button>
          <Button className={wrapButtonClass} onClick={() => void markSelected()}>
            {t('inboxAdmin.printList.confirmYes', { count: asking })}
          </Button>
        </div>
      </Dialog>
    </div>
  );
}

function DocumentGroup({
  group,
  selected,
  failed,
  onToggle,
}: {
  group: Group;
  selected: Set<string>;
  failed: Record<string, string>;
  onToggle: (id: string, on: boolean) => void;
}) {
  const { t } = useTranslation();
  const name = useMemberName();
  const titleId = useId();
  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-3 rounded-large bg-surface-container-low p-4 print:p-0">
      <h2 id={titleId} className="text-title-large wrap-anywhere">
        {group.title}
      </h2>
      <a
        href={documentFileUrl(group.documentId)}
        download={group.filename}
        aria-describedby={titleId}
        className={cn(buttonVariants({ variant: 'outline' }), 'self-start print:hidden', wrapButtonClass)}
      >
        <Download aria-hidden="true" className="size-5" />
        {t('inboxAdmin.printList.download')}
      </a>
      <ul className="flex flex-col gap-2">
        {group.items.map((it) => (
          <li key={it.id} data-entry={it.id} className="flex flex-col gap-1 rounded-medium bg-surface-container p-3 print:p-0">
            <label className="flex min-h-12 w-full cursor-pointer items-start gap-3">
              <input
                type="checkbox"
                className="mt-1 size-5 shrink-0 accent-primary print:hidden"
                checked={selected.has(it.id)}
                onChange={(e) => onToggle(it.id, e.target.checked)}
              />
              <span className="flex min-w-0 flex-col gap-1">
                <span className="text-title-medium wrap-anywhere">{name(it)}</span>
                <span className="text-body-medium text-on-surface-variant">
                  {t(`inboxAdmin.reason.${it.reason ?? 'no_account'}`)}
                </span>
              </span>
            </label>
            <p aria-live="polite" className="text-body-medium text-error empty:hidden print:hidden">
              {failed[it.id] ?? ''}
            </p>
          </li>
        ))}
      </ul>
    </section>
  );
}
