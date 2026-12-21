import { useCallback, useState } from 'react';

/** The last message of useCopy; `n` renews the message node, so the same message is announced again. */
export interface CopyMessage {
  text: string;
  n: number;
}

export interface CopyState {
  message: CopyMessage;
  /** Puts value on the clipboard and says done, or failed if the browser refuses. */
  copy: (value: string, done: string, failed: string) => Promise<void>;
  /** Drops the message, for a new start. */
  clear: () => void;
}

/**
 * Copying to the clipboard with a message for everyone, also for screen
 * readers (components/copy-status.tsx). Nothing is copied without a click
 * of the person, and the page cannot empty the clipboard afterwards.
 */
export function useCopy(): CopyState {
  const [message, setMessage] = useState<CopyMessage>({ text: '', n: 0 });
  const copy = useCallback(async (value: string, done: string, failed: string) => {
    let text: string;
    try {
      await navigator.clipboard.writeText(value);
      text = done;
    } catch {
      text = failed;
    }
    setMessage((m) => ({ text, n: m.n + 1 }));
  }, []);
  const clear = useCallback(() => setMessage((m) => ({ text: '', n: m.n + 1 })), []);
  return { message, copy, clear };
}
