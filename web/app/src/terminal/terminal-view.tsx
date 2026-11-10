import '@xterm/xterm/css/xterm.css';
import './terminal.css';
import { useEffect, useImperativeHandle, useRef, type Ref } from 'react';
import { Terminal } from '@xterm/xterm';
import { createLeaveHandler, type LeaveDirection } from './keys';
import { createLinkHandler } from './links';
import { debounce, fitSize, measureCell, type Size } from './size';
import { installStyleShim } from './styles';
import { themeFromTokens, watchTheme } from './theme';

const FONT_FAMILY = 'ui-monospace, SFMono-Regular, Menlo, Consolas, "Liberation Mono", monospace';
const FONT_SIZE = 14;
const RESIZE_WAIT_MS = 150;

export interface TerminalHandle {
  /** Writes output of the shell. */
  write(data: Uint8Array): void;
  focus(): void;
}

export interface TerminalViewProps {
  ref?: Ref<TerminalHandle>;
  /** Name of the terminal for assistive technology. */
  label: string;
  /** Id of the text that explains the keys. */
  describedBy?: string;
  /** Name of the input field of xterm, read out by screen readers. */
  inputLabel: string;
  /** What xterm announces in screen reader mode when output is too long to read. */
  tooMuchOutput: string;
  /** The question asked before a link from the output opens, for its URL. */
  linkQuestion: (url: string) => string;
  screenReader: boolean;
  /** No input any more, after the end; the output stays readable. */
  disabled: boolean;
  onInput: (data: string) => void;
  onResize: (size: Size) => void;
  onLeave: (direction: LeaveDirection) => void;
}

/**
 * xterm with the DOM renderer and no addon: it fits rows and columns to its
 * box itself, takes its colours from the Material 3 tokens and keeps the
 * CSP intact (styles.ts). The only module that imports @xterm/xterm, so it
 * lives in the lazy chunk of the terminal page.
 */
export function TerminalView({
  ref,
  label,
  describedBy,
  inputLabel,
  tooMuchOutput,
  linkQuestion,
  screenReader,
  disabled,
  onInput,
  onResize,
  onLeave,
}: TerminalViewProps) {
  const host = useRef<HTMLDivElement>(null);
  const term = useRef<Terminal | null>(null);
  // Output written before xterm is open: the handle exists a moment earlier.
  const early = useRef<Uint8Array[]>([]);
  // The callbacks change with every render; xterm keeps the first ones.
  const handlers = useRef({ onInput, onResize, onLeave, linkQuestion });
  handlers.current = { onInput, onResize, onLeave, linkQuestion };

  // Static and shared by every terminal; set before the textarea exists.
  Terminal.strings.promptLabel = inputLabel;
  Terminal.strings.tooMuchOutput = tooMuchOutput;

  useEffect(() => {
    const el = host.current;
    if (!el) return;
    const removeShim = installStyleShim(el);
    const t = new Terminal({
      fontFamily: FONT_FAMILY,
      fontSize: FONT_SIZE,
      theme: themeFromTokens(),
      scrollback: 5000,
      linkHandler: createLinkHandler((url) => window.confirm(handlers.current.linkQuestion(url))),
    });
    t.attachCustomKeyEventHandler(createLeaveHandler((d) => handlers.current.onLeave(d)));
    const data = t.onData((d) => handlers.current.onInput(d));
    t.open(el);
    term.current = t;
    for (const chunk of early.current.splice(0)) t.write(chunk);

    let last = '';
    const fit = () => {
      const cell = measureCell(el, FONT_FAMILY, FONT_SIZE);
      const size = fitSize(el.clientWidth, el.clientHeight, cell.width, cell.height);
      if (!size) return;
      if (size.rows !== t.rows || size.cols !== t.cols) t.resize(size.cols, size.rows);
      const key = `${size.rows}x${size.cols}`;
      if (key === last) return;
      last = key;
      handlers.current.onResize(size);
    };
    fit();
    const refit = debounce(fit, RESIZE_WAIT_MS);
    let observer: ResizeObserver | undefined;
    if (typeof ResizeObserver === 'function') {
      observer = new ResizeObserver(() => refit());
      observer.observe(el);
    } else {
      window.addEventListener('resize', refit);
    }
    const unwatch = watchTheme(() => {
      t.options.theme = themeFromTokens();
    });

    return () => {
      unwatch();
      observer?.disconnect();
      window.removeEventListener('resize', refit);
      refit.cancel();
      data.dispose();
      term.current = null;
      t.dispose();
      removeShim();
    };
  }, []);

  useEffect(() => {
    if (term.current) term.current.options.screenReaderMode = screenReader;
  }, [screenReader]);

  useEffect(() => {
    const t = term.current;
    if (!t) return;
    t.options.disableStdin = disabled;
    t.options.cursorInactiveStyle = disabled ? 'none' : 'outline';
    if (disabled) t.blur();
  }, [disabled]);

  useImperativeHandle(
    ref,
    () => ({
      write: (data) => {
        if (term.current) term.current.write(data);
        else early.current.push(data);
      },
      focus: () => term.current?.focus(),
    }),
    [],
  );

  return (
    <div
      role="group"
      aria-label={label}
      aria-describedby={describedBy}
      className="rounded-medium bg-surface-container p-2"
      data-terminal=""
    >
      <div ref={host} className="h-[60vh] min-h-48 w-full overflow-hidden" />
    </div>
  );
}
