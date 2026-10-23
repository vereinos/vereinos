import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Copy } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import type { CLICode } from '@/lib/auth';
import { Dialog } from './dialog';
import { formatDateTime } from './invite-dialog';

/**
 * Shows a new sign-in code for the command line once. The core keeps only
 * its hash, so closing the dialog loses the code for good.
 */
export function CLICodeDialog({ code, onClose }: { code: CLICode | null; onClose: () => void }) {
  const { t, i18n } = useTranslation();
  const [copied, setCopied] = useState('');
  const codeId = useId();

  function close() {
    setCopied('');
    onClose();
  }

  async function copy() {
    if (!code) return;
    try {
      await navigator.clipboard.writeText(code.code);
      setCopied(t('auth.security.cli.copied'));
    } catch {
      setCopied(t('auth.security.cli.copyFailed'));
    }
  }

  return (
    <Dialog open={code !== null} title={t('auth.security.cli.dialogTitle')} onClose={close}>
      {code && (
        <>
          <p role="note" className="rounded-medium bg-tertiary-container p-3 text-body-medium text-on-tertiary-container">
            {t('auth.security.cli.once')}
          </p>
          <div className="flex flex-col gap-1">
            <label htmlFor={codeId} className="text-body-medium text-on-surface-variant">
              {t('auth.security.cli.codeLabel')}
            </label>
            <input
              id={codeId}
              readOnly
              value={code.code}
              onFocus={(e) => e.currentTarget.select()}
              translate="no"
              spellCheck={false}
              autoComplete="off"
              className="min-h-14 w-full rounded-extra-small border border-outline bg-transparent px-4 font-mono text-body-medium text-on-surface focus-visible:outline-2 focus-visible:outline-solid focus-visible:-outline-offset-2 focus-visible:outline-primary"
            />
          </div>
          <Button variant="outline" className="self-start" onClick={() => void copy()}>
            <Copy aria-hidden="true" />
            {t('auth.security.cli.copy')}
          </Button>
          <p aria-live="polite" className="text-body-small text-on-surface-variant empty:hidden">
            {copied}
          </p>
          <p className="text-body-medium">
            {t('auth.security.cli.expires', { date: formatDateTime(code.expiresAt, i18n.language) })}
          </p>
          <div className="flex justify-end">
            <Button onClick={close}>{t('auth.security.cli.done')}</Button>
          </div>
        </>
      )}
    </Dialog>
  );
}
