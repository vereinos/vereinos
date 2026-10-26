import { linkify } from '@/lib/linkify';

/** The text of a message as text nodes; only http(s) addresses become links. */
export function MessageText({ body }: { body: string }) {
  return (
    <>
      {linkify(body).map((p, i) =>
        p.kind === 'link' ? (
          <a key={i} href={p.href} target="_blank" rel="noopener noreferrer" className="underline underline-offset-2">
            {p.text}
          </a>
        ) : (
          p.text
        ),
      )}
    </>
  );
}
