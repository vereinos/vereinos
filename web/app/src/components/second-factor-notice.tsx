import { createContext, useContext, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { KeyRound, ShieldAlert, Smartphone } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { useAuth } from '@/lib/auth-context';
import { currentChoice, loadNotice, saveNotice, type NoticeChoice, type NoticeRecord } from '@/lib/second-factor-notice';
import { wrapButtonClass } from '@/components/wrap-button';
import { Dialog } from './dialog';
import { useFactorSetup } from './factor-setup';
import { SignOutButton } from './sign-out-button';

interface NoticeContextValue {
  /** Logins left while the reminder card applies ("later"), otherwise null. */
  reminder: number | null;
  /** Opens the notice again, e.g. from the reminder card. */
  reopen: () => void;
}

const NoticeContext = createContext<NoticeContextValue | null>(null);

/**
 * Asks an account without own factor to set one up, from the 6th external
 * sign-in on (notice) until the core enforces it. "Later" and "Not now"
 * hold only until the next sign-in: then logins_left changes and the
 * notice comes again. "Later" leaves a card on the home page.
 */
export function SecondFactorNoticeProvider({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  const { auth } = useAuth();
  const [record, setRecord] = useState<NoticeRecord | null>(loadNotice);
  // Opened again from the card; hidden while a setup dialog is open. A
  // cancelled setup brings the notice back as it was.
  const [forced, setForced] = useState(false);
  const [hidden, setHidden] = useState(false);
  const [signOutError, setSignOutError] = useState('');
  const setup = useFactorSetup(
    () => setHidden(true),
    () => setHidden(false),
  );

  const account = auth.state === 'ready' ? auth.status.account : undefined;
  const sf = account?.secondFactor;
  const active = account !== undefined && sf !== undefined && sf.required && sf.notice && !sf.enforced;
  const choice = active ? currentChoice(record, account.id, sf.loginsLeft) : null;
  const open = active && !hidden && (forced || choice === null);
  const left = sf?.loginsLeft ?? 0;

  function choose(c: NoticeChoice) {
    if (!account || !sf) return;
    const r: NoticeRecord = { account: account.id, loginsLeft: sf.loginsLeft, choice: c };
    saveNotice(r);
    setRecord(r);
    setForced(false);
  }

  const value: NoticeContextValue = {
    reminder: active && choice === 'later' ? left : null,
    reopen: () => setForced(true),
  };

  return (
    <NoticeContext.Provider value={value}>
      {children}
      <Dialog open={open} title={t('auth.secondFactor.notice.title')} onClose={() => choose('later')}>
        <p className="text-title-medium">
          {left > 0 ? t('auth.secondFactor.loginsLeft', { count: left }) : t('auth.secondFactor.lastLogin')}
        </p>
        <p className="text-body-medium">{t('auth.secondFactor.explain')}</p>
        <p className="text-body-medium">{t('auth.secondFactor.notice.why')}</p>
        <p className="text-body-medium text-on-surface-variant">
          {t('auth.secondFactor.notice.choices', { place: t('auth.secondFactor.securityPlace') })}
        </p>
        <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
          {setup.error || signOutError}
        </div>
        {setup.needsSignOut && <SignOutButton variant="outline" onError={setSignOutError} />}
        <p className="text-body-medium">{t('auth.secondFactor.recommended')}</p>
        <div className="flex flex-col items-start gap-2">
          <Button className={wrapButtonClass} onClick={setup.startPasskey}>
            <KeyRound aria-hidden="true" />
            {t('auth.secondFactor.passkey')}
          </Button>
          <Button
            variant="outline"
            className={wrapButtonClass}
            aria-disabled={setup.busy || undefined}
            onClick={() => void setup.startTotp()}
          >
            <Smartphone aria-hidden="true" />
            {t('auth.secondFactor.totp')}
          </Button>
        </div>
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="ghost" className={wrapButtonClass} onClick={() => choose('notNow')}>
            {t('auth.secondFactor.notice.notNow')}
          </Button>
          <Button variant="ghost" className={wrapButtonClass} onClick={() => choose('later')}>
            {t('auth.secondFactor.notice.later')}
          </Button>
        </div>
      </Dialog>
      {setup.dialogs}
    </NoticeContext.Provider>
  );
}

/** Card on the home page after "Later", until the next sign-in. */
export function SecondFactorReminder() {
  const { t } = useTranslation();
  const ctx = useContext(NoticeContext);
  if (ctx?.reminder == null) return null;
  return (
    <section
      aria-labelledby="home-second-factor-title"
      className="flex flex-col items-start gap-3 rounded-large bg-tertiary-container p-4 text-on-tertiary-container"
    >
      <h2 id="home-second-factor-title" className="flex items-center gap-2 text-title-medium">
        <ShieldAlert aria-hidden="true" className="size-5" />
        {t('auth.secondFactor.reminder.title')}
      </h2>
      <p className="text-body-large">
        {ctx.reminder > 0 ? t('auth.secondFactor.loginsLeft', { count: ctx.reminder }) : t('auth.secondFactor.lastLogin')}
      </p>
      <Button className={wrapButtonClass} onClick={ctx.reopen}>
        {t('auth.secondFactor.reminder.setUp')}
      </Button>
    </section>
  );
}
