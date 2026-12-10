import { useEffect, useId, useRef, useState, type ReactNode } from 'react';
import { EllipsisVertical } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { Tooltip } from '@vereinos/ui/components/tooltip';
import { cn } from '@vereinos/ui/lib/utils';

export interface MenuAction {
  label: string;
  icon?: ReactNode;
  onSelect: () => void;
  /** Why the action is not possible now; the item stays in the menu, disabled, with this line. */
  blocked?: string;
  /** Marks the item for tests and checks (data-menu-item). */
  data?: string;
}

const itemClass =
  'flex min-h-12 w-full items-center gap-3 px-3 py-2 text-start text-body-large hover:bg-on-surface/8 focus-visible:bg-on-surface/12 focus-visible:outline-3 focus-visible:outline-solid focus-visible:-outline-offset-3 focus-visible:outline-ring aria-disabled:cursor-default aria-disabled:hover:bg-transparent';

/**
 * An M3 menu behind an icon button (three dots). The first item takes the
 * focus when it opens; arrow keys move around, Escape and a click outside
 * close it and give the focus back to the button. A blocked item stays
 * reachable, so its reason is read out.
 */
export function ActionMenu({
  label,
  actions,
  className,
  data,
}: {
  label: string;
  actions: MenuAction[];
  className?: string;
  /** Marks the button for tests and checks (data-menu). */
  data?: string;
}) {
  const [open, setOpen] = useState(false);
  const wrap = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const menuId = useId();

  useEffect(() => {
    if (!open) return;
    wrap.current?.querySelector<HTMLElement>('[role="menuitem"]')?.focus();
    const outside = (e: PointerEvent) => {
      if (!wrap.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener('pointerdown', outside);
    return () => document.removeEventListener('pointerdown', outside);
  }, [open]);

  function close() {
    // The button keeps the focus, so a dialog opened from the menu returns it there.
    button.current?.focus();
    setOpen(false);
  }

  return (
    <div
      ref={wrap}
      className={cn('relative', className)}
      onKeyDown={(e) => {
        if (e.key === 'Escape' && open) {
          e.stopPropagation();
          close();
        } else if (open && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) {
          e.preventDefault();
          const items = [...(wrap.current?.querySelectorAll<HTMLElement>('[role="menuitem"]') ?? [])];
          const i = items.indexOf(document.activeElement as HTMLElement);
          const step = e.key === 'ArrowDown' ? 1 : -1;
          items[(i + step + items.length) % items.length]?.focus();
        }
      }}
      onBlur={(e) => {
        if (open && !wrap.current?.contains(e.relatedTarget as Node | null)) setOpen(false);
      }}
    >
      <Tooltip mode="label">
        <Button
          ref={button}
          type="button"
          variant="ghost"
          size="icon"
          aria-label={label}
          aria-haspopup="menu"
          aria-expanded={open}
          aria-controls={open ? menuId : undefined}
          onClick={() => setOpen((o) => !o)}
          data-menu={data}
        >
          <EllipsisVertical aria-hidden="true" />
        </Button>
      </Tooltip>
      {open && (
        <div
          id={menuId}
          role="menu"
          aria-label={label}
          className="absolute end-0 top-full z-10 mt-1 w-max max-w-[calc(100vw-2rem)] min-w-48 rounded-extra-small bg-surface-container py-2 text-on-surface shadow-md shadow-shadow/30"
        >
          {actions.map((a) => (
            <button
              key={a.label}
              type="button"
              role="menuitem"
              aria-disabled={a.blocked ? true : undefined}
              className={itemClass}
              data-menu-item={a.data}
              onClick={() => {
                if (a.blocked) return;
                close();
                a.onSelect();
              }}
            >
              {a.icon}
              <span className="flex flex-col">
                <span className={cn(a.blocked && 'opacity-38')}>{a.label}</span>
                {a.blocked && <span className="text-body-small text-on-surface-variant">{a.blocked}</span>}
              </span>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
