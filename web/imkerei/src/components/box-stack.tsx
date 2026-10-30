// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/hive/hive-detail-page/box-configurator/BoxStack.tsx
// and QueenExcluder.tsx, as a list to read without colours and drawings.
import { useTranslation } from 'react-i18next';
import { Badge } from '@vereinos/ui/components/badge';
import type { Box } from '@/types';

/** The boxes from top to bottom, as they stand on the hive. */
export function BoxStack({ boxes }: { boxes: Box[] }) {
  const { t } = useTranslation();
  const top = [...boxes].sort((a, b) => b.position - a.position);
  return (
    <ol className="divide-outline-variant bg-surface-container-low flex flex-col divide-y rounded-large" aria-label={t('boxes.stack')}>
      {top.map((b) => {
        const variant = b.variant ? t(`boxVariant.${b.variant}`) : '';
        // Frame sizes are proper names of the server; the same name twice says nothing.
        const size = b.frameSize?.name !== variant ? (b.frameSize?.name ?? '') : '';
        return (
          <li key={b.id} className="flex min-w-0 flex-wrap items-center justify-between gap-2 px-4 py-3">
            <div className="flex min-w-0 flex-col">
              <span className="text-title-small break-words">{t(`boxType.${b.type}`)}</span>
              <span className="text-body-medium text-on-surface-variant break-words">
                {[variant, size].filter(Boolean).join(' · ') || t('boxes.noVariant')}
              </span>
            </div>
            <span className="flex flex-wrap items-center gap-2">
              <span className="text-body-medium">{t('boxes.framesOf', { frames: b.frameCount, max: b.maxFrameCount })}</span>
              {b.hasExcluder && <Badge variant="outline">{t('boxes.excluder')}</Badge>}
              {b.winterized && <Badge variant="secondary">{t('boxes.winterized')}</Badge>}
            </span>
          </li>
        );
      })}
    </ol>
  );
}
