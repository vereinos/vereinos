# UI-Review Runde 1

## Befunde
Keine Befunde.

Geprüft: `web/imkerei/src/components/apiary-sharing.tsx`, `app.tsx`, `lib/nav.ts`, `lib/rights.ts`, `lib/permissions.ts`, `lib/sync.ts`, `lib/offline.ts`, `types/index.ts`, `locales/de.json`, `locales/en.json`.

- Material 3: `Badge` aus `@vereinos/ui/components/badge` wiederverwendet statt neu gebaut; Radiogruppe nutzt bestehende Klassen (`text-body-large`, `text-label-large`, `accent-primary`) aus den Design-Tokens, keine festen Farbwerte oder Inline-Styles gefunden.
- Responsiv/Bedienelemente: Radio-Labels mit `min-h-12` (≥48 px Ziel), Text bricht mit `break-words`; keine neue horizontale Breite eingeführt.
- Barrierefreiheit: Zwei Abschnitte „Meine Helfer“/„Weitere Mitglieder“ sauber mit `h3`/`role="group"`/`aria-labelledby` verknüpft, eine gemeinsame `fieldset`/`legend` samt `aria-invalid`/`aria-describedby` bei fehlender Auswahl; Gast-Kennzeichen als Badge **mit Text** „Gast“, nicht nur Farbe; Link zu „Meine Helfer“ ist ein fokussierbarer `<a>`-Link.
- Texte: neue Schlüssel (`myHelpers`, `otherMembers`, `guest`, `noHelpers`, `myHelpersLink`) in de+en ergänzt; laut Build-Notiz greift für übrige Sprachen die bestehende i18ncheck-Regel, `./scripts/check` lief laut `build.md` grün.
- Navigation: `helpOnly`-Umleitung auf `/apiaries` und Nav-Eintrag mit `rights: [RIGHT_READ, RIGHT_HELP]` konsistent mit Spec („Stände“ als Start/Navigation für `helfen`-only); Schreibknöpfe über `canEditAt`/`mayEdit` zentral in `lib/rights.ts`, von `permissions.ts`, `sync.ts`, `offline.ts` wiederverwendet statt dupliziert.
- Keine erkennbaren Hell/Dunkel- oder PWA-Auffälligkeiten; Diff enthält keine neuen externen Schriften/CDNs.

Urteil: OK
