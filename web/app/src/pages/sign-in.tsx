import { useId, useRef, useState } from 'react';
import { useLocation, useSearchParams } from 'react-router';
import { useTranslation } from 'react-i18next';
import { KeyRound } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { AuthLayout } from '@/components/auth-layout';
import { ExternalButtons, useProviders } from '@/components/external-buttons';
import { HelpLink } from '@/components/help-link';
import { errorKind, passkeysSupported, signIn } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { beginExternal, type Provider } from '@/lib/external';
import { helpHref } from '@/lib/help';
import { goTo } from '@/lib/reload';
import { useCallbackError } from '@/lib/use-callback-error';
import { SecondStep } from './second-step';

const optionClass =
  'flex min-h-12 cursor-pointer items-center gap-3 rounded-small px-3 text-body-large hover:bg-on-surface/8 has-focus-visible:outline-3 has-focus-visible:outline-solid has-focus-visible:outline-ring';

/** ?schritt= value of the core's redirect to the second step after a provider. */
export const SECOND_STEP = 'zweiter-faktor';

/**
 * Where a sign-in through the core continues: a module (OIDC) or an AI
 * application (MCP gateway).
 */
const AUTHORIZE = ['/oidc/authorize?', '/mcp/oauth/authorize?'];

/**
 * The path to follow after signing in, from the parameter `weiter`: only
 * the authorize endpoints on this origin, so the page is no open redirect.
 */
export function continuePath(weiter: string | null): string | undefined {
  return weiter && AUTHORIZE.some((p) => weiter.startsWith(p)) ? weiter : undefined;
}

export function SignInPage() {
  const [params] = useSearchParams();
  return params.get('schritt') === SECOND_STEP ? <SecondStep /> : <SignInForm />;
}

/**
 * The same page at public_url, if this page was opened under another
 * address (passkeys are bound to public_url). The origin comes only from
 * the core, never from the address bar.
 */
function publicAddress(publicOrigin: string | undefined, here: string, path: string): string | undefined {
  if (!publicOrigin || publicOrigin === here) return undefined;
  return publicOrigin + path;
}

function SignInForm() {
  const { t } = useTranslation();
  const { auth, refresh } = useAuth();
  const location = useLocation();
  const publicOrigin = auth.state === 'ready' ? auth.status.publicOrigin : undefined;
  const elsewhere = publicAddress(publicOrigin, window.location.origin, location.pathname + location.search + location.hash);
  const [params] = useSearchParams();
  const next = continuePath(params.get('weiter'));
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const [leaving, setLeaving] = useState(false);
  // On by default (maintainer's decision): on the phone nobody wants to
  // sign in again and again; the hint asks to untick it on shared devices.
  const [remember, setRemember] = useState(true);
  const rememberHintId = useId();
  const prompt = useRef<AbortController | null>(null);
  const action = useRef<HTMLButtonElement>(null);
  const supported = passkeysSupported();
  const providers = useProviders();
  useCallbackError(setMessage);

  async function external(provider: Provider) {
    if (busy || leaving) return;
    setLeaving(true);
    setMessage('');
    try {
      await beginExternal({ provider: provider.id, purpose: 'login' });
      // The browser is leaving for the provider; the button stays busy.
    } catch (err) {
      setMessage(t(`auth.error.${errorKind(err)}`));
      setLeaving(false);
    }
  }

  async function start() {
    // Not disabled while busy, so the button keeps the keyboard focus.
    if (busy || leaving) return;
    setBusy(true);
    setMessage('');
    try {
      prompt.current = new AbortController();
      await signIn(prompt.current.signal, remember);
      if (next) {
        // Back to the module; the app itself is not shown first.
        goTo(next);
        return;
      }
      await refresh();
    } catch (err) {
      setMessage(t(`auth.error.${errorKind(err)}`));
    } finally {
      prompt.current = null;
      setBusy(false);
    }
  }

  return (
    <AuthLayout title={t('auth.signIn.title')}>
      <p className="text-body-large">{t('auth.signIn.intro')}</p>
      {!supported && (
        <p role="note" className="rounded-large bg-error-container p-4 text-body-medium text-on-error-container">
          {t('auth.unsupported')}
        </p>
      )}
      {elsewhere && (
        <div role="note" className="flex flex-col gap-2 rounded-large bg-secondary-container p-4 text-body-medium text-on-secondary-container">
          <p>{t('auth.signIn.otherAddress', { origin: publicOrigin })}</p>
          <a
            href={elsewhere}
            className="self-start rounded-small font-medium underline underline-offset-2 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring"
          >
            {t('auth.signIn.otherAddressLink')}
          </a>
        </div>
      )}
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
        {message}
      </div>
      {/* Also announces the cancel button that appears next to the action. */}
      <p aria-live="polite" aria-atomic="true" className="text-body-medium text-on-surface-variant empty:hidden">
        {busy ? t('auth.followDevice') : ''}
      </p>
      <div className="flex flex-col gap-1">
        <label className={optionClass}>
          <input
            type="checkbox"
            name="remember"
            checked={remember}
            aria-describedby={rememberHintId}
            onChange={(e) => setRemember(e.target.checked)}
            className="size-5 shrink-0 accent-primary"
          />
          {t('auth.signIn.remember')}
        </label>
        <p id={rememberHintId} className="px-3 text-body-small text-on-surface-variant">
          {t('auth.signIn.rememberHint')}
        </p>
        <HelpLink href={helpHref('angemeldet-bleiben', 'eigene-geraete')} className="px-3">
          {t('auth.signIn.rememberHelp')}
        </HelpLink>
      </div>
      <div className="flex flex-wrap gap-2">
        <Button
          ref={action}
          onClick={() => void start()}
          disabled={!supported}
          aria-disabled={busy || undefined}
        >
          <KeyRound aria-hidden="true" />
          {t('auth.signIn.submit')}
        </Button>
        {busy && (
          <Button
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
      {providers.length > 0 && (
        <section aria-labelledby="external-title" className="flex flex-col gap-3 border-t border-outline-variant pt-4">
          <h2 id="external-title" className="text-title-medium">
            {t('auth.signIn.externalTitle')}
          </h2>
          <p className="text-body-medium text-on-surface-variant">{t('auth.signIn.externalIntro')}</p>
          <ExternalButtons
            providers={providers}
            label={(name) => t('auth.signIn.external', { name })}
            busy={busy || leaving}
            onPick={(p) => void external(p)}
          />
        </section>
      )}
    </AuthLayout>
  );
}
