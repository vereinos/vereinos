# UI-Review Runde 2
Geprüft: Commit 16265bcd (setup.tsx, charges.tsx, Locales, Hilfe-Link). Keine festen Farben, keine Inline-Styles, nur Token-Klassen und vorhandene Komponenten (`Field`, `Alert`, `HelpLink`).

## Befunde
1. [niedrig] web/beitraege/src/pages/setup.tsx (Block `key_unavailable`) – `role="status"` wird zusammen mit dem Text erst eingeblendet; manche Screenreader sagen so eingefügte Live-Regionen nicht an. → Region dauerhaft rendern und nur den Text einsetzen (optional).
2. [niedrig] web/beitraege/src/pages/charges.tsx (`closedMessage`, `Alert role="status"`) – gleiches Muster nach der Navigation, zudem bleibt der Fokus nach dem Seitenwechsel nicht auf der Meldung. → Optional Meldung mit `tabIndex=-1` fokussieren oder Live-Region im Layout halten.
3. [niedrig] web/beitraege/src/pages/setup.tsx – Fokus aufs erste Feld mit `aria-invalid` ist richtig umgesetzt (erst nach `busy=false`, Fehlerzeile per `aria-describedby` angebunden, in `Field` geprüft). Kein Mangel, nur Hinweis: Das Fehlerfeld nennt den Fehler beim Fokus vor, aber ein Fehler ohne Feld (`ChangeError`) bleibt auf dessen eigene Rolle angewiesen.
4. [niedrig] Hilfe-Link im Hinweis – `min-h-12` (48 px), sichtbarer Fokusring, `rel=noopener`, Icon `aria-hidden`: in Ordnung. Er öffnet in neuem Tab; der Linktext sollte das dem Screenreader mitteilen, falls nicht schon im Label (nicht geprüft).
5. [niedrig] Sprachen – `Intl.ListFormat(lang)` für die Liste fehlender Schritte ist sprachrichtig; lange Sätze (de/fi) laufen als Fließtext in Alert/`<p>` und brechen um. Kein Layoutrisiko erkennbar. Kürzel-Vorschlag nutzt nur lateinische Buchstaben, bei griechischen/bulgarischen/chinesischen Namen bleibt das Feld leer (gewollt, manuelle Eingabe möglich).

Keine Befunde „hoch“ oder „mittel“. Die Meldung auf der Sollliste und die Hinweise folgen keinem Farb-only-Muster (Text).
Urteil: OK
