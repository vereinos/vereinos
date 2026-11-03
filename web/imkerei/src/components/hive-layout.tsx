// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// pages/apiaries/components/hives-layout/hives-layout.tsx, without drag and
// drop; places are set in the hive form (WCAG 2.5.7).
import { LayoutGrid, List } from 'lucide-react';
import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useSearchParams } from 'react-router';
import { cn } from '@vereinos/ui/lib/utils';
import { HiveStatusBadge } from '@/components/badges';
import { hiveLayout, type LayoutHive } from '@/lib/layout';

/** The URL parameter of the view at an apiary and its value for the layout; the list has none. */
export const LAYOUT_PARAM = 'view';
export const LAYOUT_PLAN = 'plan';

/**
 * Whether the layout is chosen and how to choose. The choice lives in the
 * URL only (replace: "back" leaves the apiary, not the view), never in
 * the browser store; the list is the default.
 */
export function useLayoutView(): [boolean, (plan: boolean) => void] {
  const [params, setParams] = useSearchParams();
  const choose = (plan: boolean) =>
    setParams(
      (p) => {
        const next = new URLSearchParams(p);
        if (plan) next.set(LAYOUT_PARAM, LAYOUT_PLAN);
        else next.delete(LAYOUT_PARAM);
        return next;
      },
      { replace: true },
    );
  return [params.get(LAYOUT_PARAM) === LAYOUT_PLAN, choose];
}

/** "Liste" / "Lageplan" as segmented buttons. */
export function LayoutSwitch({ plan, onChange }: { plan: boolean; onChange: (plan: boolean) => void }) {
  const { t } = useTranslation();
  const segment = (on: boolean) =>
    cn(
      'border-outline text-label-large inline-flex min-h-12 items-center gap-2 border px-4 focus-visible:z-10 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring',
      on ? 'bg-secondary-container text-on-secondary-container' : 'text-on-surface',
    );
  return (
    <div role="group" aria-label={t('layout.view.label')} className="flex">
      <button type="button" aria-pressed={!plan} onClick={() => onChange(false)} className={cn(segment(!plan), 'rounded-l-full')}>
        <List aria-hidden="true" className="size-5" />
        {t('layout.view.list')}
      </button>
      <button type="button" aria-pressed={plan} onClick={() => onChange(true)} className={cn(segment(plan), '-ml-px rounded-r-full')}>
        <LayoutGrid aria-hidden="true" className="size-5" />
        {t('layout.view.plan')}
      </button>
    </div>
  );
}

/** "Reihe 2 · Platz 3": rows and places count from 1 for people, the API from 0. */
export function usePositionText() {
  const { t } = useTranslation();
  return (row: number, col: number) => t('layout.position', { row: row + 1, col: col + 1 });
}

const linkClass =
  'text-body-large text-primary inline-flex min-h-12 min-w-0 items-center break-words underline-offset-4 hover:underline';

/**
 * The hives of an apiary as a grid of their places, then those without a
 * place. Several hives on one place stand below each other with their
 * number as text, never as colour alone.
 */
export function HiveLayout({ hives }: { hives: readonly LayoutHive[] }) {
  const { t } = useTranslation();
  const position = usePositionText();
  const layout = hiveLayout(hives);
  const scrollHint = useId();
  return (
    <div className="flex min-w-0 flex-col gap-3">
      {layout.cells.length === 0 ? (
        <p className="text-body-large text-on-surface-variant">{t('layout.none')}</p>
      ) : (
        <>
          <p id={scrollHint} className="sr-only">
            {t('layout.scrollHint')}
          </p>
          <div
            role="region"
            aria-label={t('layout.title')}
            aria-describedby={scrollHint}
            tabIndex={0}
            className="max-w-full overflow-x-auto rounded-medium focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring"
          >
            <div className="grid gap-2 p-1" style={{ gridTemplateColumns: `repeat(${layout.cols.length}, minmax(7rem, 1fr))` }}>
              {layout.cells.map((cell) =>
                cell.hives.length === 0 ? (
                  <div
                    key={`${cell.row}:${cell.col}`}
                    aria-hidden="true"
                    className="border-outline-variant min-h-12 rounded-medium border-2 border-dashed"
                    style={{ gridRow: cell.gridRow, gridColumn: cell.gridColumn }}
                  />
                ) : (
                  <div
                    key={`${cell.row}:${cell.col}`}
                    className="flex min-w-0 flex-col gap-2"
                    style={{ gridRow: cell.gridRow, gridColumn: cell.gridColumn }}
                  >
                    {cell.hives.length > 1 && (
                      <p className="text-label-medium text-on-surface-variant">{t('layout.shared', { count: cell.hives.length })}</p>
                    )}
                    {cell.hives.map((h) => (
                      <Link
                        key={h.id}
                        to={`/hives/${h.id}`}
                        className="bg-surface-container-high text-on-surface hover:bg-surface-container-highest flex min-h-12 min-w-12 flex-col gap-1 rounded-medium p-3 break-words focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring"
                      >
                        <span className="text-title-small">{h.name}</span>
                        <span className="text-body-small text-on-surface-variant">{position(cell.row, cell.col)}</span>
                        {h.status !== 'ACTIVE' && <HiveStatusBadge status={h.status} />}
                      </Link>
                    ))}
                  </div>
                ),
              )}
            </div>
          </div>
        </>
      )}
      {layout.unplaced.length > 0 && (
        <section className="flex flex-col gap-2" aria-labelledby="layout-unplaced">
          <h3 id="layout-unplaced" className="text-title-medium">
            {t('layout.unplaced')}
          </h3>
          <ul className="divide-outline-variant bg-surface-container-low flex flex-col divide-y rounded-large">
            {layout.unplaced.map((h) => (
              <li key={h.id} className="flex flex-wrap items-center justify-between gap-2 px-4">
                <Link to={`/hives/${h.id}`} className={linkClass}>
                  {h.name}
                </Link>
                {h.status !== 'ACTIVE' && <HiveStatusBadge status={h.status} />}
              </li>
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}
