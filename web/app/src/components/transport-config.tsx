import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Copy, TriangleAlert } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { wrapButtonClass } from '@/components/wrap-button';
import { CORE_BACKUP_COMMAND, configCommands, shortensRetention, type PlanStep } from '@/lib/transport';

/**
 * The config_set steps of a transport: per key the old and the new value
 * and the commands for the server, to copy. The core never writes its
 * configuration file; a shorter retention stands out as a warning, as the
 * core erases at once after the restart, and its commands start with the
 * core backup. Keys and values passed toPlan:
 * a key of CONFIG_KEYS and whole numbers.
 */
export function TransportConfig({ steps, shorter, labelledBy }: { steps: readonly PlanStep[]; shorter: boolean; labelledBy: string }) {
  const { t } = useTranslation();
  // `n` renews the message node, so the same message is announced again.
  const [message, setMessage] = useState({ text: '', n: 0 });

  async function copy(s: PlanStep) {
    let text: string;
    try {
      await navigator.clipboard.writeText(configCommands(s, shorter));
      text = t('transport.config.copied', { key: s.key });
    } catch {
      text = t('transport.config.copyFailed');
    }
    setMessage((m) => ({ text, n: m.n + 1 }));
  }

  return (
    <>
      <ul aria-labelledby={labelledBy} className="flex flex-col gap-4" data-transport-config="">
        {steps.map((s) => (
          <ConfigItem key={s.key} step={s} shorter={shortensRetention(s, shorter)} onCopy={() => void copy(s)} />
        ))}
      </ul>
      {/* Always rendered: a live region inserted together with its text is often not announced. */}
      <p role="status" className={cn('text-body-medium text-on-surface-variant', !message.text && 'sr-only')}>
        <span key={message.n}>{message.text}</span>
      </p>
    </>
  );
}

function ConfigItem({ step, shorter, onCopy }: { step: PlanStep; shorter: boolean; onCopy: () => void }) {
  const { t } = useTranslation();
  const warning = useId();
  return (
    <li className="flex flex-col gap-2 wrap-anywhere" data-key={step.key}>
      <span className="text-body-large">
        {t(`transport.config.keys.${step.key}`)} (<code className="font-mono">{step.key}</code>):{' '}
        {t('transport.config.change', { from: step.from, to: step.to })}
      </span>
      {shorter && (
        <p id={warning} className="flex items-start gap-2 rounded-medium bg-error-container p-3 text-body-medium text-on-error-container" data-transport-shorter="">
          <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
          <span>{t(step.to === '0' ? 'transport.config.shorterZero' : 'transport.config.shorter', { command: CORE_BACKUP_COMMAND })}</span>
        </p>
      )}
      <pre className="max-w-full rounded-small bg-surface-container-low px-3 py-2 whitespace-pre-wrap" translate="no">
        <code className="font-mono text-body-medium break-all">{configCommands(step, shorter)}</code>
      </pre>
      <div className="flex max-w-full flex-wrap gap-2">
        <Button
          type="button"
          variant="outline"
          className={wrapButtonClass}
          aria-label={t('transport.config.copyLabel', { key: step.key })}
          aria-describedby={shorter ? warning : undefined}
          onClick={onCopy}
        >
          <Copy aria-hidden="true" />
          {t('transport.config.copy')}
        </Button>
      </div>
    </li>
  );
}
