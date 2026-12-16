import { useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { useLocation, useNavigate } from 'react-router';
import { useMe } from '@/api/hooks';
import { activeItem, NAV_ITEMS } from '@/lib/nav';
import { usePermissions } from '@/lib/rights';
import { coreOrigin, loadNav } from '@/lib/topbar';

/** The menu group of the core the module has its pages in (provides.group of module.json). */
export const MENU_GROUP = 'finanzen';

declare module 'react' {
  namespace JSX {
    interface IntrinsicElements {
      'vos-nav': {
        ref?: React.Ref<HTMLElement>;
        label?: string;
        lang?: string;
        group?: string;
        children?: React.ReactNode;
      };
    }
  }
}

/**
 * The shared module menu of VereinOS (sdk/nav.md): a bar at the bottom on
 * phones, a rail on the left from 600 px. As in modules/imkerei/web; every entry
 * needs the right to read, which the app has checked before; an entry
 * with needs also that permission. The menu group "finanzen"
 * (sdk/nav.md#menügruppe) puts the pages of the group first; the own "/"
 * has the address of the group page "Spenden" of the manifest and gives
 * way to it.
 */
export function AppNav({ coreURL }: { coreURL: string }) {
  const { t, i18n } = useTranslation();
  const { pathname } = useLocation();
  const navigate = useNavigate();
  const ref = useRef<HTMLElement>(null);
  const core = coreOrigin(coreURL);
  const may = { ...usePermissions(), self: useMe().data?.self === true };

  useEffect(() => {
    if (core) loadNav(core);
  }, [core]);

  // The element asks before it follows a plain click; the router takes
  // over, so the page and its query cache stay.
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const onNavigate = (e: Event) => {
      const href = (e as CustomEvent<{ href?: string }>).detail?.href;
      if (!href) return;
      const url = new URL(href, window.location.href);
      if (url.origin !== window.location.origin) return;
      e.preventDefault();
      void navigate(url.pathname + url.search);
    };
    el.addEventListener('vos-nav-navigate', onNavigate);
    return () => el.removeEventListener('vos-nav-navigate', onNavigate);
  }, [navigate]);

  const active = activeItem(pathname);
  return (
    <vos-nav ref={ref} label={t('app.name')} lang={i18n.language} group={MENU_GROUP}>
      {NAV_ITEMS.filter((item) => !item.needs || may[item.needs]).map((item) => (
        // icon is an attribute of <vos-nav>'s children, unknown to React's <a> type.
        <a key={item.to} href={item.to} {...{ icon: item.icon }} aria-current={item.to === active ? 'page' : undefined}>
          {t(item.labelKey)}
        </a>
      ))}
    </vos-nav>
  );
}
