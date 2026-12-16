import { SNIPPET_MARK } from './api';

/** A piece of a search excerpt: plain text, marked if it matched. */
export interface SnippetPart {
  text: string;
  mark: boolean;
}

/**
 * Splits an excerpt of the search at its marks. The marks themselves are
 * dropped; a mark without its end runs to the end of the excerpt.
 */
export function snippetParts(snippet: string): SnippetPart[] {
  const parts: SnippetPart[] = [];
  let mark = false;
  let text = '';
  const flush = () => {
    if (text !== '') parts.push({ text, mark });
    text = '';
  };
  for (const ch of snippet) {
    if (ch === SNIPPET_MARK.start || ch === SNIPPET_MARK.end) {
      flush();
      mark = ch === SNIPPET_MARK.start;
    } else {
      text += ch;
    }
  }
  flush();
  return parts;
}
