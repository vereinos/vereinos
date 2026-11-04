import { EllipsisVertical } from 'lucide-react';
import { type KeyboardEvent, useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';

export interface MenuItem {
  label: string;
  onSelect: () => void;
}

/**
 * A menu behind ⋮: label names the button, items are its entries. Keys as
 * in the WAI-ARIA "Menu Button" pattern: on the closed button ↓/↑ open the
 * menu at the first or last entry; inside, ↓/↑ move to the next or previous
 * entry and wrap around, Home/End go to the first or last, Escape closes
 * and returns to the button, Tab closes. Only the focused entry is in the
 * tab order (roving tabIndex).
 */
export function Menu({ label, items }: { label: string; items: MenuItem[] }) {
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(0);
  const id = useId();
  const button = useRef<HTMLButtonElement>(null);
  const entries = useRef<(HTMLButtonElement | null)[]>([]);
  const box = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const close = (e: MouseEvent) => {
      if (!box.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener('mousedown', close);
    return () => document.removeEventListener('mousedown', close);
  }, [open]);

  useEffect(() => {
    if (open) entries.current[active]?.focus();
  }, [open, active]);

  const onKey = (e: KeyboardEvent) => {
    if (e.key === 'Escape' || e.key === 'Tab') {
      setOpen(false);
      if (e.key === 'Escape') button.current?.focus();
      return;
    }
    if (items.length === 0) return;
    const last = items.length - 1;
    if (!open) {
      if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
      e.preventDefault();
      setActive(e.key === 'ArrowDown' ? 0 : last);
      setOpen(true);
      return;
    }
    const next = new Map([
      ['ArrowDown', active === last ? 0 : active + 1],
      ['ArrowUp', active === 0 ? last : active - 1],
      ['Home', 0],
      ['End', last],
    ]).get(e.key);
    if (next === undefined) return;
    e.preventDefault();
    setActive(next);
  };

  return (
    <div className="relative" ref={box} onKeyDown={onKey}>
      <Button
        ref={button}
        variant="ghost"
        size="icon"
        aria-label={label}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? id : undefined}
        onClick={() => {
          setActive(0);
          setOpen((o) => !o);
        }}
      >
        <EllipsisVertical aria-hidden="true" />
      </Button>
      {open && (
        <div
          id={id}
          role="menu"
          className="bg-surface-container text-on-surface absolute end-0 top-full z-10 min-w-48 rounded-extra-small py-2 shadow-md"
        >
          {items.map((item, i) => (
            <button
              key={item.label}
              ref={(el) => {
                entries.current[i] = el;
              }}
              type="button"
              role="menuitem"
              tabIndex={i === active ? 0 : -1}
              className="text-body-large hover:bg-on-surface/8 focus-visible:bg-on-surface/12 flex min-h-12 w-full items-center px-3 text-start outline-none"
              onClick={() => {
                setOpen(false);
                button.current?.focus();
                item.onSelect();
              }}
            >
              {item.label}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

/** The menu above the list; for now with "Sign out" only. */
export function ListMenu({ onLogout }: { onLogout: () => void }) {
  const { t } = useTranslation();
  return <Menu label={t('list.menu')} items={[{ label: t('list.logout'), onSelect: onLogout }]} />;
}
