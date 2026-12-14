# UI-Review Runde 1

## Befunde
1. [niedrig] web/chat/src/components/conversation-view.tsx:250-253 – Die angesprungene Nachricht erhält Fokus über `tabIndex={-1}` und `outline-none`; der einzige Fokus-/Hervorhebungshinweis ist der `ring-tertiary`-Ring plus Hintergrundwechsel der Sprechblase. Das ist kein reiner Farbhinweis (Ring ist eine Formänderung) und verschwindet nach 2,5 s wieder – unkritisch, aber bei sehr kurzer Betrachtung evtl. schwer wahrnehmbar für Nutzer mit eingeschränktem Sehen. Vorschlag (optional, kein Blocker): Dauer oder Kontrast des Rings bei Gelegenheit mit echten Nutzenden prüfen.

## Prüfung
- **Material 3:** Suchfeld, Trefferliste, Sprung-Hervorhebung und „Zu den neuesten“-Knopf verwenden durchweg Tokens aus `web/ui` (`bg-surface-container-highest`, `text-on-surface-variant`, `bg-tertiary-container`/`text-on-tertiary-container` für `<mark>`, `ring-tertiary`, `bg-primary-container` etc.); keine festen Farbwerte oder Inline-Styles gefunden. Die vorhandene `Button`-Komponente wird wiederverwendet, keine Neubauten.
- **Responsiv:** Suchfeld `min-h-12`, Icon-Buttons `size="icon"` (≥48 px wie bestehende Muster), Layout bricht nicht; Screenshots bei 360 px (mobile-hell/-dunkel) zeigen Suchleiste, Trefferliste und Sprung ohne Umbruchprobleme. Desktop nutzt die bestehende Zweispalten-Aufteilung (Suche ersetzt die Listen-Spalte).
- **Hell/Dunkel:** Browsercheck lief in allen vier Kombinationen (360 px/Desktop × hell/dunkel) grün, Screenshots bestätigen gute Lesbarkeit von Markierung und Hervorhebung in beiden Themen.
- **Barrierefreiheit:** Suchfeld mit `label`/`sr-only`, Live-Region meldet Trefferzahl, Tastaturwege (`/`, Strg/Cmd+K, Escape zweistufig, Pfeiltasten zwischen Feld und Treffern) sind wie in der Spezifikation verlangt umgesetzt, Treffer sind echte Links. `<mark>` wird clientseitig aus Markern erzeugt, kein Server-HTML. Der axe-Lauf im Browsercheck zeigt für die neuen Abläufe keine neuen Befunde (die zwei gemeldeten Hints betreffen bestehende Menüs außerhalb dieser Änderung).
- **PWA:** Keine externen Schriften/CDNs hinzugefügt; Suchanfragen laufen über denselben `api`-Client wie der Rest des Moduls.
- **Sprachen:** Lange Übersetzungen werden durch `truncate` (Titel) bzw. `line-clamp-2 break-words` (Auszug) abgefangen; alle neuen Texte sind in `de.json` und `en.json` vorhanden und wurden laut Build-Bericht mit `scripts/i18ncheck` geprüft.

Nichts Blockierendes gefunden; der Browsercheck-Bericht (`.cache/browsercheck/r2/report.md`) bestätigt 12/12 grün ohne neue axe-/CSP-/Konsolenbefunde bei 360 px und Desktop, hell und dunkel.

Urteil: OK
