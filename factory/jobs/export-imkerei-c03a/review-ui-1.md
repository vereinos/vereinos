# UI-Review Runde 1

## Befunde
Keine.

Geprüft: `web/app/src/lib/club-export.ts`, `web/app/src/pages/admin-export.tsx` (+Test), `web/app/src/locales/{de,en}.json`, `web/e2e/flows/core/export.spec.ts`, `web/e2e/flows/core/schreibtisch.spec.ts`.

- **Material 3 / Tokens:** Neue Zeilen nutzen ausschließlich vorhandene Klassen (`optionClass`, `legendClass`, `text-on-surface-variant`, `accent-primary`, `size-5`, `rounded-small` …). Keine festen Farbwerte, keine Inline-Styles, keine neu gebauten Komponenten – die Modulart „Völkerliste“ läuft durch dieselbe Radio-/Checkbox-Darstellung wie die Kern-Arten.
- **Responsiv:** Name/Untertitel und Spaltenname/„personenbezogen“-Zusatz bekommen `flex min-w-0 … break-words` bzw. `flex-wrap`, damit lange Modul-/Spaltennamen (de/fi) und nicht-lateinische Schriften (zh/el/bg, falls übersetzt) nicht zum horizontalen Scrollen führen. Bedienelemente sind dieselben wie bisher (keine neuen kleinen Ziele).
- **Hell/Dunkel & Kontrast:** Keine neuen Farbklassen; Hinweistexte nutzen `text-on-surface-variant` wie die bestehenden Hinweise. Browsercheck-Bericht (`.cache/browsercheck/20261110T112952Z/report.md`) zeigt core/export in allen vier Darstellungen (Desktop/Mobil × hell/dunkel) grün, Gesamt 44/44.
- **Barrierefreiheit:** Der Datenschutz-Hinweis zu personenbezogenen Spalten ist `aria-live="polite"`/`aria-atomic="true"`, erscheint als Text (kein reines Farbsignal), der Zusatz „personenbezogen“ an der Spalte ebenfalls als Text. Checkbox-/Radio-Labels bleiben mit `<label>` verknüpft. Die vorhandenen Browsercheck-Hinweise (Ziele < 48 px bei `input.size-5`, Skip-Link, Hilfe-Links) sind bestehende, bereits bekannte Fundstellen aus anderen Abläufen, nicht durch diese Änderung neu eingeführt, und als „Hinweise, kein Fehler“ eingestuft (Exit 0).
- **PWA/CDN:** Keine externen Schriften/CDNs hinzugefügt; Namen/Spalten kommen aus dem Manifest über `/kinds`, keine neuen externen Aufrufe aus der Oberfläche.
- **Sprachen:** de/en vollständig inkl. Pluralformen (`personalHint_one/_other`); andere Sprachdateien (fi, zh-Hans, el, bg, …) haben die neuen Schlüssel noch nicht – das entspricht der Vorgabe „Quelle de + en“ in `CLAUDE.md`, i18next fällt für fehlende Schlüssel auf en zurück. Lange Übersetzungen werden durch `break-words`/`flex-wrap` abgefangen (s. o.); der Browsercheck-Ablauf `core/export` deckt den neuen Abschnitt „Völkerliste“ ab und ist grün.

Urteil: OK
