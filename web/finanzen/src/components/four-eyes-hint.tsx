import { Users } from 'lucide-react';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';

/** The note at the start of a dialog that four eyes turns the change into a request (F4d-vi). */
export function FourEyesHint({ text }: { text: string }) {
  return (
    <Alert data-four-eyes-hint="">
      <Users aria-hidden="true" />
      <AlertDescription>{text}</AlertDescription>
    </Alert>
  );
}
