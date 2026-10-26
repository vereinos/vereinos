import { EllipsisVertical } from 'lucide-react';
import { type KeyboardEvent, useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';

/** The menu (⋮) above the list; for now with "Sign out" only. */
export function ListMenu({ onLogout }: { onLogout: () => void }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const id = useId();
  const button = useRef<HTMLButtonElement>(null);
  const first = useRef<HTMLButtonElement>(null);
  const box = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    first.current?.focus();
    const close = (e: MouseEvent) => {
      if (!box.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener('mousedown', close);
    return () => document.removeEventListener('mousedown', close);
  }, [open]);

  const onKey = (e: KeyboardEvent) => {
    if (e.key === 'Escape' || e.key === 'Tab') {
      setOpen(false);
      if (e.key === 'Escape') button.current?.focus();
    }
  };

  return (
    <div className="relative" ref={box} onKeyDown={onKey}>
      <Button
        ref={button}
        variant="ghost"
        size="icon"
        aria-label={t('list.menu')}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? id : undefined}
        onClick={() => setOpen((o) => !o)}
      >
        <EllipsisVertical aria-hidden="true" />
      </Button>
      {open && (
        <div
          id={id}
          role="menu"
          className="bg-surface-container text-on-surface absolute end-0 top-full z-10 min-w-48 rounded-extra-small py-2 shadow-md"
        >
          <button
            ref={first}
            type="button"
            role="menuitem"
            className="text-body-large hover:bg-on-surface/8 focus-visible:bg-on-surface/12 flex min-h-12 w-full items-center px-3 text-start outline-none"
            onClick={() => {
              setOpen(false);
              onLogout();
            }}
          >
            {t('list.logout')}
          </button>
        </div>
      )}
    </div>
  );
}
