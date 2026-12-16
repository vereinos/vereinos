import { ExternalLink } from 'lucide-react';
import { useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { keys, useChange, useMe, useRoles } from '@/api/hooks';
import { api } from '@/lib/api';
import { noticeKey, useApprovalNotice } from '@/lib/approval-notice';
import { coreOrigin } from '@/lib/topbar';
import { type Account, isRequested } from '@/types';
import { Check } from './check';
import { FormDialog } from './form-dialog';
import { FourEyesHint } from './four-eyes-hint';
import { HelpLink } from './page';
import { ErrorView, Loading } from './states';

/** Role management of the core (web/app ROLES_PATH; the old /rollen sends on there too). */
export const CORE_ROLES_PATH = '/verwaltung/rollen';

/**
 * The way to a sub cash box in plain words: create a role in the role
 * management of VereinOS, give it finanzen.teilkasse, give it to the
 * person; with a link to the role management of the core in a new tab.
 */
function RoleSteps() {
  const { t } = useTranslation();
  const me = useMe();
  const core = me.data ? coreOrigin(me.data.coreUrl) : null;
  return (
    <div className="flex flex-col gap-1">
      <p className="text-body-medium">{t('subCashDialog.stepsTitle')}</p>
      <ol className="text-body-medium list-decimal ps-6">
        <li>{t('subCashDialog.step1')}</li>
        <li>{t('subCashDialog.step2')}</li>
        <li>{t('subCashDialog.step3')}</li>
      </ol>
      <div className="flex flex-col items-start">
        {core && (
          <a
            href={`${core}${CORE_ROLES_PATH}`}
            target="_blank"
            rel="noopener noreferrer"
            className="text-primary text-label-large -ms-3 inline-flex min-h-12 items-center gap-2 rounded-full px-3 underline-offset-4 hover:underline focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ring"
          >
            <ExternalLink aria-hidden="true" className="size-5" />
            {t('subCashDialog.rolesLink')}
          </a>
        )}
        <HelpLink href="/hilfe/rollen#anlegen" label={t('subCashDialog.rolesHelp')} className="-ms-3" />
      </div>
    </div>
  );
}

/** The most roles an account takes (store.MaxSubCashRoles); the server answers 409 too_many_roles beyond. */
export const MAX_ROLES = 8;

/**
 * Assigns roles of the core to an account (PUT /api/accounts/{id}/sub-cash):
 * the roles of GET /api/roles as checkboxes, at most MAX_ROLES (then the
 * others are off), an assigned role the core no longer knows by its ID
 * with "gibt es nicht mehr", to deselect it. Above the list the steps
 * to a role that fits, with a link to the role management. Without the core the dialog
 * stays open with the message instead of the list. On a phone it fills
 * the screen. The call goes out once; onDone gets the message and whether
 * it waits for a second person. With four eyes on (F4d-vi) the dialog
 * says so at its start and asks for "Zuordnung beantragen"; an answer 202
 * gives the waiting message.
 */
export function SubCashDialog({
  account,
  assigned,
  onClose,
  onDone,
}: {
  account: Account;
  assigned: readonly string[];
  onClose: () => void;
  onDone: (message: string, waiting?: boolean) => void;
}) {
  const { t } = useTranslation();
  const id = useId();
  const fourEyes = useMe().data?.four_eyes === true;
  const notice = useApprovalNotice();
  const roles = useRoles(true);
  const [chosen, setChosen] = useState<string[]>(() => [...assigned]);
  const sent = useRef(false);
  const set = useChange((roleIds: string[]) => api.setSubCash(account.id, roleIds), [keys.subCash, keys.approvals]);
  const known = new Set((roles.data ?? []).map((r) => r.id));
  const options = [
    ...(roles.data ?? []).map((r) => ({ id: r.id, label: r.name })),
    ...assigned.filter((r) => !known.has(r)).map((r) => ({ id: r, label: t('subCashDialog.gone', { id: r }) })),
  ];
  const full = chosen.length >= MAX_ROLES;
  const toggle = (role: string, on: boolean) => setChosen((c) => (on ? [...c, role] : c.filter((x) => x !== role)));
  const submit = () => {
    if (sent.current || !roles.isSuccess) return;
    sent.current = true;
    set.mutate(chosen, {
      onSuccess: (res) =>
        isRequested(res)
          ? onDone(t('accountChange.requested.SUB_CASH', { code: account.code, notice: t(noticeKey(res.notified)) }), true)
          : onDone(t('subCashDialog.saved', { code: account.code })),
      onError: () => {
        sent.current = false;
      },
    });
  };
  return (
    <FormDialog
      open
      title={t('subCashDialog.title', { code: account.code })}
      submit={t(fourEyes ? 'accountChange.request.subCash' : 'action.save')}
      busy={set.isPending || !roles.isSuccess}
      error={set.error}
      errorContext="subCash"
      hold={set.isPending}
      onSubmit={submit}
      onClose={onClose}
      className="max-medium:m-0 max-medium:h-dvh max-medium:max-h-none max-medium:w-full max-medium:max-w-none max-medium:rounded-none"
    >
      <div className="flex flex-col gap-3">
        {fourEyes && <FourEyesHint text={t('accountChange.hint.subCash', { notice })} />}
        <p className="text-body-medium text-on-surface-variant">{t('subCashDialog.intro')}</p>
        <RoleSteps />
        <p className="text-body-medium">{t('subCashDialog.hint')}</p>
        <HelpLink href="/hilfe/finanzen-einrichten#teilkassen" label={t('subCashDialog.help')} className="-ms-3 self-start" />
        {roles.isPending ? (
          <Loading />
        ) : roles.isError ? (
          <ErrorView error={roles.error} retry={() => void roles.refetch()} />
        ) : options.length === 0 ? (
          <p className="text-body-medium text-on-surface-variant">{t('subCashDialog.noRoles')}</p>
        ) : (
          <fieldset className="flex flex-col" aria-describedby={`${id}-max`}>
            <legend className="text-label-large">{t('subCashDialog.roles')}</legend>
            <p id={`${id}-max`} className="text-body-small text-on-surface-variant">
              {t('subCashDialog.max')}
            </p>
            {assigned.some((r) => !known.has(r)) && <p className="text-body-small text-on-surface-variant">{t('subCashDialog.goneHint')}</p>}
            {options.map((o) => {
              const checked = chosen.includes(o.id);
              const off = !checked && full;
              return (
                <Check
                  key={o.id}
                  label={o.label}
                  checked={checked}
                  disabled={off}
                  note={off ? t('subCashDialog.maxReached') : undefined}
                  onChange={(on) => toggle(o.id, on)}
                />
              );
            })}
          </fieldset>
        )}
      </div>
    </FormDialog>
  );
}
