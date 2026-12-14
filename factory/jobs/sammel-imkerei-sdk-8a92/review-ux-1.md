# UX-Review Runde 1

Der Sammeljob ist überwiegend SDK/Backend-Arbeit (vosauthtest, CallGuard, Konformtest, Leaflet-Wächter). UX-relevant ist nur Punkt 5: die Chat-Hinweiszeile unter dem Composer-Eingabefeld.

## Befunde

Geprüft: `web/chat/src/components/composer.tsx`, `web/chat/src/files.test.tsx`.

- Es steht jetzt höchstens eine Zeile unter dem Feld (`fileLine = failed.length > 0 ? 'failed' : uploading ? 'wait' : null`). Gescheitert geht vor Warten, das ist die richtige Priorität: Senden ist bei Fehlern ohnehin gesperrt, der Fehlertext ist die handlungsrelevantere Information.
- `aria-describedby` zeigt nur die sichtbare Zeile, keine verwaiste Referenz mehr auf ein unsichtbares Element. Gut für Screenreader-Nutzer.
- Keine neuen i18n-Schlüssel, bestehende Texte (`files.wait`, `files.failed`, `files.failedRetry`) werden unverändert weiterverwendet.
- Die Chips zeigen weiterhin den Fortschritt je Datei einzeln, die Textzeile bleibt eine Zusammenfassung – keine Informationsredundanz, keine doppelte Eingabe oder Rückfrage nötig.
- Test deckt genau den in der Spec geforderten Fall ab (eine gescheiterte + eine ladende Datei → nur „failed“ sichtbar; nach Entfernen der gescheiterten Datei → „wait“ erscheint, `aria-describedby` folgt).

Keine Befunde mit hoch oder mittel. Die übrigen Diff-Teile (vosauthtest, CallGuard, conformtest, Leaflet-Wächter, Dockerfile.dockerignore) betreffen keine Oberfläche, CLI-Ausgaben oder Texte für Menschen – nicht betroffen.

Urteil: OK
