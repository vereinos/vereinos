import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { BrowserRouter } from 'react-router';
import { I18nextProvider } from 'react-i18next';
import { applyTheme, DEFAULT_SEED } from '@vereinos/ui/theme';
import { App } from './app';
import { createI18n, loadLanguage } from './i18n';
import { loadCachedColor } from './lib/club';
import { loadSettings, prefersDark, resolveMode } from './lib/settings';
import { SettingsProvider } from './lib/settings-context';
import './index.css';

const settings = loadSettings();
// Before the first render, so the page never flashes in the wrong scheme or
// colour. SettingsProvider then asks the core for the club colour.
applyTheme(loadCachedColor() ?? DEFAULT_SEED, resolveMode(settings.scheme, prefersDark()));
document.documentElement.lang = settings.language;
const i18n = createI18n(settings.language);

function render() {
  createRoot(document.getElementById('root')!).render(
    <StrictMode>
      <I18nextProvider i18n={i18n}>
        <BrowserRouter>
          <SettingsProvider initial={settings}>
            <App />
          </SettingsProvider>
        </BrowserRouter>
      </I18nextProvider>
    </StrictMode>,
  );
}

// A language other than de and en is its own chunk: render once it is there,
// so the first paint is not English. Should it fail, English stands in.
loadLanguage(i18n, settings.language).then(render, render);
