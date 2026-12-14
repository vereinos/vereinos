# UI-Review Runde 2
## Befunde
Prüfung der Nacharbeit (03ce139) gegen review-ui-1:
- Befund 1 (mittel, „Später“ in Schritt 2–4): behoben. `laterButton` steht in Schritt 2 (vor und nach dem Erzeugen), 3 und 4 (außer bei `done`, dort „Fertig“); Schritt 1 hat „Später“ und „Jetzt nicht“. Während des Wartens auf den Server bleibt der Dialog bewusst offen (`later` kehrt zurück, Knopf `aria-disabled`). Die Rückfrage „Identität verwerfen?“ ersetzt den Inhalt desselben `<dialog>` (kein verschachtelter Dialog), Fokus springt über `step="discard"` auf die neue Überschrift, Escape führt zurück zur Identität, beide Knöpfe mit Umbruch. Wer gespeichert, gedruckt oder bestätigt hat, wird nicht gefragt.
- Befund 2 (niedrig, doppeltes `role="alert"`): behoben, Rolle entfernt, Fehler laufen über `aria-live`-Bereiche.
- Befund 3 (niedrig, Icon-Farbe): behoben (`text-error` bei off/warning, admin-backup.tsx:172).
- Befund 4: kein Handlungsbedarf.
- Neue Fehlerknöpfe (Neu beginnen, Seite neu laden, Eintragen) nutzen Button, Icon mit `aria-hidden`, Text, `wrapButtonClass`; Befehl nur bei Timeout als `wrap-anywhere`-Code; Druckblatt mit Server in `break-all`. Nur Tokens, keine festen Farben oder Inline-Styles. Kein neuer Befund.
- Browsercheck 20261119T145323Z: core/backup 4/4 grün (Desktop und Mobil 360 px, hell und dunkel), 12 Tests, Exit 0, keine Konsolen-/CSP-Fehler. Hinweis: axe ungeprüft 8 (Hinweise, kein Fehler); Kontrast stammt aus M3-Paaren.
1. [niedrig] web/app/src/components/backup-setup-dialog.tsx:~170 – Der Rückfrage-Dialog hat keine eigene Kennung im Browsercheck-Kontrast; nur als Hinweis, kein Handlungsbedarf.

Urteil: OK
