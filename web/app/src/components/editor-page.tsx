import type { ReactNode } from 'react';

/**
 * The frame of an editing page of the administration, such as the role
 * editor. It is the one place for a condition on such pages: a page that
 * may only be used under a condition (planned: "only on a computer") passes
 * what to show instead as blocked, and the frame shows that in place of
 * the editor. Without blocked the editor shows.
 */
export function EditorPage({ blocked, children }: { blocked?: ReactNode; children: ReactNode }) {
  return (
    <div className="flex max-w-3xl flex-col gap-6" data-editor-page="">
      {blocked ?? children}
    </div>
  );
}
