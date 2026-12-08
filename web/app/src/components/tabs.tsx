import { useEffect, useId, useRef, type KeyboardEvent, type ReactNode } from 'react';
import { cn } from '@vereinos/ui/lib/utils';

export interface TabItem<K extends string> {
  key: K;
  /** The visible label; label for screen readers when it differs (a badge read as a number). */
  label: ReactNode;
  ariaLabel?: string;
}

/**
 * Material 3 primary tabs after the WAI-ARIA tabs pattern: one tab stop,
 * arrow keys (and Home/End) move to the neighbour and select it at once.
 * The panel of the selected tab follows as children. Labels never break
 * inside a word: the tabs share the width while their labels fit and the
 * row scrolls sideways when they do not (M3 scrollable tabs), keeping the
 * selected tab in view.
 */
export function Tabs<K extends string>({
  label,
  tabs,
  selected,
  onSelect,
  children,
}: {
  /** Name of the tab list for screen readers. */
  label: string;
  tabs: readonly TabItem<K>[];
  selected: K;
  onSelect: (key: K) => void;
  children: ReactNode;
}) {
  const base = useId();
  const list = useRef<HTMLDivElement>(null);
  const tabId = (k: K) => `${base}-tab-${k}`;
  const panelId = `${base}-panel`;

  useEffect(() => {
    const row = list.current;
    if (!row) return;
    // Only sideways within the row: the page itself does not move.
    const reveal = () => {
      const tab = row.querySelector<HTMLElement>(`#${CSS.escape(`${base}-tab-${selected}`)}`);
      if (!tab || row.scrollWidth <= row.clientWidth) return;
      if (tab.offsetLeft < row.scrollLeft) row.scrollLeft = tab.offsetLeft;
      else if (tab.offsetLeft + tab.offsetWidth > row.scrollLeft + row.clientWidth) row.scrollLeft = tab.offsetLeft + tab.offsetWidth - row.clientWidth;
    };
    reveal();
    // Labels change width when their counts load or fonts arrive.
    if (typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver(reveal);
    observer.observe(row);
    for (const tab of row.children) observer.observe(tab);
    return () => observer.disconnect();
  }, [selected, base, tabs.length]);

  function onKeyDown(e: KeyboardEvent) {
    const i = tabs.findIndex((t) => t.key === selected);
    let next: number;
    if (e.key === 'ArrowRight') next = (i + 1) % tabs.length;
    else if (e.key === 'ArrowLeft') next = (i - 1 + tabs.length) % tabs.length;
    else if (e.key === 'Home') next = 0;
    else if (e.key === 'End') next = tabs.length - 1;
    else return;
    e.preventDefault();
    const key = tabs[next]!.key;
    onSelect(key);
    list.current?.querySelector<HTMLElement>(`#${CSS.escape(tabId(key))}`)?.focus();
  }

  return (
    <div className="flex flex-col gap-4">
      <div
        ref={list}
        role="tablist"
        aria-label={label}
        onKeyDown={onKeyDown}
        className="relative flex overflow-x-auto border-b border-outline-variant [scrollbar-width:thin]"
      >
        {tabs.map((t) => {
          const active = t.key === selected;
          return (
            <button
              key={t.key}
              id={tabId(t.key)}
              type="button"
              role="tab"
              aria-selected={active}
              aria-controls={active ? panelId : undefined}
              aria-label={t.ariaLabel}
              tabIndex={active ? 0 : -1}
              onClick={() => onSelect(t.key)}
              data-tab={t.key}
              className={cn(
                'relative flex min-h-12 shrink-0 grow basis-0 items-center justify-center px-3 py-2 text-center text-title-small whitespace-nowrap hover:bg-on-surface/8 focus-visible:outline-3 focus-visible:outline-solid focus-visible:-outline-offset-3 focus-visible:outline-ring',
                active ? 'text-primary' : 'text-on-surface-variant',
              )}
            >
              {t.label}
              {active && <span aria-hidden="true" className="absolute inset-x-2 bottom-0 h-[3px] rounded-t-full bg-primary" />}
            </button>
          );
        })}
      </div>
      <div id={panelId} role="tabpanel" aria-labelledby={tabId(selected)} tabIndex={0} className="flex flex-col gap-4 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring">
        {children}
      </div>
    </div>
  );
}
