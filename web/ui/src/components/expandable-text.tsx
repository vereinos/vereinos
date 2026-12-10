import * as React from 'react';
import { cn } from '../lib/utils';

/** Whether the collapsed content does not fit; called with the clamp classes applied. */
export type ExpandableTextMeasure = (el: HTMLElement) => boolean;

/** The texts of the button; web/ui has no i18n, the caller passes them. */
export interface ExpandableTextLabels {
  more: string;
  less: string;
}

export interface ExpandableTextProps {
  children: React.ReactNode;
  labels: ExpandableTextLabels;
  /** text: two lines with an ellipsis; block: a list or other blocks cut at two line heights. */
  mode?: 'text' | 'block';
  as?: 'p' | 'div' | 'span';
  /** Classes of the content element. */
  className?: string;
  /** Overrides the measurement of the provider and the default; keep it stable (not inline), or every render measures anew. */
  measure?: ExpandableTextMeasure;
  /** The id of the content, e.g. for aria-describedby; one is made up if missing. */
  id?: string;
  /** Data attributes go to the content element. */
  [data: `data-${string}`]: string | undefined;
}

export const defaultMeasure: ExpandableTextMeasure = (el) => el.scrollHeight - el.clientHeight > 1;

const MeasureContext = React.createContext<ExpandableTextMeasure | undefined>(undefined);

/** Sets the measurement for every ExpandableText below; tests use it, jsdom has no layout. */
export function ExpandableTextMeasureProvider({
  value,
  children,
}: {
  value: ExpandableTextMeasure;
  children: React.ReactNode;
}) {
  return <MeasureContext.Provider value={value}>{children}</MeasureContext.Provider>;
}

const CLAMP: Record<'text' | 'block', string[]> = {
  text: ['line-clamp-2'],
  block: ['max-h-[2lh]', 'overflow-hidden'],
};

const PRINT = 'print:line-clamp-none print:max-h-none print:overflow-visible';

const buttonClass =
  'min-h-12 min-w-12 cursor-pointer self-start rounded-small text-left text-label-large text-primary focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring print:hidden';

/**
 * A description that shows two lines and "Show more" below when, and only
 * when, it needs more than two lines at the current width. The decision is
 * measured, not guessed from the length, and measured again whenever the
 * size changes (width, rotation, font size, web fonts) or the content does.
 * The whole text stays in the DOM, so a screen reader reads it all; focus
 * on something cut off opens it, so the focus never disappears (WCAG
 * 2.4.11). Print shows everything.
 */
export function ExpandableText({
  children,
  labels,
  mode = 'text',
  as: Tag = 'p',
  className,
  measure,
  id: givenId,
  ...data
}: ExpandableTextProps) {
  const fromContext = React.useContext(MeasureContext);
  const measureFn = measure ?? fromContext ?? defaultMeasure;
  const ref = React.useRef<HTMLElement>(null);
  const madeId = React.useId();
  const id = givenId ?? madeId;
  const [overflowing, setOverflowing] = React.useState(false);
  const [expanded, setExpanded] = React.useState(false);

  // Measures the collapsed form whatever is shown: the clamp classes are
  // added for the measurement and taken away again before the browser paints.
  const check = React.useCallback(() => {
    const el = ref.current;
    if (!el) return;
    const added = CLAMP[mode].filter((c) => !el.classList.contains(c));
    el.classList.add(...added);
    const over = measureFn(el);
    el.classList.remove(...added);
    setOverflowing(over);
  }, [measureFn, mode]);

  React.useLayoutEffect(check, [check, children]);

  React.useEffect(() => {
    const el = ref.current;
    if (!el || typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver(() => check());
    observer.observe(el);
    return () => observer.disconnect();
  }, [check]);

  const clamped = overflowing && !expanded;
  const toggle = () => setExpanded((e) => !e);

  return (
    <div className="flex min-w-0 flex-col">
      <Tag
        {...data}
        ref={ref as React.Ref<never>}
        id={id}
        data-expandable={clamped ? 'collapsed' : 'open'}
        className={cn(className, clamped && CLAMP[mode], PRINT)}
        onFocus={() => {
          if (clamped) setExpanded(true);
        }}
      >
        {children}
      </Tag>
      {overflowing && (
        <button
          type="button"
          aria-expanded={expanded}
          aria-controls={id}
          // Several "Show more" on a page: the text it opens tells them apart.
          aria-describedby={id}
          className={buttonClass}
          // Inside a <label> (a role card with a checkbox) the click must not
          // reach the label, or it would tick the box.
          onClick={(e) => {
            e.preventDefault();
            e.stopPropagation();
            toggle();
          }}
          // The keys are handled here, not through the click the browser
          // derives from them, so they work the same everywhere.
          onKeyDown={(e) => {
            if (e.key !== 'Enter' && e.key !== ' ') return;
            e.preventDefault();
            e.stopPropagation();
            toggle();
          }}
          onKeyUp={(e) => {
            if (e.key === ' ') e.preventDefault();
          }}
        >
          {expanded ? labels.less : labels.more}
        </button>
      )}
    </div>
  );
}
