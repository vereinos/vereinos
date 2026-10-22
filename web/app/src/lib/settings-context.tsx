import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useLayoutEffect,
  useMemo,
  useState,
  useSyncExternalStore,
  type ReactNode,
} from 'react';
import { useTranslation } from 'react-i18next';
import { applyTheme, DEFAULT_SEED } from '@vereinos/ui/theme';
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
  initial?: Settings;
  /** Club colour; comes from the core once it has a setting for it. */
  seed?: string;
}) {
  const { i18n } = useTranslation();
  const [settings, setSettings] = useState<Settings>(() => initial ?? loadSettings());
  const systemDark = useSyncExternalStore(subscribeToColorScheme, prefersDark, () => false);
  const mode = resolveMode(settings.scheme, systemDark);

  useLayoutEffect(() => applyTheme(seed, mode), [seed, mode]);

  useEffect(() => {
    if (i18n.language !== settings.language) void i18n.changeLanguage(settings.language);
    document.documentElement.lang = settings.language;
  }, [i18n, settings.language]);

  const update = useCallback(
    (patch: Partial<Settings>) => {
      const next = { ...settings, ...patch };
      saveSettings(next);
      setSettings(next);
    },
    [settings],
  );

  const value = useMemo(() => ({ settings, update }), [settings, update]);
  return <SettingsContext value={value}>{children}</SettingsContext>;
}

export function useSettings(): SettingsContextValue {
  const value = useContext(SettingsContext);
  if (!value) throw new Error('useSettings needs a SettingsProvider');
  return value;
}
