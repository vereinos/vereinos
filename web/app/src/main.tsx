import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { BrowserRouter } from 'react-router';
import { I18nextProvider } from 'react-i18next';
import { applyTheme, DEFAULT_SEED } from '@vereinos/ui/theme';
import { App } from './app';
import { createI18n } from './i18n';
import { loadCachedColor } from './lib/club';
import { loadSettings, prefersDark, resolveMode } from './lib/settings';
import { SettingsProvider } from './lib/settings-context';
import './index.css';

const settings = loadSettings();
// Before the first render, so the page never flashes in the wrong scheme or
// colour. SettingsProvider then asks the core for the club colour.
applyTheme(loadCachedColor() ?? DEFAULT_SEED, resolveMode(settings.scheme, prefersDark()));
document.documentElement.lang = settings.language;

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <I18nextProvider i18n={createI18n(settings.language)}>
      <BrowserRouter>
        <SettingsProvider initial={settings}>
          <App />
        </SettingsProvider>
      </BrowserRouter>
    </I18nextProvider>
  </StrictMode>,
);
