import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Select } from '@vereinos/ui/components/select';
import { keys, useChange, useMembers, usePayers } from '@/api/hooks';
import { Field } from '@/components/field';
import { FormDialog } from '@/components/form-dialog';
import { MemberPicker } from '@/components/member-picker';
import { PageHeader } from '@/components/page';
import { Empty, ErrorView, Loading } from '@/components/states';
import { api } from '@/lib/api';
import { fullName, matches, nameOf } from '@/lib/members';
import { usePermissions } from '@/lib/rights';
import { useWide } from '@/lib/wide';
import { type Member, type Payer, PAY_METHODS, type PayMethod } from '@/types';

interface Row {
  member: Member;
  payer?: Payer;
  payerText: string;
  methodText: string;
}

/** Who pays for whom, and how: every member of the register with its payer row. */
export function PayersPage() {
  const { t } = useTranslation();
  const may = usePermissions();
  const wide = useWide();
  const members = useMembers();
  const payers = usePayers();
  const [search, setSearch] = useState('');
  const [editing, setEditing] = useState<Row | null>(null);

  const payerOf = useMemo(() => new Map((payers.data ?? []).map((p) => [p.member, p])), [payers.data]);
  const rows: Row[] = useMemo(
    () =>
      (members.data ?? [])
        .filter((m) => matches(m, search))
        .map((m) => {
          const p = payerOf.get(m.member);
          const payerText = !p
            ? t('payers.noRow')
            : p.payer_member === null
              ? t('payers.self')
              : (nameOf(members.byId, p.payer_member) ?? t('member.deleted'));
          return { member: m, payer: p, payerText, methodText: p ? t(`payers.method.${p.method}`) : '' };
        }),
    [members.data, members.byId, payerOf, search, t],
  );

  const header = <PageHeader title={t('payers.title')} subtitle={t('payers.intro')} help="/hilfe/beitraege#zahler" />;
  let body;
  const failed = [members, payers].find((q) => q.isError);
  if (failed) body = <ErrorView error={failed.error} retry={() => void Promise.all([members.refetch(), payers.refetch()])} />;
  else if (!members.data || !payers.data) body = <Loading />;
  else if (members.data.length === 0) body = <Empty title={t('payers.noMembers')} text={t('payers.noMembersText')} />;
  else {
    body = (
      <>
        <Field label={t('member.searchList')}>
          <Input type="search" value={search} onChange={(e) => setSearch(e.target.value)} autoComplete="off" />
        </Field>
        {rows.length === 0 ? (
          <p className="text-body-medium text-on-surface-variant">{t('member.noMatch')}</p>
        ) : wide ? (
          <PayerTable rows={rows} manage={may.manage} onEdit={setEditing} />
        ) : (
          <PayerCards rows={rows} manage={may.manage} onEdit={setEditing} />
        )}
      </>
    );
  }
  return (
    <div className="flex flex-col gap-4">
      {header}
      {body}
      {editing && <PayerDialog key={editing.member.member} row={editing} members={members.data ?? []} onClose={() => setEditing(null)} />}
    </div>
  );
}

function EditButton({ row, onEdit }: { row: Row; onEdit: (r: Row) => void }) {
  const { t } = useTranslation();
  return (
    <Button variant="ghost" onClick={() => onEdit(row)} aria-label={t('payers.editLabel', { name: fullName(row.member) })}>
      {t('action.edit')}
    </Button>
  );
}

function PayerTable({ rows, manage, onEdit }: { rows: Row[]; manage: boolean; onEdit: (r: Row) => void }) {
  const { t } = useTranslation();
  return (
    <div className="overflow-x-auto">
      <table className="text-body-medium w-full border-collapse">
        <caption className="sr-only">{t('payers.title')}</caption>
        <thead>
          <tr className="text-label-large text-on-surface-variant border-outline-variant border-b">
            <th scope="col" className="p-2 text-start">
              {t('payers.col.name')}
            </th>
            <th scope="col" className="p-2 text-start">
              {t('payers.col.number')}
            </th>
            <th scope="col" className="p-2 text-start">
              {t('payers.col.payer')}
            </th>
            <th scope="col" className="p-2 text-start">
              {t('payers.col.method')}
            </th>
            {manage && (
              <th scope="col" className="p-2 text-start">
                <span className="sr-only">{t('payers.col.actions')}</span>
              </th>
            )}
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.member.member} className="border-outline-variant border-b">
              <th scope="row" className="p-2 text-start font-normal">
                {fullName(r.member)}
              </th>
              <td className="p-2">{r.member.member_number ?? ''}</td>
              <td className={r.payer ? 'p-2' : 'text-on-surface-variant p-2'}>{r.payerText}</td>
              <td className="p-2">{r.methodText}</td>
              {manage && (
                <td className="p-2 text-end">
                  <EditButton row={r} onEdit={onEdit} />
                </td>
              )}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function PayerCards({ rows, manage, onEdit }: { rows: Row[]; manage: boolean; onEdit: (r: Row) => void }) {
  const { t } = useTranslation();
  return (
    <ul className="flex flex-col gap-2">
      {rows.map((r) => (
        <li key={r.member.member} className="bg-surface-container-low border-outline-variant flex flex-wrap items-center justify-between gap-2 rounded-medium border p-4">
          <div className="flex min-w-0 flex-col gap-1">
            <h2 className="text-title-medium break-words">{fullName(r.member)}</h2>
            {r.member.member_number && <p className="text-body-small text-on-surface-variant">{t('payers.number', { number: r.member.member_number })}</p>}
            <p className={r.payer ? 'text-body-medium break-words' : 'text-body-medium text-on-surface-variant'}>
              {r.payer ? t('payers.line', { payer: r.payerText, method: r.methodText }) : r.payerText}
            </p>
          </div>
          {manage && <EditButton row={r} onEdit={onEdit} />}
        </li>
      ))}
    </ul>
  );
}

function PayerDialog({ row, members, onClose }: { row: Row; members: Member[]; onClose: () => void }) {
  const { t } = useTranslation();
  const [payer, setPayer] = useState(row.payer?.payer_member ?? '');
  const [method, setMethod] = useState<PayMethod>(row.payer?.method ?? 'TRANSFER');
  const save = useChange(
    (p: { payer_member: string | null; method: PayMethod }) => api.putPayer(row.member.member, p),
    [keys.payers],
  );
  const remove = useChange(() => api.deletePayer(row.member.member), [keys.payers]);
  return (
    <FormDialog
      open
      title={t('payers.editTitle', { name: fullName(row.member) })}
      submit={t('action.save')}
      busy={save.isPending || remove.isPending}
      error={save.error ?? remove.error}
      onSubmit={() => {
        remove.reset();
        save.mutate({ payer_member: payer || null, method }, { onSuccess: onClose });
      }}
      onClose={onClose}
      extra={
        row.payer && (
          <Button
            type="button"
            variant="ghost"
            disabled={save.isPending || remove.isPending}
            onClick={() => {
              save.reset();
              remove.mutate(undefined, { onSuccess: onClose });
            }}
          >
            {t('payers.removeRow')}
          </Button>
        )
      }
    >
      <p className="text-body-medium text-on-surface-variant">{t('payers.dialogIntro')}</p>
      <MemberPicker label={t('payers.field.payer')} members={members} value={payer} onChange={setPayer} exclude={row.member.member} none={t('payers.self')} />
      <Field label={t('payers.field.method')}>
        <Select value={method} onChange={(e) => setMethod(e.target.value as PayMethod)}>
          {PAY_METHODS.map((m) => (
            <option key={m} value={m}>
              {t(`payers.method.${m}`)}
            </option>
          ))}
        </Select>
      </Field>
    </FormDialog>
  );
}
