// Small pieces the honey pages share: the error of a call, the mark of
// withdrawal conflicts, the look of a dialog (a full-screen sheet on a
// phone) and a link that opens a page of the server in a new tab.
import { TriangleAlert } from 'lucide-react';
import type { ReactNode } from 'react';
import type { FieldError } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { honeyErrorKey } from '@/lib/honey';
import type { HoneyLot } from '@/types';

/** Dialogs of the honey pages: a full-screen sheet below 600 px. */
export const SHEET =
  'max-medium:m-0 max-medium:h-dvh max-medium:max-h-none max-medium:w-full max-medium:max-w-none max-medium:rounded-none medium:w-[min(100%-2rem,36rem)]';

/** Why a honey call failed, in the words of the UI (never the server's text). */
export function HoneyErrorText({ error }: { error: unknown }) {
  const { t } = useTranslation();
  if (!error) return null;
  return (
    <Alert role="alert" variant="destructive">
      <AlertDescription>{t(honeyErrorKey(error))}</AlertDescription>
    </Alert>
  );
}

/** "Wartezeit prüfen" on a lot whose conflicts nobody confirmed; with text, never colour alone. */
export function LotConflictMark({ lot }: { lot: Pick<HoneyLot, 'needsWithdrawalAck'> }) {
  const { t } = useTranslation();
  if (!lot.needsWithdrawalAck) return null;
  return (
    <Badge variant="destructive">
      <TriangleAlert aria-hidden="true" />
      {t('honey.lot.needsAck')}
    </Badge>
  );
}

/** An error of a field: the message is an i18n key, as the zod schemas have them. */
export const fieldError = (key: string | null | false | undefined): FieldError | undefined =>
  key ? { type: 'custom', message: key } : undefined;

/**
 * A plain link styled as a button to a page of the server (print or CSV);
 * without network it has no href and points at the reason instead.
 */
export function ServerLink({
  href,
  offlineReason,
  newTab = false,
  variant = 'outline',
  children,
}: {
  href: string;
  offlineReason: string | undefined;
  newTab?: boolean;
  variant?: 'default' | 'outline';
  children: ReactNode;
}) {
  const props = offlineReason
    ? { role: 'link', 'aria-disabled': true, 'aria-describedby': offlineReason }
    : newTab
      ? { href, target: '_blank', rel: 'noopener' }
      : { href, download: '' };
  return (
    <Button asChild variant={variant} className="aria-disabled:opacity-38 w-full medium:w-auto">
      <a {...props}>{children}</a>
    </Button>
  );
}
