import * as React from 'react';

/** How long the pointer rests on the button before the tooltip opens. */
export const TOOLTIP_HOVER_DELAY = 400;
/** How long the tooltip stays after the pointer left button and tooltip (WCAG 1.4.13). */
export const TOOLTIP_LEAVE_DELAY = 150;

/** Distance to the edge of the viewport and to the button, in pixels. */
const MARGIN = 8;
const GAP = 4;

/** Closes the one open tooltip; only one is open at a time. */
let closeOpen: (() => void) | null = null;

type AnchorProps = {
  ref?: React.Ref<HTMLElement>;
  'aria-describedby'?: string;
  'aria-label'?: string;
  onPointerEnter?: (e: React.PointerEvent<HTMLElement>) => void;
  onPointerLeave?: (e: React.PointerEvent<HTMLElement>) => void;
  onFocus?: (e: React.FocusEvent<HTMLElement>) => void;
  onBlur?: (e: React.FocusEvent<HTMLElement>) => void;
  onClick?: (e: React.MouseEvent<HTMLElement>) => void;
};

export interface TooltipProps {
  /**
   * The sentence shown. In label mode it may be left out: the tooltip then
   * shows the aria-label of the button.
   */
  text?: string;
  /**
   * description: the text describes the button (aria-describedby).
   * label: the text only shows the name the button already has, or a reason
   * it already points to; hidden from screen readers, so nothing is read twice.
   */
  mode?: 'description' | 'label';
  /** Where it goes when there is room; it flips when there is not. */
  side?: 'top' | 'bottom';
  /** Exactly one element that takes a ref, usually a button. */
  children: React.ReactElement<AnchorProps>;
}

function setRef<T>(ref: React.Ref<T> | undefined, value: T | null) {
  if (typeof ref === 'function') ref(value);
  else if (ref) (ref as React.RefObject<T | null>).current = value;
}

function focusVisible(el: Element): boolean {
  try {
    return el.matches(':focus-visible');
  } catch {
    return true;
  }
}

function hasPopover(el: HTMLElement): el is HTMLElement & { showPopover(): void; hidePopover(): void } {
  return typeof (el as { showPopover?: unknown }).showPopover === 'function';
}

/** Below the button, above it when there is no room; inside the viewport with a margin. */
function place(tip: HTMLElement, anchor: HTMLElement, side: 'top' | 'bottom') {
  const r = anchor.getBoundingClientRect();
  const width = tip.offsetWidth;
  const height = tip.offsetHeight;
  const vw = document.documentElement.clientWidth || window.innerWidth;
  const vh = window.innerHeight;
  const below = r.bottom + GAP;
  const above = r.top - GAP - height;
  const fitsBelow = below + height <= vh - MARGIN;
  const fitsAbove = above >= MARGIN;
  const top = side === 'top' ? (fitsAbove || !fitsBelow ? above : below) : fitsBelow || !fitsAbove ? below : above;
  const left = Math.max(MARGIN, Math.min(r.left + r.width / 2 - width / 2, vw - MARGIN - width));
  // CSSOM, not a style attribute: the CSP allows no inline styles.
  tip.style.left = `${Math.round(left)}px`;
  tip.style.top = `${Math.round(Math.max(MARGIN, top))}px`;
}

const tipClass =
  'fixed inset-auto z-50 m-0 w-max max-w-[min(20rem,calc(100vw-1rem))] overflow-visible rounded-extra-small border-0 bg-inverse-surface px-2 py-1 text-body-small break-words text-inverse-on-surface motion-safe:transition-opacity motion-safe:duration-150 motion-safe:starting:opacity-0 print:hidden';

/**
 * A plain M3 tooltip for one button: one sentence on what it does. It opens
 * after the pointer rests 400 ms on the button (not on touch) and at once on
 * keyboard focus; Escape, blur, a click and another tooltip close it, and
 * leaving button and tooltip closes it 150 ms later, so the pointer can move
 * onto it. Nothing in it takes the focus. It sits in the top layer
 * (popover), so overflow does not cut it and it stays above dialogs. Touch
 * has no hover: the tooltip is never the only place that says what a
 * button does.
 */
export function Tooltip({ text, mode = 'description', side = 'bottom', children }: TooltipProps) {
  const id = React.useId();
  const [open, setOpen] = React.useState(false);
  const isOpen = React.useRef(false);
  const anchor = React.useRef<HTMLElement | null>(null);
  const tip = React.useRef<HTMLSpanElement>(null);
  const timer = React.useRef<number | undefined>(undefined);

  const clear = React.useCallback(() => {
    window.clearTimeout(timer.current);
    timer.current = undefined;
  }, []);
  const hide = React.useCallback(() => {
    clear();
    isOpen.current = false;
    setOpen(false);
    if (closeOpen === hide) closeOpen = null;
  }, [clear]);
  const show = () => {
    clear();
    if (closeOpen && closeOpen !== hide) closeOpen();
    closeOpen = hide;
    isOpen.current = true;
    setOpen(true);
  };
  const after = (ms: number, fn: () => void) => {
    clear();
    timer.current = window.setTimeout(fn, ms);
  };
  // Opened by the keyboard, it stays while the button has the focus, whatever the pointer does.
  const focused = () => {
    const a = anchor.current;
    return a !== null && document.activeElement === a && focusVisible(a);
  };
  const enter = () => (isOpen.current ? clear() : after(TOOLTIP_HOVER_DELAY, show));
  const leave = () => (isOpen.current && !focused() ? after(TOOLTIP_LEAVE_DELAY, hide) : clear());

  React.useEffect(() => hide, [hide]);

  React.useLayoutEffect(() => {
    const el = tip.current;
    const a = anchor.current;
    if (!el) return;
    if (!open) {
      if (hasPopover(el) && el.matches(':popover-open')) el.hidePopover();
      return;
    }
    if (hasPopover(el) && !el.matches(':popover-open')) el.showPopover();
    // Escape closes it wherever the focus is, also when the pointer opened it
    // (WCAG 1.4.13). Caught first, on the way down: the first Escape in a
    // dialog or menu closes only the tooltip.
    // isOpen, not open: between a blur and the next render the listener
    // still hangs, and an Escape then belongs to whatever has the focus.
    const escape = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || !isOpen.current) return;
      e.stopPropagation();
      e.preventDefault();
      hide();
    };
    document.addEventListener('keydown', escape, true);
    const update = () => {
      if (a) place(el, a, side);
    };
    update();
    window.addEventListener('scroll', update, true);
    window.addEventListener('resize', update);
    return () => {
      document.removeEventListener('keydown', escape, true);
      window.removeEventListener('scroll', update, true);
      window.removeEventListener('resize', update);
    };
  }, [open, side, text, hide]);

  const props = children.props;
  const shown = text ?? (mode === 'label' ? props['aria-label'] : undefined) ?? '';
  const childRef = props.ref;
  const ref = React.useCallback(
    (node: HTMLElement | null) => {
      anchor.current = node;
      setRef(childRef, node);
    },
    [childRef],
  );

  const anchorProps: AnchorProps = {
    ref,
    onPointerEnter: (e) => {
      props.onPointerEnter?.(e);
      if (e.pointerType !== 'touch') enter();
    },
    onPointerLeave: (e) => {
      props.onPointerLeave?.(e);
      if (e.pointerType !== 'touch') leave();
    },
    onFocus: (e) => {
      props.onFocus?.(e);
      if (focusVisible(e.currentTarget)) show();
    },
    onBlur: (e) => {
      props.onBlur?.(e);
      hide();
    },
    onClick: (e) => {
      props.onClick?.(e);
      hide();
    },
  };
  // Nothing to show (a label tooltip on a button without a name): the button alone.
  if (!shown) return children;
  if (mode === 'description') {
    anchorProps['aria-describedby'] = [props['aria-describedby'], id].filter(Boolean).join(' ');
  }

  return (
    <>
      {React.cloneElement(children, anchorProps)}
      <span
        ref={tip}
        id={mode === 'description' ? id : undefined}
        role="tooltip"
        aria-hidden={mode === 'label' || undefined}
        popover="manual"
        hidden={!open}
        data-tooltip={mode}
        className={tipClass}
        onPointerEnter={(e) => {
          if (e.pointerType !== 'touch') clear();
        }}
        onPointerLeave={(e) => {
          if (e.pointerType !== 'touch') leave();
        }}
      >
        {shown}
      </span>
    </>
  );
}
