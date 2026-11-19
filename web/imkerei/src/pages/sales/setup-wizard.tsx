// The setup of selling, in the quick sale while no finished good has a
// price: step 1 the prices, step 2 the switch "gewerblich". "Später" puts
// it away until the next visit, "Jetzt nicht" for the rest of the day
// (lib/sales.ts, only a time on the device).
import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import type { SaleProducts } from '@/api/sales-hooks';
import { useOfflineReason } from '@/components/offline-reason';
import { PriceList } from './prices';
import { CommercialSwitch } from './settings';

export function SetupWizard({ data, onLater, onNotNow }: { data: SaleProducts; onLater: () => void; onNotNow: () => void }) {
  const { t } = useTranslation();
  const id = useId();
  const [step, setStep] = useState<1 | 2>(1);
  const offline = useOfflineReason({ text: t('sales.offlineOnly') });
  const heading = useRef<HTMLHeadingElement>(null);
  const moved = useRef(false);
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
          <PriceList data={data} online={offline.online} describedBy={offline.describedBy} level={4} />
        </>
      ) : (
        <CommercialSwitch />
      )}
      <div className="flex flex-wrap gap-2">
        {step === 1 ? (
          <Button type="button" onClick={() => setStep(2)}>
            {t('sales.setup.next')}
          </Button>
        ) : (
          <>
            <Button type="button" variant="outline" onClick={() => setStep(1)}>
              {t('sales.setup.back')}
            </Button>
            <Button type="button" onClick={onLater}>
              {t('sales.setup.done')}
            </Button>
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
