import { useEffect, useState } from 'react';
import { ApiError } from './auth';
import { ADDRESS_POLL_MS, ADDRESS_WAIT_MS, getModuleAddress, type AddressState, type ModuleInfo } from './modules';

/**
 * How long after its first install the page of a module counts as fresh:
 * up to 5 minutes until the core looks for new addresses, the order at
 * Let's Encrypt, and some to spare. Only fresh modules ask for their address.
 */
export const ADDRESS_FRESH_MS = 15 * 60 * 1000;

// setTimeout takes at most 2^31-1 ms; a later end would fire at once.
const MAX_DELAY_MS = 2 ** 31 - 1;

/**
 * The end of the fresh window of module m, in ms since the epoch; null when
 * its page does not wait: no address_wait in the catalog, no url, or added
 * more than ADDRESS_FRESH_MS before now. installed_at stays at the first
 * install across updates; one in the future (clock skew) counts as fresh.
 */
export function freshUntil(m: Pick<ModuleInfo, 'url' | 'installedAt'>, addressWait: boolean, now: number): number | null {
  if (!addressWait || !m.url || !m.installedAt) return null;
  const at = Date.parse(m.installedAt);
  if (Number.isNaN(at)) return null;
  const until = at + ADDRESS_FRESH_MS;
  return until > now ? until : null;
}

/** The address of a module as a page follows it. */
export interface AddressView {
  state: AddressState;
  /** Ten minutes passed without "ready": asking stopped. */
  stuck: boolean;
  /**
   * until passed without "ready": asking stopped and a page may let the
   * user try anyway, but nothing says the address works.
   */
  expired: boolean;
}

/**
 * Follows the address of module id: with wait (tls "acme") it asks every
 * ADDRESS_POLL_MS until "ready", at most ADDRESS_WAIT_MS; without it the
 * address is ready at once. A failed request changes nothing and the next
 * one follows; 403 and 404 count as ready, there is nothing this account
 * could wait for. Past until (ms since the epoch) asking stops and
 * expired is set, the state stays as last answered: the domain page tells
 * about lasting trouble. retry starts a new round after the time is up.
 */
export function useModuleAddress(id: string, wait: boolean, until?: number): AddressView & { retry: () => void } {
  // null until the first answer; wait may only arrive later, with the catalog.
  const [answer, setAnswer] = useState<AddressState | null>(null);
  const [stuck, setStuck] = useState(false);
  const [expired, setExpired] = useState(false);
  const [round, setRound] = useState(0);
  const state: AddressState = !wait ? 'ready' : (answer ?? 'waiting');
  const ready = state === 'ready';
  useEffect(() => {
    if (!wait || ready || until === undefined) return;
    const timer = setTimeout(() => setExpired(true), Math.min(Math.max(until - Date.now(), 0), MAX_DELAY_MS));
    return () => clearTimeout(timer);
  }, [wait, ready, until]);
  useEffect(() => {
    if (!wait || ready || expired) return;
    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout> | undefined;
    const stop = () => {
      clearTimeout(timer);
      clearTimeout(deadline);
      controller.abort();
    };
    const deadline = setTimeout(() => {
      stop();
      setStuck(true);
    }, ADDRESS_WAIT_MS);
    const ask = () => {
      getModuleAddress(id, controller.signal).then(
        (s) => {
          if (controller.signal.aborted) return;
          setAnswer(s);
          if (s === 'ready') stop();
          else timer = setTimeout(ask, ADDRESS_POLL_MS);
        },
        (err: unknown) => {
          if (controller.signal.aborted) return;
          if (err instanceof ApiError && (err.status === 403 || err.status === 404)) {
            stop();
            setAnswer('ready');
            return;
          }
          timer = setTimeout(ask, ADDRESS_POLL_MS);
        },
      );
    };
    ask();
    return stop;
    // A new round only with "Check again"; "ready" ends it for good.
  }, [id, wait, ready, expired, round]);
  return {
    state,
    stuck: stuck && !ready,
    expired: expired && wait && !ready,
    retry: () => {
      setStuck(false);
      setRound((r) => r + 1);
    },
  };
}
