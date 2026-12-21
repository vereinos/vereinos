import { useCallback, useEffect, useState, type ReactNode } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { CircleCheck, DatabaseBackup, KeyRound } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { BackupSetupDialog } from '@/components/backup-setup-dialog';
import { useDesktopOnly } from '@/components/desktop-only';
import { HelpLink } from '@/components/help-link';
import { useReauth } from '@/components/reauth-dialog';
import { wrapButtonClass } from '@/components/wrap-button';
import { useAuth } from '@/lib/auth-context';
import { BACKUP_PATH, getBackupReport, type BackupReport } from '@/lib/backup';
import { RIGHT_SYSTEM_READ } from '@/lib/domain';
import { grantsHave, useGrants } from '@/lib/grants-context';
import { helpHref } from '@/lib/help';
import { RIGHT_MODULES_MANAGE } from '@/lib/modules';
import { useApiError } from '@/lib/use-api-error';

// noRight: refused (403) or no right to read; failed: the state could not be read.
type Key = 'loading' | 'missing' | 'ok' | 'noRight' | 'failed';

const cardClass = 'flex flex-col items-start gap-3 rounded-large bg-surface-container-low p-4';

/**
 * The card "Set up backups" of the club wizard (step 5): who manages the
 * modules creates the backup key right here, with the same assistant as
 * Administration → Backup (BackupSetupDialog). "Not now" there only
 * closes it: the reminder on the start page stays, unlike on the backup
 * page. Without the right the card names who does it and where; when the
 * state cannot be read, it says so and links there too. No command for the
 * terminal.
 *
 * The dialogs are returned apart from the card: the wizard is a form, and
 * the forms of the dialogs must not sit inside it (a submit would bubble
 * to the wizard through the React tree).
 */
export function useWizardBackup({ active, onLeave }: { active: boolean; onLeave: () => void }): { card: ReactNode; dialogs: ReactNode } {
  const { t } = useTranslation();
  const { auth } = useAuth();
  const grants = useGrants();
  const handleError = useApiError();
  const desktop = useDesktopOnly('backup');
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const { withReauth, dialog } = useReauth(totp, t('backup.setup.reauthDetail'));
  const [key, setKey] = useState<Key>('loading');
  const [setup, setSetup] = useState(false);
  const canManage = grantsHave(grants, RIGHT_MODULES_MANAGE);
  const canRead = canManage || grantsHave(grants, RIGHT_SYSTEM_READ);
  const rightsKnown = grants.state !== 'loading';

  const refresh = useCallback(
    async (signal?: AbortSignal) => {
      try {
        const report: BackupReport = await getBackupReport(signal);
        if (!signal?.aborted) setKey(report.key === 'missing' || report.key === 'ok' ? report.key : 'failed');
      } catch (err) {
        if (signal?.aborted) return;
        // A refusal or failure is no error page here: the card names the way through the administration.
        const problem = handleError(err);
        if (problem !== 'unauthenticated') setKey(problem === 'forbidden' ? 'noRight' : 'failed');
      }
    },
    [handleError],
  );

  useEffect(() => {
    if (!active || !rightsKnown) return;
    if (!canRead) {
      setKey('noRight');
      return;
    }
    const controller = new AbortController();
    void refresh(controller.signal);
    return () => controller.abort();
  }, [active, rightsKnown, canRead, refresh]);

  const offer = key === 'missing' && canManage;
  const noRight = key === 'noRight' || (key === 'missing' && !canManage);

  const card = (
    <section aria-labelledby="wizard-backup-title" aria-busy={key === 'loading'} className={cardClass} data-wizard-backup={key}>
      <h2 id="wizard-backup-title" className="text-title-medium">
        {t('clubWizard.security.backupTitle')}
      </h2>
      {key === 'ok' && (
        <p role="status" className="flex items-start gap-2 text-body-large" data-wizard-backup-done="">
          <CircleCheck aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-primary" />
          <span>{t('clubWizard.security.backupDone')}</span>
        </p>
      )}
      {offer && (
        <>
          <p className="text-body-large">{t('clubWizard.security.backupText')}</p>
          <p className="text-body-large">{t('clubWizard.security.backupKeep')}</p>
          {desktop.blocked ? (
            desktop.line
          ) : (
            <Button type="button" variant="outline" className={wrapButtonClass} onClick={() => setSetup(true)} data-wizard-backup-start="">
              <KeyRound aria-hidden="true" />
              {t('clubWizard.security.backupStart')}
            </Button>
          )}
        </>
      )}
      {(noRight || key === 'failed') && (
        <>
          {noRight ? (
            <p className="text-body-large" data-wizard-backup-no-right="">
              {t('clubWizard.security.backupNoRight')}
            </p>
          ) : (
            <p className="text-body-large" data-wizard-backup-failed="">
              {t('clubWizard.security.backupFailed')}
            </p>
          )}
          <Button asChild variant="outline" className={wrapButtonClass}>
            <Link to={BACKUP_PATH} onClick={onLeave}>
              <DatabaseBackup aria-hidden="true" />
              {t('clubWizard.security.backupLink')}
            </Link>
          </Button>
        </>
      )}
      <HelpLink href={helpHref('backup')}>{t('clubWizard.security.backupHelp')}</HelpLink>
    </section>
  );

  const dialogs = (
    <>
      <BackupSetupDialog
        open={setup}
        withReauth={withReauth}
        onLater={() => setSetup(false)}
        // Only closes: in the wizard the reminder on the start page stays.
        onNotNow={() => setSetup(false)}
        onDone={() => {
          setSetup(false);
          void refresh();
        }}
      />
      {dialog}
    </>
  );

  return { card, dialogs };
}
