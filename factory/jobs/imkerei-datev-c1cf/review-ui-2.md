# UI-Review Runde 2
Geprüft: Commit 817d937 – `datev-export.tsx`, `datev-settings.tsx`, `sale-list.tsx`, `settings.tsx`, `confirm-dialog.tsx`, `useDatevExport` (statische Durchsicht; `browsercheck` nicht ausgeführt).

## Befunde
1. [erledigt] Runde-1-Befund 1 (Kontenrahmenwechsel verwirft Eingaben): datev-settings.tsx:176/207 – Auswahl öffnet nun den gemeinsamen `ConfirmDialog` (natives modales `<dialog>`, Fokus auf „Abbrechen“, Escape bricht ab); Warnung „ungespeicherte Eingaben“ nur bei `dirty`. Das Auswahlfeld bleibt kontrolliert, bei Abbruch bleibt der alte Rahmen.
2. [erledigt] Befund 2 (Zahl der übersprungenen Verkäufe): Zahl kommt jetzt aus `X-Imkerei-Skipped` (datev-export.tsx:72), Ausgabe in `role="status"`.
3. [erledigt] Befund 3 (Abschnitt bei „Hobby“): `DatevSection` nur bei `commercial` (settings.tsx).
4. [erledigt] Befund 4 / neu: Hilfetexte unter Berater- und Mandantennummer (datev-settings.tsx:196/199), mit Label und Fehlerverknüpfung.
5. [niedrig] datev-export.tsx:70 – Erfolgs-/Skip-Meldung bleibt nach einem Zeitraumwechsel nicht stehen (`key={query}` setzt zurück): gut. Der Fehler-Alert hat `role="alert"` und erscheint erst nach Klick; Knopf zeigt `aria-busy` und ist während des Ladens deaktiviert. Kein Handlungsbedarf.
6. [niedrig] datev-export.tsx:41 – Hinweis „ungeprüfte Konten“ als `Alert role="note"` mit Textlink (Unterstreichung, nicht nur Farbe) zu den Einstellungen; Link-Zielhöhe vermutlich unter 48 px (Fließtextlink, WCAG 2.2 Zielgröße AA durch Inline-Ausnahme gedeckt). Optional.

Positiv: nur Tokens/Klassen aus `web/ui` (`Alert`, `Button`, `text-body-*`, `text-primary`), keine festen Farben/Inline-Styles; Knopf volle Breite mobil, `medium:w-auto` am Desktop; Offline: Knopf deaktiviert mit `aria-describedby`-Grund, Dialog-Bestätigung ebenfalls offline-gesperrt mit Text; Fehlertexte als Sätze (Alert destruktiv, Text statt nur Farbe); alle Texte über i18n; kein Festbreiten-Layout, lange Texte (fi) und andere Schriften fließen um; keine externen Ressourcen.

Alle Runde-1-Befunde sind behoben oder neutral; keine Befunde „hoch“ oder „mittel“.
Urteil: OK
