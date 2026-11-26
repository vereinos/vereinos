import { ChevronRight } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { useAccounts, useCategories, useCostCenters, useSettings } from '@/api/hooks';
import { StatusBanners } from '@/components/banners';
import { Message } from '@/components/message';
import { PageHeader } from '@/components/page';
import { SettingsForm } from '@/components/settings-form';
import { ErrorView, Loading } from '@/components/states';
import { YearCard } from '@/components/year-card';

/**
 * Einrichten (/settings, finanzen.einrichten): the fiscal years, the
 * settings and the ways to the accounts and to the categories and cost
 * centres, each with how many there are.
 */
export function SettingsPage() {
  const { t } = useTranslation();
  const settings = useSettings();
  const accounts = useAccounts(null);
  const categories = useCategories();
  const costCenters = useCostCenters();
  const [message, setMessage] = useState<string | null>(null);
  const count = (n: number | undefined) => (n === undefined ? '…' : String(n));
  return (
    <>
      <PageHeader title={t('settings.title')} subtitle={t('settings.subtitle')} help="/hilfe/finanzen#einrichten" />
      <StatusBanners />
      <Message text={message} />
      <nav aria-label={t('settings.cards.label')} className="grid gap-3 sm:grid-cols-2">
        <SetupCard to="/accounts" title={t('settings.cards.accounts')} text={t('settings.cards.accountsCount', { accounts: count(accounts.data?.accounts.length) })} />
        <SetupCard
          to="/categories"
          title={t('settings.cards.categories')}
          text={t('settings.cards.categoriesCount', { categories: count(categories.data?.length), costCenters: count(costCenters.data?.length) })}
        />
      </nav>
      <YearCard onDone={setMessage} />
      {settings.isPending ? (
        <Loading />
      ) : settings.isError ? (
        <ErrorView error={settings.error} retry={() => void settings.refetch()} />
      ) : (
        <SettingsForm settings={settings.data} onDone={setMessage} />
      )}
    </>
  );
}

function SetupCard({ to, title, text }: { to: string; title: string; text: string }) {
  return (
    <Link
      to={to}
      className="bg-surface-container-low border-outline-variant hover:bg-surface-container flex min-h-12 items-center justify-between gap-3 rounded-medium border p-4 focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ring"
    >
      <span className="flex min-w-0 flex-col gap-1">
        <span className="text-title-medium text-primary break-words">{title}</span>
        <span className="text-body-medium text-on-surface-variant">{text}</span>
      </span>
      <ChevronRight aria-hidden="true" className="size-5 shrink-0" />
    </Link>
  );
}
