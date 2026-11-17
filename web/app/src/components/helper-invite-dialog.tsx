import { useRef, useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { ArrowLeft, ArrowRight, Link2 } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { ApiError } from '@/lib/auth';
import { createHelperInvite, guestErrorKey, type IssuedLink, type WizardChoice } from '@/lib/guests';
import { Dialog } from './dialog';
import { ReauthCancelled } from './reauth-dialog';
import { ShareLink, type ShareNames } from './share-link';
import { TextField } from './text-field';
import { wrapButtonClass } from './wrap-button';

type Step = 'intro' | 'label' | 'link';

type WithReauth = <T>(action: () => Promise<T>) => Promise<T>;

/**
 * The assistant "Invite a helper": what it is → a reminder for oneself
 * (optional) → fresh confirmation (withReauth) → the link to share. Closing
 * it drops the link for good; the core keeps only its hash. onChoice
 * reports "Later" and "Not now" of the first step; onCreated a new link.
 */
export function HelperInviteDialog({
  open,
  onClose,
  onChoice,
  onCreated,
  withReauth,
  share,
}: {
  open: boolean;
  onClose: () => void;
  onChoice: (choice: WizardChoice) => void;
  onCreated: () => void;
  withReauth: WithReauth;
  /** Names for the text of the share sheet. */
  share: ShareNames;
}) {
  const { t } = useTranslation();
  const [step, setStep] = useState<Step>('intro');
  const [label, setLabel] = useState('');
  const [labelError, setLabelError] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [link, setLink] = useState<IssuedLink | null>(null);
  const inFlight = useRef(false);

  function reset() {
    setStep('intro');
    setLabel('');
    setLabelError('');
    setError('');
    setLink(null);
  }

  function close() {
    reset();
    onClose();
  }

  function choose(choice: WizardChoice) {
    reset();
    onChoice(choice);
  }

  async function create(e: FormEvent) {
    e.preventDefault();
    if (inFlight.current) return;
    inFlight.current = true;
    setBusy(true);
    setError('');
    setLabelError('');
    try {
      const issued = await withReauth(() => createHelperInvite(label.trim()));
      setLink(issued);
      setStep('link');
      onCreated();
    } catch (err) {
      if (err instanceof ReauthCancelled) return;
      if (err instanceof ApiError && err.code === 'invalid' && err.fields.label) {
        setLabelError(t('helpers.invite.labelInvalid'));
      } else {
        setError(t(guestErrorKey(err)));
      }
    } finally {
      inFlight.current = false;
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} title={t(`helpers.invite.title.${step}`)} onClose={close} step={step}>
      {step === 'intro' && (
        <>
          <p className="text-body-medium">{t('helpers.invite.intro')}</p>
          <ul className="flex list-disc flex-col gap-1 ps-5 text-body-medium">
            <li>{t('helpers.invite.point.phone')}</li>
            <li>{t('helpers.invite.point.rights')}</li>
            <li>{t('helpers.invite.point.end')}</li>
          </ul>
          <div className="flex flex-wrap justify-end gap-2">
            <Button variant="ghost" className={wrapButtonClass} onClick={() => choose('notNow')}>
              {t('helpers.invite.notNow')}
            </Button>
            <Button variant="ghost" className={wrapButtonClass} onClick={() => choose('later')}>
              {t('helpers.invite.later')}
            </Button>
            <Button className={wrapButtonClass} onClick={() => setStep('label')}>
              {t('helpers.invite.next')}
              <ArrowRight aria-hidden="true" />
            </Button>
          </div>
        </>
      )}
      {step === 'label' && (
        <form noValidate onSubmit={(e) => void create(e)} className="flex flex-col gap-4">
          <TextField
            label={t('helpers.invite.labelLabel')}
            hint={t('helpers.invite.labelHint')}
            error={labelError || undefined}
            name="label"
            maxLength={64}
            autoComplete="off"
            value={label}
            onChange={(e) => setLabel(e.target.value)}
          />
          <p className="text-body-medium text-on-surface-variant">{t('helpers.invite.confirmHint')}</p>
          <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
            {error}
          </div>
          <div className="flex flex-wrap justify-end gap-2">
            <Button type="button" variant="ghost" className={wrapButtonClass} onClick={() => setStep('intro')}>
              <ArrowLeft aria-hidden="true" />
              {t('helpers.invite.back')}
            </Button>
            <Button type="submit" className={wrapButtonClass} aria-disabled={busy || undefined}>
              <Link2 aria-hidden="true" />
              {t('helpers.invite.create')}
            </Button>
          </div>
        </form>
      )}
      {step === 'link' && link && (
        <>
          <ShareLink link={link} kind="invite" {...share} />
          <div className="flex justify-end">
            <Button onClick={close}>{t('helpers.invite.done')}</Button>
          </div>
        </>
      )}
    </Dialog>
  );
}
