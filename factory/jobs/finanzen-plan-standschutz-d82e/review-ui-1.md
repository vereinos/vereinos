# UI-Review Runde 1
Betroffen: nur der Fall 409 `budget_changed` beim Speichern/Entfernen einer Planposition (neuer Text `error.code.budget_changed_budgetLines`). Keine neuen Komponenten, keine Farben, keine Inline-Styles.

## Befunde
1. [niedrig] web/finanzen/src/components/states.tsx:96 – Der Hinweis nutzt die vorhandene `ChangeError` (`Alert role="alert"`, destructive-Token, Text über i18n). Das ist als Live-Region korrekt und wird vorgelesen; der Fokus wandert aber nicht zum Hinweis, er geht nach dem Schließen des Dialogs zur Seitenüberschrift (`focus.restore`). Das ist dasselbe Muster wie bei `budget_changed` (Beschluss) und `budgetCopy`, daher hier hinnehmbar → bei Gelegenheit prüfen, ob der Hinweis oberhalb der Überschrift/im Sichtbereich liegt.
2. [niedrig] .cache/browsercheck/20261130T090729Z/screenshots/finanzen/haushalt/mobile-hell/haushaltsplan/02-haushaltsplan-anderswo-geandert.png und mobile-dunkel/…/01-haushaltsplan-anderswo-geandert.png – Die Fotos des Zustands existieren (360 px, hell und dunkel), zeigen aber nur den bereits nachgeladenen Plan (Beträge 110/71 € von der anderen Seite) ausgescrollt; der Hinweis selbst ist auf beiden Fotos nicht im Bild. Sichtbarkeit unter der festen Kopfleiste ist damit nicht belegt (der Test prüft nur `toBeVisible` am Alert). Desktop-Fotos nicht angesehen → Foto nach dem Alert (Scroll nach oben bzw. Foto des Alerts) ergänzen.
3. [niedrig] web/finanzen/src/locales/de.json:138, en.json:138 – Text de + en vorhanden, Test prüft Existenz und Unterschied zu `budget_changed`. Deutsch ist lang (ca. 190 Zeichen), bricht als Fließtext im Alert um; kein Problem erkennbar. Finnisch/Chinesisch nicht betroffen (Quelle de + en).

Sonstiges: Abstände, Formen, Kontrast kommen aus `Alert` (Token); Hell/Dunkel über dieselbe Komponente. Keine neuen Bedienelemente, 48-px-Schaltflächen unverändert (Fotos).

Urteil: OK
