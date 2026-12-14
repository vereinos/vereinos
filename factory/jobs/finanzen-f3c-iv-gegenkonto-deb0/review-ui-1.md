# UI-Review Runde 1
Geprüft: Diff web/, Quelle entry-list.tsx, HelpLink (page.tsx), Screenshots desktop-dunkel/hell und mobile-hell (04-lea-umbuchungen-auf-der-eigenen-kasse.png).

## Befunde
1. [niedrig] web/finanzen/src/components/entry-list.tsx:~95 – Linktext „Warum?“ steht in jeder betroffenen Zeile gleich; in einer Linkliste des Screenreaders mehrdeutig. WCAG 2.4.4 (AA) ist erfüllt, weil der Link im selben Absatz wie der erklärende Satz steht (Kontext programmatisch bestimmbar). → Optional: HelpLink um `ariaLabel` erweitern, z. B. „Warum? Buchung L3-2026-0001“ (wie `ledger.reverseLabel` beim Knopf), dann ist der Name je Zeile eindeutig.
2. [niedrig] entry-list.tsx:~93 – Der Hinweis ist `text-body-small` (12 px), obwohl er den fehlenden Knopf erklärt. Token und Farbe (on-surface-variant) sind korrekt, Kontrast laut Screenshot hell/dunkel ausreichend. → Optional `text-body-medium`; in der Tabelle nimmt die Spalte das auf (bricht um, Zeilenhöhe wächst nur um eine Zeile).
3. [niedrig] Screenshots – Der mobile Screenshot 04 zeigt nur den Seitenanfang, die Karte mit dem Hinweis ist bei 360 px nicht zu sehen. Aus dem Code: Karte ist `flex-col`, der Absatz bricht um, `-my-3` hebt nur den Außenabstand des 48-px-Links auf (Trefferfläche bleibt 48 px), kein Überlauf zu erwarten. → Screenshot nach unten scrollen/Element-Screenshot ergänzen, damit der Umbruch belegt ist (Finnisch/Deutsch lange Texte brechen über normalen Zeilenumbruch).

## Geprüft ohne Befund
- Tokens: nur `text-body-small`, `text-on-surface-variant`, vorhandene HelpLink-Klassen; keine festen Farben, keine Inline-Styles; HelpLink wiederverwendet.
- Desktop (Screenshot dunkel): Aktionsspalte nimmt den Hinweis zweizeilig auf, Link „Warum?“ sauber in der zweiten Zeile, keine horizontale Rolle, Zeilen angenehm hoch.
- Link-Ziel: `/hilfe/finanzen-teilkasse#umbuchung` existiert (docs/hilfe/de/finanzen-teilkasse.md, Abschnitt „Umbuchung stornieren {#umbuchung}“) und nennt den Satz wörtlich; en-Seite vorhanden.
- Fokus: Hinweis ist Text, nur der Link ist fokussierbar; Reihenfolge Tabelle/Karte in DOM-Reihenfolge, sichtbarer Fokusring (outline-3) vom HelpLink. Kein Knopf wird durch Text ersetzt, ohne dass der Grund dabei steht.
- Information nicht nur über Farbe; Link öffnet in neuem Tab (bestehendes HelpLink-Muster, rel gesetzt). Ohne Core-URL entfällt der Link, der Satz erklärt sich selbst. Keine externen Ressourcen, offline unkritisch (Hinweis ist lokal).
- i18n: de + en vorhanden; entfernter `reverse.pairScoped`-Text in beiden Sprachen konsistent.

Urteil: OK
