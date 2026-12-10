import { ExpandableText, type ExpandableTextProps } from '@vereinos/ui/components/expandable-text';
import { useTranslation } from 'react-i18next';

/**
 * A description that shows two lines and "Show more" when it needs more.
 * Only for introductions and explanations: warnings and what an action
 * will cause always stay fully visible.
 */
export function Description(props: Omit<ExpandableTextProps, 'labels'>) {
  const { t } = useTranslation();
  return <ExpandableText labels={{ more: t('description.more'), less: t('description.less') }} {...props} />;
}
