# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- **Schwärzung auf dem Server:** `api/inboxdecide.go:74` setzt `reverse.approval_id` auf `nil`, wenn `!mayDecide(store.ActionReverse, sess)` gilt. Das passiert vor `writeJSON`, also auf dem Server und nicht in der Oberfläche. `mayDecide(REVERSE)` = `{buchen}` oder `{bestaetigen}` (`api/approvals.go:56`). Es gibt keine neuen Rechte und `mayDecide` bleibt unverändert.
- **Weitere Wege zur Kennung (nicht vorhanden für reine Leser):**
  - `GET /api/inbox` (`listInbox`): `InboxItem` hat kein Feld für eine Freigabe. `reverseTarget` wird nur beim Aufbau des Vorschlags (`store/inboxdecide.go:289`) und in `checkReverseFirst` aufgerufen.
  - `409 reverse_first` mit `approval_id` (`api/inboxdecide.go:46`) kommt nur aus `decideFail`. Das nutzen `bookInbox`, `matchInbox`, `ignoreInbox` und `decideInboxConflict`. Alle verlangen `lesen`+`buchen` (`api/server.go:440-443`), also ein Recht nach `mayDecide(REVERSE)`.
  - `GET /api/inbox/{n}/candidates` (Recht `lesen`) schluckt `ErrReverseFirst` und liefert keine Kennung (`store/inboxdecide.go:715`).
  - Fehlertexte und Logs: Es gibt keine neue Logzeile und keinen neuen Fehlertext.
  - `/vos/export` liefert nur die Daten der betroffenen Person und nur an den Kern.
  - Prüfseite `GET /api/years/{y}/audit` braucht `finanzen.pruefen`. Ein reiner Leser kommt dort nicht hin. Dass ein Prüfer im Prüfprotokoll Kennungen sieht, gab es schon vorher, und es ist im Rahmen seiner Rolle gewollt.
- **Wert der Kennung:** Ein reiner Leser kann mit der Kennung nichts anfangen. Alle Routen unter `/api/approvals` verlangen eines der `approvalRights` (buchen, bestaetigen, abschliessen, einrichten) (`api/server.go:395-398`), sonst gibt es `403`. `getApproval` und `cancel` prüfen dazu `approvalVisible` bzw. `mayAct` (Antragsteller oder `mayDecide`). Die Kennung ist eine zufällige UUID. Das alte Leck war deshalb nur eine Informationspreisgabe ohne Ausnutzungsweg, Schwere niedrig. Die Änderung schließt es passend zu `approvalVisible`.
- **`approval_pending` verrät nicht mehr als bisher:** Das Feld wird in `reverseTarget` mit derselben Abfrage gesetzt wie früher die Kennung (offen, nicht abgelaufen). Es gilt `approval_pending` ⇔ früher `approval_id != null`. Der Leser bekommt also genau ein Bit, das er vorher auch hatte, nur ohne die Kennung. Das Feld enthält keine Personendaten.
- **Tabellentest** `TestInboxReverseApprovalID`: Er prüft `lesen`, `lesen+buchen`, `lesen+bestaetigen`, alle Rechte, `teilkasse` allein (`403`) und `lesen+teilkasse` (Kennung `null`, weil `mayDecide` falsch ist). Er läuft über die Zustände „keine Freigabe“, „offen“ (zwei Zeilen und Freigaben, die richtige Kennung je Zeile), „gebucht“ und „abgelaufen“. `"approval_id":null` wird wörtlich im Body geprüft. Der Test ist aussagekräftig und lokal grün, ebenso `TestOpeningAuditDetail` und die Inbox-Tests.
- **Store-Test Anfangsbestand:** Es ist nur ein Test, Produktionscode ist nicht geändert. Es gibt keine Sicherheitswirkung.
- **Oberfläche und Fake:** `guidedOf` braucht die Kennung nicht mehr. Der Fake schwärzt wie der Server. Der Link führt weiter auf die Liste `/approvals`, die auf dem Server gefiltert wird.
- **Lieferkette:** Es gibt keine neuen Abhängigkeiten.
- **DSGVO:** Es gibt keine neue Datenart und keine Personendaten in Logs. Export und Löschung sind nicht berührt.

Urteil: OK
