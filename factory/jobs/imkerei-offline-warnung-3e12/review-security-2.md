# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 1 (mittel) ist behoben. `ownStore()` in `web/imkerei/src/lib/offline.ts` steht am Anfang von `saveApiaries`, `saveRound`, `saveHives`, `saveBatches` und `saveBatch`. Es verlangt, dass der Tab ein Konto gebunden hat (`boundAccount() !== null`) und dass `meta.account` genau dieses Konto ist. `refreshRounds` bricht bei abweichendem oder fehlendem Konto ab, bevor es `roundsAt` schreibt. Alle Stellen, an denen `putSnapshot` aufgerufen wird, laufen über diese Funktionen. `updateSnapshot` ändert nur einen schon vorhandenen Batch-Schnappschuss nach einem eigenen Schritt, und das Gate rendert bei `foreign` keine Formulare.
- Header-Absicherung der Schnappschuss-Abrufe: `apiaries`, `round`, `activeHives`, `batches` und `batch` senden `X-Imkerei-Account` mit dem gebundenen Konto. `keepAs` speichert nur, wenn der Tab nach der Antwort noch dasselbe Konto gebunden hat. Der Server prüft den Header in `apiWith` (`modules/imkerei/internal/api/server.go:345`) auch bei GET. Das geschieht nach der Sitzung und vor Recht und Handler, mit `ConstantTimeCompare`. Bei leerem oder mehrfachem Header antwortet er `412`. Damit ist der Fokus-Refetch eines alten Tabs der vorigen Person mit Bs Cookie geschlossen, und das Gate wird auch dann wirksam, wenn `/api/me` den Wechsel noch nicht gemeldet hat. Ohne gebundenes Konto (`readAs()` = `undefined`) geht kein Header mit, und es wird auch nichts gespeichert.
- Der Header-Wert ist der Konto-Hash, den der Server in `/api/me` liefert. Header-Injection ist nicht möglich, weil `fetch` CR/LF ablehnt und der Wert vom Server stammt. Er erscheint nicht in Konsole oder Logs.
- Für `412` bei GET gibt es keine Anmelde-Umleitung, die Umleitung gibt es nur bei `401`. Die Folge ist ein kurzer allgemeiner Fehler im alten Tab, wie im Build beschrieben. Daten werden dabei nicht offengelegt.
- Es entsteht kein Import-Kreis: `offline.ts` importiert `sync.ts`, aber `sync.ts` importiert `offline.ts` nicht. `ACCOUNT_HEADER` liegt jetzt in `api.ts`.
- Befund 2 aus Runde 1 (niedrig) ist behoben. Der Absatz „Restrisiko“ in `modules/imkerei/README.md` nennt jetzt auch `/queue` und den Chip mit Volk-, Stand- und Sammelnamen, wenn man offline öffnet oder ohne Netz neu lädt. Die Absätze „Konto“ und „Zwei Tabs“ beschreiben den neuen Header bei Schnappschuss-Abrufen zutreffend.
- Neue Tests in `foreign-entries.test.tsx`: Ein ungebundener Tab schreibt nichts, ein an ein anderes Konto gebundener Tab ebenfalls nicht, und ein alter Tab bekommt `412` ohne Schnappschuss. Bestehende Tests binden jetzt über `bindTab`, damit die Prüfungen der Datensparsamkeit weiter greifen. vitest `foreign-entries`, `offline` und `batch-offline`: 75 von 75 grün.
- Keine neuen Abhängigkeiten, keine Änderung an Backend, Kern, Leiste oder `sdk/`, keine neue Datenart, kein neues `console.*`.

Urteil: OK
