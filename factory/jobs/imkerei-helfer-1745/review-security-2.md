# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 1 [hoch] ist geschlossen (modules/imkerei/internal/store/hives.go:249, `sameOwner`). Die Prüfung läuft in derselben Transaktion nach `requireRole` am Ziel. Damit ergibt ein nicht erreichbares oder nicht existierendes Ziel weiter `404` statt `403` oder `500`, und Fremde erfahren nichts über den Halter. `owner_sub` wird nirgends geändert (`UPDATE apiaries` setzt es nicht), also gibt es kein TOCTOU. `ErrOtherOwner` steht in `fail` vor dem allgemeinen `ForbiddenError`.
- Mein Wegwerf-Test aus Runde 1 lief erneut in einer Scratch-Kopie (`git archive HEAD`, danach gelöscht). Bernd zieht Annas Volk in seinen eigenen Stand: `403`. Danach ergibt `GET` durch Anna `200` und `DELETE …/permanent` durch Bernd `403`. Weitere Fälle: Ziel als gültige, aber unbekannte UUID → `404` (für Anna und Bernd). Anna in Dieters Stand ohne Freigabe → `404`. VIEWER an der Quelle → `403`. Fremder zieht in seinen eigenen Stand → `404`. Gleicher Stand → `200`. Bernd zieht sein eigenes Volk in Annas Stand → `403`. Der `/vos/export` von Bernd enthält danach nur sein eigenes Volk.
- Andere Wege, Daten eines Halters einem anderen zuzuordnen: `apiary_id` von `hives` ändert nur `UpdateHive` (PATCH und Archivieren). `CreateHive` vergibt die ID auf dem Server und verlangt die Rolle am Ziel. `apiary_members` ändert `apiary_id` nie. Stände wechseln `owner_sub` nicht. Weitere Tabellen mit Fremdschlüsseln gibt es nicht (Migrationen 0001/0002). `change` kann die Zeile nicht wechseln, denn `UPDATE … WHERE id = ?` nutzt die Pfad-ID.
- Verzeichnis-Verwerfen (directory.go:212–227, 262–270): `current()` verwirft Snapshot, ETag und `lastSuccess` nach `MaxAge`. `Run` prüft das jede Minute ohne Abruf, die Frist von 16 min in `/vos/records` und README stimmt also. `401`/`403` verwerfen sofort, `500` und Netzfehler behalten den Stand bis `MaxAge`. Nach dem Verwerfen geht kein `If-None-Match` mehr hinaus (`etag != "" && prev != nil`). Ein `304` ohne Stand gilt als Fehler. Ein Abruf, der vor dem Verwerfen begann und `304` bekommt, setzt den alten Stand wieder ein. Das ist zulässig, weil der Kern ihn damit als aktuell bestätigt. Alle Nutzer von `Snapshot` sind nil-sicher (`Name`, `Members`), `userName` ist dann `null`. Der Zustand ändert sich nur unter `c.mu`.
- Fail closed: Mit `ok=false` aus `current()` zählen Freigaben nicht (`TestCoreRefusesDirectory`, `TestFailClosedAPI`).
- Kein neuer Code mit Eingaben in SQL ohne Platzhalter, keine neue Abhängigkeit, keine Personendaten in neuen Logzeilen. Die Fehlermeldung von `ErrOtherOwner` enthält keine Interna.
- Tests: `go test -count=1 ./modules/imkerei/...` grün (Scratch-Kopie, `golang:1-alpine` über `./scripts/go-run`).

Urteil: OK
