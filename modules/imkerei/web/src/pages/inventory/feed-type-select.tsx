// The feed types a FEED item can count: built-in ones and the own ones
// that are not archived (an archived one only while the item still names
// it). Feedings of that type then book on the item (README "Lager").
import type { ChangeEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { useOwnFeedTypes } from '@/api/hooks';
import { Field, selectClass } from '@/components/field';
import { BUILTIN_FEED_TYPES, getBuiltinFeedType, type UserFeedType } from '@/types';

/** The name of a feed type: built-in ones translated, own ones by label; undefined when unknown. */
export function useFeedTypeName(): (id: string | null) => string | undefined {
  const { t } = useTranslation();
  const own = useOwnFeedTypes();
  return (id) => {
    if (id === null) return undefined;
    if (getBuiltinFeedType(id)) return t(`feedType.${id}`);
    return own.data?.find((f) => f.id === id)?.label;
  };
}

/**
 * A select of feed types with "none" first and a link to manage the own
 * ones. value "" is no feed type.
 */
export function FeedTypeSelect({
  value,
  onChange,
  current,
}: {
  value: string;
  onChange: (id: string, label: string) => void;
  /** The feed type the item has now: shown even when archived. */
  current?: string | null;
}) {
  const { t } = useTranslation();
  const own = useOwnFeedTypes();
  const usable = (own.data ?? []).filter((f) => !f.archived || f.id === current);
  const option = (f: UserFeedType) => (
    <option key={f.id} value={f.id}>
      {f.label}
    </option>
  );
  const change = (e: ChangeEvent<HTMLSelectElement>) => {
    const id = e.target.value;
    const label = getBuiltinFeedType(id) ? t(`feedType.${id}`) : (usable.find((f) => f.id === id)?.label ?? '');
    onChange(id, label);
  };
  return (
    <div className="flex flex-col gap-1.5">
      <Field label={t('inventory.field.feedType')} hint={t('inventory.field.feedTypeHint')}>
        <select className={selectClass()} value={value} onChange={change}>
          <option value="">{t('inventory.field.noFeedType')}</option>
          {usable.length > 0 && <optgroup label={t('inventory.field.ownGroup')}>{usable.map(option)}</optgroup>}
          <optgroup label={t('inventory.field.builtinGroup')}>
            {BUILTIN_FEED_TYPES.map((f) => (
              <option key={f.id} value={f.id}>
                {t(`feedType.${f.id}`)}
              </option>
            ))}
          </optgroup>
        </select>
      </Field>
      {own.isError && (
        <p role="alert" className="text-body-small text-error">
          {t('inventory.field.feedTypesError')}
        </p>
      )}
      <Link to="/feed-types" className="text-body-medium text-primary inline-flex min-h-12 items-center self-start underline underline-offset-4">
        {t('inventory.field.manageFeedTypes')}
      </Link>
    </div>
  );
}
