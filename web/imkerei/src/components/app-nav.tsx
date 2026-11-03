import { useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { useLocation, useNavigate } from 'react-router';
import { useMe } from '@/api/hooks';
import { activeItem, navItems } from '@/lib/nav';
import { coreOrigin, loadNav } from '@/lib/topbar';

declare module 'react' {
  namespace JSX {
    interface IntrinsicElements {
      'vos-nav': {
        ref?: React.Ref<HTMLElement>;
        label?: string;
        lang?: string;
        children?: React.ReactNode;
      };
    }
  }
}

/**
 * The shared module menu of VereinOS (sdk/nav.md): a bar at the bottom on
 * phones, a rail on the left from 600 px. Only once /api/me is loaded, as
 * the entries follow the rights. Hiding is no protection: the server checks.
 */
export function AppNav() {
  const { t, i18n } = useTranslation();
  const me = useMe();
  const { pathname } = useLocation();
  const navigate = useNavigate();
  const ref = useRef<HTMLElement>(null);
  const core = me.isSuccess ? coreOrigin(me.data.coreUrl) : null;
  // From the offline store there is no core address: no script, no menu.
  const loaded = me.isSuccess && !me.data.offlineAt;

  useEffect(() => {
    if (core) loadNav(core);
  }, [core]);

  // The element asks before it follows a plain click; the router takes over,
  // so the page and its query cache stay. loaded is a dependency because
  // <vos-nav> exists only once loaded; before, ref.current is null.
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
  }, [navigate, loaded]);

  if (!me.isSuccess || !loaded) return null;
  const active = activeItem(pathname);
  return (
    <vos-nav ref={ref} label={t('app.name')} lang={i18n.language}>
      {navItems(me.data.rights).map((item) => (
        // icon is an attribute of <vos-nav>'s children, unknown to React's <a> type.
        <a
          key={item.to}
          href={item.to}
          {...{ icon: item.icon }}
          aria-current={item.to === active ? 'page' : undefined}
        >
          {t(item.labelKey)}
        </a>
      ))}
    </vos-nav>
  );
}
