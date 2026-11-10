import type { ILinkHandler } from '@xterm/xterm';

/**
 * The URL a link from the terminal output may open, or null. Output can
 * come from anyone (a log file, an import), so only http and https open;
 * javascript:, data:, file: and the like never do.
 */
export function linkTarget(uri: string): string | null {
  let url: URL;
  try {
    url = new URL(uri);
  } catch {
    return null;
  }
  return url.protocol === 'http:' || url.protocol === 'https:' ? url.href : null;
}

function openInNewTab(url: string) {
  window.open(url, '_blank', 'noopener,noreferrer');
}

/**
 * Replaces the default of xterm for OSC 8 hyperlinks, which asks in English
 * and opens any scheme: this one asks with ask (translated) and opens only
 * what linkTarget allows, without opener and referrer.
 */
export function createLinkHandler(ask: (url: string) => boolean, open: (url: string) => void = openInNewTab): ILinkHandler {
  return {
    allowNonHttpProtocols: false,
    activate(_event, text) {
      const url = linkTarget(text);
      if (url !== null && ask(url)) open(url);
    },
  };
}
