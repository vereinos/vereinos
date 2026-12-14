# UI-Review Runde 1
## Befunde
1. [niedrig] web/imkerei/src/pages/year-report.tsx:~205 – Karten (`md:hidden`) und Tabelle (`hidden md:block`) liegen beide im DOM; beim Drucken auf schmaler Seitenbreite kann die Kartenansicht erscheinen. Vertretbar, da der Druck die Breite des Blattes nutzt → bei Bedarf `print:hidden`/`print:block` ergänzen.
2. [niedrig] web/imkerei/src/components/hive-moves.tsx:~82 – `aria-disabled` statt `disabled` hält den Fokus, aber `aria-disabled:opacity-38` ist ein reiner Farbhinweis; `aria-busy` ist gesetzt, Statusmeldung folgt. Ausreichend → keine Änderung nötig.
3. [niedrig] web/imkerei/src/components/queen.tsx:~270 – „Entfernen“ als Ghost mit `text-error`: Kontrast hängt am Token `error` auf `surface` (hell/dunkel); Icon plus Text, keine Information nur über Farbe. Durch browsercheck (axe) abgedeckt → nur im Blick behalten.
4. [niedrig] web/imkerei/src/pages/hive-form.tsx:~125 – Link „Umsetzen“ hat `min-h-12` (48 px), Tokens, Unterstreichung, Tastatur ok. Lange Übersetzungen (fi) brechen um, da kein `whitespace-nowrap`. Kein Befund.

Geprüft ohne Befund: keine festen Farben/Inline-Styles; nur Tokens; Karten mit `<dl>`, `break-words`, ab 360 px ohne Seitenrolle (laut build.md browsercheck grün); Fehler `role="alert"`, Erfolg `role="status"`, Fokus nach Rückgängig auf Überschrift (`tabIndex=-1`, `outline-none` nur programmatisch fokussiert); keine neuen externen Ressourcen; Offline: Rückgängig bleibt über `disabled` + Beschreibung gesperrt, „Umsetzen“-State nur online.
Urteil: OK
