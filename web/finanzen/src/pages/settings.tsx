import { Check, ChevronRight } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { useAccounts, useCategories, useCostCenters, useSettings } from '@/api/hooks';
import { StatusBanners } from '@/components/banners';
import { FourEyesCard } from '@/components/four-eyes-card';
import { Message } from '@/components/message';
import { PageHeader } from '@/components/page';
import { SettingsForm } from '@/components/settings-form';
import { ErrorView, Loading } from '@/components/states';
import { YearCard } from '@/components/year-card';

/**
 * Einrichten (/settings, finanzen.einrichten) in the order of the setup:
 * the fiscal years, then the ways to the accounts and to the categories
 * and cost centres (each with how many there are, "done" once there is
 * one), then the settings and the switch of four eyes.
 */
export function SettingsPage() {
  const { t } = useTranslation();
  const settings = useSettings();
  const accounts = useAccounts(null);
  const categories = useCategories();
  const costCenters = useCostCenters();
  const [message, setMessage] = useState<string | null>(null);
  // A request to switch four eyes off: the message shows the hourglass, not the tick.
  const [waiting, setWaiting] = useState(false);
  // A request of the role for notifications (F4d-ix): the message also links to the approvals.
  const [link, setLink] = useState(false);
  const done = (m: string, w = false) => {
    setMessage(m);
    setWaiting(w);
    setLink(false);
  };
  const roleDone = (m: string, w: boolean) => {
    done(m, w);
    setLink(w);
  };
  const count = (n: number | undefined) => (n === undefined ? '…' : String(n));
  return (
    <>
      <PageHeader
        title={t('settings.title')}
        subtitle={t('settings.subtitle')}
        help="/hilfe/finanzen-einrichten"
        actions={
          <Button asChild variant="outline">
            <Link to="/setup">{t('settings.wizard')}</Link>
          </Button>
        }
      />
      <StatusBanners />
      {/* The form stands far below: the waiting message of a requested role takes the focus, so it scrolls into view. */}
      <Message text={message} waiting={waiting} focus={link}>
        {link && (
          <Button asChild variant="outline">
            <Link to="/approvals">{t('settingChange.toApprovals')}</Link>
          </Button>
        )}
      </Message>
      <YearCard onDone={done} />
      <nav aria-label={t('settings.cards.label')} className="grid gap-3 sm:grid-cols-2">
        <SetupCard
          to="/accounts"
          title={t('settings.cards.accounts')}
          text={t('settings.cards.accountsCount', { accounts: count(accounts.data?.accounts.length) })}
          done={!!accounts.data?.accounts.length}
        />
        <SetupCard
          to="/categories"
          title={t('settings.cards.categories')}
          text={t('settings.cards.categoriesCount', { categories: count(categories.data?.length), costCenters: count(costCenters.data?.length) })}
          done={!!categories.data?.length}
        />
      </nav>
      {settings.isPending ? (
        <Loading />
      ) : settings.isError ? (
        <ErrorView error={settings.error} retry={() => void settings.refetch()} />
      ) : (
        <>
          <SettingsForm settings={settings.data} onDone={roleDone} />
          <FourEyesCard settings={settings.data} onDone={done} />
        </>
      )}
    </>
  );
}

function SetupCard({ to, title, text, done }: { to: string; title: string; text: string; done: boolean }) {
  const { t } = useTranslation();
  return (
    <Link
      to={to}
      className="bg-surface-container-low border-outline-variant hover:bg-surface-container flex min-h-12 items-center justify-between gap-3 rounded-medium border p-4 focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ring"
    >
      <span className="flex min-w-0 flex-col gap-1">
        <span className="text-title-medium text-primary break-words">{title}</span>
        <span className="text-body-medium text-on-surface-variant">{text}</span>
        {done && (
          <span className="text-label-large text-primary flex items-center gap-1">
            <Check aria-hidden="true" className="size-4 shrink-0" />
            {t('settings.cards.done')}
          </span>
        )}
      </span>
      <ChevronRight aria-hidden="true" className="size-5 shrink-0" />
    </Link>
  );
}
