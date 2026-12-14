# UI-Review Runde 1

Geänderte Dateien (web/): `web/app/src/lib/modules.ts`, `web/app/src/locales/de.json`, `web/app/src/locales/en.json`. Kein neuer Markup, keine neue Komponente, keine Inline-Styles – nur ein neuer Eintrag in `JOB_CODES` und zugehörige Übersetzungstexte.

## Prüfung

- **Anzeigeort/Live-Region:** `update_unsupported` ist Teil von `JOB_CODES` (`web/app/src/lib/modules.ts:185`) und wird dadurch generisch über `t(\`modules.jobCodes.${job.code}\`)` in `JobOutcome` (`web/app/src/pages/admin-modules.tsx:546`) gerendert – derselbe Pfad wie `catalog_differs`/`consent_required`, gleiche Darstellung (Fehler-Container, Icon, Text, Dismiss-Button) und dieselbe Umgebung wie alle anderen Job-Codes. Über `TRANSPORT_CODES = [...JOB_CODES, ...TRANSPORT_ONLY_CODES]` (`web/app/src/lib/transport.ts:34`) landet der Code automatisch auch auf der Transport-Seite (`admin-transport.tsx:77`), die für Codes aus `JOB_CODES` ebenfalls `modules.jobCodes.<code>` nachschlägt. Keine Sonderbehandlung nötig, kein Code-Pfad übersehen.
- **Design-Tokens/Farben:** keine neuen Styles, keine festen Farbwerte – die Darstellung nutzt ausschließlich bereits vorhandene, token-basierte Klassen (`bg-error-container`, `text-on-error-container` usw.) aus dem bestehenden `JobOutcome`.
- **i18n:** `de.json` und `en.json` vollständig und parallel ergänzt, Tonfall und Struktur passend zu `consent_required` daneben. Andere Sprachdateien (fr, zh-Hans, …) enthalten den Schlüssel nicht – das entspricht aber dem bereits bestehenden Muster bei `consent_required` (dort ebenfalls nur de/en gepflegt), i18n greift für fehlende Sprachen auf den Fallback zurück; keine neue Abweichung durch diesen Job.
- **Responsiv/Hell-Dunkel/Barrierefreiheit/PWA:** nicht betroffen, da nur Text/Konstante ergänzt wurden und der bestehende, bereits geprüfte Rendering-Pfad wiederverwendet wird.

## Befunde

Keine.

Urteil: OK
