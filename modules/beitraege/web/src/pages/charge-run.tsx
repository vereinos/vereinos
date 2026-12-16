import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate, useSearchParams } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { keys, useFeeTypes, useMembers } from '@/api/hooks';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { PageHeader } from '@/components/page';
import { PeriodPicker } from '@/components/period-picker';
import { ChangeError, NoAccessPage } from '@/components/states';
import { api, ApiError } from '@/lib/api';
import { departmentsOf } from '@/lib/lookup';
import { nameOf } from '@/lib/members';
import { formatCents } from '@/lib/money';
import { parsePeriod, type PeriodParts, periodLabel, periodString } from '@/lib/period';
import { usePermissions } from '@/lib/rights';
import type { Hint, HintCode, Preview } from '@/types';

/** How many names a hint lists before "and n more". */
const NAMES_SHOWN = 20;

/**
 * The charge run in two steps: a preview of the period (count, sum, sums
 * per department, hints with names), then a confirmation that sends what
 * the preview showed as expect. If something changed meanwhile (409
 * preview_changed) nothing is created: the page says so and shows the new
 * preview, which needs a confirmation of its own.
 */
export function ChargeRunPage() {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const may = usePermissions();
  const navigate = useNavigate();
  const qc = useQueryClient();
  const [params] = useSearchParams();
  const [period, setPeriod] = useState<PeriodParts>(
    () => parsePeriod(params.get('period') ?? '') ?? { kind: 'YEAR', year: new Date().getFullYear(), part: 1 },
  );
  const [confirming, setConfirming] = useState(false);
  const [changed, setChanged] = useState(false);
  const feeTypes = useFeeTypes();
  const members = useMembers();

  const preview = useMutation({ mutationFn: (p: string) => api.preview(p) });
  const run = useMutation({
    mutationFn: (pv: Preview) => api.run(pv.period, { count: pv.count, total_cents: pv.total_cents }),
    onSuccess: async (res, pv) => {
      await qc.invalidateQueries({ queryKey: keys.openItems });
      void navigate(`/?period=${pv.period}`, { state: { created: res.created } });
    },
    onError: (err, pv) => {
      setConfirming(false);
      if (err instanceof ApiError && err.code === 'preview_changed') {
        // Nothing was created: show the preview as it is now.
        setChanged(true);
        run.reset();
        preview.mutate(pv.period);
      }
    },
  });

  const departments = useMemo(() => new Map(departmentsOf(feeTypes.data ?? []).map((d) => [d.id, d.name])), [feeTypes.data]);
  const feeTypeNames = useMemo(() => new Map((feeTypes.data ?? []).map((f) => [f.id, f.name])), [feeTypes.data]);
  const previewRef = useRef<HTMLElement>(null);
  const shownChange = useRef<Preview | null>(null);
  // After preview_changed the new preview may lie below the fold on a
  // phone: bring it into view once it is there.
  useEffect(() => {
    if (!changed || preview.isPending || !preview.data || shownChange.current === preview.data) return;
    shownChange.current = preview.data;
    previewRef.current?.scrollIntoView?.({ behavior: 'smooth', block: 'start' });
  }, [changed, preview.isPending, preview.data]);

  if (!may.manage) return <NoAccessPage />;

  const chosen = periodString(period);
  const pv = preview.data?.period === chosen ? preview.data : undefined;
  const label = periodLabel(chosen, t, lang);
  const showPreview = () => {
    setChanged(false);
    run.reset();
    preview.mutate(chosen);
  };

  return (
    <div className="flex flex-col gap-4">
      <PageHeader
        title={t('run.title')}
        crumbs={[{ label: t('charges.title'), to: '/' }, { label: t('run.title') }]}
        subtitle={t('run.intro')}
        help="/hilfe/beitraege#sollstellung"
      />
      <section aria-labelledby="run-period" className="flex flex-col gap-3">
        <h2 id="run-period" className="text-title-large">
          {t('run.step1')}
        </h2>
        <PeriodPicker
          value={period}
          onChange={(p) => {
            setPeriod(p);
            setChanged(false);
            preview.reset();
            run.reset();
          }}
        />
        <div className="flex flex-wrap gap-2">
          <Button onClick={showPreview} disabled={preview.isPending}>
            {t('run.preview')}
          </Button>
          <Button asChild variant="ghost">
            <Link to={`/?period=${chosen}`}>{t('action.cancel')}</Link>
          </Button>
        </div>
      </section>

      {changed && (
        <Alert role="alert">
          <AlertDescription>{t('error.previewChanged')}</AlertDescription>
        </Alert>
      )}
      <ChangeError error={preview.error} context="run" />
      <ChangeError error={run.error} context="run" />
      {preview.isPending && (
        <p role="status" className="text-body-medium text-on-surface-variant">
          {t('run.loading')}
        </p>
      )}

      {pv && (
        <section ref={previewRef} aria-labelledby="run-preview" className="bg-surface-container-low border-outline-variant flex flex-col gap-4 rounded-medium border p-4">
          <h2 id="run-preview" className="text-title-large">
            {t('run.step2', { period: label })}
          </h2>
          <dl className="grid grid-cols-2 gap-x-4 gap-y-1 sm:max-w-md">
            <dt className="text-on-surface-variant">{t('run.count')}</dt>
            <dd className="text-title-medium text-end tabular-nums">{pv.count}</dd>
            <dt className="text-on-surface-variant">{t('run.total')}</dt>
            <dd className="text-title-medium text-end tabular-nums">{formatCents(pv.total_cents, lang)}</dd>
          </dl>
          {pv.departments.length > 0 && (
            <div className="flex flex-col gap-2">
              <h3 className="text-title-medium">{t('run.perDepartment')}</h3>
              <ul className="flex flex-col gap-1">
                {pv.departments.map((d) => (
                  <li key={d.department_id} className="text-body-medium flex flex-wrap justify-between gap-2 sm:max-w-md">
                    <span>{departments.get(d.department_id) ?? t('charges.unknownDepartment')}</span>
                    <span className="tabular-nums">{t('run.departmentSum', { count: d.count, total: formatCents(d.total_cents, lang) })}</span>
                  </li>
                ))}
              </ul>
            </div>
          )}
          {pv.hints.length > 0 && (
            <div className="flex flex-col gap-2">
              <h3 className="text-title-medium">{t('run.hints')}</h3>
              <ul className="flex flex-col gap-3">
                {pv.hints.map((h) => (
                  <HintItem
                    key={h.code}
                    hint={h}
                    period={pv.period}
                    feeTypes={(h.fee_type_ids ?? []).map((id) => feeTypeNames.get(id) ?? t('charges.unknownFeeType'))}
                    names={h.members.map((m) => nameOf(members.byId, m) ?? t('member.deleted')).sort((a, b) => a.localeCompare(b))}
                  />
                ))}
              </ul>
            </div>
          )}
          {pv.count === 0 ? (
            <p className="text-body-medium text-on-surface-variant">{t('run.nothing')}</p>
          ) : (
            <div className="flex flex-wrap gap-2">
              <Button onClick={() => setConfirming(true)} disabled={run.isPending}>
                {t('run.create')}
              </Button>
            </div>
          )}
        </section>
      )}

      {pv && (
        <ConfirmDialog
          open={confirming}
          title={t('run.confirmTitle')}
          text={t('run.confirmText', { period: label, count: pv.count, total: formatCents(pv.total_cents, lang) })}
          confirm={t('run.confirm')}
          tone="default"
          busy={run.isPending}
          onConfirm={() => run.mutate(pv)}
          onCancel={() => setConfirming(false)}
        />
      )}
    </div>
  );
}

/** The page where a hint of the preview can be resolved, with the text of its link; the period goes along. */
const HINT_LINKS: Partial<Record<HintCode, { to: string; label: 'run.toRates' | 'run.toPayers' }>> = {
  fee_type_without_rate: { to: '/rates', label: 'run.toRates' },
  member_without_payer_row: { to: '/payers', label: 'run.toPayers' },
};

/** A hint of the preview with the fee types (without a rate), the members it is about and where to resolve it. */
function HintItem({ hint, period, feeTypes, names }: { hint: Hint; period: string; feeTypes: string[]; names: string[] }) {
  const { t } = useTranslation();
  const shown = names.slice(0, NAMES_SHOWN);
  const link = HINT_LINKS[hint.code];
  return (
    <li className="flex flex-col gap-1">
      <p className="text-body-medium">{t(`hint.${hint.code}`, { count: hint.count })}</p>
      {feeTypes.length > 0 && <p className="text-body-small text-on-surface-variant break-words">{t('run.feeTypes', { names: feeTypes.join(', ') })}</p>}
      {shown.length > 0 && (
        <p className="text-body-small text-on-surface-variant break-words">
          {names.length > shown.length ? t('run.namesMore', { names: shown.join(', '), count: names.length - shown.length }) : shown.join(', ')}
        </p>
      )}
      {link && (
        <Link to={`${link.to}?period=${encodeURIComponent(period)}`} className="text-primary text-label-large inline-flex min-h-12 items-center self-start underline-offset-4 hover:underline">
          {t(link.label)}
        </Link>
      )}
    </li>
  );
}
