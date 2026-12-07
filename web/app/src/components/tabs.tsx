import { useId, useRef, type KeyboardEvent, type ReactNode } from 'react';
import { cn } from '@vereinos/ui/lib/utils';

export interface TabItem<K extends string> {
  key: K;
  /** The visible label; label for screen readers when it differs (a dot read as a number). */
  label: ReactNode;
  ariaLabel?: string;
}

/**
 * Material 3 primary tabs after the WAI-ARIA tabs pattern: one tab stop,
 * arrow keys (and Home/End) move to the neighbour and select it at once.
 * The panel of the selected tab follows as children.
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
        className="flex border-b border-outline-variant"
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
                'relative flex min-h-12 min-w-0 flex-1 items-center justify-center px-2 py-2 text-center text-title-small wrap-anywhere hover:bg-on-surface/8 focus-visible:outline-3 focus-visible:outline-solid focus-visible:-outline-offset-3 focus-visible:outline-ring',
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
