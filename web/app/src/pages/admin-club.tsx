import { useTranslation } from 'react-i18next';
import { Flag, Globe, Mail, Sparkles } from 'lucide-react';
import type { Destination } from '@/components/destinations';
import { allowedDestinations } from '@/components/navigation';
import { AI_PATH, RIGHT_AI_MANAGE } from '@/lib/ai';
import { PageHeading } from '@/components/page-heading';
import { CLUB_WIZARD_PATH, RIGHT_CLUB_WRITE } from '@/lib/club';
import { DOMAIN_PATH, RIGHT_SYSTEM_READ } from '@/lib/domain';
import { useGrants } from '@/lib/grants-context';
import { MAIL_PATH } from '@/lib/mail';
import type { ClubWizardState } from './club-wizard';
import { AreaTiles } from './admin-home';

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
  { to: DOMAIN_PATH, label: 'domain.menu', icon: Globe, anyOf: [RIGHT_SYSTEM_READ], hint: 'admin.club.domain' },
  { to: AI_PATH, label: 'ai.menu', icon: Sparkles, anyOf: [RIGHT_AI_MANAGE], hint: 'admin.club.ai' },
];

/** Verwaltung → Verein: the setup wizard, the mailbox, domain and certificates and the AI provider, each with its right. */
export function AdminClubPage() {
  const { t } = useTranslation();
  const grants = useGrants();
  // The guard let the page open with one of the rights. If the rights could
  // not be loaded, all links show, and the pages behind them ask the API.
  const areas = grants.state === 'ready' ? allowedDestinations(CLUB_AREAS, grants) : CLUB_AREAS;
  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-col gap-2">
        <PageHeading>{t('admin.club.title')}</PageHeading>
        <p className="text-body-large text-on-surface-variant">{t('admin.club.intro')}</p>
      </header>
      <AreaTiles areas={areas} />
    </div>
  );
}
