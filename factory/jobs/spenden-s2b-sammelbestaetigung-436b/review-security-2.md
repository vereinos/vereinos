# Security-Review Runde 2

Geprüft: 470041b7 und b538d729 gegen review-security-1.md, maintainer-r9.md und build.md „Runde 2“.

## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 1 (Storno nach vereinfachtem Nachweis) ist behoben. `CancelDonation` (`store/donations.go:429`) prüft `donationProven` in derselben Transaktion nach `donationReceipted` und gibt `ErrAlreadyProven` zurück, die API antwortet mit `409 already_proven`. In der Datenbank sperrt zusätzlich der Trigger `donations_proven` (0005) jede Stornozeile auf eine nachgewiesene Zuwendung, auch an der Anwendung vorbei. Tests decken das in drei Schichten ab: Store, die Trigger-Tabelle in `store/s2b_test.go:137` und die API in `api/s2b_test.go:460`. Der README-Code ist ergänzt.
- `BANK_DEPOSIT`: `CheckProof` erlaubt jetzt genau `TRANSFER`, `DEBIT` und `BANK_DEPOSIT`. `CASH` (Vereinskasse) und `OTHER` bleiben `method_not_allowed`, das ist getestet in Store und API. Die Zahlart ist nur als Wert der Zuwendung neu. Kein anderer Pfad (Bestätigung, Lauf, Import) leitet daraus weitere Rechte ab. `donations_immutable` verhindert, dass eine Zuwendung nachträglich auf `BANK_DEPOSIT` umgestellt wird, und ein Storno übernimmt die Zahlart des Originals. Der Import ordnet nur `bareinzahlung`, `bank deposit` und `bank_deposit` zu, „bar“ und „cash“ bleiben `CASH`.
- Migration 0002 geändert: Das ist zulässig, weil `spenden` in `packaging/unreleased-modules` steht und noch in keinem Paket ausgeliefert wurde. Der CHECK von `donations.method` wird nur um einen Wert erweitert. Der Schritt mit `writable_schema` aus 470041b7 ist in b538d729 vollständig entfernt, die Store-Diffs enthalten keinen Schreibzugriff auf `sqlite_schema` mehr. Der Test prüft `integrity_check`, dass `BANK_DEPOSIT` angenommen wird und dass eine unbekannte Zahlart (`CHEQUE`) abgelehnt wird.
- Zeitraum Kalenderjahr: `CollectiveReceipt` gibt „01.01.JJJJ – 31.12.JJJJ“ aus. Bei Zuwendungen aus zwei Jahren bricht es mit einem Fehler ab. Da die Reihenfolge nach Tag vorher erzwungen wird, genügt der Vergleich der ersten mit der letzten Zuwendung. Der Jahres-Schnitt geschieht erst, nachdem `day()` jedes `ReceivedOn` geprüft hat. Die Auswahl in `receipts.go:342` beschränkt ohnehin auf ein Jahr, die Prüfung hier sichert das zusätzlich ab. Der Fehler fällt vor dem Speichern in der Render-Funktion der Transaktion an, es bleibt also keine Nummer verbraucht.
- `ErrPageTooLarge`: Liefert `409 too_many_donations` statt `500`. Der Fehler fällt in der Transaktion an, daher Rollback ohne Lücke in der Nummernfolge. Im Lauf wird er als `skipped` geführt, ohne Interna.
- `runSelect`: Die Rechte und die Begrenzung auf `MaxRunDonors` ausstellbare Spender bleiben. Die Kern-Abfragen laufen weiter in Blöcken zu höchstens 100 mit `coreCheckLimit`. Das Mehrlesen von bis zu 99 Anschriften je angebrochenem Block wird je Block mit `ADDRESS_READ_CORE` protokolliert. Die Anschriften bleiben nur im Request. Das ist datensparsam vertretbar und dokumentiert. Das Log enthält nur Anzahlen.
- Lieferkette: go.mod und go.sum unverändert.
- Tests: `go test ./modules/spenden/...` grün.

Urteil: OK
