// Small pieces the harvest pages share: status, conflict mark, the water
// content rating and weights. Meaning never only in colour: each carries
// its text, the icons are decoration.
import { CircleCheck, CircleMinus, OctagonAlert, TriangleAlert } from 'lucide-react';
import { useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import { Badge } from '@vereinos/ui/components/badge';
import { formatNumber } from '@/lib/format';
import { waterRatingKey } from '@/lib/harvests';
import type { HarvestStatus, WaterRating } from '@/types';

export function HarvestStatusBadge({ status }: { status: HarvestStatus }) {
  const { t } = useTranslation();
  const variant = status === 'COMPLETED' ? 'default' : status === 'IN_PROGRESS' ? 'secondary' : 'outline';
  return <Badge variant={variant}>{t(`harvest.status.${status}`)}</Badge>;
}

/** "Wartezeit" with a warning sign, on a harvest whose day lies in a withdrawal period. */
export function ConflictMark({ count }: { count: number }) {
  const { t } = useTranslation();
  if (count === 0) return null;
  return (
    <Badge variant="destructive">
      <TriangleAlert aria-hidden="true" />
      {t('harvest.conflicts.mark', { count })}
    </Badge>
  );
}

/** The rating of the server as text with a sign; without water content "nicht gemessen". */
export function WaterRatingText({ rating }: { rating: WaterRating | null }) {
  const { t } = useTranslation();
  const key = waterRatingKey(rating) ?? 'harvest.water.none';
  const Icon = rating === 'ok' ? CircleCheck : rating === 'aboveQualityMark' ? TriangleAlert : rating === 'aboveLimit' ? OctagonAlert : CircleMinus;
  const tone = rating === 'aboveLimit' ? 'text-error' : rating === 'ok' ? 'text-on-surface' : 'text-on-surface-variant';
  return (
    <p className={`text-body-large flex items-center gap-2 ${tone}`}>
      <Icon aria-hidden="true" className="size-5 shrink-0" />
      <span>{t(key)}</span>
    </p>
  );
}

/** A weight as the server has it: 12,4 kg. */
export function formatWeight(amount: number, unit: string, lang: string): string {
  return `${formatNumber(amount, lang, 1)} ${unit}`;
}

/** Leaving the browser with entries not saved asks first; nothing is kept on the device. */
export function useLeaveGuard(dirty: boolean) {
  useEffect(() => {
    if (!dirty) return;
    const ask = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener('beforeunload', ask);
    return () => window.removeEventListener('beforeunload', ask);
  }, [dirty]);
}
