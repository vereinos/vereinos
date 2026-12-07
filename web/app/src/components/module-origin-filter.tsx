import type { ReactNode } from 'react';
import { Check } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { cn } from '@vereinos/ui/lib/utils';
import { isPublisher, PUBLISHER_VEREINOS } from '@/lib/modules';

/** The origins among publishers, each once: VereinOS first, the others by short name. Unknown ones are left out. */
export function originsOf(publishers: Iterable<string | null | undefined>): string[] {
  const known = new Set<string>();
  for (const p of publishers) if (isPublisher(p)) known.add(p);
  return [...known].sort((a, b) => Number(b === PUBLISHER_VEREINOS) - Number(a === PUBLISHER_VEREINOS) || (a < b ? -1 : a > b ? 1 : 0));
}

/** The origin asked for, if a list with these origins offers it; else null ("All"). */
export function activeOrigin(asked: string | null, origins: readonly string[]): string | null {
  return asked !== null && origins.length > 1 && origins.includes(asked) ? asked : null;
}

const chipClass =
  'inline-flex min-h-12 items-center rounded-small border px-4 text-label-large focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring';

/**
 * Filter chips above a list of modules: "All", "VereinOS" and the short
 * name of each other publisher in the list. Nothing with a single origin.
 * Under a filter it says how many of the modules are shown. The row wraps
 * instead of scrolling sideways, so every chip stays visible on a phone.
 */
export function ModuleOriginFilter({
  origins,
  selected,
  onSelect,
  shown,
  total,
}: {
  /** As originsOf gives them. */
  origins: readonly string[];
  /** The chosen origin; null for "All". */
  selected: string | null;
  onSelect: (origin: string | null) => void;
  shown: number;
  total: number;
}) {
  const { t } = useTranslation();
  if (origins.length < 2) return null;
  const name = (p: string) => (p === PUBLISHER_VEREINOS ? t('modules.origin.vereinos') : p);
  return (
    <div className="flex flex-col gap-2">
      <div role="group" aria-label={t('modules.origin.label')} className="flex flex-wrap gap-2" data-origin-filter="">
        {/* "All" when already chosen does nothing, so the history gets no second, equal entry. */}
        <Chip pressed={selected === null} onClick={() => selected !== null && onSelect(null)} data="">
          {t('modules.origin.all')}
        </Chip>
        {origins.map((p) => (
          <Chip key={p} pressed={selected === p} onClick={() => onSelect(selected === p ? null : p)} data={p}>
            <span className="wrap-anywhere">{name(p)}</span>
          </Chip>
        ))}
      </div>
      {selected !== null && (
        <p className="text-body-medium text-on-surface-variant" data-origin-count="">
          {t('modules.origin.shown', { shown, count: total })}
        </p>
      )}
    </div>
  );
}

function Chip({ pressed, onClick, data, children }: { pressed: boolean; onClick: () => void; data: string; children: ReactNode }) {
  return (
    <button
      type="button"
      aria-pressed={pressed}
      onClick={onClick}
      data-origin={data}
      className={cn(
        chipClass,
        pressed
          ? 'gap-2 border-transparent bg-secondary-container pl-2 text-on-secondary-container'
          : 'border-outline-variant text-on-surface-variant hover:bg-on-surface/8',
      )}
    >
      {/* As the M3 filter chip: a chosen chip shows a check mark, not only a colour. */}
      {pressed && <Check aria-hidden="true" className="size-[18px] shrink-0" />}
      {children}
    </button>
  );
}
