# Code-Review Runde 3
Prüfungen: ./scripts/check – grün (auf 7c4d87708, Worktree sauber). Zusätzlich je 30 Wiederholungen ohne Fehler: die Sperr- und Zustimmungstests in `importgate`, `erasure`, `modules` und `TestList*` in `clubimport`. Den Browsercheck habe ich nicht wiederholt (laut build.md grün auf 7c4d87708), `go test -race` ist nicht gelaufen (Nebenläufigkeit nur gelesen).

Geprüft: Änderung 0933d4c92..7c4d87708.

## Stand der Befunde aus Runde 2
| Befund | Stand |
|---|---|
| Security 1, Herkunft | behoben: `LostTo` ist die eine Regel für Anzeige, Aufruf, Zustimmen und Abgleich; `PUT` verlangt `origin` |
| Security 2, 40 Sekunden | behoben: Frist im Speicher mit monotoner Uhr, Löschung läuft zum Ende der Sperre an |
| Security 3, Doku zum Alter der Antwort | behoben |
| Code 1, 80 Sekunden | entfällt |
| Code 2, wiederholte Warnung | behoben, `TestReconcileWarnsOnce` |

## Sperre
- **Nebenläufigkeit:** Die Sperre steht im Speicher, bevor die Schreibtransaktion abschließt; eine spätere Löschung sieht sie, eine frühere nimmt dem Speichern das Mitglied. `Release` ruft `ended` ohne gehaltenes Schloss, `Kick` blockiert nicht. `Release` eines alten Speicherns beendet keine neuere Sperre. `Purge` läuft in einer Schreibtransaktion und kann keine gerade entstehende Zeile treffen. `due` und der Aufruf fragen beide die Sperre, gesperrte Module füllen den Stapel nicht.
- **Neustart:** Restzeit, höchstens 40 Sekunden ab Start, auch bei zurückgestellter Uhr. Läuft die Frist ab, bevor `OnEnd` gesetzt ist, holt der erste Lauf des Arbeiters die Löschung ab.
- **Zeitgeber beim Stoppen:** Höchstens einer je Modul, höchstens 40 Sekunden. Er fasst die Datenbank nicht an, `Kick` in einen beendeten Arbeiter schadet nicht.
- **Ein Prozess:** `RunOnce` und `NewLocks` werden außerhalb der Tests nur im laufenden Kern benutzt, es gibt keinen zweiten Löschlauf ohne die Sperren im Speicher.

## Testkorrektur 7c4d87708
Richtig. Entfernt werden nur die Zeitstempel der Logzeilen bzw. das erwartete Pseudonym in der Anfrage an das Modul; die gesuchten Werte bleiben dieselben. Ein Datenleck wird dadurch nicht verdeckt.

## Befunde
1. [niedrig] core/internal/clubimport/lists_test.go:393 – Der Fall „no audit entry“ scheitert nach `LockTx`, prüft aber nur die Zeile in der Datenbank. Ohne das `Release` in `modulecall.go:112` bliebe der Test grün, das Modul wäre dann 40 Sekunden „busy“. → Zusätzlich `!e.s.lists.Locks.Locked("hunde")` prüfen.
2. [niedrig] core/cmd/vos-core/import_lists_wiring_test.go:455 – `expireLock` ersetzt `c.importLocks`, `c.erasure` behält die alten Sperren. Heute ohne Wirkung (der Test löscht nicht), ein späterer Test würde sich täuschen. → Kern mit `newTestCore` neu bauen oder die Grenze im Kommentar nennen.
3. [niedrig] core/internal/importgate/importgate.go:209 – Eine Zustimmung für `manual` bleibt so gespeichert, wenn das Modul später aus dem Katalog kommt (gleiche Liste, erneutes Zustimmen ändert die Zeile nicht). Wird danach wieder von Hand installiert, zählt sie erneut. Gleicher Anbieter, gleiche Liste, nur mit Serverzugang; die Person hatte einer Installation von Hand zugestimmt. → Kein Muss; sonst beim Abgleich die Herkunft der Zeile auf die geprüfte anheben.

## Geprüft ohne Befund
- Herkunft: Die von `GET /api/v1/modules` gezeigte Angabe und der Vergleich in `PUT` nutzen dieselbe Funktion; gespeicherte Werte passen zur `CHECK`-Bedingung der Migration; 0059 ist neu, die Spalte braucht keinen eigenen Schritt.
- Abgleich: ohne gespeicherte Herkunft wird nichts gelöscht, die Zustimmung zählt trotzdem nicht; die Grenze für Auftrag und Antwort bleibt gleich.
- Die beiden in build.md genannten Abweichungen sind nur strenger als gefordert und in der Doku beschrieben.
- Grenze „Uhr beim Neustart weiter vor als der Rest“: in `docs/import.md` genannt.
- Keine neue Abhängigkeit, kein toter Code gefunden.

Urteil: OK
