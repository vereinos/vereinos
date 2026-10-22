import { useRef, useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import { KeyRound } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { AuthLayout } from '@/components/auth-layout';
import { SIGN_IN_PATH } from '@/components/auth-gate';
import { TextField } from '@/components/text-field';
import { ApiError, errorKind, passkeysSupported, setUp } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';

interface FieldErrors {
  code?: string;
  displayName?: string;
}

/** First start: one-time code, display name, passkey. There is no "later" here, see the spec. */
export function SetupPage() {
  const { t } = useTranslation();
  const { refresh } = useAuth();
  const navigate = useNavigate();
  const [code, setCode] = useState('');
  const [displayName, setDisplayName] = useState('');
  const [fields, setFields] = useState<FieldErrors>({});
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const prompt = useRef<AbortController | null>(null);
  const action = useRef<HTMLButtonElement>(null);
  const supported = passkeysSupported();

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    const missing: FieldErrors = {};
    if (!code.trim()) missing.code = t('auth.setup.codeRequired');
    if (!displayName.trim()) missing.displayName = t('auth.setup.nameErrors.required');
    setFields(missing);
    if (missing.code || missing.displayName) {
      setMessage(t('auth.setup.checkFields'));
      return;
    }
    setBusy(true);
    setMessage('');
    try {
      prompt.current = new AbortController();
      await setUp(code, displayName, prompt.current.signal);
      await refresh();
    } catch (err) {
      const kind = errorKind(err);
      if (kind === 'setupDone') {
        await refresh();
        navigate(SIGN_IN_PATH, { replace: true });
        return;
      }
      if (kind === 'invalidCode') {
        setFields({ code: t('auth.setup.codeInvalid') });
      }
      if (kind === 'invalidInput' && err instanceof ApiError) {
        const reason = err.fields.display_name ?? 'invalid_chars';
        setFields({ displayName: t(`auth.setup.nameErrors.${reason}`, t('auth.setup.nameErrors.invalid_chars')) });
      }
      setMessage(t(`auth.error.${kind}`));
    } finally {
      prompt.current = null;
      setBusy(false);
    }
  }

  return (
    <AuthLayout title={t('auth.setup.title')}>
      <p className="text-body-large">{t('auth.setup.intro')}</p>
      <section aria-labelledby="passkey-explained" className="flex flex-col gap-1 rounded-large bg-surface-container p-4">
        <h2 id="passkey-explained" className="text-title-small">
          {t('auth.setup.passkeyTitle')}
        </h2>
        <p className="text-body-medium text-on-surface-variant">{t('auth.setup.passkeyText')}</p>
      </section>

      {!supported && (
        <p role="note" className="rounded-large bg-error-container p-4 text-body-medium text-on-error-container">
          {t('auth.unsupported')}
        </p>
      )}

      <form noValidate onSubmit={(e) => void submit(e)} className="flex flex-col gap-4">
        <TextField
          label={t('auth.setup.codeLabel')}
          hint={t('auth.setup.codeHint')}
          error={fields.code}
          name="code"
          autoComplete="one-time-code"
          autoCapitalize="characters"
          spellCheck={false}
          required
          value={code}
          onChange={(e) => setCode(e.target.value)}
        />
        <TextField
          label={t('auth.setup.nameLabel')}
          hint={t('auth.setup.nameHint')}
          error={fields.displayName}
          name="display_name"
          autoComplete="nickname"
          maxLength={64}
          required
          value={displayName}
          onChange={(e) => setDisplayName(e.target.value)}
        />
        <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
          {message}
        </div>
        {/* Also announces the cancel button that appears next to the action. */}
        <p aria-live="polite" aria-atomic="true" className="text-body-medium text-on-surface-variant empty:hidden">
          {busy ? t('auth.followDevice') : ''}
        </p>
        <div className="flex flex-wrap gap-2">
          <Button ref={action} type="submit" disabled={!supported} aria-disabled={busy || undefined}>
            <KeyRound aria-hidden="true" />
            {t('auth.setup.submit')}
          </Button>
          {busy && (
            <Button
              type="button"
              variant="ghost"
              onClick={() => {
                prompt.current?.abort();
                // The cancel button disappears; keep the keyboard focus on the action.
                action.current?.focus();
              }}
            >
              {t('auth.cancel')}
            </Button>
          )}
        </div>
      </form>
    </AuthLayout>
  );
}
