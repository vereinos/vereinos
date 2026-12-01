import { Users } from 'lucide-react';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';

/**
 * The note in a dialog that four eyes turns the change into a request
 * (F4d-vi). On the container colour it stands apart from the dialog; at
 * 360 px the icon column stays narrow so the text keeps its width.
 */
export function FourEyesHint({ text }: { text: string }) {
  return (
    <Alert data-four-eyes-hint="" className="bg-secondary-container text-on-secondary-container gap-2 px-3 sm:gap-3 sm:px-4">
      <Users aria-hidden="true" />
      <AlertDescription>{text}</AlertDescription>
    </Alert>
  );
}
