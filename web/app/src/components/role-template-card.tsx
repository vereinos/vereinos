import { useId } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Plus, PlusCircle } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { BlockedHint } from '@/components/hint';
import { RightSentenceList } from '@/components/right-sentence-list';
import { textLinkClass } from '@/components/text-link';
import { wrapButtonClass } from '@/components/wrap-button';
import { MODULES_PATH } from '@/lib/modules';
import type { makeRightSentences } from '@/lib/right-sentences';
import { moneyKind, type RoleTemplate } from '@/lib/role-templates';
import { roleEditPath } from '@/lib/roles';
import { Description } from './description';

const linkClass = cn(textLinkClass, 'self-start');

/**
 * One ready-made role: name, for whom and what it can do; with
 * core.roles.write (canWrite) the one button that fits its state. The core
 * decides allowed; the card only shows it.
 */
export function RoleTemplateCard({
  template: tpl,
  sentences,
  canWrite,
  busy,
  onApply,
}: {
  template: RoleTemplate;
  sentences: ReturnType<typeof makeRightSentences>;
  canWrite: boolean;
  busy: boolean;
  onApply: (tpl: RoleTemplate) => void;
}) {
  const { t } = useTranslation();
  const titleId = useId();
  const reasonId = useId();
  const name = t(`roles.templates.${tpl.id}.name`);
  // Without core.roles.write every template is out of reach; only say why
  // where it helps: no fitting module is installed.
  const reason = tpl.state === 'present' || tpl.allowed || (!canWrite && tpl.reason !== 'empty') ? '' : t(`roles.templates.${tpl.reason || 'escalation'}`);
  const blocked = !tpl.allowed || busy;
  const money = moneyKind(tpl.rights);
  const press = (label: string) => ({
    'aria-label': label,
    'aria-disabled': blocked || undefined,
    'aria-describedby': reason ? reasonId : undefined,
    className: cn('self-start', wrapButtonClass, blocked && 'opacity-38'),
    onClick: () => {
      if (!blocked) onApply(tpl);
    },
  });
  return (
    <section aria-labelledby={titleId} data-template={tpl.id} className="flex flex-col gap-3 rounded-large bg-surface-container-low p-4 medium:p-6">
      <div className="flex flex-col gap-1">
        <h3 id={titleId} className="text-title-large wrap-anywhere">
          {name}
        </h3>
        <Description className="text-body-medium text-on-surface-variant">{t(`roles.templates.${tpl.id}.for`)}</Description>
      </div>
      {tpl.scoped && <p className="text-body-medium">{t('roles.templates.scoped')}</p>}
      {tpl.rights.length > 0 && (
        <div className="flex flex-col gap-1">
          <p className="text-label-large text-on-surface-variant">{t('roles.functions.can')}</p>
          <RightSentenceList groups={sentences.groupedSentences(tpl.rights)} />
        </div>
      )}
      {money && (
        <p data-template-money={money} className="text-body-medium">
          {t(money === 'confirm' ? 'roles.templates.moneyConfirm' : 'roles.templates.moneyBook')}
        </p>
      )}
      {tpl.state === 'extend' && (
        <div data-template-extend="" className="flex flex-col gap-1 rounded-medium bg-tertiary-container p-3 text-on-tertiary-container">
          <p className="text-body-medium wrap-anywhere">{t('roles.templates.extendText', { role: tpl.roleName })}</p>
          <RightSentenceList groups={sentences.groupedSentences(tpl.missing)} />
          <p className="text-body-medium">{t('roles.templates.affects', { count: tpl.holders })}</p>
        </div>
      )}
      {tpl.state === 'present' && <p className="text-body-medium wrap-anywhere">{t('roles.templates.present', { role: tpl.roleName })}</p>}
      {canWrite && tpl.state === 'create' && (
        <BlockedHint reason={reason}>
          <Button {...press(t('roles.templates.createLabel', { name }))}>
            <Plus aria-hidden="true" />
            {t('roles.templates.create')}
          </Button>
        </BlockedHint>
      )}
      {canWrite && tpl.state === 'extend' && (
        <BlockedHint reason={reason}>
          <Button {...press(t('roles.templates.extendLabel', { name }))}>
            <PlusCircle aria-hidden="true" />
            {t('roles.templates.extend')}
          </Button>
        </BlockedHint>
      )}
      {canWrite && tpl.state === 'present' && (
        <Link to={roleEditPath(tpl.id)} aria-label={t('roles.templates.adjustLabel', { name })} className={linkClass}>
          {t('roles.functions.edit')}
        </Link>
      )}
      {reason && (
        <p id={reasonId} data-template-reason={tpl.reason} className="text-body-small text-on-surface-variant">
          {reason}
        </p>
      )}
      {canWrite && reason && tpl.reason === 'empty' && (
        <Link to={MODULES_PATH} data-template-modules="" className={linkClass}>
          {t('roles.templates.toModules')}
        </Link>
      )}
    </section>
  );
}
