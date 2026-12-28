import { useEffect, useId, useRef, useState } from 'react';
import { useLocation } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Flag, Globe, IdCard, Mail, Sparkles } from 'lucide-react';
import { useDesktopOnly } from '@/components/desktop-only';
import type { Destination } from '@/components/destinations';
import { allowedDestinations } from '@/components/navigation';
import { AI_PATH, RIGHT_AI_MANAGE } from '@/lib/ai';
import { PageHeading } from '@/components/page-heading';
import { CLUB_WIZARD_PATH, getClub, GUESTS_ANCHOR, RIGHT_CLUB_WRITE, saveGuestsEnabled } from '@/lib/club';
import { useClubWizard } from '@/lib/club-wizard-context';
import { useCoreVersion } from '@/lib/core-version';
import { DOMAIN_PATH, RIGHT_SYSTEM_READ } from '@/lib/domain';
import { useGrants } from '@/lib/grants-context';
import { MAIL_PATH } from '@/lib/mail';
import { MEMBER_FIELDS_PATH } from '@/lib/member-fields';
import { hasRight } from '@/lib/roles';
import { useSettings } from '@/lib/settings-context';
import { useApiError } from '@/lib/use-api-error';
import type { ClubWizardState } from './club-wizard';
import { AreaTiles } from './admin-home';
import { Description } from '@/components/description';

const CLUB_AREAS: Destination[] = [
  {
    to: CLUB_WIZARD_PATH,
    label: 'clubWizard.menu',
    icon: Flag,
    anyOf: [RIGHT_CLUB_WRITE],
    hint: 'admin.club.wizard',
    // From the first step, as the entry in the settings menu used to.
    linkState: { restart: true } satisfies ClubWizardState,
  },
  { to: MAIL_PATH, label: 'mail.menu', icon: Mail, anyOf: [RIGHT_CLUB_WRITE], hint: 'admin.club.mail' },
  {
    to: MEMBER_FIELDS_PATH,
    label: 'memberFields.menu',
    icon: IdCard,
    anyOf: [RIGHT_CLUB_WRITE],
    hint: 'admin.club.memberFields',
  },
  { to: DOMAIN_PATH, label: 'domain.menu', icon: Globe, anyOf: [RIGHT_SYSTEM_READ], hint: 'admin.club.domain' },
  { to: AI_PATH, label: 'ai.menu', icon: Sparkles, anyOf: [RIGHT_AI_MANAGE], hint: 'admin.club.ai' },
];

/**
 * Verwaltung → Verein: the setup wizard, the mailbox, domain and
 * certificates and the AI provider, each with its right; with
 * core.club.write also the switch "Allow guests".
 */
export function AdminClubPage() {
  const { t } = useTranslation();
  const grants = useGrants();
  // The guard let the page open with one of the rights. If the rights could
  // not be loaded, all links show, and the pages behind them ask the API.
  const allowed = grants.state === 'ready' ? allowedDestinations(CLUB_AREAS, grants) : CLUB_AREAS;
  // Once set up, the tile says that it changes the details instead of starting over.
  const setUp = useClubWizard().wizard?.state === 'done';
  const areas = allowed.map((a) =>
    setUp && a.to === CLUB_WIZARD_PATH ? { ...a, label: 'admin.club.change', hint: 'admin.club.changeHint' } : a,
  );
  // Only the switch for guests waits for a computer; the other areas stay open.
  const desktop = useDesktopOnly('club');
  const guests = grants.state === 'ready' && hasRight(grants.grants, RIGHT_CLUB_WRITE);
  const guestsCard = useRef<HTMLDivElement>(null);
  const { hash } = useLocation();
  // "Allow guests" in "My helpers" links to #gaeste: below the tiles it may be out of sight on a phone.
  useEffect(() => {
    if (guests && hash === `#${GUESTS_ANCHOR}`) guestsCard.current?.scrollIntoView?.({ block: 'start' });
  }, [guests, hash]);
  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-col gap-2">
        <PageHeading>{t('admin.club.title')}</PageHeading>
        <Description className="text-body-large text-on-surface-variant">{t('admin.club.intro')}</Description>
      </header>
      <AreaTiles areas={areas} />
      <CoreVersionRow />
      {guests && (
        // The anchor holds the notice too while it stands in for the switch.
        <div id={GUESTS_ANCHOR} ref={guestsCard}>
          {desktop.blocked ? desktop.notice : <GuestsSwitch />}
        </div>
      )}
    </div>
  );
}

/** The version of the core as selectable text, for questions and error reports; also on a phone. */
function CoreVersionRow() {
  const { t } = useTranslation();
  const version = useCoreVersion();
  return (
    <dl className="flex flex-col gap-1 rounded-large bg-surface-container-low p-4 medium:p-6" data-core-version="">
      <dt className="text-title-medium">{t('admin.club.version.label')}</dt>
      <dd className="text-body-large [overflow-wrap:anywhere]">
        {version.state === 'ok' && <span className="select-text">{t('admin.club.version.value', { version: version.version })}</span>}
        {version.state === 'loading' && (
          <span role="status" className="text-on-surface-variant">
            {t('admin.club.version.loading')}
          </span>
        )}
        {version.state === 'error' && <span className="text-on-surface-variant">{t('admin.club.version.error')}</span>}
      </dd>
    </dl>
  );
}

type Switch = { state: 'loading' } | { state: 'error' } | { state: 'ready'; enabled: boolean };

/** "Allow guests" (club.guests_enabled): off by default; members with core.guests.invite may then invite helpers. */
function GuestsSwitch() {
  const { t } = useTranslation();
  const { setClub } = useSettings();
  const handleError = useApiError();
  const [value, setValue] = useState<Switch>({ state: 'loading' });
  const [busy, setBusy] = useState(false);
  const [status, setStatus] = useState('');
  const [error, setError] = useState('');
  const titleId = useId();
  const hintId = useId();

  useEffect(() => {
    const controller = new AbortController();
    getClub(controller.signal).then(
      (c) => !controller.signal.aborted && setValue({ state: 'ready', enabled: c.guestsEnabled === true }),
      () => !controller.signal.aborted && setValue({ state: 'error' }),
    );
    return () => controller.abort();
  }, []);

  async function toggle(enabled: boolean) {
    if (busy) return;
    setBusy(true);
    setStatus('');
    setError('');
    try {
      const club = await saveGuestsEnabled(enabled);
      setClub(club);
      const now = club.guestsEnabled === true;
      setValue({ state: 'ready', enabled: now });
      setStatus(t(now ? 'admin.club.guests.on' : 'admin.club.guests.off'));
    } catch (err) {
      const problem = handleError(err);
      if (problem !== 'unauthenticated') setError(t(problem === 'forbidden' ? 'admin.club.guests.forbidden' : 'admin.club.guests.error'));
    } finally {
      setBusy(false);
    }
  }

  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-2 rounded-large bg-surface-container-low p-4 medium:p-6">
      <h2 id={titleId} className="text-title-large">
        {t('admin.club.guests.title')}
      </h2>
      {value.state === 'loading' && (
        <p role="status" className="text-body-medium">
          {t('admin.loading')}
        </p>
      )}
      {value.state === 'error' && (
        <p role="alert" className="text-body-medium text-error">
          {t('admin.club.guests.loadError')}
        </p>
      )}
      {value.state === 'ready' && (
        <label className="flex min-h-12 cursor-pointer items-center justify-between gap-3 rounded-small px-2 hover:bg-on-surface/8">
          <span className="text-body-large">{t('admin.club.guests.label')}</span>
          <input
            type="checkbox"
            role="switch"
            checked={value.enabled}
            aria-describedby={hintId}
            aria-disabled={busy || undefined}
            onChange={() => void toggle(!value.enabled)}
            className="size-5 shrink-0 accent-primary"
          />
        </label>
      )}
      <p id={hintId} className="px-2 text-body-medium text-on-surface-variant">
        {t('admin.club.guests.hint')}
      </p>
      <div aria-live="polite" aria-atomic="true" className="px-2 text-body-medium empty:hidden">
        {status}
      </div>
      <div aria-live="assertive" aria-atomic="true" className="px-2 text-body-medium text-error empty:hidden">
        {error}
      </div>
    </section>
  );
}
