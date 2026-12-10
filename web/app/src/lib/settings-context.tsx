import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
  type ReactNode,
} from 'react';
import { useTranslation } from 'react-i18next';
import { onTopbarLanguage } from '@vereinos/ui/lib/languages';
import { applyTheme, DEFAULT_SEED } from '@vereinos/ui/theme';
import { loadLanguage, OFFERED } from '@/i18n';
import { cacheColor, getClub, loadCachedColor, type Club } from './club';
import {
  loadSettings,
  prefersDark,
  resolveMode,
  saveSettings,
  type Settings,
} from './settings';

interface SettingsContextValue {
  settings: Settings;
  update: (patch: Partial<Settings>) => void;
  /** Name and colour of the club; null until the core answered. */
  club: Club | null;
  /** Takes what the core stored (after saving) and remembers the colour. */
  setClub: (club: Club) => void;
  /** Shows a colour without saving it (null: the default); undefined ends the preview. */
  previewColor: (color: string | null | undefined) => void;
}

const SettingsContext = createContext<SettingsContextValue | null>(null);

const DARK_QUERY = '(prefers-color-scheme: dark)';

function subscribeToColorScheme(onChange: () => void): () => void {
  const query = window.matchMedia?.(DARK_QUERY);
  query?.addEventListener('change', onChange);
  return () => query?.removeEventListener('change', onChange);
}

export function SettingsProvider({
  children,
  initial,
  seed = DEFAULT_SEED,
}: {
  children: ReactNode;
  /** Settings to start with instead of the stored ones; the rail defaults to labels. */
  initial?: Omit<Settings, 'rail'> & Partial<Pick<Settings, 'rail'>>;
  /** Colour while the club has none. */
  seed?: string;
}) {
  const { i18n } = useTranslation();
  const [settings, setSettings] = useState<Settings>(() => (initial ? { rail: 'labels', ...initial } : loadSettings()));
  const [club, setClubState] = useState<Club | null>(null);
  // The last known colour until the core answers, as main.tsx applied it.
  const [clubColor, setClubColor] = useState<string | null>(() => loadCachedColor());
  const [preview, setPreview] = useState<string | null | undefined>(undefined);
  const systemDark = useSyncExternalStore(subscribeToColorScheme, prefersDark, () => false);
  const mode = resolveMode(settings.scheme, systemDark);
  const shown = (preview === undefined ? clubColor : preview) ?? seed;

  useLayoutEffect(() => applyTheme(shown, mode), [shown, mode]);

  useEffect(() => {
    const lng = settings.language;
    let current = true;
    const show = () => {
      if (!current) return;
      if (i18n.language !== lng) void i18n.changeLanguage(lng);
      document.documentElement.lang = lng;
    };
    // Loaded languages switch at once; others keep the old texts until theirs arrived.
    if (i18n.hasResourceBundle(lng, 'translation')) show();
    else loadLanguage(i18n, lng).then(show, show);
    return () => {
      current = false;
    };
  }, [i18n, settings.language]);

  const setClub = useCallback((next: Club) => {
    setClubState(next);
    setClubColor(next.color);
    cacheColor(next.color);
  }, []);

  // Public, so it colours the sign-in and setup pages too. Offline or with
  // an older core the last known colour stays.
  useEffect(() => {
    const controller = new AbortController();
    getClub(controller.signal).then(
      (c) => {
        if (!controller.signal.aborted) setClub(c);
      },
      () => {},
    );
    return () => controller.abort();
  }, [setClub]);

  const update = useCallback(
    (patch: Partial<Settings>) => {
      const next = { ...settings, ...patch };
      saveSettings(next);
      setSettings(next);
    },
    [settings],
  );

  // The language of the account comes first (the top bar announces it when
  // it differs from the page), then the local choice, then the browser.
  const latest = useRef(update);
  useEffect(() => {
    latest.current = update;
  }, [update]);
  useEffect(() => onTopbarLanguage(OFFERED, (language) => latest.current({ language })), []);

  const value = useMemo(
    () => ({ settings, update, club, setClub, previewColor: setPreview }),
    [settings, update, club, setClub],
  );
  return <SettingsContext value={value}>{children}</SettingsContext>;
}

export function useSettings(): SettingsContextValue {
  const value = useContext(SettingsContext);
  if (!value) throw new Error('useSettings needs a SettingsProvider');
  return value;
}
