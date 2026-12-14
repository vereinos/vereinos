# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund aus Runde 1 ist behoben (core/internal/backup/install.go). `checkRequestDir` gibt jetzt die per Lstat gefundene `FileInfo` zurück. Nach `openRequestDir` prüft `root.Stat(".")` Verzeichnis, Besitzer und `os.SameFile(checked, di)`. Erst danach wird das `defer root.Remove(name)` registriert. Wird der Ordner ausgetauscht, wird darin nichts gelesen, nichts gelöscht und nichts installiert, und der Fehler läuft als `ErrUsage` zurück. Dass der Path-Unit dann erneut anläuft, ist unkritisch, weil `oneshot` und die Anfrage im echten Ordner bleiben.
- `TestInstallRecipientDirSwapped` prüft die Lücke wirklich. Beide Temp-Ordner gehören derselben euid, also schlägt nur `SameFile` an, nicht die Besitzerprüfung. Der Test stellt sicher, dass die Datei im fremden Ordner bleibt und keine Empfängerdatei entsteht. `openRequestDir` ist eine Paketvariable, die nur Tests ersetzen, und sie ist nicht von außen erreichbar. Die Tests laufen mit `-count=1` grün.
- Servername auf dem Druckblatt und in der Identitätsdatei: `window.location.host` kommt aus dem URL-Parser des Browsers und kann weder Zeilenumbrüche noch Steuerzeichen enthalten. Im Druckblatt wird der Wert über i18n (`escapeValue: false`) als React-Textknoten gerendert und dabei von React escaped. In der Datei steht er als eigene Kommentarzeile `# server: …` vor der Schlüsselzeile. Eine zusätzliche Zeile oder ein HTML-Kontext lässt sich damit nicht einschleusen. Es geht nichts an den Server, und die Adresse ist kein personenbezogenes Datum im Sinne der DSGVO.
- Identität verwerfen: Die Rückfrage (`asking`) bleibt nur im React-State. „Schließen“ ruft `reset()` auf und setzt `pair` auf null. „Neu beginnen“ (`restart`) und „Seite neu laden“ (`reload`) laufen ebenfalls über `reset()`. Nirgends kommt `localStorage`, `sessionStorage` oder ein Netzwerkaufruf mit der Identität hinzu. Dass `kept` schon beim Klick auf Drucken oder Speichern gesetzt wird, betrifft nur die Bedienung, nicht die Sicherheit.
- Fehlerzustände: Die Oberfläche ordnet nur Server-Codes (`key_exists`, `invalid_recipient`) festen i18n-Schlüsseln zu und zeigt keine Interna. Der Terminalbefehl ist fester Text. Reauth und Terminalsperre auf dem Server sind unverändert.
- Statusseite: Die Fehlerfarbe und der Hilfelink für „Grund steht im Log“ sind reine Darstellung. Codes werden über `runCode` auf bekannte Werte begrenzt.
- Lieferkette: keine neue Abhängigkeit. Die Icons `RefreshCw` und `RotateCcw` stammen aus dem schon vorhandenen lucide-react.
- Tests: `go test ./core/internal/backup/` und `vitest src/pages/admin-backup.test.tsx` mit 17 Tests sind grün.

Urteil: OK
