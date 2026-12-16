import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { cn } from '@vereinos/ui/lib/utils';
import { formatCents } from '@/lib/money';
import type { ReserveFigures } from '@/types';

/** A label and its value, the value at the end; an amount never breaks. */
export function Row({ label, value, strong, amount }: { label: string; value: ReactNode; strong?: boolean; amount?: boolean }) {
  return (
    <div className={cn('flex flex-wrap justify-between gap-x-3', strong && 'text-title-small')}>
      <dt className={strong ? undefined : 'text-on-surface-variant'}>{label}</dt>
      <dd className={cn('ms-auto min-w-0 text-end tabular-nums', amount ? 'whitespace-nowrap' : 'break-words')}>{value}</dd>
    </div>
  );
}

/** State on January 1st, allocations, releases and state on December 31st of a year. */
export function Figures({ f }: { f: ReserveFigures }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  return (
    <dl className="text-body-medium grid gap-x-8 gap-y-1 medium:grid-cols-2">
      <Row label={t('reserves.figures.opening')} value={formatCents(f.opening_cents, lang)} amount />
      <Row label={t('reserves.figures.allocated')} value={formatCents(f.allocated_cents, lang)} amount />
      <Row label={t('reserves.figures.released')} value={formatCents(f.released_cents, lang)} amount />
      <Row label={t('reserves.figures.closing')} value={formatCents(f.closing_cents, lang)} amount strong />
    </dl>
  );
}
