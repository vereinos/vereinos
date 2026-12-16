import { CircleCheck, Hourglass } from 'lucide-react';
import { type ReactNode, useEffect, useRef } from 'react';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';

/**
 * The result of the last step, announced politely; null shows nothing but
 * keeps the live region. With focus the message takes the focus when it
 * appears: for a step whose button is gone afterwards. children follow
 * the text, e.g. a link to the next step. waiting shows an hourglass
 * instead of the tick: a request that waits for a second person.
 */
export function Message({
  text,
  focus = false,
  waiting = false,
  children,
}: {
  text: string | null;
  focus?: boolean;
  waiting?: boolean;
  children?: ReactNode;
}) {
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (focus && text) box.current?.focus();
  }, [focus, text]);
  return (
    <div ref={box} role="status" aria-live="polite" tabIndex={focus && text ? -1 : undefined}
      className="rounded-medium focus:outline-3 focus:outline-offset-2 focus:outline-ring"
    >
      {text && (
        <Alert>
          {waiting ? <Hourglass aria-hidden="true" className="text-tertiary" /> : <CircleCheck aria-hidden="true" />}
          <div className="flex min-w-0 flex-col items-start gap-2">
            <AlertDescription>{text}</AlertDescription>
            {children}
          </div>
        </Alert>
      )}
    </div>
  );
}
