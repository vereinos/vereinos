# Security-Review Runde 1
## Befunde
1. [niedrig] docs/hilfe/de/finanzen-vier-augen.md:25 (en:25), docs/finanzen-verfahren.md:404 – Die ehrliche Liste des Freien nennt als Beispiel nur die Ausgabe „Fehlbetrag“, und der [Verein]-Hinweis für die Kassenprüfung lautet „Buchungen mit der Kategorie ‚Kassendifferenz‘ außerhalb einer Zählung“. Ein konkreter weiterer Weg fällt dadurch nicht auf: Eine Person bucht vor der Zählung eine gewöhnliche **Umbuchung** des Fehlbetrags von der LEDGER-Kasse auf eine Theke (OPEN_TILL). Danach geht die LEDGER-Zählung ohne Differenz auf (frei), und die Theke-Zählung kürzt bloß die Tageslosung (frei, nicht nachprüfbar, R3-f). Eine Umbuchung hat keine Kategorie „Kassendifferenz“, also greifen der Prüfhinweis und der geplante Später-Punkt hier nicht. Es gibt eine Spur (Belegnummer und Person im Kassenbuch), und die Spec lässt Buchungen bewusst frei. Deshalb kein Blocker. → In `#zaehlung` (de/en) und in Abschnitt 16 der Verfahrensdoku „Ausgabe oder Umbuchung, etwa auf eine Theke“ nennen. Den Prüfhinweis und den Später-Punkt (Prüfseite) um „Umbuchungen von einer Kasse mit Einzelaufzeichnung kurz vor einer Zählung“ erweitern.

## Ohne Befund geprüft
- **Sperre in `SaveCount`:** `four_eyes` wird in derselben Transaktion gelesen, die mit `_txlock=immediate` läuft (store.go:165). Der Schalter wird also mit Schreibsperre gelesen, ein Wettlauf mit dem Umlegen ist nicht möglich. Die Sperre greift genau bei `diff ≠ 0` und einer Kasse, die nicht OPEN_TILL ist. Sie steht vor `book` und vor dem INSERT, es wird also nichts geschrieben. Kippt der Schalter zwischen 202-Pfad und `RequestCountDifference` auf aus, entsteht nur ein harmloser Antrag.
- **Kassenart:** Ein Wechsel von LEDGER auf OPEN_TILL ist bei eingeschaltetem Schalter gesperrt (`patchAccount` mit `gatedPatch`, ACCOUNT_CHANGE). Ein Wechsel zwischen Antrag und Bestätigung ergibt über `mode` im Prüfwert `count_changed`. `applyCountDifference` verlangt außerdem `p.Mode == LEDGER` und `p.DiffCents ≠ 0`.
- **Andere Wege, die Differenz verschwinden zu lassen:**
  - `cash_counts` wird nur in `saveCount` geschrieben (grep). Es gibt eine Route (`POST …/counts`), und Eingangskorb, Entwurf und Import zählen nicht.
  - Eine Zählung ohne Differenz verändert den Kassenbestand nicht. Eine Zählung auf einen früheren Tag mit passendem Stand verschiebt also nichts, und die nächste heutige Zählung zeigt die Differenz wieder.
  - Kasse schließen: `not_counted`, solange der Antrag wartet. CLOSE_CASH_BOX steht unter Vier-Augen und überträgt den Buchbestand, nicht das Gezählte.
  - Jahresabschluss: `cash_counted` blockiert. Wird das Jahr trotzdem geschlossen (nach einer neuen Zählung ohne Differenz), ergibt die Bestätigung `count_changed` oder `year_closed`, über `checkYear` in `saveCount`. Eine Nachbuchung in ein geschlossenes Jahr ist nicht möglich.
  - Storno: REVERSE.
  - Festkasse und Anfangsbestand: OPEN_CASH_BOX und ACCOUNT_CHANGE.
  - Restore: `checkRestore` steht in `saveCount` und gilt bei Antrag und Bestätigung.
  - Die Theke kann kein Minus speichern (`takings_negative`).
- **Prüfwert:** `mode`, `book_cents` am Zähltag (`booked_on <= day`) und `last_count_id` (`lastCountOrder`) werden vor der Wirkung verglichen. Danach laufen alle Prüfungen von `saveCount` erneut, mit `in.BookCents = p.BookCents`, und das Ergebnis wird gegen `counted_cents`/`diff_cents` der Payload geprüft. Jeder Fehler rollt zurück, die Freigabe bleibt PENDING (Tests).
- **Bestätigung:** `saveCount` läuft innerhalb der `onPending`-Transaktion mit `requestedBy`. Zähl-Hash und Belegnummer kommen aus demselben Code, beim Antrag wird im SAVEPOINT keine Nummer verbraucht. `same_person` wird über `RequestedBy(sub)` und die DB-Trigger geprüft. Die Payload ist über `payload_sha256` an das Gezeigte gebunden, `account_id = object_id` wird im Modul und per CHECK geprüft. `decodePayload` ist strikt.
- **Rechte:**
  - `mayDecide` bekommt nur den neuen Fall `{buchen}|{bestaetigen}`, keine andere Aktion wird gelockert (`may_decide.json`).
  - Die Confirm-Route hat kein `partial`, deshalb bekommt eine reine Teilkasse 403/404. Mit einer zweiten Rolle bestätigt sie nur kraft `buchen`/`bestaetigen`, genau wie bei REVERSE.
  - Die Teilkasse sieht nur Anträge mit `object_id` in ihrem Scope (`withCountView` setzt `accounts`).
  - Zurückziehen geht nur bei eigenen Anträgen. Beantragen erfordert `ownAccount`.
  - `einrichten` allein und `abschliessen` allein sehen den Antrag nicht (`approvalVisible`).
- **Sichtbarkeit:** Stückelung, Beträge und Kategorienamen sehen nur Konten, die entscheiden dürfen, und die beantragende Person. Für `bestaetigen` ohne `lesen` ist das laut Spec bewusst so und vergleichbar mit REVERSE und CLOSE_CASH_BOX. Kategorienamen sind Vereinsdaten und liegen für Teilkassen ohnehin auf `partialAllow`.
- **Migration 0024 (→0025):** gegen 0023 gedifft. Geändert sind nur die Aktionsliste und die CHECK-Zweige für COUNT_DIFFERENCE (`length(object_id)=36`, `$.account_id IS object_id`, `$.counted_on` gültiger Tag). Indizes `approvals_pending` (unique je Aktion+Objekt PENDING), `approvals_state`, `*_sub` und die Trigger insert/immutable/retained sind wörtlich übernommen.
- **DSGVO:**
  - Zweck, Kategorien, Empfänger und Frist (1 Jahr) stehen in `docs/datenschutz/finanzen.md` und `/vos/records`.
  - Export und Erase laufen über die bestehende generische Behandlung von `approvals` (Test).
  - Die Benachrichtigung nennt nur das Kürzel (über `code.MatchString` geprüft), ohne Betrag und ohne `sub`.
  - Das Log enthält nur Routenmuster und Status (Test „Logs ohne Payload“).
  - Es gibt keinen KI-Aufruf.
- **Eingaben:** Die Payload entsteht serverseitig aus geprüftem `CountInput` (Stückelung `denominationsJSON`, Zeilen `linesTotal`/`book`, Begründung 1–140). SQL läuft durchgehend parametrisiert, Größenlimit `MaxApprovalPayload`.
- **Lieferkette:** keine neuen Abhängigkeiten (Go und web).
- **Tests:** `go test` für store, api und approvalnotice grün.

Urteil: OK
