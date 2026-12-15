import './zod-config';
import { QueryClientProvider } from '@tanstack/react-query';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { I18nextProvider } from 'react-i18next';
import { BrowserRouter } from 'react-router';
import { applyTheme, DEFAULT_SEED } from '@vereinos/ui/theme';
import { createQueryClient } from './api/hooks';
import { App } from './app';
import { createI18n, detectLanguage, followTopbarLanguage } from './i18n';
import './index.css';

// Colours from the default seed in the system's scheme, as in the chat.
const DARK = '(prefers-color-scheme: dark)';
const theme = () => applyTheme(DEFAULT_SEED, window.matchMedia?.(DARK).matches ? 'dark' : 'light');
theme();
window.matchMedia?.(DARK).addEventListener('change', theme);

const language = detectLanguage(navigator.languages ?? [navigator.language]);
document.documentElement.lang = language;
const i18n = createI18n(language);
// Before the bar loads: it announces the language of the account once.
followTopbarLanguage(i18n);

// Only the built app has a worker (public/sw.js): in `pnpm dev` it would
// keep old files.
if (import.meta.env.PROD && 'serviceWorker' in navigator) {
  window.addEventListener('load', () => {
    void navigator.serviceWorker.register('/sw.js').catch(() => {
      // without a worker the app works the same, only not offline
    });
  });
}

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <I18nextProvider i18n={i18n}>
      <QueryClientProvider client={createQueryClient()}>
        <BrowserRouter>
          <App />
        </BrowserRouter>
      </QueryClientProvider>
    </I18nextProvider>
  </StrictMode>,
);
