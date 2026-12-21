# UI-Review Runde 1
## Befunde
1. [niedrig] web/app/src/components/navigation.tsx:136-143 – Das Info-Symbol ist ein fokussierbares `span role="img"`. Das ist ungewöhnlich (ein Bild mit Tabstopp), aber im Repo mit Tooltip-Muster vertretbar, und der Browsercheck mit axe ist grün. Der Name steht im `aria-label`, der Tooltip wird nur bei `:focus-visible` oder Hover gezeigt. → Optional später als `button` ohne Aktion oder mit `aria-describedby` auf den Tooltip prüfen; kein Blocker.
2. [niedrig] web/app/src/components/navigation.tsx:147 – `text-label-small` ist 11 px (Token `--text-label-small`). Das ist klein, aber der Text steht auch auf der Seite Verein in Normalgröße (`text-body-large`), und Farbe `on-surface-variant` auf Rail-Fläche ist ein Token-Paar mit AA-Kontrast in beiden Themen. Lange Werte brechen über `[overflow-wrap:anywhere]` in der 96-px-Leiste um. → Keine Änderung nötig.
3. [niedrig] web/app/src/components/navigation.tsx:111 – Im Fehlerfall bleibt ein leerer `div` als Abstandshalter. Er ist ohne Inhalt, ohne Rolle und unsichtbar für Hilfstechnik. → Keine Änderung nötig.
4. [niedrig] web/e2e/flows/core/seitenleiste.spec.ts – Die längste Entwicklungsversion (17 Zeichen) wird nur per Vitest, nicht im Browser geprüft (Testkern meldet `browsercheck`). → Hinnehmbar wegen des Umbruchs; kein Blocker.

## Geprüft ohne Befund
- Tokens: nur Material-3-Tokens (`text-on-surface-variant`, `bg-surface-container-low`, `rounded-large`, `text-label-small`, `text-title-medium`, `text-body-large`, `outline-ring`), keine festen Farben, keine Inline-Styles. Der Aufbau der Kachel ist identisch zu den vorhandenen Karten, die Komponente `Tooltip` wird wiederverwendet.
- Responsiv: Block in der Seitenleiste ist unter 600 px ausgeblendet (`max-medium:hidden`), kein Platz in der unteren Leiste verloren. Die Zeile „Version“ auf der Seite Verein ist einspaltig, bricht lange Werte um und erzeugt bei 360 px keine Seitenrolle. Das Info-Symbol hat 48 × 48 px, der Block `min-h-12`.
- Hell/Dunkel: ausschließlich Token-Farben beider Themen; der Browsercheck deckt beide ab.
- Barrierefreiheit: Symbol per Tastatur erreichbar (vor dem Einklapp-Knopf), sichtbarer Fokusring, Name über `aria-label`, Icon `aria-hidden`, Tooltip ohne `title`-Dopplung. Ladezustand `role="status"`, Fehler als Text, keine Information nur über Farbe. Text auf der Seite und in der Leiste markierbar (`select-text`).
- PWA/Offline: Fehlerzustand mit Text auf der Seite, in der Leiste entfällt der Block; keine externen Ressourcen.
- Sprachen: Texte über i18n (de, en), wortgleich; Umbruch `anywhere` schützt bei langen Übersetzungen und anderen Schriften; „Version“ und „VereinOS {{version}}“ sind kurz.

Urteil: OK
