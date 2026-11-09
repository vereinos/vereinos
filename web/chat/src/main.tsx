import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { I18nextProvider } from 'react-i18next';
import { BrowserRouter } from 'react-router';
import { applyTheme, DEFAULT_SEED } from '@vereinos/ui/theme';
import { App } from './app';
import { createI18n, detectLanguage, followTopbarLanguage } from './i18n';
import { ChatStore } from './lib/chat';
import { ChatProvider } from './lib/context';
import { DARK, matches } from './lib/media';
import './index.css';

// Colours from the default seed in the system's scheme (the club colour
// would need the core, see the spec's "later").
const theme = () => applyTheme(DEFAULT_SEED, matches(DARK) ? 'dark' : 'light');
theme();
window.matchMedia?.(DARK).addEventListener('change', theme);

const language = detectLanguage(navigator.languages ?? [navigator.language]);
document.documentElement.lang = language;
const i18n = createI18n(language);
// Before the bar loads: it announces the language of the account once.
followTopbarLanguage(i18n);

const store = new ChatStore();

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <I18nextProvider i18n={i18n}>
      <BrowserRouter>
        <ChatProvider store={store}>
          <App />
        </ChatProvider>
      </BrowserRouter>
    </I18nextProvider>
  </StrictMode>,
);
