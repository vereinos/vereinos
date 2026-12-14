# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff: `POST /api/prenotices/list` bleibt serverseitig an `RightCollect` gebunden, `GET /api/audit-report` und `/csv` an `RightRead` (`modules/beitraege/internal/api/server.go:247-249`). Die Oberfläche blendet nur aus, `/audit` ohne Lesen zeigt „Kein Zugriff“ (rights.test).
- Neues Feld `recollect_item_ids`: Es geht durch dieselbe Prüfung wie bei `POST /api/collections` (`selectReturns`, `store/returns.go:377 ff.`). Mehr als `MaxRecollect` oder doppelte IDs ergeben `400 invalid`, unbekannte oder nicht wieder einziehbare `409 recollect_invalid`. Alles läuft in der Transaktion, deshalb wird bei einem Fehler keine `LIST`-Zeile geschrieben (Tabellentest `TestPrenoticeListRecollect` grün). Der Body ist durch `MaxBytesError` begrenzt, unbekannte Felder werden abgelehnt, und die IDs gehen nur als Map-Schlüssel ein (kein SQL-Text).
- Log: Der Handler loggt weiterhin nur die Zahl der Zeilen, IDs oder Namen landen nicht im Log.
- Oberfläche/Dateien: Liste und CSV gehen nicht in den Query-Cache und in keine URL. Objekt-URLs werden in `openPrintout`/`saveFile` freigegeben, das Fenster wird vor dem `await` mit `opener = null` geöffnet, und bei blockiertem Popup geht keine Anfrage hinaus. `dispositionName` entfernt Pfadanteile sowie `.`/`..`.
- Kassenprüfung: Im Cache liegt nur der Bericht ohne IBAN und Namen, `sub` wird gekürzt und nicht aufgelöst. Der Referenz-Link wird mit `encodeURIComponent` gebaut, und `detail` geht als Text durch React (keine HTML-Injection). `since` wird über `q()` URL-kodiert.
- Rücklastschrift-Dialog: Die Änderungen betreffen nur die Oberfläche (Laden/Fehler/Sperre), am Server ändert sich nichts.
- DSGVO: Es gibt keine neue Datenart und keinen neuen Speicher. Der Nachweis bleibt die bestehende `prenotices`-Zeile.
- Lieferkette: Es gibt keine neuen Abhängigkeiten (Go und npm).
- `modules/beitraege/internal/crypt` ist unberührt. An Härtung, CSP und Container ändert sich nichts.
- Go-Tests `Prenotice|Audit` in `internal/api` liefen grün.

Urteil: OK
