import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Copy } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import type { IssuedInvite } from '@/lib/accounts';
import { Dialog } from './dialog';
import { QRCode } from './qr-code';

/** Formats an RFC 3339 time as date and time in the UI language. */
export function formatDateTime(iso: string, language: string): string {
  return new Intl.DateTimeFormat(language, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(iso));
}

/**
 * Shows a new invitation link once: to copy or to scan. The core keeps
 * only its hash, so closing the dialog loses the link for good.
 */
export function InviteDialog({ invite, onClose }: { invite: IssuedInvite | null; onClose: () => void }) {
  const { t, i18n } = useTranslation();
  const [copied, setCopied] = useState('');
  const linkId = useId();

  function close() {
    setCopied('');
    onClose();
  }

  async function copy() {
    if (!invite) return;
    try {
      await navigator.clipboard.writeText(invite.link);
      setCopied(t('accounts.inviteDialog.copied'));
    } catch {
      setCopied(t('accounts.inviteDialog.copyFailed'));
    }
  }

  return (
    <Dialog open={invite !== null} title={t('accounts.inviteDialog.title')} onClose={close}>
      {invite && (
        <>
          <p className="text-body-medium">{t('accounts.inviteDialog.intro')}</p>
          <p role="note" className="rounded-medium bg-tertiary-container p-3 text-body-medium text-on-tertiary-container">
            {t('accounts.inviteDialog.once')}
          </p>
          <div className="flex flex-col gap-1">
            <label htmlFor={linkId} className="text-body-medium text-on-surface-variant">
              {t('accounts.inviteDialog.linkLabel')}
            </label>
            <input
              id={linkId}
              readOnly
              value={invite.link}
              onFocus={(e) => e.currentTarget.select()}
              translate="no"
              spellCheck={false}
              className="min-h-14 w-full rounded-extra-small border border-outline bg-transparent px-4 font-mono text-body-medium text-on-surface focus-visible:outline-2 focus-visible:outline-solid focus-visible:-outline-offset-2 focus-visible:outline-primary"
            />
          </div>
          <Button variant="outline" className="self-start" onClick={() => void copy()}>
            <Copy aria-hidden="true" />
            {t('accounts.inviteDialog.copy')}
          </Button>
          <p aria-live="polite" className="text-body-small text-on-surface-variant empty:hidden">
            {copied}
          </p>
          <div className="flex justify-center">
            <QRCode size={invite.qr.size} modules={invite.qr.modules} label={t('accounts.inviteDialog.qrLabel')} />
          </div>
          <p className="text-body-medium">
            {t('accounts.inviteDialog.expires', { date: formatDateTime(invite.expiresAt, i18n.language) })}
          </p>
          <div className="flex justify-end">
            <Button onClick={close}>{t('accounts.inviteDialog.done')}</Button>
          </div>
        </>
      )}
    </Dialog>
  );
}
