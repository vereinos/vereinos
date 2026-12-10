import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { UserRound } from 'lucide-react';
import { hintName, type LedgerKind } from '@/lib/modules';
import { Description } from './description';

/**
 * The kinds of booking suggestions as a list: name in the language of
 * the UI, the kind below, and for personal kinds what that means.
 */
export function LedgerKindList({ kinds, data }: { kinds: readonly LedgerKind[]; data: string }) {
  const { t, i18n } = useTranslation();
  return (
    <ul className="list-disc ps-5 text-body-medium" data-ledger-list={data}>
      {kinds.map((k) => (
        <li key={k.kind} data-ledger-kind={k.kind}>
          <span className="flex flex-col">
            <span>{hintName(k.name, k.kind, i18n.language)}</span>
            <code className="text-body-small wrap-anywhere opacity-80">{k.kind}</code>
            {k.personal && (
              <span className="flex items-start gap-1 text-body-small" data-ledger-personal="">
                <UserRound aria-hidden="true" className="mt-0.5 size-4 shrink-0" />
                <span>{t('modules.ledger.personal')}</span>
              </span>
            )}
          </span>
        </li>
      ))}
    </ul>
  );
}

/**
 * "Booking suggestions for the cash book" in the consent of adding a
 * module: the kinds it offers (provides.ledger), with what the cash book
 * gets of them. Nothing without provides.ledger.
 */
export function LedgerSection({
  kinds,
  module,
  fold = true,
}: {
  kinds: readonly LedgerKind[];
  module: string;
  /** false in the install assistant: who may fetch what is part of the decision. */
  fold?: boolean;
}) {
  const { t } = useTranslation();
  const titleId = useId();
  if (kinds.length === 0) return null;
  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-1" data-ledger="">
      <h4 id={titleId} className="text-label-large text-on-surface-variant">
        {t('modules.ledger.title')}
      </h4>
      {fold ? (
        <Description className="text-body-medium text-on-surface-variant">{t('modules.ledger.intro', { module })}</Description>
      ) : (
        <p className="text-body-medium text-on-surface-variant">{t('modules.ledger.intro', { module })}</p>
      )}
      <LedgerKindList kinds={kinds} data="install" />
    </section>
  );
}
