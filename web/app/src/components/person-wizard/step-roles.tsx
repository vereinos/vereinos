import { useId, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { SelectField } from '@/components/member-departments';
import { RightSentenceList } from '@/components/right-sentence-list';
import { textLinkClass } from '@/components/text-link';
import { wrapButtonClass } from '@/components/wrap-button';
import { pathText, type TreeNode } from '@/lib/departments';
import type { CardReason, RoleCard, RoleChoice } from '@/lib/person-wizard';
import type { makeRightSentences } from '@/lib/right-sentences';
import { MAX_INVITE_ROLES } from '@/lib/accounts';
import { cardClass, choiceInputClass, noteClass } from './card';

/** The i18n key of why a card cannot be chosen. */
export function cardReasonKey(reason: CardReason): string {
  switch (reason) {
    case 'onlyAdmin':
    case 'missingRights':
      return `roles.reason.${reason}`;
    case 'noDepartments':
      return 'personWizard.roles.noDepartments';
    default:
      return `roles.templates.${reason}`;
  }
}

/** The name of a card: the club's role, or the name of the template. */
export function useCardName(): (card: RoleCard) => string {
  const { t } = useTranslation();
  return (card) => card.roleName || t(`roles.templates.${card.id}.name`);
}

/**
 * Step 3 "Welche Funktion?": "No special role" first and chosen until
 * another card is, then the templates and the club's roles. Several may
 * be chosen; a role meant for one department asks which. On a phone the
 * step only says that roles wait for a computer.
 */
export function StepRoles({
  cards,
  chosen,
  tree,
  defaultDepartment,
  sentences,
  phone,
  fixed,
  via,
  loadFailed = false,
  onRetry,
  onChange,
  onCopy,
}: {
  cards: RoleCard[];
  chosen: RoleChoice[];
  tree: TreeNode[];
  /** The department of step 2, the first answer to "Für welche Abteilung?". */
  defaultDepartment: string;
  sentences: ReturnType<typeof makeRightSentences> | null;
  /** On a phone: the line of the desktop-only notice instead of the cards. */
  phone: ReactNode | null;
  /** Changing a person: chosen cards that stay as they are, with the reason (last administration, not yours to take). */
  fixed?: ReadonlyMap<string, string>;
  /** Changing a person: cards held through a group, with "über Gruppe X"; checked and not to be unchecked. */
  via?: ReadonlyMap<string, string>;
  /** The roles or the templates could not be loaded: some cards may be missing. */
  loadFailed?: boolean;
  /** Loads the roles and the templates again. */
  onRetry?: () => void;
  onChange: (roles: RoleChoice[]) => void;
  /** Opens "Wie bei einer anderen Person einrichten"; without it there is no such link. */
  onCopy?: () => void;
}) {
  const { t } = useTranslation();
  const id = useId();
  const name = useCardName();

  if (phone) {
    return (
      <div className="flex flex-col gap-3" data-roles-phone="">
        <p role="note" className={noteClass}>
          {t('personWizard.roles.phone')}
        </p>
        {phone}
      </div>
    );
  }

  const full = chosen.length >= MAX_INVITE_ROLES;
  const toggle = (card: RoleCard, on: boolean) => {
    const rest = chosen.filter((c) => c.role !== card.id);
    if (!on) return onChange(rest);
    const department = card.scoped ? defaultDepartment || tree[0]?.department.id || '' : undefined;
    onChange([...rest, department ? { role: card.id, department } : { role: card.id }]);
  };
  const setDepartment = (card: RoleCard, department: string) =>
    onChange(chosen.map((c) => (c.role === card.id ? { role: c.role, department } : c)));

  return (
    <fieldset className="flex flex-col gap-3" data-wizard-roles="">
      <legend className="sr-only">{t('personWizard.roles.title')}</legend>
      {loadFailed && (
        <div role="note" className={`flex flex-col items-start gap-2 ${noteClass}`} data-roles-load-failed="">
          <p>{t('personWizard.roles.loadFailed')}</p>
          {onRetry && (
            <Button type="button" variant="outline" className={wrapButtonClass} onClick={onRetry}>
              {t('members.list.retry')}
            </Button>
          )}
        </div>
      )}
      {onCopy && (
        <button type="button" onClick={onCopy} className={cn(textLinkClass, 'self-start text-start text-label-large')} data-copy-open="">
          {t('personCopy.open')}
        </button>
      )}
      {/* A radio, not a checkbox: choosing it clears the others, and it is left by choosing a role. */}
      <label className={cardClass(chosen.length === 0, false)} data-role-card="">
        <input type="radio" name="roles-none" checked={chosen.length === 0} onChange={() => onChange([])} className={choiceInputClass} />
        <span className="flex min-w-0 flex-col gap-1">
          <span className="text-title-medium">{t('personWizard.roles.none')}</span>
          <span className="text-body-medium">{t('personWizard.roles.noneText')}</span>
        </span>
      </label>
      {cards.map((card) => {
        const choice = chosen.find((c) => c.role === card.id);
        const fixedText = fixed?.get(card.id);
        const viaText = via?.get(card.id);
        const viaOnly = !!viaText && !choice;
        const blocked = card.reason !== null || (full && !choice) || !!fixedText || viaOnly;
        const reasonId = `${id}-${card.id}-reason`;
        const viaId = `${id}-${card.id}-via`;
        const hasReason = !!fixedText || card.reason !== null || (full && !choice);
        const describedBy = [viaText ? viaId : '', hasReason ? reasonId : ''].filter(Boolean).join(' ') || undefined;
        const cardName = name(card);
        return (
          <div key={card.id} className="flex flex-col gap-2">
            <label className={cardClass(!!choice, blocked)} data-role-card={card.id}>
              <input
                type="checkbox"
                checked={!!choice || viaOnly}
                disabled={(blocked && !choice) || !!fixedText}
                aria-describedby={describedBy}
                onChange={(e) => toggle(card, e.target.checked)}
                className={choiceInputClass}
              />
              <span className="flex min-w-0 flex-col gap-1">
                <span className={cn('text-title-medium wrap-anywhere', blocked && !choice && !viaOnly && 'opacity-38')}>{cardName}</span>
                {card.template && <span className="text-body-medium">{t(`roles.templates.${card.id}.for`)}</span>}
                {card.admin ? (
                  <span className="text-body-medium">{t('personWizard.roles.adminCan')}</span>
                ) : (
                  sentences &&
                  card.rights.length > 0 && (
                    <span className="flex flex-col gap-1">
                      <span className="text-label-large text-on-surface-variant">{t('roles.functions.can')}</span>
                      <RightSentenceList groups={sentences.groupedSentences(card.rights)} />
                    </span>
                  )
                )}
                {viaText && (
                  <span id={viaId} className="text-body-medium wrap-anywhere" data-role-via="">
                    {viaOnly ? t('personChange.roles.viaOnly', { via: viaText }) : viaText}
                  </span>
                )}
                {fixedText && (
                  <span id={reasonId} className="text-body-small text-on-surface-variant" data-role-fixed="">
                    {fixedText}
                  </span>
                )}
                {!fixedText && card.reason !== null && (
                  <span id={reasonId} className="text-body-small text-on-surface-variant" data-role-reason={card.reason}>
                    {t(cardReasonKey(card.reason))}
                  </span>
                )}
                {!fixedText && card.reason === null && full && !choice && (
                  <span id={reasonId} className="text-body-small text-on-surface-variant">
                    {t('personWizard.roles.full', { count: MAX_INVITE_ROLES })}
                  </span>
                )}
              </span>
            </label>
            {choice && card.scoped && !fixedText && (
              <div className="pl-4" data-role-department={card.id}>
                <SelectField
                  label={t('personWizard.roles.department', { role: cardName })}
                  name={`department-${card.id}`}
                  value={choice.department ?? ''}
                  required
                  onChange={(d) => setDepartment(card, d)}
                >
                  {tree.map((n) => (
                    <option key={n.department.id} value={n.department.id}>
                      {pathText(n.path)}
                    </option>
                  ))}
                </SelectField>
              </div>
            )}
          </div>
        );
      })}
    </fieldset>
  );
}
