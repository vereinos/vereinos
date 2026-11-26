import { ArrowLeft, Plus } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useSearchParams } from 'react-router';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { useCategories, useCostCenters, useDepartments, useSettings } from '@/api/hooks';
import { StatusBanners } from '@/components/banners';
import { CategoryDialog } from '@/components/category-dialog';
import { Check } from '@/components/check';
import { CostCenterDialog } from '@/components/cost-center-dialog';
import { Message } from '@/components/message';
import { HelpLink, PageHeader } from '@/components/page';
import { Empty, ErrorView, Loading } from '@/components/states';
import { TemplatePicker } from '@/components/template-picker';
import { categoryName } from '@/lib/names';
import { useReturnFocus } from '@/lib/return-focus';
import { type Category, type CostCenter, DIRECTIONS } from '@/types';

type Open = { kind: 'category'; category?: Category } | { kind: 'costCenter'; costCenter?: CostCenter } | null;

/**
 * Kategorien und Kostenstellen (/categories, finanzen.einrichten): the
 * template, the categories by direction (deactivated ones on request)
 * and the cost centres; creating and changing in dialogs. Coming from
 * the setup wizard (?from=setup) a link leads back to its step 3.
 */
export function CategoriesPage() {
  const { t } = useTranslation();
  const settings = useSettings();
  const [params] = useSearchParams();
  const [open, setOpen] = useState<Open>(null);
  const [message, setMessage] = useState<string | null>(null);
  const focus = useReturnFocus();
  const show = (o: Exclude<Open, null>, from: HTMLElement) => {
    focus.remember(from);
    setMessage(null);
    setOpen(o);
  };
  const close = () => {
    setOpen(null);
    focus.restore();
  };
  const done = (m: string) => {
    setOpen(null);
    setMessage(m);
    focus.restore();
  };
  return (
    <>
      <PageHeader
        title={t('categories.title')}
        help="/hilfe/finanzen-einrichten#kategorien"
        actions={
          params.get('from') === 'setup' && (
            <Button asChild variant="outline">
              <Link to="/setup?step=3">
                <ArrowLeft aria-hidden="true" />
                {t('categories.backToWizard')}
              </Link>
            </Button>
          )
        }
      />
      <StatusBanners />
      <Message text={message} />
      {settings.isPending ? (
        <Loading />
      ) : settings.isError ? (
        <ErrorView error={settings.error} retry={() => void settings.refetch()} />
      ) : (
        <TemplatePicker current={settings.data.template} onDone={setMessage} />
      )}
      <Categories onOpen={(category, from) => show({ kind: 'category', category }, from)} />
      <CostCenters onOpen={(costCenter, from) => show({ kind: 'costCenter', costCenter }, from)} />
      {open?.kind === 'category' && <CategoryDialog category={open.category} onClose={close} onDone={done} />}
      {open?.kind === 'costCenter' && <CostCenterDialog costCenter={open.costCenter} onClose={close} onDone={done} />}
    </>
  );
}

function Categories({ onOpen }: { onOpen: (c: Category | undefined, from: HTMLElement) => void }) {
  const { t, i18n } = useTranslation();
  const categories = useCategories();
  const [all, setAll] = useState(false);
  const shown = (categories.data ?? []).filter((c) => all || c.active);
  const inactive = (categories.data ?? []).filter((c) => !c.active).length;
  return (
    <section aria-labelledby="categories-title" className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="categories-title" className="text-title-large">
          {t('categories.list.title')}
        </h2>
        <Button onClick={(e) => onOpen(undefined, e.currentTarget)}>
          <Plus aria-hidden="true" />
          {t('categories.create')}
        </Button>
      </div>
      <Check label={t('categories.list.showInactive', { count: inactive })} checked={all} onChange={setAll} />
      {categories.isPending ? (
        <Loading />
      ) : categories.isError ? (
        <ErrorView error={categories.error} retry={() => void categories.refetch()} />
      ) : shown.length === 0 ? (
        <Empty title={t('categories.list.empty')} text={t('categories.list.emptyText')} />
      ) : (
        DIRECTIONS.map((d) => {
          const group = shown.filter((c) => c.direction === d);
          if (group.length === 0) return null;
          return (
            <section key={d} aria-labelledby={`categories-${d}`} className="flex flex-col gap-2">
              <h3 id={`categories-${d}`} className="text-title-medium">
                {t(`categories.list.direction.${d}`)}
              </h3>
              <ul className="flex flex-col gap-2">
                {group.map((c) => {
                  const name = categoryName(c, i18n.language);
                  return (
                    <li key={c.id} className="bg-surface-container-low border-outline-variant flex flex-wrap items-center justify-between gap-2 rounded-medium border px-4 py-3">
                      <div className="flex min-w-0 flex-col gap-1">
                        <span className="text-body-large break-words">{name}</span>
                        <span className="text-body-small text-on-surface-variant flex flex-wrap items-center gap-x-2 gap-y-1">
                          <span>{t(`area.name.${c.default_area}`)}</span>
                          {c.taxable_turnover && <Badge variant="tertiary">{t('categories.mark.taxable')}</Badge>}
                          {c.sport_event && <Badge variant="tertiary">{t('categories.mark.sport')}</Badge>}
                          {c.chart_account && <span>{t('categories.mark.chart', { chart: c.chart_account })}</span>}
                          {!c.active && <Badge variant="outline">{t('categories.mark.inactive')}</Badge>}
                        </span>
                      </div>
                      <Button variant="outline" aria-label={t('categories.editLabel', { name })} onClick={(e) => onOpen(c, e.currentTarget)}>
                        {t('action.edit')}
                      </Button>
                    </li>
                  );
                })}
              </ul>
            </section>
          );
        })
      )}
    </section>
  );
}

/**
 * The cost centres with "Kostenstelle anlegen"; onOpen opens the dialog.
 * Inside the setup wizard (heading false) the part it is folded into
 * names them.
 */
export function CostCenters({ onOpen, heading = true }: { onOpen: (c: CostCenter | undefined, from: HTMLElement) => void; heading?: boolean }) {
  const { t } = useTranslation();
  const costCenters = useCostCenters();
  const departments = useDepartments(true);
  const names = new Map((departments.data ?? []).map((d) => [d.id, d.name]));
  return (
    <section aria-labelledby={heading ? 'cost-centers-title' : undefined} className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        {heading && (
          <h2 id="cost-centers-title" className="text-title-large">
            {t('costCenters.title')}
          </h2>
        )}
        <div className="flex flex-wrap items-center gap-2">
          <HelpLink href="/hilfe/finanzen-einrichten#kostenstellen" className={heading ? undefined : '-ms-3'} />
          <Button onClick={(e) => onOpen(undefined, e.currentTarget)}>
            <Plus aria-hidden="true" />
            {t('costCenters.create')}
          </Button>
        </div>
      </div>
      <p className="text-body-medium text-on-surface-variant">{t('costCenters.text')}</p>
      {departments.isError && <p className="text-body-medium">{t('costCenters.form.coreHint')}</p>}
      {costCenters.isPending ? (
        <Loading />
      ) : costCenters.isError ? (
        <ErrorView error={costCenters.error} retry={() => void costCenters.refetch()} />
      ) : costCenters.data.length === 0 ? (
        <Empty title={t('costCenters.empty')} text={t('costCenters.emptyText')} />
      ) : (
        <ul className="flex flex-col gap-2">
          {costCenters.data.map((c) => (
            <li key={c.id} className="bg-surface-container-low border-outline-variant flex flex-wrap items-center justify-between gap-2 rounded-medium border px-4 py-3">
              <div className="flex min-w-0 flex-col gap-1">
                <span className="text-body-large break-words">{c.name}</span>
                <span className="text-body-small text-on-surface-variant flex flex-wrap items-center gap-x-2 gap-y-1">
                  <span>
                    {c.department_id
                      ? t('costCenters.departmentOf', { name: names.get(c.department_id) ?? t('costCenters.departmentId', { id: c.department_id }) })
                      : t('costCenters.project')}
                  </span>
                  {!c.active && <Badge variant="outline">{t('costCenters.inactive')}</Badge>}
                </span>
              </div>
              <Button variant="outline" aria-label={t('costCenters.editLabel', { name: c.name })} onClick={(e) => onOpen(c, e.currentTarget)}>
                {t('action.edit')}
              </Button>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
