import { useQueryClient } from '@tanstack/react-query';
import { CircleCheck, CircleMinus, CircleX, ExternalLink, Hourglass, Undo2, UserRound } from 'lucide-react';
import { useId, useRef, useState } from 'react';
import type { TFunction } from 'i18next';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Alert, AlertDescription, AlertTitle } from '@vereinos/ui/components/alert';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { keys, useAccounts, useApprovals, useEntry, useMe } from '@/api/hooks';
import { StatusBanners } from '@/components/banners';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { Message } from '@/components/message';
import { HelpLink, PageHeader } from '@/components/page';
import { DEFAULT_ROLE } from '@/components/settings-form';
import { CORE_ROLES_PATH } from '@/components/sub-cash-dialog';
import { ChangeError, Empty, ErrorView, Loading, NoAccessPage } from '@/components/states';
import { api, ApiError } from '@/lib/api';
import { noticeKey, settingNoticeKey, useApprovalReaches } from '@/lib/approval-notice';
import { confirmTone } from '@/lib/approvals';
import { adds } from '@/lib/balance';
import { formatDay, formatTime } from '@/lib/format';
import { formatCents, formatSigned } from '@/lib/money';
import { acknowledgeReadNotice, readNoticeSeen } from '@/lib/read-notice';
import { useReturnFocus } from '@/lib/return-focus';
import { usePermissions } from '@/lib/rights';
import { coreOrigin } from '@/lib/topbar';
import {
  ACTION_ACCOUNT_CHANGE,
  ACTION_CLOSE_CASH_BOX,
  ACTION_CLOSE_YEAR,
  ACTION_COUNT_DIFFERENCE,
  ACTION_FOUR_EYES_OFF,
  ACTION_OPEN_CASH_BOX,
  ACTION_REVERSE,
  ACTION_SETTING_CHANGE,
  type Account,
  type AccountChangePayload,
  type Approval,
  type ApprovalState,
  type CloseCashBoxPayload,
  type CloseYearPayload,
  type CountDifferencePayload,
  type Entry,
  type OpenCashBoxPayload,
  type ReversePayload,
  type RoleName,
  type SettingChangePayload,
} from '@/types';

export const HELP = '/hilfe/finanzen-freigaben';
const HELP_FOUR_EYES = '/hilfe/finanzen-vier-augen';
/** How many decided approvals the page shows at first and adds with "Mehr anzeigen". */
export const DONE_STEP = 20;

/** The day (YYYY-MM-DD) of a time in Europe/Berlin, the zone of today. */
function berlinDay(at: string): string | null {
  const d = new Date(at);
  if (Number.isNaN(d.getTime())) return null;
  return new Intl.DateTimeFormat('en-CA', { timeZone: 'Europe/Berlin', year: 'numeric', month: '2-digit', day: '2-digit' }).format(d);
}

/** Whole days from today to the day of at (Europe/Berlin), at least 0; null for a time that is no time. */
export function daysLeft(today: string, at: string): number | null {
  const day = berlinDay(at);
  if (!day || !/^\d{4}-\d{2}-\d{2}$/.test(today)) return null;
  const utc = (s: string) => {
    const [y, m, d] = s.split('-').map(Number) as [number, number, number];
    return Date.UTC(y, m - 1, d);
  };
  return Math.max(0, Math.round((utc(day) - utc(today)) / 86_400_000));
}

/** The decided approvals, newest decision first. */
function newestFirst(list: readonly Approval[]): Approval[] {
  const at = (a: Approval) => a.decided_at ?? a.requested_at;
  return [...list].sort((a, b) => (at(a) < at(b) ? 1 : at(a) > at(b) ? -1 : 0));
}

const STATE_ICON: Record<ApprovalState, typeof Hourglass> = {
  PENDING: Hourglass,
  CONFIRMED: CircleCheck,
  DECLINED: CircleX,
  WITHDRAWN: Undo2,
  EXPIRED: CircleMinus,
};

type Decision = { kind: 'withdraw' | 'confirm' | 'decline'; approval: Approval; entry: Entry | undefined };

/** The group of texts of an action: approvals.* for a reversal, approvals.<group>.* for the others. */
function group(action: string): string {
  if (action === ACTION_FOUR_EYES_OFF) return 'approvals.fourEyesOff';
  if (action === ACTION_CLOSE_YEAR) return 'approvals.closeYear';
  if (action === ACTION_OPEN_CASH_BOX) return 'approvals.openCashBox';
  if (action === ACTION_CLOSE_CASH_BOX) return 'approvals.closeCashBox';
  if (action === ACTION_ACCOUNT_CHANGE) return 'accountChange.card';
  if (action === ACTION_COUNT_DIFFERENCE) return 'countApproval.card';
  if (action === ACTION_SETTING_CHANGE) return 'settingChange.card';
  if (action === ACTION_REVERSE) return 'approvals';
  return 'approvals.unknown';
}

/** The context of the error texts of a decision on action (lib/errors.ts); mine: the session requested it. */
export function errorContext(action: string, mine = false): string {
  if (action === ACTION_COUNT_DIFFERENCE) return mine ? 'approvalCountMine' : 'approvalCount';
  if (action === ACTION_SETTING_CHANGE) return mine ? 'approvalSettingMine' : 'approvalSetting';
  if (action === ACTION_FOUR_EYES_OFF) return 'approvalOff';
  if (action === ACTION_CLOSE_YEAR) return 'approvalClose';
  if (action === ACTION_OPEN_CASH_BOX) return 'approvalOpenBox';
  if (action === ACTION_CLOSE_CASH_BOX) return 'approvalCloseBox';
  if (action === ACTION_ACCOUNT_CHANGE) return 'approvalAccount';
  return 'approval';
}

/** The values the texts of an approval fill in: the year of a closing, the code of a cash box or account. */
function textValues(a: Approval): { year?: number; code?: string } {
  if (a.action === ACTION_ACCOUNT_CHANGE) return { code: (a.payload as AccountChangePayload).code ?? a.object_id };
  if (a.action === ACTION_CLOSE_YEAR) return { year: (a.payload as CloseYearPayload).year };
  if (a.action === ACTION_OPEN_CASH_BOX) return { code: a.cash_box ?? (a.payload as OpenCashBoxPayload).code };
  if (a.action === ACTION_CLOSE_CASH_BOX || a.action === ACTION_COUNT_DIFFERENCE) return { code: a.cash_box ?? '…' };
  return {};
}

/**
 * Freigaben (/approvals, F4d-iii, F4d-ii): the approvals waiting for a
 * second person ("Offen", oldest first) and the decided ones ("Erledigt",
 * the 20 newest, "Mehr anzeigen" adds 20). The card depends on the
 * action: a reversal with the entry it reverses (GET /api/entries/{id}),
 * day and reason; switching four eyes off; a closing with its year and
 * how many statements and carry corrections it holds; opening a cash box
 * with its name, source, change money and day; closing one with the
 * target, the day of its count and the balance that goes back; a change
 * of an account (F4d-vi) with its field "vorher → nachher" (roles with
 * their names, amounts in euro, for a deactivation the balance); the role
 * for notifications (F4d-ix) "vorher → nachher"; an action this UI
 * does not know with its code and without "Bestätigen". Each with its
 * times. The own one can be withdrawn; another's confirmed (the dialog
 * shows the content again and sends its payload_sha256) or declined when
 * mayDecide of the action allows it; otherwise the card says who may.
 * Only the server decides; after a refusal (403, 404, 409) the list loads
 * anew and the page says what happened. No person is named: only "Von
 * dir beantragt".
 */
export function ApprovalsPage() {
  const { t } = useTranslation();
  const may = usePermissions();
  if (!may.approvals) {
    return (
      <NoAccessPage text={t('noAccess.approvals')}>
        <Button asChild variant="outline">
          <Link to="/">{t('nav.toLedger')}</Link>
        </Button>
      </NoAccessPage>
    );
  }
  return <Approvals />;
}

function Approvals() {
  const { t } = useTranslation();
  const may = usePermissions();
  const me = useMe();
  const today = me.data?.today ?? '';
  const approvals = useApprovals();
  const accounts = useAccounts(null);
  const qc = useQueryClient();
  const focus = useReturnFocus();
  const openHeading = useRef<HTMLHeadingElement>(null);
  const [shownDone, setShownDone] = useState(DONE_STEP);
  const [message, setMessage] = useState<string | null>(null);
  const [pageError, setPageError] = useState<{ error: unknown; action: string; mine: boolean } | null>(null);
  const [decision, setDecision] = useState<Decision | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const sending = useRef(false);

  // A confirmation may have booked, switched four eyes off, closed a year or opened or closed a cash box.
  const refresh = () =>
    Promise.all(
      [keys.approvals, keys.entries, keys.overview, keys.settings, keys.me, keys.closing, keys.years, keys.accounts, keys.counts, keys.subCash].map((k) =>
        qc.invalidateQueries({ queryKey: k }),
      ),
    );
  const fallback = () => openHeading.current;

  const decide = (kind: Decision['kind'], approval: Approval, entry: Entry | undefined, from: HTMLElement) => {
    focus.remember(from);
    setMessage(null);
    setPageError(null);
    setError(null);
    setDecision({ kind, approval, entry });
  };
  const cancel = () => {
    setDecision(null);
    setError(null);
    focus.restore(fallback);
  };
  const send = async () => {
    if (!decision || sending.current) return;
    // Exactly the approval the dialog shows: its ID and the hash of the content it read.
    const { kind, approval } = decision;
    sending.current = true;
    setBusy(true);
    setError(null);
    try {
      if (kind === 'confirm') await api.confirmApproval(approval.id, approval.payload_sha256);
      else await api.cancelApproval(approval.id);
      setDecision(null);
      setMessage(t(`${group(approval.action)}.${kind}Done`, textValues(approval)));
      await refresh();
      focus.restore(fallback);
    } catch (e) {
      if (e instanceof ApiError && [403, 404, 409].includes(e.status)) {
        // What the dialog showed is no longer the server's: it closes, the page says why and loads anew.
        setDecision(null);
        setPageError({ error: e, action: approval.action, mine: approval.mine });
        await refresh();
        focus.restore(fallback);
      } else setError(e);
    } finally {
      sending.current = false;
      setBusy(false);
    }
  };

  const header = (
    <PageHeader
      title={t('approvals.title')}
      subtitle={t('approvals.subtitle')}
      help={HELP}
      actions={
        <Button asChild variant="outline">
          <Link to="/">{t('approvals.toLedger')}</Link>
        </Button>
      }
    />
  );
  if (approvals.isPending) {
    return (
      <>
        {header}
        <Loading />
      </>
    );
  }
  if (approvals.isError) {
    return (
      <>
        {header}
        <ErrorView error={approvals.error} retry={() => void approvals.refetch()} />
      </>
    );
  }
  const list = approvals.data;
  const open = list.filter((a) => a.state === 'PENDING');
  const done = newestFirst(list.filter((a) => a.state !== 'PENDING'));
  const accountList = accounts.data?.accounts ?? [];
  const fourEyesOff = me.data?.four_eyes === false;
  const kind = decision?.kind;
  const texts = decision ? group(decision.approval.action) : 'approvals';
  return (
    <>
      {header}
      <StatusBanners />
      {may.setup && <ReadNotice />}
      <Message text={message} />
      <ChangeError error={pageError?.error ?? null} context={pageError ? errorContext(pageError.action, pageError.mine) : undefined} names={{ account: (id) => accountName(t, accountList, id) }} />
      {fourEyesOff && open.length > 0 && (
        <Alert role="status">
          <AlertDescription>{t('approvals.off')}</AlertDescription>
        </Alert>
      )}
      <section aria-labelledby="approvals-open" className="flex flex-col gap-3">
        <h2 id="approvals-open" ref={openHeading} tabIndex={-1} className="text-title-large outline-none">
          {t('approvals.open')}
        </h2>
        {open.length === 0 ? (
          <Empty title={t('approvals.noneOpen')} />
        ) : (
          <ul className="grid items-start gap-3 lg:grid-cols-2">
            {open.map((a) => (
              <ApprovalCard key={a.id} approval={a} accounts={accountList} today={today} mayDecide={may.mayDecide(a.action)} onDecide={decide} />
            ))}
          </ul>
        )}
      </section>
      <section aria-labelledby="approvals-done" className="flex flex-col gap-3">
        <h2 id="approvals-done" className="text-title-large">
          {t('approvals.done')}
        </h2>
        {done.length === 0 ? (
          <Empty title={t('approvals.noneDone')} />
        ) : (
          <>
            <ul className="grid items-start gap-3 lg:grid-cols-2">
              {done.slice(0, shownDone).map((a) => (
                <ApprovalCard key={a.id} approval={a} accounts={accountList} today={today} mayDecide={false} onDecide={decide} />
              ))}
            </ul>
            <p className="text-body-medium text-on-surface-variant">{t('approvals.shown', { shown: Math.min(shownDone, done.length), total: done.length })}</p>
            {done.length > shownDone && (
              <Button variant="outline" className="self-start" onClick={() => setShownDone((n) => n + DONE_STEP)}>
                {t('approvals.more')}
              </Button>
            )}
          </>
        )}
      </section>
      <ConfirmDialog
        open={decision !== null}
        title={kind ? t(`${texts}.${kind}Title`, textValues(decision.approval)) : ''}
        text={kind ? t(`${texts}.${kind}Text`) : ''}
        confirm={kind ? (kind === 'confirm' ? t(`${texts}.confirmButton`) : t(`approvals.${kind}`)) : ''}
        tone={decision && kind === 'confirm' ? confirmTone(decision.approval.action) : 'default'}
        busy={busy}
        hold
        onCancel={cancel}
        onConfirm={() => void send()}
        extra={
          decision?.approval.action === ACTION_COUNT_DIFFERENCE && kind === 'confirm' ? (
            <HelpLink href="/hilfe/finanzen-vier-augen#zaehlung" label={t('countApproval.card.dialogHelp')} className="-ms-3" />
          ) : undefined
        }
      >
        {decision && kind === 'confirm' && (
          <div className="mb-6">
            <Facts approval={decision.approval} entry={decision.entry} accounts={accountList} today={today} number />
          </div>
        )}
        {error !== null && decision !== null && (
          <div className="mb-4">
            <ChangeError error={error} context={errorContext(decision.approval.action, decision.approval.mine)} names={{ account: (id) => accountName(t, accountList, id) }} />
          </div>
        )}
      </ConfirmDialog>
    </>
  );
}

/**
 * For those who set up the treasury, until "Verstanden": since 2026.11.71
 * deciding needs finanzen.lesen, and a role with "Bestätigen" alone needs
 * it added in the role editor of the system. Kept in this browser only.
 */
function ReadNotice() {
  const { t } = useTranslation();
  const me = useMe();
  const [seen, setSeen] = useState(readNoticeSeen);
  if (seen) return null;
  const core = me.data ? coreOrigin(me.data.coreUrl) : null;
  return (
    <Alert role="status" className="flex-col" data-read-notice="">
      <AlertTitle>{t('approvals.readNotice.title')}</AlertTitle>
      <AlertDescription>{t('approvals.readNotice.text', { read: t('missingRead.right'), confirm: t('approvals.readNotice.confirmRight') })}</AlertDescription>
      <div className="flex flex-wrap items-center gap-2">
        <Button
          variant="outline"
          onClick={() => {
            acknowledgeReadNotice();
            setSeen(true);
          }}
        >
          {t('approvals.readNotice.ok')}
        </Button>
        {core && (
          <a
            href={`${core}${CORE_ROLES_PATH}`}
            target="_blank"
            rel="noopener noreferrer"
            className="text-primary text-label-large inline-flex min-h-12 items-center gap-2 rounded-full px-3 underline-offset-4 hover:underline focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ring"
          >
            <ExternalLink aria-hidden="true" className="size-5" />
            {t('approvals.readNotice.roles')}
          </a>
        )}
        <HelpLink href={`${HELP_FOUR_EYES}#wer-entscheidet`} label={t('approvals.readNotice.help')} className="-ms-3" />
      </div>
    </Alert>
  );
}

/** "K1 · Girokonto" of an account ID, the ID itself for one the list does not know. */
function accountName(t: TFunction, accounts: readonly Account[], id: string): string {
  const a = accounts.find((x) => x.id === id);
  return a ? t('ledger.accountChip', { code: a.code, name: a.name }) : id;
}

/** One approval: what it changes by action, the times, the state and what the session may do. */
function ApprovalCard(props: CardProps) {
  const { t } = useTranslation();
  if (props.approval.action === ACTION_REVERSE) return <ReverseCard {...props} />;
  const known = [ACTION_FOUR_EYES_OFF, ACTION_CLOSE_YEAR, ACTION_OPEN_CASH_BOX, ACTION_CLOSE_CASH_BOX, ACTION_ACCOUNT_CHANGE, ACTION_COUNT_DIFFERENCE, ACTION_SETTING_CHANGE].includes(
    props.approval.action,
  );
  // An action this UI does not know is never confirmed here: it cannot show what it would confirm.
  return <Card {...props} mayDecide={known && props.mayDecide} title={cardTitle(t, props.approval)} />;
}

type CardProps = {
  approval: Approval;
  accounts: readonly Account[];
  today: string;
  mayDecide: boolean;
  onDecide: (kind: Decision['kind'], a: Approval, entry: Entry | undefined, from: HTMLElement) => void;
};

/** The key of the texts of a change: ACTIVE that turns an account on again is REACTIVATE. */
function changeKey(p: AccountChangePayload): string {
  return p.field === 'ACTIVE' && p.after === true ? 'REACTIVATE' : p.field;
}

/** The heading of a card of an action other than a reversal. */
function cardTitle(t: TFunction, a: Approval): string {
  if (a.action === ACTION_CLOSE_YEAR) return t('approvals.closeYear.title', { year: (a.payload as CloseYearPayload).year });
  if (a.action === ACTION_FOUR_EYES_OFF) return t('approvals.fourEyesOff.title');
  if (a.action === ACTION_OPEN_CASH_BOX) return t('approvals.openCashBox.title', textValues(a));
  if (a.action === ACTION_CLOSE_CASH_BOX) return t('approvals.closeCashBox.title', textValues(a));
  if (a.action === ACTION_COUNT_DIFFERENCE) return t('countApproval.card.title', textValues(a));
  if (a.action === ACTION_SETTING_CHANGE) return t('settingChange.card.title');
  if (a.action === ACTION_ACCOUNT_CHANGE) {
    const p = a.payload as AccountChangePayload;
    return t('accountChange.card.title', { code: p.code, field: t(`accountChange.card.field.${changeKey(p)}`, { year: p.year, defaultValue: p.field }) });
  }
  return t('approvals.unknown.title');
}

/** A reversal: the card waits for the entry before it may be confirmed. */
function ReverseCard(props: CardProps) {
  const { t } = useTranslation();
  const entry = useEntry(props.approval.object_id);
  const e = entry.data;
  return (
    <Card
      {...props}
      entry={e}
      entryState={entry.isPending ? 'loading' : entry.isError ? 'failed' : 'ok'}
      title={e ? t('approvals.cardTitle', { number: e.doc_no }) : t('approvals.cardTitleUnknown')}
      label={(kind) => (e ? t(`approvals.${kind}Label`, { number: e.doc_no }) : undefined)}
    />
  );
}

function Card({
  approval: a,
  accounts,
  today,
  mayDecide,
  onDecide,
  title,
  entry: e,
  entryState,
  label,
}: CardProps & {
  title: string;
  entry?: Entry;
  entryState?: 'loading' | 'failed' | 'ok';
  label?: (kind: Decision['kind']) => string | undefined;
}) {
  const { t } = useTranslation();
  const id = useId();
  const Icon = STATE_ICON[a.state] ?? Hourglass;
  const pending = a.state === 'PENDING';
  const texts = group(a.action);
  const reaches = useApprovalReaches();
  const notice = t(a.action === ACTION_SETTING_CHANGE ? settingNoticeKey(reaches) : noticeKey(reaches));
  const reverse = a.action === ACTION_REVERSE;
  // Several cards have the same buttons: the name carries what they decide, starting with the visible word.
  const name = (kind: Decision['kind']) => (label ? label(kind) : t('approvals.decideLabel', { verb: t(`approvals.${kind}`), title }));
  return (
    <li aria-labelledby={`${id}-title`} className="bg-surface-container-low border-outline-variant flex flex-col gap-3 rounded-medium border p-4">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <h3 id={`${id}-title`} className="text-title-medium break-words">
          {title}
        </h3>
        <span className="text-label-large inline-flex items-center gap-1">
          <Icon aria-hidden="true" className={pending ? 'text-tertiary size-5' : a.state === 'CONFIRMED' ? 'text-primary size-5' : 'text-on-surface-variant size-5'} />
          <span className="sr-only">{t('approvals.state')}: </span>
          <span>{t(`approvals.stateName.${a.state}`, { defaultValue: a.state })}</span>
        </span>
      </div>
      {a.mine && (
        <Badge variant="secondary">
          <UserRound aria-hidden="true" />
          {t('approvals.mine')}
        </Badge>
      )}
      <Facts approval={a} entry={e} entryState={entryState} accounts={accounts} today={today} />
      {pending &&
        (a.mine ? (
          <>
            <p className="text-body-medium text-on-surface-variant">{t(`${texts}.mineText`, { notice })}</p>
            <Button variant="outline" className="self-start" aria-label={name('withdraw')} aria-describedby={`${id}-title`} onClick={(ev) => onDecide('withdraw', a, e, ev.currentTarget)}>
              {t('approvals.withdraw')}
            </Button>
          </>
        ) : mayDecide ? (
          <div className="flex flex-wrap gap-2">
            {/* Confirmed is only what the card shows: a reversal not before its entry is there. */}
            <Button variant={confirmTone(a.action)} aria-label={name('confirm')} aria-describedby={`${id}-title`} disabled={reverse && !e} onClick={(ev) => onDecide('confirm', a, e, ev.currentTarget)}>
              {t('approvals.confirm')}
            </Button>
            <Button variant="outline" aria-label={name('decline')} aria-describedby={`${id}-title`} onClick={(ev) => onDecide('decline', a, e, ev.currentTarget)}>
              {t('approvals.decline')}
            </Button>
          </div>
        ) : (
          <p className="text-body-medium text-on-surface-variant">{t(`${texts}.othersDecide`)}</p>
        ))}
      <HelpLink href={`${HELP}#${pending ? 'entscheiden' : 'zustaende'}`} label={t('approvals.help')} className="-ms-3 self-start" />
    </li>
  );
}

/** What an approval changes, by action, and its times. */
function Facts({
  approval: a,
  entry: e,
  entryState = 'ok',
  accounts,
  today,
  number = false,
}: {
  approval: Approval;
  entry: Entry | undefined;
  entryState?: 'loading' | 'failed' | 'ok';
  accounts: readonly Account[];
  today: string;
  /** The dialog: names the document number and counter entry of a reversal, and every statement and correction of a closing. */
  number?: boolean;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const left = a.state === 'PENDING' ? daysLeft(today, a.expires_at) : null;
  const expires = formatTime(a.expires_at, lang);
  const reverse = a.action === ACTION_REVERSE ? (a.payload as ReversePayload) : null;
  const closing = a.action === ACTION_CLOSE_YEAR ? (a.payload as CloseYearPayload) : null;
  const opening = a.action === ACTION_OPEN_CASH_BOX ? (a.payload as OpenCashBoxPayload) : null;
  const closingBox = a.action === ACTION_CLOSE_CASH_BOX ? (a.payload as CloseCashBoxPayload) : null;
  const change = a.action === ACTION_ACCOUNT_CHANGE ? (a.payload as AccountChangePayload) : null;
  const count = a.action === ACTION_COUNT_DIFFERENCE ? (a.payload as CountDifferencePayload) : null;
  const setting = a.action === ACTION_SETTING_CHANGE ? (a.payload as SettingChangePayload) : null;
  const known = reverse || closing || opening || closingBox || change || count || setting || a.action === ACTION_FOUR_EYES_OFF;
  const bank = closing?.bank ?? [];
  const corrections = closing?.corrections ?? [];
  return (
    <div className="text-body-medium flex flex-col gap-1">
      {reverse && !e && <p className="text-on-surface-variant">{t(entryState === 'failed' ? 'approvals.entryFailed' : 'approvals.entryLoading')}</p>}
      {a.action === ACTION_FOUR_EYES_OFF && <p>{t('approvals.fourEyesOff.what')}</p>}
      {closing && !number && <p>{t('approvals.closeYear.what', { year: closing.year })}</p>}
      {opening && <p>{t('approvals.openCashBox.what')}</p>}
      {closingBox && <p>{t('approvals.closeCashBox.what')}</p>}
      {change && <p>{t(`accountChange.card.what.${changeKey(change)}`, { defaultValue: '' })}</p>}
      {/* The dialog says the same in its text. */}
      {count && !number && <p>{t('countApproval.card.what')}</p>}
      {setting && !number && <p>{t('settingChange.card.what')}</p>}
      {!known && <p className="text-on-surface-variant">{t('approvals.unknown.text')}</p>}
      <dl className="flex flex-col gap-1">
        {reverse && e && (
          <>
            {number && <Row label={t('approvals.number')} value={e.doc_no} />}
            <Row label={t('approvals.account')} value={accountName(t, accounts, e.account_id)} />
            <Row label={t('approvals.amount')} value={formatCents(adds(e.kind) ? e.amount_cents : -e.amount_cents, lang)} />
            {number && <Row label={t('approvals.counter')} value={formatCents(adds(e.kind) ? -e.amount_cents : e.amount_cents, lang)} />}
            <Row label={t('approvals.bookedOn')} value={formatDay(e.booked_on, lang)} />
            <Block label={t('approvals.text')} value={e.text} />
          </>
        )}
        {reverse && (
          <>
            <Row label={t('approvals.day')} value={formatDay(reverse.booked_on, lang)} />
            <Block label={t('approvals.reason')} value={reverse.reason} />
          </>
        )}
        {closing && (
          <>
            <Row label={t('approvals.closeYear.year')} value={String(closing.year)} />
            {number ? (
              <>
                {bank.map((b) => (
                  <Row key={b.account_id} label={t('approvals.closeYear.statement', { account: accountName(t, accounts, b.account_id) })} value={formatCents(b.statement_cents, lang)} />
                ))}
                {corrections.map((c) => (
                  <Block key={c.account_id} label={t('approvals.closeYear.correction', { account: accountName(t, accounts, c.account_id) })} value={c.reason} />
                ))}
              </>
            ) : (
              <>
                <Row label={t('approvals.closeYear.statements')} value={String(bank.length)} />
                <Row label={t('approvals.closeYear.corrections')} value={String(corrections.length)} />
              </>
            )}
          </>
        )}
        {opening && (
          <>
            <Row label={t('approvals.openCashBox.name')} value={opening.name} wrap />
            <Row label={t('approvals.openCashBox.area')} value={t(`area.name.${opening.default_area}`, { defaultValue: opening.default_area })} />
            {opening.amount_cents > 0 && <Row label={t('approvals.openCashBox.from')} value={accountName(t, accounts, opening.from_account_id)} />}
            <Row label={t('approvals.openCashBox.amount')} value={formatCents(opening.amount_cents, lang)} />
            <Row label={t('approvals.openCashBox.day')} value={formatDay(opening.booked_on, lang)} />
          </>
        )}
        {closingBox && (
          <>
            <Row label={t('approvals.closeCashBox.target')} value={accountName(t, accounts, closingBox.to_account_id)} />
            <Row label={t('approvals.closeCashBox.day')} value={formatDay(closingBox.day, lang)} />
            <Row label={t('approvals.closeCashBox.amount')} value={formatCents(closingBox.amount_cents, lang)} />
          </>
        )}
        {change && <AccountChangeRows change={change} />}
        {count && <CountRows approval={a} count={count} pieces={number} />}
        {setting && <SettingRows setting={setting} />}
        {!known && <Row label={t('approvals.unknown.code')} value={a.action} />}
        <Row label={t('approvals.requestedAt')} value={formatTime(a.requested_at, lang)} />
        {a.state === 'PENDING' ? (
          <Row
            label={t('approvals.expiresAt')}
            value={left === null ? expires : left === 0 ? t('approvals.expiresToday', { at: expires }) : t('approvals.expiresIn', { at: expires, count: left })}
            wrap
          />
        ) : (
          a.decided_at && <Row label={t('approvals.decidedAt')} value={formatTime(a.decided_at, lang)} />
        )}
      </dl>
      {e?.transfer_pair_id && <p className="text-on-surface-variant">{t('approvals.pair')}</p>}
      {change?.field === 'ACTIVE' && change.after === false && !!change.balance_cents && accounts.find((x) => x.id === change.account_id)?.kind === 'CASH' && (
        <p className="text-on-surface-variant">{t('accountChange.card.cashAdvice')}</p>
      )}
    </div>
  );
}

/** The roles of a sub cash box as the request named them; a role the core did not know by its ID. */
function roleList(t: TFunction, roles: unknown): string {
  const list = Array.isArray(roles) ? (roles as RoleName[]) : [];
  if (list.length === 0) return t('accountChange.card.none');
  return list.map((r) => r.name || t('accounts.roleGone', { id: r.role_id })).join(', ');
}

/** What a change of an account changes: "vorher → nachher" of its field, the details of a new account. */
function AccountChangeRows({ change: p }: { change: AccountChangePayload }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const arrow = (before: string, after: string) => t('accountChange.card.change', { before, after });
  const money = (v: unknown) => (typeof v === 'number' ? formatCents(v, lang) : t('accountChange.card.noOpening'));
  const mode = (v: unknown) => (typeof v === 'string' ? t(`accounts.cashMode.${v}`, { defaultValue: v }) : '–');
  if (p.field === 'CREATE') {
    const n = (p.after ?? {}) as Partial<{ name: string; kind: string; cash_mode: string | null; default_area: string | null; iban_last4: string | null }>;
    return (
      <>
        <Row label={t('accountChange.card.name')} value={arrow(t('accountChange.card.new'), n.name ?? '')} wrap />
        <Row label={t('accountChange.card.kind')} value={t(`accounts.kind.${n.kind}`, { defaultValue: n.kind ?? '' })} />
        {n.cash_mode && <Row label={t('accountChange.card.cashMode')} value={mode(n.cash_mode)} />}
        <Row label={t('accountChange.card.area')} value={n.default_area ? t(`area.name.${n.default_area}`, { defaultValue: n.default_area }) : t('accounts.noArea')} />
        {n.iban_last4 && <Row label={t('accountChange.card.iban')} value={n.iban_last4} />}
      </>
    );
  }
  if (p.field === 'ACTIVE') {
    const yesNo = (v: unknown) => t(v === true ? 'accountChange.card.yes' : 'accountChange.card.no');
    return (
      <>
        <Row label={t('accountChange.card.active')} value={arrow(yesNo(p.before), yesNo(p.after))} />
        <Row label={t('accountChange.card.balance')} value={money(p.balance_cents)} />
      </>
    );
  }
  if (p.field === 'CASH_MODE') return <Row label={t('accountChange.card.cashMode')} value={arrow(mode(p.before), mode(p.after))} wrap />;
  if (p.field === 'SUB_CASH') return <Block label={t('accountChange.card.roles')} value={arrow(roleList(t, p.before), roleList(t, p.after))} />;
  if (p.field === 'OPENING') return <Row label={t('accountChange.card.opening')} value={arrow(money(p.before), money(p.after))} wrap />;
  return null;
}

/** A change of a setting: "vorher → nachher" of the role for notifications, role IDs only, null as the default role. */
function SettingRows({ setting: p }: { setting: SettingChangePayload }) {
  const { t } = useTranslation();
  const role = (r: string | null) => r ?? t('settingChange.card.default', { role: DEFAULT_ROLE });
  // Its own line: "vorstand (Standard) → kasse" does not break beside the long label at 360 px.
  return <Block label={t('settingChange.card.role')} value={t('settingChange.card.change', { before: role(p.before), after: role(p.after) })} />;
}

/** The denominations as on the coin or note: "500 €", "0,50 €". */
function denominationText(cents: number, lang: string): string {
  return new Intl.NumberFormat(lang, { style: 'currency', currency: 'EUR', minimumFractionDigits: cents % 100 === 0 ? 0 : 2 }).format(cents / 100);
}

/**
 * What a count with a difference books: day, counted, the cash book,
 * the difference by its word, reason, area and category of each line;
 * with pieces (the dialog) also every denomination counted, to compare
 * with the money on the table.
 */
function CountRows({ approval: a, count: p, pieces }: { approval: Approval; count: CountDifferencePayload; pieces: boolean }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const money = (cents: number) => formatCents(cents, lang);
  const diff = p.diff_cents > 0 ? t('count.surplus', { amount: `+${money(p.diff_cents)}` }) : t('count.shortfall', { amount: formatSigned(p.diff_cents, lang) });
  const category = (id: string) => {
    const n = a.categories?.[id];
    if (!n) return t('countApproval.card.categoryGone');
    return lang.startsWith('en') && n.en ? n.en : n.de;
  };
  const counted = Object.entries(p.denominations ?? {})
    .map(([d, n]) => [Number(d), n] as const)
    .filter(([, n]) => n > 0)
    .sort(([x], [y]) => y - x);
  return (
    <>
      <Row label={t('countApproval.card.day')} value={formatDay(p.counted_on, lang)} />
      <Row label={t('count.counted')} value={money(p.counted_cents)} />
      <Row label={t('count.book')} value={money(p.book_cents)} />
      <Row label={t('count.diff')} value={diff} wrap />
      {pieces && (
        <div className="flex flex-col gap-0.5">
          <dt className="text-on-surface-variant">{t('countApproval.card.pieces')}</dt>
          <dd>
            {counted.length === 0 ? (
              t('countApproval.card.noPieces')
            ) : (
              <ul className="flex flex-col">
                {counted.map(([d, n]) => (
                  <li key={d} className="flex justify-between gap-x-3 tabular-nums">
                    <span>{t('countApproval.card.piece', { count: n, denomination: denominationText(d, lang) })}</span>
                    <span>{money(d * n)}</span>
                  </li>
                ))}
              </ul>
            )}
          </dd>
        </div>
      )}
      <Block label={t('count.reason')} value={p.reason} />
      {(p.lines ?? []).map((l, i) => (
        <Row
          key={i}
          label={t('countApproval.card.line', { area: t(`area.name.${l.area}`, { defaultValue: l.area }) })}
          value={category(l.category_id)}
        />
      ))}
    </>
  );
}

/** A fact in one line; with wrap a long value breaks within its column beside the label instead of below it. */
function Row({ label, value, wrap = false }: { label: string; value: string; wrap?: boolean }) {
  return (
    <div className={wrap ? 'flex justify-between gap-x-3' : 'flex flex-wrap justify-between gap-x-3'}>
      <dt className={wrap ? 'text-on-surface-variant shrink-0' : 'text-on-surface-variant'}>{label}</dt>
      <dd className={wrap ? 'ms-auto min-w-0 text-end tabular-nums' : 'ms-auto text-end tabular-nums'}>{value}</dd>
    </div>
  );
}

function Block({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex flex-col gap-0.5">
      <dt className="text-on-surface-variant">{label}</dt>
      <dd className="break-words">{value}</dd>
    </div>
  );
}
