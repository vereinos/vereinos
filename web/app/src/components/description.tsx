import { ExpandableText, type ExpandableTextProps } from '@vereinos/ui/components/expandable-text';
import { useTranslation } from 'react-i18next';

/**
 * A description that shows two lines and "Show more" when it needs more.
 * Only for introductions and explanations: warnings and what an action
 * will cause always stay fully visible. rights: the button names the rights.
 */
export function Description({ rights = false, ...props }: Omit<ExpandableTextProps, 'labels'> & { rights?: boolean }) {
  const { t } = useTranslation();
  const labels = rights
    ? { more: t('description.moreRights'), less: t('description.lessRights') }
    : { more: t('description.more'), less: t('description.less') };
  return <ExpandableText labels={labels} {...props} />;
}
