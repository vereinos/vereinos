// Copied from modules/beitraege/web/src/components/top-bar.tsx, current="finanzen".
import { useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import { coreOrigin, loadTopbar } from '@/lib/topbar';

declare module 'react' {
  namespace JSX {
    interface IntrinsicElements {
      'vos-topbar': {
        core?: string;
        current?: string;
        'app-name'?: string;
        lang?: string;
      };
    }
  }
}

/**
 * The shared top bar of VereinOS (sdk/topbar.md), loaded from the core once
 * its address is known. Without a usable address the element stays empty.
 */
export function TopBar({ coreURL }: { coreURL: string | null }) {
  const { t, i18n } = useTranslation();
  const core = coreURL ? coreOrigin(coreURL) : null;
  useEffect(() => {
    if (core) loadTopbar(core);
  }, [core]);
  return <vos-topbar core={core ?? undefined} current="finanzen" app-name={t('app.name')} lang={i18n.language} />;
}
