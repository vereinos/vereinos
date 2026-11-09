-- Language the account holder chose for the core and the modules (package
-- core/internal/auth, GET/PUT /api/v1/me/language). The top bar hands it
-- to the module surfaces; later mails follow it. Purpose and retention are
-- described in docs/datenschutz/anmeldung.md: gone with the account row.
-- Keep the list in step with i18n.Codes (core/internal/i18n), which a test
-- compares with this CHECK.

-- Language code (web/ui/src/lib/languages.ts); NULL until the holder
-- chooses one, then the surfaces detect the language of the browser.
ALTER TABLE accounts ADD COLUMN language TEXT CHECK (language IS NULL OR language IN (
	'bg', 'cs', 'da', 'de', 'el', 'en', 'es', 'et', 'fi', 'fr', 'ga', 'hr', 'hu',
	'it', 'lt', 'lv', 'mt', 'nl', 'pl', 'pt', 'ro', 'sk', 'sl', 'sv', 'zh-Hans'
));
