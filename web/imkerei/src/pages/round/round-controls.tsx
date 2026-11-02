// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/round/round-controls.tsx, on the M3 tokens.
import { Minus, Plus } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { cn } from '@vereinos/ui/lib/utils';
import type { Finding } from './round-state';

export type FindingKey = 'queenSeen' | 'eggs' | 'swarmCells' | 'calm';

/**
 * A large tile for one finding, sized for gloves (at least 76 px high).
 * Tapping cycles it; an alarm finding (swarm cells) shows as an error when
 * present.
 */
export function FindingTile({
  finding,
  value,
  alarm = false,
  onToggle,
}: {
  finding: FindingKey;
  value: Finding;
  alarm?: boolean;
  onToggle: () => void;
}) {
  const { t } = useTranslation();
  const state = t(`round.finding.${value === true ? 'yes' : value === false ? 'no' : 'open'}`);
  const warn = alarm && value === true;
  return (
    <button
      type="button"
      onClick={onToggle}
      aria-pressed={value === true}
      className={cn(
        'flex min-h-[76px] flex-col items-start justify-center gap-1 rounded-large border-2 px-4 py-2 text-left transition-colors',
        'focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring',
        value === true && !warn && 'border-primary bg-primary-container text-on-primary-container',
        warn && 'border-error bg-error-container text-on-error-container',
        value !== true && 'border-outline-variant bg-surface-container-low text-on-surface',
      )}
    >
      <span className="text-title-medium">{t(`round.${finding}`)}</span>
      <span className="text-body-medium">{state}</span>
    </button>
  );
}

/** − value + for a frame count; each button at least 48 px. */
export function FrameStepper({
  label,
  value,
  max,
  onChange,
}: {
  label: string;
  value: number;
  max: number;
  onChange: (delta: number) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="bg-surface-container-low flex items-center gap-2 rounded-large py-2 pr-2 pl-4" role="group" aria-label={label}>
      <span className="text-title-medium grow">{label}</span>
      <button
        type="button"
        onClick={() => onChange(-1)}
        disabled={value <= 0}
        aria-label={t('round.frames.less', { label })}
        className="bg-secondary-container text-on-secondary-container flex size-13 items-center justify-center rounded-large focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring disabled:opacity-38"
      >
        <Minus className="size-6" aria-hidden="true" />
      </button>
      <output className="text-headline-small w-10 text-center tabular-nums" aria-live="polite">
        {value}
      </output>
      <button
        type="button"
        onClick={() => onChange(1)}
        disabled={value >= max}
        aria-label={t('round.frames.more', { label })}
        className="bg-primary text-on-primary flex size-13 items-center justify-center rounded-large focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring disabled:opacity-38"
      >
        <Plus className="size-6" aria-hidden="true" />
      </button>
    </div>
  );
}
