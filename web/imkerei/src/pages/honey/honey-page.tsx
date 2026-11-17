// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/honey/honey-page.tsx and honey-lot-card.tsx: the
// open lots with what is left and their withdrawal mark, the closed ones
// folded away, "Neue Charge" and the jar types. Empty, a short
// introduction (jar type, lot, filling) with "Später" and "Jetzt nicht".
// Only with network: nothing of honey goes on the device.
import { ChevronRight, Package, Plus } from 'lucide-react';
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { useHoneyLots } from '@/api/hooks';
import { useOfflineReason } from '@/components/offline-reason';
import { PageHeader } from '@/components/page';
import { ErrorView, ForbiddenPage, Loading } from '@/components/states';
import { formatNumber } from '@/lib/format';
import { dismissIntro, introDismissed } from '@/lib/honey';
import { usePermissions } from '@/lib/permissions';
import type { HoneyLot } from '@/types';
import { LotConflictMark } from './honey-parts';
import { LotCreateDialog } from './lot-create-dialog';

function LotRow({ lot }: { lot: HoneyLot }) {
  const { t, i18n } = useTranslation();
  return (
    <li>
      <Link
        to={`/honey/lots/${lot.id}`}
        className="hover:bg-on-surface/8 focus-visible:outline-ring flex min-h-12 items-center justify-between gap-3 px-4 py-3 focus-visible:outline-3 focus-visible:-outline-offset-3 focus-visible:outline-solid"
      >
        <span className="flex min-w-0 flex-col gap-1">
          <span className="text-title-medium flex flex-wrap items-center gap-2 break-words">
            {t('honey.lot.number', { lot: lot.lotNumber })}
            <LotConflictMark lot={lot} />
          </span>
          <span className="text-body-medium text-on-surface-variant flex flex-wrap gap-x-3 break-words">
            <span>{lot.honeyType}</span>
            <span>{t('honey.lot.remaining', { kg: formatNumber(lot.remainingKg, i18n.language, 1) })}</span>
          </span>
        </span>
        <ChevronRight aria-hidden="true" className="text-on-surface-variant size-5 shrink-0" />
      </Link>
    </li>
  );
}

function LotList({ lots }: { lots: HoneyLot[] }) {
  return (
    <ul className="bg-surface-container-low divide-outline-variant flex flex-col divide-y overflow-hidden rounded-large">
      {lots.map((l) => (
        <LotRow key={l.id} lot={l} />
      ))}
    </ul>
  );
}

/** The three steps, once, until "Jetzt nicht"; "Später" puts it away until the next visit. */
function Intro({ onLater, onNotNow }: { onLater: () => void; onNotNow: () => void }) {
  const { t } = useTranslation();
  const id = useId();
  return (
    <section aria-labelledby={id} className="bg-surface-container-low flex flex-col gap-3 rounded-large p-4">
      <h2 id={id} className="text-title-large">
        {t('honey.intro.title')}
      </h2>
      <ol className="text-body-large flex list-decimal flex-col gap-2 ps-6">
        <li>{t('honey.intro.jarType')}</li>
        <li>{t('honey.intro.lot')}</li>
        <li>{t('honey.intro.filling')}</li>
      </ol>
      <div className="flex flex-wrap gap-2">
        <Button asChild variant="outline">
          <Link to="/honey/jar-types">{t('honey.intro.toJarTypes')}</Link>
        </Button>
        <Button type="button" variant="ghost" onClick={onLater}>
          {t('honey.intro.later')}
        </Button>
        <Button type="button" variant="ghost" onClick={onNotNow}>
          {t('honey.intro.notNow')}
        </Button>
      </div>
    </section>
  );
}

function Honey() {
  const { t } = useTranslation();
  const titleId = useId();
  const lots = useHoneyLots(true);
  const offline = useOfflineReason({ text: t('honey.offline') });
  const [creating, setCreating] = useState(false);
  const [introAway, setIntroAway] = useState(introDismissed);

  const createButton = (
    <Button type="button" onClick={() => setCreating(true)} disabled={!offline.online} aria-describedby={offline.describedBy}>
      <Plus aria-hidden="true" />
      {t('honey.create.button')}
    </Button>
  );

  let body;
  if (lots.isPending) body = <Loading />;
  else if (lots.isError) body = <ErrorView error={lots.error} retry={() => void lots.refetch()} />;
  else {
    const open = lots.data.filter((l) => !l.closed);
    const closed = lots.data.filter((l) => l.closed);
    body = (
      <>
        {lots.data.length === 0 &&
          (introAway ? (
            <p className="text-body-large text-on-surface-variant">{t('honey.empty')}</p>
          ) : (
            <Intro
              onLater={() => setIntroAway(true)}
              onNotNow={() => {
                dismissIntro();
                setIntroAway(true);
              }}
            />
          ))}
        {open.length > 0 && (
          <section className="flex flex-col gap-3" aria-labelledby={`${titleId}-open`}>
            <h2 id={`${titleId}-open`} className="text-title-large">
              {t('honey.open')}
            </h2>
            <LotList lots={open} />
          </section>
        )}
        {lots.data.length > 0 && open.length === 0 && <p className="text-body-large text-on-surface-variant">{t('honey.noOpen')}</p>}
        {closed.length > 0 && (
          <details className="flex flex-col gap-3">
            <summary className="text-title-medium focus-visible:outline-ring min-h-12 cursor-pointer content-center rounded-small focus-visible:outline-3 focus-visible:outline-solid">
              {t('honey.closed', { count: closed.length })}
            </summary>
            <div className="mt-3">
              <LotList lots={closed} />
            </div>
          </details>
        )}
      </>
    );
  }

  return (
    <>
      <PageHeader
        title={t('honey.title')}
        actions={
          <>
            <Button asChild variant="outline">
              <Link to="/honey/jar-types">
                <Package aria-hidden="true" />
                {t('honey.jarTypes')}
              </Link>
            </Button>
            {createButton}
          </>
        }
      />
      {offline.reason}
      {body}
      <LotCreateDialog open={creating} onClose={() => setCreating(false)} />
    </>
  );
}

export function HoneyPage() {
  // Lots are the keeper's own: the right to write, no apiary role.
  if (!usePermissions().write) return <ForbiddenPage />;
  return <Honey />;
}
