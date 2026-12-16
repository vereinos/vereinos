import { useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Input } from '@vereinos/ui/components/input';
import { keys, useChange, useMembers } from '@/api/hooks';
import { api, type DonorCreated } from '@/lib/api';
import { addressOf, type AddressFields, EMPTY_ADDRESS, LIMITS, validText } from '@/lib/limits';
import type { Donor } from '@/types';
import { Field } from './field';
import { FormDialog } from './form-dialog';
import { MemberPicker } from './member-picker';
import { focusFirstError } from './yes-no';

/** The fields of an address, all or none; the country defaults to DE. */
export function AddressInputs({
  value,
  onChange,
  problems,
}: {
  value: AddressFields;
  onChange: (a: AddressFields) => void;
  problems: Partial<Record<keyof AddressFields, string>>;
}) {
  const { t } = useTranslation();
  const set = (k: keyof AddressFields) => (e: React.ChangeEvent<HTMLInputElement>) => onChange({ ...value, [k]: e.target.value });
  const err = (k: keyof AddressFields) => (problems[k] ? t(problems[k]) : undefined);
  return (
    <fieldset className="flex flex-col gap-3">
      <legend className="text-label-large mb-1">{t('donors.form.address')}</legend>
      <p className="text-body-small text-on-surface-variant">{t('donors.form.addressHint')}</p>
      <Field label={t('donors.form.street')} error={err('street')}>
        <Input value={value.street} onChange={set('street')} autoComplete="off" maxLength={LIMITS.addressPart} />
      </Field>
      <div className="grid grid-cols-[minmax(0,1fr)_minmax(0,2fr)] gap-3">
        <Field label={t('donors.form.postcode')} error={err('postcode')}>
          <Input value={value.postcode} onChange={set('postcode')} autoComplete="off" maxLength={LIMITS.postcode} />
        </Field>
        <Field label={t('donors.form.city')} error={err('city')}>
          <Input value={value.city} onChange={set('city')} autoComplete="off" maxLength={LIMITS.addressPart} />
        </Field>
      </div>
      <Field label={t('donors.form.country')} hint={t('donors.form.countryHint')} error={err('country')}>
        <Input value={value.country} onChange={set('country')} autoComplete="off" maxLength={2} className="max-w-24" />
      </Field>
    </fieldset>
  );
}

/**
 * Enters a donor: a member of the register (picked by name or number) or
 * an external with name and, if known, a complete address. Nothing goes
 * out while a field breaks a rule.
 */
export function DonorCreateDialog({ open, onClose, onCreated }: { open: boolean; onClose: () => void; onCreated: (r: DonorCreated) => void }) {
  const { t } = useTranslation();
  const id = useId();
  const formRef = useRef<HTMLDivElement>(null);
  const members = useMembers(open);
  const [kind, setKind] = useState<'member' | 'external'>('member');
  const [member, setMember] = useState('');
  const [name, setName] = useState('');
  const [address, setAddress] = useState<AddressFields>(EMPTY_ADDRESS);
  const [problems, setProblems] = useState<Record<string, string>>({});
  const create = useChange(
    (v: { member: string } | { name: string; address: AddressFields }) =>
      'member' in v ? api.createMemberDonor(v.member) : api.createExternalDonor(v.name.trim(), addressOf(v.address).address),
    [keys.donors],
    { forget: true },
  );
  const reset = () => {
    setKind('member');
    setMember('');
    setName('');
    setAddress(EMPTY_ADDRESS);
    setProblems({});
    create.reset();
  };
  const close = () => {
    reset();
    onClose();
  };
  const submit = () => {
    const p: Record<string, string> = {};
    if (kind === 'member') {
      if (!member) p.member = 'donors.form.memberMissing';
    } else {
      if (!validText(name, LIMITS.donorName)) p.name = 'donors.form.nameInvalid';
      Object.assign(p, addressOf(address).problems);
    }
    setProblems(p);
    if (Object.keys(p).length > 0) {
      focusFirstError(formRef.current);
      return;
    }
    create.mutate(kind === 'member' ? { member } : { name, address }, {
      onSuccess: (r) => {
        reset();
        onCreated(r);
      },
    });
  };
  return (
    <FormDialog
      open={open}
      title={t('donors.createTitle')}
      submit={t('donors.createSubmit')}
      busy={create.isPending}
      error={create.error}
      errorContext="donor"
      onSubmit={submit}
      onClose={close}
    >
      <div ref={formRef} className="flex flex-col gap-4">
        <fieldset className="flex flex-col gap-1">
          <legend className="text-label-large mb-1">{t('donors.form.kind')}</legend>
          {(['member', 'external'] as const).map((k) => (
            <label key={k} className="text-body-large flex min-h-12 items-center gap-3">
              <input
                type="radio"
                name={`${id}-kind`}
                className="accent-primary size-5"
                checked={kind === k}
                onChange={() => {
                  setKind(k);
                  setProblems({});
                }}
              />
              {t(`donors.kind.${k}`)}
            </label>
          ))}
        </fieldset>
        {kind === 'member' ? (
          <MemberPicker
            label={t('donors.form.member')}
            members={members.data ?? []}
            value={member}
            onChange={setMember}
            error={problems.member ? t(problems.member) : undefined}
          />
        ) : (
          <>
            <Field label={t('donors.form.name')} error={problems.name ? t(problems.name) : undefined}>
              <Input value={name} onChange={(e) => setName(e.target.value)} autoComplete="off" maxLength={LIMITS.donorName} />
            </Field>
            <AddressInputs value={address} onChange={setAddress} problems={problems} />
          </>
        )}
      </div>
    </FormDialog>
  );
}

/**
 * Changes name and address of an external donor. The list knows only
 * postcode and place, so the address is entered anew; left empty, the
 * stored one goes.
 */
export function DonorEditDialog({ donor, onClose, onDone }: { donor: Donor | null; onClose: () => void; onDone: (message: string) => void }) {
  const { t } = useTranslation();
  const formRef = useRef<HTMLDivElement>(null);
  const [name, setName] = useState('');
  const [address, setAddress] = useState<AddressFields>(EMPTY_ADDRESS);
  const [problems, setProblems] = useState<Record<string, string>>({});
  const [openedFor, setOpenedFor] = useState<string | null>(null);
  if (donor && openedFor !== donor.id) {
    setOpenedFor(donor.id);
    setName(donor.name ?? '');
    setAddress({ street: '', postcode: donor.address?.postcode ?? '', city: donor.address?.city ?? '', country: 'DE' });
    setProblems({});
  }
  const update = useChange((v: { id: string; name: string; address: AddressFields }) => api.updateDonor(v.id, v.name.trim(), addressOf(v.address).address), [
    keys.donors,
  ], { forget: true });
  const close = () => {
    setOpenedFor(null);
    update.reset();
    onClose();
  };
  const submit = () => {
    if (!donor) return;
    const p: Record<string, string> = {};
    if (!validText(name, LIMITS.donorName)) p.name = 'donors.form.nameInvalid';
    Object.assign(p, addressOf(address).problems);
    setProblems(p);
    if (Object.keys(p).length > 0) {
      focusFirstError(formRef.current);
      return;
    }
    update.mutate(
      { id: donor.id, name, address },
      {
        onSuccess: () => {
          close();
          onDone(t('donors.changed'));
        },
      },
    );
  };
  return (
    <FormDialog
      open={donor !== null}
      title={t('donors.editTitle')}
      submit={t('action.save')}
      busy={update.isPending}
      error={update.error}
      errorContext="donor"
      onSubmit={submit}
      onClose={close}
    >
      <div ref={formRef} className="flex flex-col gap-4">
        <Field label={t('donors.form.name')} error={problems.name ? t(problems.name) : undefined}>
          <Input value={name} onChange={(e) => setName(e.target.value)} autoComplete="off" maxLength={LIMITS.donorName} />
        </Field>
        <p className="text-body-medium text-on-surface-variant">{t('donors.editAddressHint')}</p>
        <AddressInputs value={address} onChange={setAddress} problems={problems} />
      </div>
    </FormDialog>
  );
}
