import { useId } from 'react';
import type { SentenceGroup } from '@/lib/right-sentences';
import { RightIdDetails } from './role-editor';

/**
 * What a role lets someone do, as sentences under the name of the club or
 * the module they come from: a module cannot pass its right off as one of
 * the core. A right without a name gets its own "Details" with its ID.
 */
export function RightSentenceList({ groups }: { groups: readonly SentenceGroup[] }) {
  const id = useId();
  return (
    <div className="flex flex-col gap-2">
      {groups.map((g, i) => (
        <div key={g.module} data-sentence-group={g.module} className="flex flex-col gap-1">
          <p id={`${id}-${i}`} className="text-label-large text-on-surface-variant wrap-anywhere">
            {g.title}
          </p>
          <ul aria-labelledby={`${id}-${i}`} className="flex list-disc flex-col gap-1 pl-5 text-body-medium">
            {g.sentences.map((s) => (
              <li key={s.right} data-right={s.right} className="wrap-anywhere">
                {s.named ? (
                  s.text
                ) : (
                  <span className="inline-flex min-w-0 flex-col">
                    <span className="wrap-anywhere">{s.text}</span>
                    <RightIdDetails right={s.right} />
                  </span>
                )}
              </li>
            ))}
          </ul>
        </div>
      ))}
    </div>
  );
}
