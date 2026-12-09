import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { DeskItems } from '@/components/desk-items';
import { DeskTiles } from '@/components/desk-tiles';
import { DeskWizards } from '@/components/desk-wizards';
import { HelperInviteReminder } from '@/components/helper-invite-reminder';
import { SecondFactorReminder } from '@/components/second-factor-notice';
import { wrapButtonClass } from '@/components/wrap-button';
import { MEMBERS_PATH } from '@/lib/members';
import { ROLE_PARAM } from '@/lib/people';
import { listNotices, type Notice } from '@/lib/accounts';
import { getDesk, getModules, mergeTiles, selfServiceTile, type Desk, type DeskModules } from '@/lib/desk';
import { grantsHave, useGrants } from '@/lib/grants-context';
import { fetchHealth, type Health } from '@/lib/health';
import { ADMIN_ROLE, RIGHT_ACCOUNTS_READ } from '@/lib/roles';
import { useSettings } from '@/lib/settings-context';

/**
 * The desk, the start page: notices, open assistants, today, new, tiles
 * and, small at the end, the state of the core (docs/schreibtisch.md).
 */
export function HomePage() {
  const { t } = useTranslation();
  const { club } = useSettings();

  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-col gap-2">
        <h1 className="text-headline-medium wrap-anywhere medium:text-headline-large">
          {club?.name ? t('home.titleClub', { name: club.name }) : t('home.title')}
        </h1>
        <p className="text-body-large text-on-surface-variant">{t('home.intro')}</p>
      </header>

      <Notices />

      <SecondFactorReminder />

      <HelperInviteReminder />

      <DeskSections />

      <CoreStatus />
    </div>
  );
}

type DeskState = { state: 'loading' } | { state: 'ok'; desk: Desk } | { state: 'error' };

/** Mobile one column, from medium two: assistants, today | new, tiles. */
function DeskSections() {
  const { t, i18n } = useTranslation();
  const [desk, setDesk] = useState<DeskState>({ state: 'loading' });
  const [modules, setModules] = useState<DeskModules | null | undefined>(undefined);
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    setDesk({ state: 'loading' });
    getDesk(controller.signal).then(
      (d) => {
        if (!controller.signal.aborted) setDesk({ state: 'ok', desk: d });
      },
      () => {
        if (!controller.signal.aborted) setDesk({ state: 'error' });
      },
    );
    getModules(controller.signal).then(
      (m) => {
        if (!controller.signal.aborted) setModules(m);
      },
      () => {
        if (!controller.signal.aborted) setModules(null);
      },
    );
    return () => controller.abort();
  }, [attempt]);

  if (desk.state === 'loading') {
    return (
      <p role="status" className="text-body-large text-on-surface-variant">
        {t('desk.loading')}
      </p>
    );
  }
  if (desk.state === 'error') {
    return (
      <div className="flex flex-col items-start gap-3 rounded-large bg-surface-container-low p-4">
        <p role="status" className="text-body-large">
          {t('desk.error')}
        </p>
        <Button variant="outline" className={wrapButtonClass} onClick={() => setAttempt((n) => n + 1)}>
          {t('desk.reload')}
        </Button>
      </div>
    );
  }
  const d = desk.desk;
  const tiles = modules
    ? mergeTiles(modules.modules, d.tiles, d.sections.tiles, i18n.language, selfServiceTile(modules.selfService, t('desk.tiles.selfService')))
    : modules;
  return (
    <div className="grid grid-cols-1 gap-6 medium:grid-cols-2">
      <DeskWizards items={d.sections.wizards} unavailable={d.unavailableSections.includes('wizards')} />
      <DeskItems section="today" desk={d} />
      <DeskItems section="new" desk={d} />
      <DeskTiles
        tiles={tiles}
        unavailable={d.unavailableSections.includes('tiles')}
        onSaved={(saved) => setDesk({ state: 'ok', desk: { ...d, tiles: saved } })}
      />
    </div>
  );
}

function CoreStatus() {
  const { t } = useTranslation();
  const [health, setHealth] = useState<Health>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    setHealth({ state: 'loading' });
    void fetchHealth(controller.signal).then((result) => {
      if (!controller.signal.aborted) setHealth(result);
    });
    return () => controller.abort();
  }, [attempt]);

  const retry = useCallback(() => setAttempt((n) => n + 1), []);

  return (
    <section
      aria-labelledby="core-status-title"
      className="flex flex-col items-start gap-2 rounded-large bg-surface-container-lowest p-4"
    >
      <h2 id="core-status-title" className="text-title-small">
        {t('home.status.title')}
      </h2>
      <p role="status" className="text-body-medium text-on-surface-variant" data-state={health.state}>
        {health.state === 'loading' && t('home.status.loading')}
        {health.state === 'ok' && t('home.status.ok', { version: health.version })}
        {health.state === 'error' && t('home.status.error')}
      </p>
      {health.state === 'error' && <Button onClick={retry}>{t('home.status.retry')}</Button>}
    </section>
  );
}

/**
 * Notices of the core for the administration. They stay until the cause is
 * gone and cannot be dismissed. Without the right to read accounts (403),
 * signed out or offline the section is simply not there. Known rights
 * without core.accounts.read ask nothing: the core would answer 403.
 */
function Notices() {
  const { t } = useTranslation();
  const grants = useGrants();
  const ask = grants.state === 'error' || grantsHave(grants, RIGHT_ACCOUNTS_READ);
  const [loaded, setNotices] = useState<Notice[]>([]);
  const notices = ask ? loaded : [];

  useEffect(() => {
    if (!ask) return;
    const controller = new AbortController();
    listNotices(controller.signal).then(
      (list) => {
        if (!controller.signal.aborted) setNotices(list);
      },
      () => {
        if (!controller.signal.aborted) setNotices([]);
      },
    );
    return () => controller.abort();
  }, [ask]);

  if (notices.length === 0) return null;
  return (
    <section
      role="alert"
      aria-labelledby="home-notice-title"
      className="flex flex-col items-start gap-3 rounded-large bg-error-container p-4 text-on-error-container"
    >
      <h2 id="home-notice-title" className="text-title-medium">
        {t('home.notice.title')}
      </h2>
      {notices.map((n) => (
        <p key={`${n.id}-${n.accountId}`} className="text-body-large">
          {n.reason === 'member_erased' ? t('home.notice.memberErased') : t('home.notice.memberLeft')}
        </p>
      ))}
      <Button asChild>
        <Link to={noticeTarget(notices)}>{t('home.notice.toAccounts')}</Link>
      </Button>
    </section>
  );
}

/**
 * Where the notice leads: the holders of the administration, former members
 * included, so the person whose account it is shows up. An erased member is
 * no person any more: then the plain list, to pick another one.
 */
export function noticeTarget(notices: Notice[]): string {
  if (notices.every((n) => n.reason === 'member_erased')) return MEMBERS_PATH;
  return `${MEMBERS_PATH}?${ROLE_PARAM}=${ADMIN_ROLE}&status=all`;
}
