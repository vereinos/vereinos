// The language of the signed-in account (/api/v1/me/language). The core
// hands it to the modules through the top bar.
import type { Language } from '@/i18n';
import { apiCall } from './api';

export const ACCOUNT_LANGUAGE_PATH = '/api/v1/me/language';

/** Stores lng as the language of the account; null clears the choice. */
export async function saveAccountLanguage(lng: Language | null, signal?: AbortSignal): Promise<void> {
  await apiCall('PUT', ACCOUNT_LANGUAGE_PATH, { language: lng }, signal);
}
