# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Shell-CSP (`modules/finanzen/internal/webui/webui.go`, `api/ui.go`): Die CSP bekommt nur `style-src 'self' <printout.StyleSource>` dazu. Es gibt kein `unsafe-*`, kein `blob:` oder `data:` in einer Direktive und keinen fremden Host. `script-src` und `connect-src` sind unverändert, `frame-ancestors 'none'` bleibt. `TestUICSP` vergleicht die ganze Zeichenkette. Außerdem prüft er, dass `printout.CSP` denselben Hash nutzt. Die `blob:`-Druckseiten erben die Shell-CSP, also bleiben Inline-Skripte darin gesperrt. Die Go-Tests für api, webui und printout sind grün.
- `openPrintout` (`web/ui/src/lib/printout.ts`, nicht geändert): Das Fenster öffnet im Klick, danach wird `opener = null` gesetzt. Schlägt das Laden fehl, schließt sich das Fenster. Die Blob-URL wird nach dem Laden widerrufen, wenn das Fenster zu ist, oder spätestens nach 30 s. Ein blockiertes Pop-up endet mit einem Fehler, bevor der Server angefragt wird.
- CSV-Download (`web/finanzen/src/lib/files.ts`, `lib/api.ts` `getBlob`): Die Datei kommt als Blob und landet nicht im Query-Cache. Die Object-URL wird einen Task nach dem Klick widerrufen. Der Server antwortet mit `Cache-Control: no-store` und `nosniff`, das ist vorhanden und durch Tests in `overview_test.go` abgedeckt. Der Dateiname wird im Client aus der Jahreszahl gebildet, Eingaben des Nutzers gehen nicht ein.
- Rechte: Alle vier Routen (`overview`, `overview.csv`, `overview.html`, `report`) prüfen `RightRead` auf dem Server (`server.go:195-198`). Die Oberfläche sperrt ohne `finanzen.lesen` die ganze App (`app.tsx`, `NoAccessPage`). `/overview` liegt innerhalb dieser Sperre. Die Jahreszahl in der URL ist eine Zahl (`pickYear`), Pfad-Injection ist damit ausgeschlossen.
- Datensparsamkeit: Typen und Seite der Übersicht enthalten nur Summen, Konto-, Kategorie- und Kostenstellennamen. Personen und Buchungstexte kommen nicht vor. Der laufende Bestand im Kassenbuch wird im Client aus Daten gerechnet, die dort schon geladen sind. Es gibt keine neue Route, keinen neuen Datenbestand und keine neue Frist.
- Kein `console.*` in den neuen oder geänderten Dateien, also auch keine Beträge in der Konsole. Kein `dangerouslySetInnerHTML`, Serverdaten zeigt React escaped an.
- Service Worker (`web/finanzen/public/sw.js`, nicht geändert): `/api` ist ausgenommen, gecacht werden nur Shell und Build-Dateien. Die neue App-Route `/overview` ist eine Navigation und bekommt nur die Shell.
- Modulgrenze und Lieferkette: Es gibt nur Modul-Code und `@vereinos/ui`, keine neue Abhängigkeit, `packaging/` ist unberührt.
- `wording_test.go` liest nur eine Datei im Repository über einen festen relativen Pfad. Das ist unkritisch.
Urteil: OK
