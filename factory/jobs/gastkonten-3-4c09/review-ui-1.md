# UI-Review Runde 1

## Befunde
Keine Befunde.

Geprüft: `web/app/src/app.tsx`, `components/account-actions.tsx`, `components/account-roles.tsx`, `components/data-export-panel.tsx`, `components/page-heading.tsx`, `lib/accounts.ts`, `lib/data-export.ts`, `pages/account-data.tsx`, `pages/member-edit.tsx`, `locales/de.json`, `locales/en.json`, `e2e/flows/core/gaeste.spec.ts` sowie die zugehörigen Tests.

- **Material 3:** nur Tokens aus `web/ui`/Tailwind-Theme (`bg-secondary-container`, `text-on-secondary-container`, `rounded-small`, `text-body-medium` usw.), keine festen Farbwerte oder Inline-Styles gefunden. Das Gast-Kennzeichen auf `account-data.tsx` nutzt dieselbe Klassenkombination wie bestehende Badges (`accounts.tsx:144`, `devices.tsx:124`). Knopf „Auskunft“ verwendet `buttonVariants`, kein Neubau. `DataExportPanel` wird wiederverwendet statt dupliziert.
- **Responsiv:** neue Seite mit `flex flex-col gap-6 max-w-2xl`, Knöpfe in `flex flex-wrap gap-2` – bricht nicht bei 360 px, Desktop nutzt die Breite sinnvoll begrenzt. Der entziehen-Knopf der Rollen-Chips wurde von 24 px auf 48 px vergrößert (`size-12 -m-3`), behebt eine bestehende Verletzung der Mindestgröße, ohne die Optik zu ändern.
- **Hell/Dunkel:** keine themenspezifischen Werte eingeführt, nur semantische Tokens, die in beiden Themen funktionieren; laut Build-Notiz läuft `./scripts/browsercheck --core --flow core/gaeste` grün in allen 4 Projekten (hell/dunkel, 360 px/Desktop).
- **Barrierefreiheit:** `aria-label` für den neuen Knopf „Auskunft für {{name}}“, Icon mit `aria-hidden`; Fokus-Stile (`focus-visible:outline-3 …`) an Link und Knopf vorhanden; Löschrückfrage für Gäste nennt Gastgeber/Module statt Mitglied/Rollen/Authenticator-App (keine Information nur über Farbe); `aria-label` der Rollen-Chips wurde verbessert (enthält jetzt sichtbaren Text). `PageHeading` erhält `documentTitle`, damit der Personenname nicht im Browser-Titel/Verlauf landet – sauber gelöst und wie in der Build-Notiz offen benannt.
- **PWA:** keine externen Schriften/CDNs, keine neuen Netzwerkabhängigkeiten.
- **Sprachen:** alle neuen Texte in `de.json` und `en.json`, kein Hinweis auf feste Breiten, die bei langen Übersetzungen brechen würden; Badges und Buttons nutzen `flex-wrap`.

Urteil: OK
