import { useEffect, useId, useRef, useState } from 'react';
import { useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Trash2 } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { useDesktopOnly } from '@/components/desktop-only';
import { Dialog } from '@/components/dialog';
import { Hint } from '@/components/hint';
import { ReauthCancelled, useReauth } from '@/components/reauth-dialog';
import { wrapButtonClass } from '@/components/wrap-button';
import { ApiError, errorKind } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { RIGHT_PRIVACY_MANAGE } from '@/lib/data-export';
import { eraseMember, getErasePreview, type ErasePreview } from '@/lib/erasures';
import { grantsHave, useGrants } from '@/lib/grants-context';
import { MEMBERS_PATH } from '@/lib/members';
import { useApiError } from '@/lib/use-api-error';
import type { PeopleNotice } from '@/pages/people';

/**
 * "Erase on request" (Art. 17 GDPR): erases the member, its account and
 * its data in the modules at once, also of a member without an account in
 * the modules that know members. A question first names what
 * goes and what stays (from erase-preview), Cancel has the focus; then the
 * core asks for a fresh confirmation. Only with core.privacy.manage.
 */
export function MemberEraseSection({ memberId }: { memberId: string }) {
  const grants = useGrants();
  if (!grantsHave(grants, RIGHT_PRIVACY_MANAGE)) return null;
  return <EraseSection memberId={memberId} />;
}

function EraseSection({ memberId }: { memberId: string }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const handleError = useApiError();
  const { auth } = useAuth();
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const { withReauth, dialog } = useReauth(totp);
  const titleId = useId();
  const [preview, setPreview] = useState<ErasePreview | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const desktop = useDesktopOnly('members');

  function errorText(err: unknown): string {
    if (err instanceof ApiError) {
      if (err.status === 401) {
        handleError(err);
        return '';
      }
      if (err.status === 409 && err.code === 'self') return t('members.erase.error.self');
      if (err.status === 409 && err.code === 'last_admin') return t('members.erase.error.lastAdmin');
      if (err.status === 403 && err.code === 'forbidden') return t('members.erase.error.forbidden');
      if (err.status === 404) return t('members.erase.error.gone');
    }
    return t(`auth.error.${errorKind(err)}`);
  }

  async function ask() {
    if (busy) return;
    setBusy(true);
    setError('');
    try {
      setPreview(await getErasePreview(memberId));
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  async function erase() {
    setPreview(null);
    setBusy(true);
    setError('');
    try {
      await withReauth(() => eraseMember(memberId));
      const notice: PeopleNotice = 'erased';
      navigate(MEMBERS_PATH, { state: { notice } });
    } catch (err) {
      if (!(err instanceof ReauthCancelled)) setError(errorText(err));
      setBusy(false);
    }
  }

  return (
    <section aria-labelledby={titleId} className="flex flex-col items-start gap-3 rounded-large bg-surface-container-low p-4" data-erase-section="">
      <h2 id={titleId} className="text-title-large">
        {t('members.erase.title')}
      </h2>
      <p className="text-body-medium">{t('members.erase.intro')}</p>
      {desktop.blocked ? (
        desktop.notice
      ) : (
        <Hint name="members.erase">
          <Button variant="outline" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => void ask()}>
            <Trash2 aria-hidden="true" />
            {t('members.erase.start')}
          </Button>
        </Hint>
      )}
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
        {error}
      </div>
      <EraseDialog preview={preview} onClose={() => setPreview(null)} onConfirm={() => void erase()} />
      {dialog}
    </section>
  );
}

/** Names what goes and what stays; Cancel has the focus, Escape closes without a call. */
function EraseDialog({
  preview,
  onClose,
  onConfirm,
}: {
  preview: ErasePreview | null;
  onClose: () => void;
  onConfirm: () => void;
}) {
  const { t } = useTranslation();
  const cancel = useRef<HTMLButtonElement>(null);
  const open = preview !== null;

  // Runs after Dialog has focused its heading (child effects run first).
  useEffect(() => {
    if (open) cancel.current?.focus();
  }, [open]);

  return (
    <Dialog open={open} title={t('members.erase.confirmTitle')} onClose={onClose}>
      {preview && (
        <>
          <p className="text-body-medium">{t('members.erase.goes')}</p>
          <ul className="list-disc ps-6 text-body-medium" data-erase-goes="">
            <li>{t('members.erase.member')}</li>
            {preview.account && <li>{t('members.erase.account')}</li>}
            {preview.modules.length > 0 && (
              <li className="wrap-anywhere">{t('members.erase.modules', { modules: preview.modules.join(', ') })}</li>
            )}
          </ul>
          <p className="text-body-medium">{t('members.erase.stays')}</p>
          <ul className="list-disc ps-6 text-body-medium" data-erase-stays="">
            {preview.modules.length > 0 && <li>{t('members.erase.retained')}</li>}
            <li>{t('members.erase.audit')}</li>
          </ul>
          <p className="text-body-medium font-medium">{t('members.erase.final')}</p>
          <div className="flex flex-wrap justify-end gap-2">
            <Button ref={cancel} variant="ghost" onClick={onClose}>
              {t('auth.cancel')}
            </Button>
            <Button variant="destructive" onClick={onConfirm}>
              {t('members.erase.confirm')}
            </Button>
          </div>
        </>
      )}
    </Dialog>
  );
}
