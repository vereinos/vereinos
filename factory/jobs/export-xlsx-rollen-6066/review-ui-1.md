# UI-Review Runde 1

## Geprüft
- Diff `web/app/src/pages/admin-export.tsx`, `lib/club-export.ts`, `app.tsx`, `components/destinations.ts`, `locales/de.json`, `locales/en.json` gegen `JOB/spec.md`.
- Browserprüfung-Bericht `WT/.cache/browsercheck/20261109T101459Z` (Exit 0, 36/36 grün, `core/export` in allen 4 Kombinationen grün) inkl. Screenshots aller vier Schritte/Themen/Breiten.

## Befunde
Keine. Im Einzelnen:
- **Material 3:** Neue Schritte (Datenart-Radios für Rollen/Rollenzuordnungen, Spalten-Hinweis je Art) verwenden dieselben vorhandenen Klassen (`optionClass`, `legendClass`, `size-5 shrink-0 accent-primary` usw.) wie Teil a – keine neuen festen Farben oder Inline-Styles, keine neu gebauten Komponenten.
- **Responsiv:** Screenshots 360 px (mobil, Schritte „Datenart“, „Spalten der Rollenzuordnungen“) zeigen keinen Umbruch-/Überlauf-Fehler, Desktop nutzt die Breite wie zuvor.
- **Hell/Dunkel:** Beide Themen im Bericht grün (axe/Konsole/CSP ohne Fund für `core/export`); Checkbox-Haken sind nicht die einzige Kennzeichnung (Symbol + Text), keine Information nur über Farbe.
- **Barrierefreiheit:** Radios/Checkboxen bleiben mit `<label>`/`<legend>` verknüpft; Fehlermeldung „Wähle mindestens eine Spalte“ bleibt als `<p>` neben dem Fieldset. Der im Bericht gelistete Hinweis „`input.size-5.shrink-0`: 20×20 px (< 48 px)“ ist ein vorbestehendes, app-weites Muster (auch auf unveränderten Seiten wie `/verwaltung/rollen`, `/konto/meine-daten` u. a. vorhanden, als Hinweis und nicht als Fehler markiert) und keine Regression dieser Änderung – das tatsächliche Tippziel ist das umschließende `<label>` mit `py-2`.
- **PWA:** keine externen Schriften/CDNs im Diff; `no-store`/`nosniff`/CSP unverändert laut `build.md`.
- **Sprachen:** `de.json`/`en.json` nach der Änderung schlüsselgleich (0 nur-de, 0 nur-en); deutsche Texte (längste Quelle) brechen auf 360 px im Screenshot nicht um.

Urteil: OK
