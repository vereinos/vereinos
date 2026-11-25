import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { useProofs } from '@/api/hooks';
import { formatDay } from '@/lib/format';
import { useWide } from '@/lib/wide';
import type { SimpleProof } from '@/types';
import type { NamedDonor } from './donor-picker';
import { ProofReprintDialog, type ReprintTarget } from './proof-dialog';
import { Empty, ErrorView, Loading } from './states';

/**
 * The simplified proofs issued in a year: day, donor, the start of the
 * check value and, with spenden.bestaetigen (reprint), "Zweitschrift".
 */
export function ProofSection({
  year,
  donors,
  reprint,
  onMessage,
}: {
  year: number;
  donors: ReadonlyMap<string, NamedDonor>;
  reprint: boolean;
  onMessage: (m: string) => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const wide = useWide();
  const id = useId();
  const proofs = useProofs(year);
  const [reprinting, setReprinting] = useState<ReprintTarget | null>(null);
  const name = (p: SimpleProof) => donors.get(p.donor_id)?.name ?? t('donors.member');
  const donor = (p: SimpleProof) => (
    <Link to={`/donor?id=${encodeURIComponent(p.donor_id)}`} className="text-primary inline-flex min-h-12 items-center underline-offset-4 hover:underline">
      {name(p)}
    </Link>
  );
  const what = (p: SimpleProof) => t('proof.issuedOn', { date: formatDay(p.issued_on, lang), name: name(p) });
  const action = (p: SimpleProof) =>
    reprint ? (
      <Button variant="outline" onClick={() => setReprinting({ id: p.id, what: what(p) })} aria-label={t('proofs.reprintLabel', { date: formatDay(p.issued_on, lang), name: name(p) })}>
        {t('donations.reprintProof')}
      </Button>
    ) : null;

  let body;
  if (proofs.isPending) body = <Loading />;
  else if (proofs.isError) body = <ErrorView error={proofs.error} retry={() => void proofs.refetch()} />;
  else if (proofs.data.length === 0) body = <Empty title={t('proofs.empty', { year })} />;
  else if (wide) {
    body = (
      <div className="overflow-x-auto">
        <table className="text-body-medium w-full border-collapse">
          <thead>
            <tr className="text-label-large text-on-surface-variant border-outline-variant border-b text-start">
              <th scope="col" className="p-2 text-start">{t('proofs.col.day')}</th>
              <th scope="col" className="p-2 text-start">{t('proofs.col.donor')}</th>
              <th scope="col" className="p-2 text-start">{t('proofs.col.check')}</th>
              {reprint && (
                <th scope="col" className="p-2 text-start">
                  <span className="sr-only">{t('proofs.col.actions')}</span>
                </th>
              )}
            </tr>
          </thead>
          <tbody>
            {proofs.data.map((p) => (
              <tr key={p.id} className="border-outline-variant border-b">
                <td className="p-2 whitespace-nowrap">{formatDay(p.issued_on, lang)}</td>
                <td className="p-2">{donor(p)}</td>
                <td className="p-2 font-mono">{p.sha256_prefix}</td>
                {reprint && <td className="p-2">{action(p)}</td>}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    );
  } else {
    body = (
      <ul className="flex flex-col gap-3">
        {proofs.data.map((p) => (
          <li key={p.id} className="bg-surface-container-low border-outline-variant flex flex-col gap-2 rounded-medium border p-4">
            <div className="text-body-large">{donor(p)}</div>
            <div className="text-body-medium text-on-surface-variant flex flex-wrap gap-x-3">
              <span>{formatDay(p.issued_on, lang)}</span>
              <span className="font-mono">{t('proofs.check', { value: p.sha256_prefix })}</span>
            </div>
            {action(p)}
          </li>
        ))}
      </ul>
    );
  }

  return (
    <section aria-labelledby={`${id}-title`} className="flex flex-col gap-3">
      <h2 id={`${id}-title`} className="text-title-large">
        {t('proofs.title', { year })}
      </h2>
      {body}
      {reprint && (
        <ProofReprintDialog
          target={reprinting}
          onClose={() => setReprinting(null)}
          onDone={(m) => {
            setReprinting(null);
            onMessage(m);
          }}
        />
      )}
    </section>
  );
}
