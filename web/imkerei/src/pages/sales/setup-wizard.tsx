// The setup of selling, in the quick sale while no finished good has a
// price: step 1 the prices, step 2 the switch "gewerblich". "Weiter" saves
// every changed row first and stays when one cannot be saved, so typed
// prices are never dropped unseen. "Fertig" only once a price is saved;
// without one the step says that nothing can be sold yet. "Später" puts
// it away until the next visit, "Jetzt nicht" for the rest of the day
// (lib/sales.ts, only a time on the device).
import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import type { SaleProducts } from '@/api/sales-hooks';
import { useOfflineReason } from '@/components/offline-reason';
import { PriceList, type PriceRegistry } from './prices';
import { CommercialSwitch } from './settings';

export function SetupWizard({ data, onLater, onNotNow }: { data: SaleProducts; onLater: () => void; onNotNow: () => void }) {
  const { t } = useTranslation();
  const id = useId();
  const [step, setStep] = useState<1 | 2>(1);
  const offline = useOfflineReason({ text: t('sales.offlineOnly') });
  const heading = useRef<HTMLHeadingElement>(null);
  const moved = useRef(false);
  const registry = useRef<PriceRegistry>(new Map()).current;
  const [problem, setProblem] = useState<'offline' | 'failed' | null>(null);
  const [saving, setSaving] = useState(false);
  const priced = data.products.some((p) => p.salePriceCents !== null);
  const next = async () => {
    const changed = [...registry.values()].filter((r) => r.dirty());
    if (changed.length > 0) {
      if (!offline.online) return setProblem('offline');
      setSaving(true);
      const ok = (await Promise.all(changed.map((r) => r.save()))).every(Boolean);
      setSaving(false);
      if (!ok) return setProblem('failed');
    }
    setProblem(null);
    setStep(2);
  };
  useEffect(() => {
    // The focus follows a change of step, not the first showing.
    if (moved.current) heading.current?.focus();
    moved.current = true;
  }, [step]);
  return (
    <section aria-labelledby={`${id}-title`} className="bg-surface-container flex flex-col gap-4 rounded-large p-4">
      <div className="flex flex-col gap-1">
        <h2 id={`${id}-title`} className="text-title-large">
          {t('sales.setup.title')}
        </h2>
        <p className="text-body-medium text-on-surface-variant">{t('sales.setup.step', { step, total: 2 })}</p>
      </div>
      <h3 ref={heading} tabIndex={-1} className="text-title-medium">
        {t(step === 1 ? 'sales.setup.pricesTitle' : 'sales.setup.commercialTitle')}
      </h3>
      {step === 1 ? (
        <>
          <p className="text-body-medium">{t('sales.setup.pricesText')}</p>
          {offline.reason}
          <PriceList data={data} online={offline.online} describedBy={offline.describedBy} level={4} registry={registry} />
          {problem && (
            <Alert role="alert" variant="destructive">
              <AlertDescription>{t(problem === 'offline' ? 'sales.setup.unsavedOffline' : 'sales.setup.unsavedFailed')}</AlertDescription>
            </Alert>
          )}
        </>
      ) : (
        <>
          <CommercialSwitch />
          {!priced && <p className="text-body-medium text-on-surface-variant">{t('sales.setup.noPrice')}</p>}
        </>
      )}
      <div className="flex flex-wrap gap-2">
        {step === 1 ? (
          <Button type="button" onClick={() => void next()} disabled={saving}>
            {t('sales.setup.next')}
          </Button>
        ) : (
          <>
            <Button type="button" variant="outline" onClick={() => setStep(1)}>
              {t('sales.setup.back')}
            </Button>
            {priced && (
              <Button type="button" onClick={onLater}>
                {t('sales.setup.done')}
              </Button>
            )}
          </>
        )}
        <Button type="button" variant="ghost" onClick={onLater}>
          {t('sales.setup.later')}
        </Button>
        <Button type="button" variant="ghost" onClick={onNotNow}>
          {t('sales.setup.notNow')}
        </Button>
      </div>
    </section>
  );
}
