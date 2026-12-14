# UI-Review Runde 1

Geprüft: `git diff main...HEAD -- web` (dritte Karte im Assistenten `club-wizard.tsx`, Startseiten-Karte „drei Sicherheitstipps“, Locale-Strings de/en, `help.ts`).

## Befunde
1. [niedrig] `web/app/src/pages/club-wizard.tsx:244` – Die Klasse `"font-mono text-body-medium break-all"` ist wörtlich aus `domain-setup.tsx` (`monoClass`) übernommen statt importiert/geteilt. Keine funktionale Auswirkung, nur Duplikat. → Bei Gelegenheit `monoClass` aus `domain-setup.tsx` exportieren und wiederverwenden.
2. [niedrig] `web/app/src/pages/club-wizard.tsx:243` – Der Befehlsblock nutzt `bg-surface-container-high`, während `CodeBlock` in `DomainSetup` `bg-surface-container-low` nutzt. Laut Build-Notiz bewusst gewählt, weil die Karte selbst `-low` ist (sonst kein Kontrast zum Kartenhintergrund) – beides sind gültige M3-Tokens, keine festen Farben. Nur zur Kenntnis, kein Mangel.

## Prüfungen ohne Befund
- **Material 3 / Tokens:** Neue Karte nutzt dieselbe `cardClass` wie die beiden bestehenden Sicherheits-Karten, nur Tokens (`text-title-medium`, `text-body-large`, `text-body-medium`, `rounded-small`, `bg-surface-container-high`, `font-mono`). Keine Inline-Styles, keine Hex-/RGB-Werte im Diff. `HelpLink` ist eine wiederverwendete, bereits vorhandene Komponente, keine Neubauten.
- **Responsiv (360 px–Desktop):** `pre` hat `max-w-full whitespace-pre-wrap`, `code` hat `break-all`; der Befehl `sudo vos-core backup keygen` bricht sauber um, keine horizontale Rolle zu erwarten. Karte ordnet sich wie die anderen beiden in `flex flex-col gap-4` ein, nutzt denselben Platz wie bisher.
- **Hell/Dunkel:** Ausschließlich Tokens aus `web/ui` verwendet (`surface-container-high`, `on-surface-variant`, `primary` über `HelpLink`), die für beide Themen definiert sind; kein fester Farbwert, der ein Theme brechen könnte.
- **Barrierefreiheit:** `section` mit `aria-labelledby` + `h2`-Id wie bei den Nachbarkarten; `pre`/`code` tragen `translate="no"`, damit der Befehl nicht automatisch übersetzt wird; `HelpLink` hat sichtbaren Fokusring (`focus-visible:outline-*`), öffnet in neuem Tab mit `sr-only`-Hinweis „(neuer Tab)“. Keine Information nur über Farbe.
- **PWA:** Keine externen Schriften/CDNs hinzugefügt; `font-mono` kommt aus dem lokalen Tailwind/Token-Set wie im Rest der App.
- **i18n de/en:** Neue Schlüssel `backupTitle`, `backupText`, `backupKeep`, `backupHelp` vollständig in `de.json` und `en.json`; Startseiten-Texte „zwei“ → „drei Sicherheitstipps“ in beiden Sprachen angepasst; `vitest` (`club-wizard.test.tsx`, 36 Tests) läuft grün, inkl. der neuen Fälle für Karte, „Später“/„Jetzt nicht“ in beiden Sprachen und unveränderter Schrittzahl (`WIZARD_STEPS` bleibt 4, 3 Karten in Schritt „Sicherheit“).
- **Lange/andere Schriften:** Texte stehen in normalen `<p>`-Elementen ohne feste Breite oder `nowrap`; der einzige nicht umbrechende Teil (der Befehl) ist technisch bedingt und per `break-all`/`whitespace-pre-wrap` abgesichert, auch für sehr lange Übersetzungen oder nicht-lateinische Schriften unkritisch.

Urteil: OK
