// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// the score cards of hive-header-stats.tsx and score-preview.tsx, as a list.
import { TriangleAlert } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { formatNumber } from '@/lib/format';
import type { Score } from '@/types';

const PARTS = ['overallScore', 'populationScore', 'storesScore', 'queenScore'] as const;

/** Warnings of the score, translated; unknown codes get a general text. */
export function Warnings({ warnings }: { warnings: string[] }) {
  const { t } = useTranslation();
  if (warnings.length === 0) return null;
  return (
    <Alert role="note" variant="destructive">
      <TriangleAlert aria-hidden="true" />
      <AlertDescription>
        <ul className="flex flex-col gap-1">
          {warnings.map((w) => (
            <li key={w}>{t([`warning.${w}`, 'warning.unknown'])}</li>
          ))}
        </ul>
      </AlertDescription>
    </Alert>
  );
}

/** The scores out of 10; a missing one is "not rated". */
export function ScoreList({ score, title }: { score: Score; title: string }) {
  const { t, i18n } = useTranslation();
  return (
    <section aria-label={title} className="flex flex-col gap-3">
      <h2 className="text-title-large">{title}</h2>
      <dl className="grid grid-cols-2 gap-3 medium:grid-cols-4">
        {PARTS.map((p) => {
          const v = score[p];
          return (
            <div key={p} className="bg-surface-container-low rounded-medium p-3">
              <dt className="text-label-medium text-on-surface-variant">{t(`score.${p}`)}</dt>
              <dd className="text-title-large">
                {v === null ? t('score.none') : t('score.outOfTen', { value: formatNumber(v, i18n.language) })}
              </dd>
            </div>
          );
        })}
      </dl>
      <Warnings warnings={score.warnings} />
    </section>
  );
}
