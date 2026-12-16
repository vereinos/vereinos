import { differenceInCalendarDays, format, type Locale } from 'date-fns';
import { de, enUS } from 'date-fns/locale';
import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { formatNumber } from '@/lib/format';
import { segments, type Series } from '@/lib/charts';

const W = 360;
const H = 180;
const LEFT = 32;
const RIGHT = 12;
const TOP = 10;
const BOTTOM = 26;

/**
 * Per series a colour, a mark and a dash, so colour is never the only difference (WCAG 1.4.1).
 * Four, as the largest chart has four series; no error colour, as no series is a warning.
 */
const LOOKS = [
  { stroke: 'stroke-primary', fill: 'fill-primary', mark: 'circle', dash: undefined },
  { stroke: 'stroke-tertiary', fill: 'fill-tertiary', mark: 'square', dash: '6 3' },
  { stroke: 'stroke-outline', fill: 'fill-outline', mark: 'triangle', dash: '2 3' },
  { stroke: 'stroke-on-surface-variant', fill: 'fill-on-surface-variant', mark: 'diamond', dash: '8 3 2 3' },
] as const;
type Look = (typeof LOOKS)[number];

export function dateLocale(lang: string): Locale {
  return lang.startsWith('de') ? de : enUS;
}

function Mark({ look, x, y }: { look: Look; x: number; y: number }) {
  const r = 4;
  const cls = look.fill;
  switch (look.mark) {
    case 'circle':
      return <circle cx={x} cy={y} r={r} className={cls} />;
    case 'square':
      return <rect x={x - r} y={y - r} width={2 * r} height={2 * r} className={cls} />;
    case 'triangle':
      return <polygon points={`${x},${y - r - 1} ${x + r + 1},${y + r} ${x - r - 1},${y + r}`} className={cls} />;
    case 'diamond':
      return <polygon points={`${x},${y - r - 1} ${x + r + 1},${y} ${x},${y + r + 1} ${x - r - 1},${y}`} className={cls} />;
  }
}

/** The look of a series as a small picture for the legend. */
function Sample({ look }: { look: Look }) {
  return (
    <svg viewBox="0 0 32 12" width="32" height="12" aria-hidden="true" focusable="false" className="shrink-0">
      <line x1="0" y1="6" x2="32" y2="6" strokeWidth="2" strokeDasharray={look.dash} className={look.stroke} />
      <Mark look={look} x={16} y={6} />
    </svg>
  );
}

export interface LineChartProps {
  series: Series[];
  /** The names of the series, in their order. */
  names: string[];
  max: number;
  ticks: number[];
  title: string;
  description: string;
}

/**
 * A line chart as inline SVG: the x axis by calendar days, the y axis from
 * 0 to max. It scales to the width of its container; the legend is a list.
 */
export function LineChart({ series, names, max, ticks, title, description }: LineChartProps) {
  const { i18n } = useTranslation();
  const id = useId();
  const locale = dateLocale(i18n.language);
  const dates = series.flatMap((s) => s.points.map((p) => p.date));
  const first = new Date(Math.min(...dates.map((d) => d.getTime())));
  const last = new Date(Math.max(...dates.map((d) => d.getTime())));
  const span = differenceInCalendarDays(last, first);
  const plotW = W - LEFT - RIGHT;
  const plotH = H - TOP - BOTTOM;
  const x = (d: Date) => (span === 0 ? LEFT + plotW / 2 : LEFT + (differenceInCalendarDays(d, first) / span) * plotW);
  const y = (v: number) => TOP + plotH - (v / max) * plotH;
  const label = (d: Date) => format(d, 'P', { locale });

  return (
    <div className="flex flex-col gap-2">
      <svg
        role="img"
        aria-labelledby={`${id}-title ${id}-desc`}
        viewBox={`0 0 ${W} ${H}`}
        className="h-auto w-full max-w-xl"
        focusable="false"
      >
        <title id={`${id}-title`}>{title}</title>
        <desc id={`${id}-desc`}>{description}</desc>
        <g aria-hidden="true">
          {ticks.map((tick) => (
            <g key={tick}>
              <line x1={LEFT} x2={W - RIGHT} y1={y(tick)} y2={y(tick)} strokeWidth="1" className="stroke-outline-variant" />
              <text x={LEFT - 6} y={y(tick)} dy="0.35em" textAnchor="end" fontSize="12" className="fill-on-surface-variant">
                {formatNumber(tick, i18n.language)}
              </text>
            </g>
          ))}
          {span === 0 ? (
            <text x={x(first)} y={H - 6} textAnchor="middle" fontSize="12" className="fill-on-surface-variant">
              {label(first)}
            </text>
          ) : (
            <>
              <text x={LEFT} y={H - 6} textAnchor="start" fontSize="12" className="fill-on-surface-variant">
                {label(first)}
              </text>
              <text x={W - RIGHT} y={H - 6} textAnchor="end" fontSize="12" className="fill-on-surface-variant">
                {label(last)}
              </text>
            </>
          )}
          {series.map((s, i) => {
            const look = LOOKS[i % LOOKS.length]!;
            return (
              <g key={s.key}>
                {segments(s.points)
                  .filter((run) => run.length > 1)
                  .map((run) => (
                    <polyline
                      key={run[0]!.date.getTime()}
                      points={run.map((p) => `${x(p.date)},${y(p.value)}`).join(' ')}
                      fill="none"
                      strokeWidth="2"
                      strokeLinejoin="round"
                      strokeDasharray={look.dash}
                      className={look.stroke}
                    />
                  ))}
                {s.points.map((p, j) => (
                  <Mark key={j} look={look} x={x(p.date)} y={y(p.value)} />
                ))}
              </g>
            );
          })}
        </g>
      </svg>
      <ul className="text-body-medium flex flex-wrap gap-x-4 gap-y-1">
        {series.map((s, i) => (
          <li key={s.key} className="flex items-center gap-2">
            <Sample look={LOOKS[i % LOOKS.length]!} />
            {names[i]}
          </li>
        ))}
      </ul>
    </div>
  );
}
