import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Copy, Mail, Share2 } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import type { IssuedLink } from '@/lib/guests';
import { formatDateTime } from './invite-dialog';
import { QRCode } from './qr-code';

/** Whether the browser offers the share sheet of the system (WhatsApp, SMS …). */
function canShare(): boolean {
  return typeof navigator !== 'undefined' && typeof navigator.share === 'function';
}

/**
 * A mailto: link that opens the host's own mail program with subject and
 * text, without a recipient: the host picks the guest's address there, and
 * the core never learns it (docs/konzept-gastkonten.md, E2).
 */
export function mailtoHref(subject: string, body: string): string {
  return `mailto:?subject=${encodeURIComponent(subject)}&body=${encodeURIComponent(body)}`;
}

/** Who shares the link and for which club, for the text of the share sheet. */
export interface ShareNames {
  /** The display name of the signed-in account. */
  host: string;
  /** The name of the club; empty while it has none. */
  club: string;
}

/**
 * The link step of "Invite a helper" and "Send a new link": share first
 * (the share sheet of the phone), copy as a fallback, the QR code for
 * someone at the same table. Sharing adds a short text with the own name
 * and the club, copying only the link; the owner drops it when the dialog
 * closes.
 */
export function ShareLink({ link, kind, host, club }: { link: IssuedLink; kind: 'invite' | 'signin' } & ShareNames) {
  const { t, i18n } = useTranslation();
  const [feedback, setFeedback] = useState('');
  const [error, setError] = useState('');
  const linkId = useId();
  const share = canShare();

  const text = club ? t(`helpers.share.text.${kind}`, { host, club }) : t(`helpers.share.textNoClub.${kind}`, { host });
  const subject = club ? t(`helpers.share.subject.${kind}`, { club }) : t(`helpers.share.subjectNoClub.${kind}`);

  async function shareLink() {
    setFeedback('');
    setError('');
    try {
      await navigator.share({ text, url: link.link });
    } catch (err) {
      // Closing the share sheet is no error.
      if (err instanceof DOMException && err.name === 'AbortError') return;
      setError(t('helpers.share.shareFailed'));
    }
  }

  async function copy() {
    setFeedback('');
    setError('');
    try {
      await navigator.clipboard.writeText(link.link);
      setFeedback(t('helpers.share.copied'));
    } catch {
      setError(t('helpers.share.copyFailed'));
    }
  }

  return (
    <div className="flex flex-col gap-4">
      <p className="text-body-medium">{t(`helpers.share.intro.${kind}`)}</p>
      <div className="flex flex-col gap-1">
        <label htmlFor={linkId} className="text-body-medium text-on-surface-variant">
          {t('helpers.share.linkLabel')}
        </label>
        <input
          id={linkId}
          readOnly
          value={link.link}
          onFocus={(e) => e.currentTarget.select()}
          translate="no"
          spellCheck={false}
          className="min-h-14 w-full rounded-extra-small border border-outline bg-transparent px-4 font-mono text-body-medium text-on-surface focus-visible:outline-2 focus-visible:outline-solid focus-visible:-outline-offset-2 focus-visible:outline-primary"
        />
      </div>
      <div className="flex flex-wrap gap-2">
        {share && (
          <Button className="w-full medium:w-auto" onClick={() => void shareLink()}>
            <Share2 aria-hidden="true" />
            {t('helpers.share.share')}
          </Button>
        )}
        <Button variant={share ? 'outline' : 'default'} className="w-full medium:w-auto" onClick={() => void copy()}>
          <Copy aria-hidden="true" />
          {t('helpers.share.copy')}
        </Button>
        <Button asChild variant="outline" className="w-full medium:w-auto">
          <a href={mailtoHref(subject, `${text}\n\n${link.link}`)}>
            <Mail aria-hidden="true" />
            {t('helpers.share.mail')}
          </a>
        </Button>
      </div>
      <p aria-live="polite" className="text-body-medium empty:hidden">
        {feedback}
      </p>
      <p aria-live="assertive" className="text-body-medium text-error empty:hidden">
        {error}
      </p>
      <p className="text-body-medium text-on-surface-variant">{t('helpers.share.qrHint')}</p>
      <div className="flex justify-center">
        <QRCode size={link.qr.size} modules={link.qr.modules} label={t('helpers.share.qrLabel')} />
      </div>
      <p className="text-body-medium">
        {t(`helpers.share.expires.${kind}`, { date: formatDateTime(link.expiresAt, i18n.language) })}
      </p>
    </div>
  );
}
