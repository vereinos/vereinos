import { useCallback, useEffect, useState } from 'react';
import { Link, useSearchParams } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Button, buttonVariants } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Forbidden } from '@/components/forbidden';
import { HelpLink } from '@/components/help-link';
import { ListWizard } from '@/components/list-import/list-wizard';
import { PageHeading } from '@/components/page-heading';
import { wrapButtonClass } from '@/components/wrap-button';
import { hasAnyRight } from '@/lib/admin';
import { IMPORT_PATH } from '@/lib/club-import';
import { useGrants } from '@/lib/grants-context';
import { helpHref } from '@/lib/help';
import {
  getLists,
  IMPORT_MEMBERS_PATH,
  LIST_PARAM,
  listPath,
  listsAccess,
  MEMBER_LIST,
  MODULE_PARAM,
  nameIn,
  type ListInfo,
} from '@/lib/list-import';
import { RIGHT_MEMBERS_WRITE } from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';
import { AdminImportPage } from './admin-import';

/**
 * The import page (/verwaltung/import): asks what to import, the member
 * list or a list of a module, unless only one of them is possible or the
 * link names one. Without lists the member import opens at once: GET
 * /access tells that without the supervisor, for which GET /lists may wait.
 */
export function ImportPage() {
  const [params] = useSearchParams();
  const grants = useGrants();
  const members = grants.state === 'error' || (grants.state === 'ready' && hasAnyRight(grants.grants, [RIGHT_MEMBERS_WRITE]));
  const module = params.get(MODULE_PARAM);
  const kind = params.get(LIST_PARAM);
  if (module && kind) return <Lists key={`${module}/${kind}`} members={members} wanted={{ module, kind }} />;
  if (kind === MEMBER_LIST) return members ? <AdminImportPage /> : <Forbidden />;
  return members ? <MembersOrLists /> : <Lists members={false} />;
}

/** For whoever may import members: asks first whether there is anything else. */
function MembersOrLists() {
  const { t } = useTranslation();
  const [lists, setLists] = useState<boolean | null>(null);
  useEffect(() => {
    const controller = new AbortController();
    listsAccess(controller.signal).then(
      (l) => !controller.signal.aborted && setLists(l),
      // The member import does not depend on it.
      () => !controller.signal.aborted && setLists(false),
    );
    return () => controller.abort();
  }, []);
  if (lists === null) {
    return (
      <p role="status" className="text-body-large">
        {t('clubImport.loading')}
      </p>
    );
  }
  return lists ? <Lists members /> : <AdminImportPage />;
}

const cardClass = 'flex flex-col items-start gap-3 rounded-large bg-surface-container-low p-4';

function Lists({ members, wanted }: { members: boolean; wanted?: { module: string; kind: string } }) {
  const { t, i18n } = useTranslation();
  const onError = useApiError();
  const [lists, setLists] = useState<ListInfo[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [attempt, setAttempt] = useState(0);
  // The list of the wizard that read the lists again: it stays open even if there is a second one now.
  const [kept, setKept] = useState<{ module: string; kind: string } | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    setFailed(false);
    getLists(controller.signal).then(
      (l) => !controller.signal.aborted && setLists(l),
      (err: unknown) => {
        if (controller.signal.aborted) return;
        if (onError(err) !== 'unauthenticated') setFailed(true);
      },
    );
    return () => controller.abort();
  }, [attempt, onError]);

  /**
   * Reads the lists again behind an open wizard and returns its list. If it
   * is gone, null, and the page stays as it is: the wizard says why.
   */
  const reload = useCallback(async (l: ListInfo) => {
    const next = await getLists();
    const now = next.find((x) => x.module === l.module && x.kind === l.kind);
    if (!now) return null;
    setLists(next);
    setKept({ module: l.module, kind: l.kind });
    return now;
  }, []);

  const lang = i18n.language;
  const chooser = members || (lists !== null && lists.length > 1);
  const named = wanted ?? kept;
  const open = named
    ? lists?.find((l) => l.module === named.module && l.kind === named.kind)
    : !members && lists?.length === 1
      ? lists[0]
      : undefined;
  if (lists && open) {
    // Only lists of the same module can come before; one the account has no right for is not named.
    const after = lists.filter((l) => l.module === open.module && open.after.includes(l.kind)).map((l) => nameIn(l.name, lang, l.kind));
    // Without a list in the address there was nothing to choose.
    const back = wanted && chooser ? IMPORT_PATH : null;
    return <ListWizard key={`${open.module}/${open.kind}`} list={open} after={after} members={members} back={back} reload={reload} />;
  }
  if (lists && lists.length === 0 && !wanted) return members ? <AdminImportPage /> : <Forbidden />;

  return (
    <div className="flex max-w-3xl flex-col gap-6" data-import-choice="">
      <header className="flex flex-col gap-2">
        <PageHeading>{t(wanted ? 'listImport.title' : 'listImport.choice.title')}</PageHeading>
        {!wanted && <p className="text-body-large text-on-surface-variant">{t('listImport.choice.intro')}</p>}
      </header>
      {members && !wanted && (
        <section aria-labelledby="import-members" className={cardClass}>
          <h2 id="import-members" className="text-title-medium">
            {t('listImport.choice.members')}
          </h2>
          <p className="text-body-medium text-on-surface-variant">{t('listImport.choice.membersText')}</p>
          <Link to={IMPORT_MEMBERS_PATH} aria-describedby="import-members" className={cn(buttonVariants(), wrapButtonClass)} data-import-members="">
            {t('listImport.choice.open')}
          </Link>
        </section>
      )}
      {!lists && !failed && (
        <p role="status" className="text-body-large" data-import-waiting="">
          {t('listImport.waiting')}
        </p>
      )}
      {failed && (
        <div className="flex flex-col items-start gap-4">
          <p role="alert" className="text-body-large">
            {t('listImport.loadError')}
          </p>
          <Button className={wrapButtonClass} onClick={() => setAttempt((n) => n + 1)}>
            {t('clubImport.retry')}
          </Button>
        </div>
      )}
      {lists && wanted && (
        <div className="flex flex-col items-start gap-4" data-import-gone="">
          <p role="alert" className="text-body-large">
            {t('listImport.gone')}
          </p>
          <Link to={IMPORT_PATH} className={cn(buttonVariants(), wrapButtonClass)}>
            {t('listImport.toImport')}
          </Link>
        </div>
      )}
      {lists &&
        !wanted &&
        lists.map((l) => {
          const id = `import-${l.module}-${l.kind}`;
          const description = nameIn(l.description, lang);
          return (
            <section key={id} aria-labelledby={id} className={cardClass} data-import-list={`${l.module}/${l.kind}`}>
              <h2 id={id} className="text-title-medium wrap-anywhere">
                {nameIn(l.name, lang, l.kind)}
              </h2>
              <p className="text-body-medium text-on-surface-variant wrap-anywhere">
                {t('listImport.choice.for', { module: nameIn(l.moduleName, lang, l.module) })}
                {description && ` ${description}`}
              </p>
              {l.blocked.length > 0 && <p className="text-body-medium">{t('listImport.choice.blocked')}</p>}
              <Link to={listPath(l.module, l.kind)} aria-describedby={id} className={cn(buttonVariants(), wrapButtonClass)}>
                {t('listImport.choice.open')}
              </Link>
            </section>
          );
        })}
      <HelpLink href={helpHref('import', 'listen')}>{t('clubImport.help')}</HelpLink>
    </div>
  );
}
