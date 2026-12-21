# UI-Review Runde 2
## Befunde
1. [niedrig] web/app/src/components/module-card.tsx:362-369 – Der mittlere Befund aus Runde 1 ist behoben. `domainAllowed` kommt aus `grantsHave(grants, RIGHT_SYSTEM_READ)` (admin-modules.tsx:719) und wird über Liste, Karte und Detailansicht bis `ModuleButtons` durchgereicht. Ohne Recht erscheint `modules.finish.address.askAdmin` (de/en vorhanden) statt des Links, mit Recht der Link mit `min-h-12`. Das ist gleich wie im Abschlussdialog. Ein Test deckt den Fall ab (`module-card-address.test.tsx`, „asks the administration when paused“). → keine Änderung nötig.
2. [niedrig] Der Standardwert von `domainAllowed` ist `true` (module-card.tsx:307, module-detail.tsx:70). Wer die Karte künftig ohne die Eigenschaft einbindet, zeigt den Link auch ohne Recht. Alle heutigen Aufrufer setzen sie. → optional Standard `false`, das ist die sichere Seite.

## Weiterhin geprüft ohne Befund
- Material 3: Nur Tokens und Klassen aus `web/ui`, keine festen Farben, keine Inline-Styles. Die Eltern-Komponenten (`Button`, `HelpLink`) werden wiederverwendet. Der Text bei fehlendem Recht nutzt `text-on-surface-variant`.
- 360 px: Knöpfe in `flex-wrap`, Text und Link umbrechen. Es gibt keine festen Breiten. Der neue Text `released` ist länger, bricht aber um.
- Barrierefreiheit: Gesperrte Knöpfe sind fokussierbar (`aria-disabled`, `aria-describedby`). Die Live-Region ist `aria-live="polite"` und `aria-atomic`. Der neue Text „Öffnen ist jetzt wieder möglich“ behauptet nicht, die Seite sei erreichbar, und enthält keine Information nur über Farbe.
- Hell/Dunkel: Nur Tokens, dadurch beide Themen abgedeckt. Kontrast bitte im Browsercheck prüfen (docs/browserpruefung.md wurde ergänzt).
- PWA und Sprachen: Keine externen Ressourcen. Texte laufen über i18n (de/en), ohne feste Breiten.

Urteil: OK
