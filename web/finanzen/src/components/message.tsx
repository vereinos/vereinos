import { CircleCheck } from 'lucide-react';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';

/** The result of the last step, announced politely; null shows nothing but keeps the live region. */
export function Message({ text }: { text: string | null }) {
  return (
    <div role="status" aria-live="polite">
      {text && (
        <Alert>
          <CircleCheck aria-hidden="true" />
          <AlertDescription>{text}</AlertDescription>
        </Alert>
      )}
    </div>
  );
}
