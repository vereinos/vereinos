# UI-Review Runde 1

Geprüft: `web/app/src/components/terminal-confirm-dialog.tsx`, `web/app/src/lib/terminal.ts`, `locales/{de,en}.json`, `lib/roles.ts`, `lib/admin.ts`, `test/render.tsx` (Diff `main...HEAD -- web/`).

## Befunde
1. [niedrig] `web/app/src/components/terminal-confirm-dialog.tsx:49` – Die Schrittliste (`<ul>`) hat keine eigene Zugänglichkeitsbeschriftung (z. B. `aria-label`); bei 32 Einträgen liest ein Screenreader nur „Liste, 32 Einträge“ ohne Bezug zum vorangehenden Satz. Der vorangestellte `<p data-confirm-action>` dient als visueller Kontext, eine explizite Verknüpfung (`aria-describedby` auf den Dialog oder `aria-label` auf die Liste) wäre robuster, ist aber angesichts der unmittelbaren Nachbarschaft im DOM kein Blocker.
2. [niedrig] `web/app/src/components/dialog.tsx:48` (bestehende Komponente, nicht in diesem Diff geändert) – Bei 32 Schritten wächst der Inhalt über `max-h-[calc(100dvh-2rem)]` hinaus; `overflow-y-auto` sitzt auf dem gesamten `<dialog>`-Element, wodurch „Bestätigen“/„Ablehnen“ mit nach unten scrollen. Das ist nutzbar (native Dialog-Scrollbarkeit, Fokus bleibt erhalten), aber bei einer langen Liste muss erst gescrollt werden, um die Aktionsschaltflächen zu erreichen. Kein Pflichtbefund, da bestehendes, bereits akzeptiertes Dialogmuster wiederverwendet wird (laut `build.md` „bestehender Dialog“) und mit Tastatur/Scroll weiterhin bedienbar bleibt.

## Prüfung im Einzelnen
- **Material 3:** Nur vorhandene Tailwind/Token-Klassen verwendet (`text-body-medium`, `text-title-medium`, `text-on-surface-variant`, `text-error`, `list-disc`, `ps-6`); keine Inline-Styles oder Hex-/RGB-Farbwerte im Diff (grep ohne Treffer). Der Bestätigungsdialog wird wiederverwendet, keine Neukomponente.
- **Responsiv (360 px):** Dialoggröße unverändert (`w-[calc(100vw-2rem)] max-w-lg`); die neue Liste ist reiner Fließtext mit `ps-6`-Einzug, logische Richtungs-Klasse statt fixer `pl-`, bricht bei langen Modul-IDs/Versionsnummern normal um, keine horizontale Rolle zu erwarten. Buttons unverändert groß genug.
- **Hell/Dunkel:** Keine neuen Farbwerte, nur bestehende Text-/Oberflächen-Tokens, daher in beiden Themen konsistent.
- **Barrierefreiheit:** Liste ist semantisch korrekt (`<ul>/<li>`), Backup-Hinweis als eigener Absatz, kein Informationsverlust nur über Farbe. Fokusreihenfolge/-falle, `aria-live`-Problemmeldung und `alertdialog`-Rolle unverändert vom bestehenden Dialog übernommen. Siehe Befund 1 für eine kleine Verbesserungsmöglichkeit.
- **PWA:** Keine externen Schriften/CDNs, keine Netzwerkabhängigkeit über das Bestehende hinaus.
- **Sprachen:** de/en-Locale-Einträge vollständig und symmetrisch ergänzt (`core_transport_apply`, `action.transport`, `transport.step`, `transport.backup`, `problem.planChanged`); deutsche Texte sind länger, aber reiner Fließtext ohne feste Breiten – kein Layoutbruch zu erwarten. Modul-IDs/Versionen sind lateinische ASCII-Strings, kein Risiko durch andere Schriftsysteme in diesem Feature.

Urteil: OK
