import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import { Link, useLocation, useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { checkNameKey, NameKeyFields, type GroupFields } from '@/components/group-dialogs';
import { draftLine, GroupRuleEditor, lineErrors, PreviewLine, ruleOf, useRulePreview, type DraftLine } from '@/components/group-rule-editor';
import { MemberPicker, useActiveMembers } from '@/components/member-picker';
import { PageHeading } from '@/components/page-heading';
import { wrapButtonClass } from '@/components/wrap-button';
import { ApiError } from '@/lib/auth';
import { buildTree, DEPARTMENTS_WIZARD_PATH, flatten, listDepartments, pathText, type Department } from '@/lib/departments';
import {
  addGroupMember,
  createGroup,
  groupErrorField,
  GROUPS_PATH,
  handedOverGroupName,
  listGroups,
  saveGroupsWizard,
  suggestKey,
  uniqueKey,
  useGroupErrorText,
  type Group,
  type GroupKind,
} from '@/lib/groups';
import type { Member } from '@/lib/members';
import type { GroupsState } from './admin-groups';

const STEPS = 4;
const STEP_KEYS = ['kind', 'name', 'content', 'summary'] as const;
const cardClass = 'flex flex-col items-start gap-3 rounded-large bg-surface-container-low p-4';

/**
 * Assistant "Set up groups": (1) what for: by hand (e.g. coaches) or by
 * rule (e.g. youth football), (2) the name, the key behind "More",
 * (3) the members (can be skipped) or the rule with "Applies to N members
 * today", (4) summary, then create. "Later" and "Not now" on every step
 * (stored in this browser, see saveGroupsWizard). Without departments "By
 * rule" is disabled and points to their assistant. If adding members
 * stops halfway, it says what exists and adds only the rest on the next
 * try.
 */
export function GroupsWizardPage() {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const location = useLocation();
  const errorText = useGroupErrorText();
  const start = (location.state as GroupsState | null)?.start;
  const [startName] = useState(() => (start ? handedOverGroupName() : ''));
  // Without the name (it lives in memory only) the assistant asks for it again.
  const [step, setStep] = useState(start ? (startName ? 2 : 1) : 0);
  const [kind, setKind] = useState<GroupKind>(start?.kind ?? 'manual');
  const [fields, setFields] = useState<GroupFields>({ name: startName, key: startName ? suggestKey(startName) : '' });
  const [follow, setFollow] = useState(true);
  const [fieldErrors, setFieldErrors] = useState<{ name?: string; key?: string }>({});
  const [lines, setLines] = useState<DraftLine[]>(() => [draftLine()]);
  const [lineErrs, setLineErrs] = useState<Record<number, string>>({});
  const [chosen, setChosen] = useState<Member[]>([]);
  const [created, setCreated] = useState<Group | null>(null);
  const [added, setAdded] = useState<string[]>([]);
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const [departments, setDepartments] = useState<Department[] | null>(null);
  const [taken, setTaken] = useState<Set<string>>(new Set());
  const nameRef = useRef<HTMLInputElement>(null);
  const rule = ruleOf(lines);

  // A name handed over gets its key once the keys of the other groups are known.
  useEffect(() => {
    if (!follow) return;
    setFields((f) => (f.name ? { ...f, key: uniqueKey(suggestKey(f.name), taken) } : f));
  }, [taken, follow]);
  const preview = useRulePreview(kind === 'rule' && step >= 2 ? rule : null);

  useEffect(() => {
    const controller = new AbortController();
    listDepartments(controller.signal).then(
      (list) => !controller.signal.aborted && setDepartments(list),
      () => !controller.signal.aborted && setDepartments([]),
    );
    listGroups(controller.signal).then(
      (list) => !controller.signal.aborted && setTaken(new Set(list.map((g) => g.key))),
      () => undefined,
    );
    return () => controller.abort();
  }, []);

  // The router state started the assistant at the rule; it is not wanted again on reload.
  const startOnce = useRef(start);
  useEffect(() => {
    if (!startOnce.current) return;
    startOnce.current = undefined;
    navigate({ pathname: location.pathname }, { replace: true, state: null });
  }, [location.pathname, navigate]);

  const noDepartments = departments !== null && departments.length === 0;
  const nodes = useMemo(() => flatten(buildTree(departments ?? [], i18n.language)), [departments, i18n.language]);
  const chosenIds = useMemo(() => new Set(chosen.map((m) => m.id)), [chosen]);
  const name = (m: Member) => t('members.list.name', { family: m.familyName, given: m.givenName });

  function goTo(next: number) {
    setMessage('');
    setStep(next);
  }

  function leave(state: 'later' | 'dismissed') {
    if (busy) return;
    saveGroupsWizard(state);
    navigate(GROUPS_PATH);
  }

  function checkStep(): boolean {
    if (step === 0 && kind === 'rule' && noDepartments) {
      setMessage(t('groups.kind.ruleBlocked'));
      return false;
    }
    if (step === 1) {
      const found = checkNameKey(fields, t);
      setFieldErrors(found);
      if (found.name || found.key) {
        setMessage(t('groupsWizard.checkFields'));
        if (found.name) nameRef.current?.focus();
        return false;
      }
    }
    if (step === 2 && kind === 'rule' && !rule) {
      setLineErrs(Object.fromEntries(lines.filter((l) => !l.departmentId).map((l) => [l.key, t('groups.rule.departmentRequired')])));
      setMessage(t('groupsWizard.checkFields'));
      return false;
    }
    return true;
  }

  /** Creates the group unless it exists, then adds the members not added yet; stops at the first failure. */
  async function create() {
    if (busy) return;
    setBusy(true);
    setMessage('');
    let group = created;
    if (!group) {
      try {
        group = await createGroup({ name: fields.name.trim(), key: fields.key.trim(), kind, rule: kind === 'rule' && rule ? rule : undefined });
        setCreated(group);
      } catch (err) {
        setBusy(false);
        const text = errorText(err);
        if (!text) return;
        const field = groupErrorField(err);
        if (field) {
          // Name or key taken: back to the step where they are entered.
          setFieldErrors({ [field]: text });
          setStep(1);
        } else if (kind === 'rule' && err instanceof ApiError && Object.keys(err.fields).some((f) => f.startsWith('rule'))) {
          const { byLine, general } = lineErrors(err.fields, lines, text);
          setLineErrs(byLine);
          setStep(2);
          setMessage(general || t('groupsWizard.checkFields'));
          return;
        }
        setMessage(t('groupsWizard.failed', { reason: text }));
        return;
      }
    }
    const done = [...added];
    for (const m of chosen) {
      if (done.includes(m.id)) continue;
      try {
        await addGroupMember(group.id, m.id);
        done.push(m.id);
      } catch (err) {
        setAdded(done);
        setBusy(false);
        const text = errorText(err);
        if (!text) return;
        const names = chosen.filter((c) => done.includes(c.id)).map(name);
        setMessage(
          names.length > 0
            ? t('groupsWizard.partly', { group: group.name, done: names.join(', '), name: name(m), reason: text })
            : t('groupsWizard.partlyNone', { group: group.name, name: name(m), reason: text }),
        );
        return;
      }
    }
    saveGroupsWizard('open');
    const state: GroupsState = { notice: 'wizardDone', id: group.id };
    navigate(`${GROUPS_PATH}/${group.id}`, { state });
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    if (busy || !checkStep()) return;
    if (step < STEPS - 1) goTo(step + 1);
    else void create();
  }

  const key = STEP_KEYS[step]!;
  const ruleText = (rule ?? []).map((l) => {
    const node = nodes.find((n) => n.department.id === l.departmentId);
    const dept = node ? pathText(node.path) : '';
    const fee = node?.department.feeTypes.find((f) => f.id === l.feeTypeId)?.name;
    return l.subtree
      ? t('groups.rule.textSubtree', { department: dept })
      : fee
        ? t('groups.rule.textFee', { department: dept, fee })
        : t('groups.rule.text', { department: dept });
  });

  return (
    <form noValidate onSubmit={submit} className="flex max-w-2xl flex-col gap-6">
      <header className="flex flex-col gap-2">
        <p aria-live="polite" aria-atomic="true" className="text-label-large text-on-surface-variant">
          {t('groupsWizard.progress', { step: step + 1, total: STEPS })}
        </p>
        {/* A new heading per step takes the focus, so screen readers announce the step. */}
        <PageHeading key={key}>{t(`groupsWizard.${key}.title${key === 'content' ? `.${kind}` : ''}`)}</PageHeading>
        <p className="text-body-large text-on-surface-variant">{t(`groupsWizard.${key}.intro${key === 'content' ? `.${kind}` : ''}`)}</p>
      </header>

      {step === 0 && (
        <fieldset className="flex flex-col gap-3">
          <legend className="sr-only">{t('groups.dialog.kind')}</legend>
          {(['manual', 'rule'] as const).map((k) => {
            const blocked = k === 'rule' && noDepartments;
            return (
              <label
                key={k}
                className={cn(
                  'flex items-start gap-3 rounded-large border p-4 has-focus-visible:outline-3 has-focus-visible:outline-solid has-focus-visible:outline-offset-2 has-focus-visible:outline-ring',
                  kind === k ? 'border-primary bg-secondary-container text-on-secondary-container' : 'border-outline-variant bg-surface-container-low',
                  blocked ? 'cursor-default' : 'cursor-pointer hover:bg-on-surface/8',
                )}
                data-kind-card={k}
              >
                <input
                  type="radio"
                  name="kind"
                  value={k}
                  checked={kind === k}
                  disabled={blocked}
                  aria-describedby={`kind-${k}-text`}
                  onChange={() => setKind(k)}
                  className="mt-1 size-5 shrink-0 accent-primary"
                />
                <span className="flex min-w-0 flex-col gap-1">
                  <span className={cn('text-title-medium', blocked && 'opacity-38')}>{t(`groups.kind.${k}Long`)}</span>
                  <span id={`kind-${k}-text`} className="text-body-medium">
                    {blocked ? t('groups.kind.ruleBlocked') : t(`groupsWizard.kind.example.${k}`)}
                  </span>
                </span>
              </label>
            );
          })}
          {noDepartments && (
            <Button asChild variant="outline" className={`self-start ${wrapButtonClass}`}>
              <Link to={DEPARTMENTS_WIZARD_PATH}>{t('groupsWizard.kind.toDepartments')}</Link>
            </Button>
          )}
        </fieldset>
      )}

      {step === 1 && (
        <NameKeyFields
          value={fields}
          onChange={(v) => {
            if (v.key !== fields.key && v.name === fields.name) setFollow(false);
            setFields(v);
            setFieldErrors({});
          }}
          taken={taken}
          errors={fieldErrors}
          nameRef={nameRef}
          followName={follow && !created}
        />
      )}

      {step === 2 && kind === 'manual' && (
        <div className="flex flex-col gap-3">
          <WizardMemberPicker
            selected={chosenIds}
            onToggle={(m, on) => setChosen((list) => (on ? [...list, m] : list.filter((c) => c.id !== m.id)))}
          />
          <p aria-live="polite" className="text-body-medium text-on-surface-variant">
            {t('groupsWizard.content.chosen', { count: chosen.length })}
          </p>
        </div>
      )}

      {step === 2 && kind === 'rule' && (
        <div className="flex flex-col gap-4">
          {departments === null ? (
            <p role="status" className="text-body-medium">
              {t('departments.loading')}
            </p>
          ) : (
            <GroupRuleEditor
              departments={departments}
              lines={lines}
              onChange={(l) => {
                setLines(l);
                setLineErrs({});
                setMessage('');
              }}
              errors={lineErrs}
            />
          )}
          <PreviewLine preview={preview} />
        </div>
      )}

      {step === 3 && (
        <section aria-labelledby="groups-wizard-summary" className={cardClass}>
          <h2 id="groups-wizard-summary" className="text-title-medium">
            {t('groupsWizard.summary.listTitle')}
          </h2>
          <dl className="flex flex-col gap-2 text-body-large">
            <div>
              <dt className="text-body-medium text-on-surface-variant">{t('groups.dialog.name')}</dt>
              <dd className="wrap-anywhere">{fields.name.trim()}</dd>
            </div>
            <div>
              <dt className="text-body-medium text-on-surface-variant">{t('groups.dialog.kind')}</dt>
              <dd>{t(`groups.kind.${kind}Long`)}</dd>
            </div>
            <div>
              <dt className="text-body-medium text-on-surface-variant">{t(kind === 'rule' ? 'groups.rule.title' : 'groupsWizard.summary.members')}</dt>
              <dd>
                {kind === 'rule' ? (
                  <ul className="flex list-disc flex-col gap-1 ps-6">
                    {ruleText.map((line, i) => (
                      <li key={i} className="wrap-anywhere">
                        {line}
                      </li>
                    ))}
                  </ul>
                ) : chosen.length === 0 ? (
                  t('groupsWizard.summary.noMembers')
                ) : (
                  <span className="wrap-anywhere">{chosen.map(name).join(', ')}</span>
                )}
              </dd>
            </div>
          </dl>
          {kind === 'rule' && <PreviewLine preview={preview} />}
          {created && <p className="text-body-medium">{t('groupsWizard.summary.exists')}</p>}
        </section>
      )}

      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:sr-only">
        {message}
      </div>
      <p aria-live="polite" className="text-body-medium text-on-surface-variant empty:hidden">
        {busy && step === 3 ? t('groupsWizard.saving') : ''}
      </p>

      <div className="flex flex-col gap-3">
        <div className="flex max-w-full flex-wrap gap-2">
          {step > 0 && !created && (
            <Button type="button" variant="outline" className={wrapButtonClass} onClick={() => goTo(step - 1)}>
              {t('groupsWizard.back')}
            </Button>
          )}
          <Button type="submit" className={wrapButtonClass} aria-disabled={busy || undefined}>
            {step === STEPS - 1 ? t('groupsWizard.create') : t('groupsWizard.next')}
          </Button>
          {step === 2 && kind === 'manual' && (
            <Button
              type="button"
              variant="outline"
              className={wrapButtonClass}
              onClick={() => {
                setChosen((list) => list.filter((m) => added.includes(m.id)));
                goTo(3);
              }}
            >
              {t('groupsWizard.content.skip')}
            </Button>
          )}
        </div>
        <div className="flex max-w-full flex-wrap gap-2">
          <Button type="button" variant="ghost" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => leave('later')}>
            {t('groups.later')}
          </Button>
          <Button type="button" variant="ghost" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => leave('dismissed')}>
            {t('groups.notNow')}
          </Button>
        </div>
        <p className="text-body-small text-on-surface-variant">{t('groupsWizard.skipHint')}</p>
      </div>
    </form>
  );
}

/** The member search of the assistant; it loads the members only on this step. */
function WizardMemberPicker({ selected, onToggle }: { selected: ReadonlySet<string>; onToggle: (m: Member, on: boolean) => void }) {
  const { members, retry } = useActiveMembers();
  return <MemberPicker members={members} onRetry={retry} selected={selected} onToggle={onToggle} />;
}
