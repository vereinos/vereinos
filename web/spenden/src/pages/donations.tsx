import { Plus } from 'lucide-react';
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { TFunction } from 'i18next';
import { Link, useLocation, useSearchParams } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { Select } from '@vereinos/ui/components/select';
import { useDonations, useExemptionStatus, useMe, useSettings } from '@/api/hooks';
import { StatusBanners } from '@/components/banners';
import { CancelDialog } from '@/components/cancel-dialog';
import { DonationDialog } from '@/components/donation-dialog';
import { DonationList } from '@/components/donation-list';
import { DonorCreateDialog } from '@/components/donor-dialog';
import { DonorPicker } from '@/components/donor-picker';
import { Field } from '@/components/field';
import { IssueDialog, type IssueTarget } from '@/components/issue-dialog';
import { LockNote, useIssueLock } from '@/components/issue-lock';
import { Message } from '@/components/message';
import { PageHeader } from '@/components/page';
import { ProofDialog, ProofReprintDialog, type ProofTarget, type ReprintTarget } from '@/components/proof-dialog';
import { Empty, ErrorView, Loading } from '@/components/states';
import { formatDay } from '@/lib/format';
import { formatCents } from '@/lib/money';
import { useNamedDonors } from '@/lib/named-donors';
import { usePermissions } from '@/lib/rights';
import { setupIncomplete, type SetupClosed } from '@/lib/setup';
import type { Donation } from '@/types';

/** The years the list offers: this one and eight back (the retention period). */
export function donationYears(today: string): number[] {
  const y = Number(today.slice(0, 4));
  return Array.from({ length: 9 }, (_, i) => y - i);
}

/** What the setup wizard left behind when it closed: the state and, after "Fertig", what is still missing. */
export function closedMessage(t: TFunction, lang: string, closed: SetupClosed): string {
  const missing = new Intl.ListFormat(lang, { type: 'conjunction' }).format(closed.missing.map((m) => t(`setup.closed.part.${m}`)));
  return t(closed.setup === 'done' && closed.missing.length > 0 ? 'setup.closed.doneMissing' : `setup.closed.${closed.setup}`, { missing });
}

/** The donations of a year, filtered by donor; with spenden.verwalten entering and cancelling, with spenden.bestaetigen issuing receipts. */
export function DonationsPage() {
  const { t, i18n } = useTranslation();
  const may = usePermissions();
  const today = useMe().data?.today ?? '';
  const [params, setParams] = useSearchParams();
  const years = donationYears(today);
  const year = years.includes(Number(params.get('year'))) ? Number(params.get('year')) : years[0]!;
  const donorFilter = params.get('donor') ?? '';
  const { named, byId } = useNamedDonors();
  const donations = useDonations(year, donorFilter || undefined);
  const settings = useSettings();
  const status = useExemptionStatus();
  const [entering, setEntering] = useState(false);
  const [newDonor, setNewDonor] = useState(false);
  const [preselect, setPreselect] = useState<string | undefined>();
  const [cancelling, setCancelling] = useState<Donation | null>(null);
  const location = useLocation();
  const [message, setMessage] = useState<string | null>(() => {
    const closed = location.state as Partial<SetupClosed> | null;
    return closed?.setup && closed.missing ? closedMessage(t, i18n.language, closed as SetupClosed) : null;
  });
  const [issuing, setIssuing] = useState<IssueTarget | null>(null);
  const [proving, setProving] = useState<ProofTarget | null>(null);
  const [reprinting, setReprinting] = useState<ReprintTarget | null>(null);
  const lock = useIssueLock();
  const lockId = useId();

  const setParam = (k: string, v: string) => {
    const next = new URLSearchParams(params);
    if (v) next.set(k, v);
    else next.delete(k);
    setParams(next, { replace: true });
  };
  const incomplete = setupIncomplete(settings.data, status.data);
  const issue = (d: Donation) => {
    const n = byId.get(d.donor_id);
    if (n) setIssuing({ kind: 'single', donation: d, donor: n.donor, name: n.name });
  };
  const prove = (d: Donation) => setProving({ donation: d, name: byId.get(d.donor_id)?.name ?? t('donors.member') });
  const reprint = (d: Donation) => {
    if (d.covered?.kind === 'proof') {
      setReprinting({ id: d.covered.id, what: t('issue.single', { date: formatDay(d.received_on, i18n.language), amount: formatCents(d.amount_cents, i18n.language) }) });
    }
  };

  return (
    <section className="flex flex-col gap-4">
      <PageHeader
        title={t('donations.title')}
        help="/hilfe/spenden#zuwendungen"
        actions={
          may.manage && (
            <Button
              onClick={() => {
                setPreselect(donorFilter || undefined);
                setEntering(true);
              }}
            >
              <Plus aria-hidden="true" />
              {t('donations.enter')}
            </Button>
          )
        }
      />
      <StatusBanners exemption />
      <Message text={message} />
      <div className="grid gap-3 sm:grid-cols-[12rem_minmax(0,1fr)]">
        <Field label={t('donations.year')}>
          <Select value={String(year)} onChange={(e) => setParam('year', e.target.value)}>
            {years.map((y) => (
              <option key={y} value={y}>
                {y}
              </option>
            ))}
          </Select>
        </Field>
        <DonorPicker label={t('donations.donorFilter')} donors={named} value={donorFilter} onChange={(v) => setParam('donor', v)} none={t('donations.allDonors')} />
      </div>
      {donations.isPending ? (
        <Loading />
      ) : donations.isError ? (
        <ErrorView error={donations.error} retry={() => void donations.refetch()} />
      ) : donations.data.length === 0 ? (
        incomplete ? (
          <Empty title={t('donations.setupTitle')} text={t('donations.setupText')}>
            <Button asChild variant="outline">
              {may.setup ? <Link to="/setup">{t('donations.toSetup')}</Link> : <Link to="/settings">{t('donations.toSettings')}</Link>}
            </Button>
          </Empty>
        ) : (
          <Empty title={t('donations.empty', { year })} text={may.manage ? t('donations.emptyManage') : undefined} />
        )
      ) : (
        <>
          {incomplete && !(may.confirm && lock) && (
            <Alert role="status">
              <AlertDescription>
                {t('donations.setupOpen')}{' '}
                <Link to={may.setup ? '/setup' : '/settings'} className="font-medium underline underline-offset-4">
                  {t(may.setup ? 'donations.toSetup' : 'donations.toSettings')}
                </Link>
              </AlertDescription>
            </Alert>
          )}
          {may.confirm && lock && <LockNote id={lockId} lock={lock} />}
          <DonationList
            donations={donations.data}
            donors={byId}
            showDonor
            onCancel={may.manage ? setCancelling : undefined}
            onIssue={may.confirm ? issue : undefined}
            onProve={may.confirm ? prove : undefined}
            onReprintProof={may.confirm ? reprint : undefined}
            issueLockId={lock ? lockId : undefined}
          />
        </>
      )}
      {may.confirm && (
        <>
          <IssueDialog
            target={issuing}
            onClose={() => setIssuing(null)}
            onDone={(m) => {
              setIssuing(null);
              setMessage(m);
            }}
          />
          <ProofDialog
            target={proving}
            onClose={() => setProving(null)}
            onDone={(m) => {
              setProving(null);
              setMessage(m);
            }}
          />
          <ProofReprintDialog
            target={reprinting}
            onClose={() => setReprinting(null)}
            onDone={(m) => {
              setReprinting(null);
              setMessage(m);
            }}
          />
        </>
      )}
      {may.manage && (
        <>
          <DonationDialog
            open={entering}
            donors={named}
            initialDonor={preselect}
            onClose={() => setEntering(false)}
            onNewDonor={() => {
              setEntering(false);
              setNewDonor(true);
            }}
            onDone={(d) => {
              setEntering(false);
              setMessage(d.notice ? t(`notice.${d.notice}`) : t('donations.entered'));
              if (d.received_on.slice(0, 4) !== String(year)) setParam('year', d.received_on.slice(0, 4));
            }}
          />
          <DonorCreateDialog
            open={newDonor}
            onClose={() => {
              setNewDonor(false);
              setEntering(true);
            }}
            onCreated={(r) => {
              setNewDonor(false);
              setPreselect(r.donor.id);
              setEntering(true);
            }}
          />
          <CancelDialog donation={cancelling} onClose={() => setCancelling(null)} onDone={setMessage} />
        </>
      )}
    </section>
  );
}
