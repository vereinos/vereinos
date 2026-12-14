# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- review-security-1 #1 ist behoben. `Options.Now` (Standard `time.Now`) wird in `forger` verwendet, und Chat (`t0`) und Imkerei (`e.now`) übergeben ihre Testuhr. Das gefälschte Token unterscheidet sich damit nur in der Signatur. Der neue Fall „all but the signature checked“ (`claimsOnly`: prüft Header, iss, aud, htm, vos_path, iat/exp zur festen Uhr, die Signatur aber nicht) erwartet 4 Fehler und sichert so ab, dass der Konformtest eine fehlende Signaturprüfung findet.
- review-security-1 #2 ist behoben. `excluded`/`reincludes` meldet `!`-Regeln nach der letzten Ausschlusszeile, wenn sie denselben Pfad, einen Pfad darunter oder ein Verzeichnis darüber wieder einschließen, auch mit Wildcard pro Ebene und mit führendem oder abschließendem `/`. `TestExcluded` deckt diese Fälle tabellengetrieben ab. Nicht erkannt werden Muster mit `**` über mehrere Ebenen und Wildcard-Muster unterhalb des Pfads, etwa `!modules/*/internal/fakecore/x`. In build.md ist das offen benannt. In den heutigen Allowlists kommt keines davon vor, und `TestNotInPrograms` schließt die Testschlüssel weiterhin aus jedem ausgelieferten Binary aus. Einen konkreten Fehlerfall gibt es also nicht.
- `sdk/vosauth/call.go` hat nur einen Kommentar dazubekommen, die Logik von `allowed` ist unverändert.
- Der Kommentar am Import von `vosauthtest` in `conformtest` ist inhaltlich richtig: `conformtest` wird nur aus Tests importiert, und der Wächter prüft das.
- Keine neuen Abhängigkeiten, keine personenbezogenen Daten, keine Logausgaben. Geändert wurde nur Test- und SDK-Testcode, Produktionspfade sind nicht betroffen.
- Eigener Testlauf grün: `go test -count=1` für `sdk/vosauth/...`, `sdk/vosconform/...`, `modules/chat/internal/vos` und `modules/imkerei/internal/api`.

Urteil: OK
