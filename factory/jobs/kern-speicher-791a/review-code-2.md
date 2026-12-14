# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (zusätzlich `go test ./core/internal/store/... -count=5` grün, keine Flakiness)

## Befunde
Keine Befunde der Stufe hoch oder mittel.

1. [niedrig] `core/internal/store/store.go:22-34` – `journal_size_limit(0)` ist eine neue, nicht in der Spec genannte Pragma. Sie ist aber die korrekte, minimale Antwort auf den Security-Befund aus Runde 1 (WAL-Reste trotz `secure_delete`), im Build-Protokoll begründet und im Kommentar sauber erklärt. Kein Änderungsbedarf.

Positive Beobachtungen:
- Der Security-Befund aus Runde 1 (mittel, WAL-Reste) ist korrekt behoben: `journal_size_limit(0)` ergänzt die bestehende `secure_delete(1)`-Pragma, der Kommentar an `pragmas` erklärt jetzt verständlich, warum beide zusammen nötig sind, ohne überflüssig zu werden.
- `TestDeletedDataLeavesNoTrace` prüft Verhalten, nicht Implementierung: Es fügt einen Marker ein, checkpointet (Vorbedingung: Marker steht in `core.db`), löscht, checkpointet, erzwingt einen WAL-Reset durch einen weiteren Schreibzugriff, checkpointet erneut und liest dann `core.db` und `core.db-wal` als rohe Bytes. Das deckt genau den in der Security-Review nachgestellten Fall ab und wäre ohne den Fix (laut Build-Protokoll per Gegenprobe verifiziert) rot.
- Der Test nutzt bewusst nur `PASSIVE`-Checkpoints (kein explizites `TRUNCATE`), sodass er tatsächlich das Pragma prüft und nicht einen manuellen Workaround; die Checkpoint-Hilfsfunktion prüft `busy == 0` und `logFrames == done`, also dass der Checkpoint vollständig durchläuft, statt das Ergebnis zu erraten.
- `TestPragmasOnEveryConnection` wurde korrekt um `journal_size_limit` = 0 auf beiden gleichzeitig gehaltenen Verbindungen erweitert (AK4 bleibt vollständig abgedeckt).
- `doc.go` dokumentiert knapp und korrekt, wann gelöschte Bytes verschwinden und dass `wal_checkpoint(TRUNCATE)` nötig ist, wenn die Löschung sofort wirksam sein muss (z. B. vor einer Dateisicherung) – das ist für künftige Lösch-Jobs (`/vos/erase`) eine sinnvolle, nicht überzogene Vorgabe.
- Keine neuen Abstraktionen, keine neue Abhängigkeit, keine Verhaltensänderung außerhalb des behobenen Lecks; die übrigen, in Runde 1 schon „niedrig“ eingestuften und bewusst beibehaltenen Punkte (`SetMaxIdleConns`, keine Rechte-Nachrüstung bestehender Ordner/Dateien) sind unverändert und weiterhin unkritisch.
- Ressourcen/Stabilität: Der zusätzliche Schreibaufwand entsteht nur beim WAL-Reset nach einem vollständigen Checkpoint und ist bei Vereinsgrößen vernachlässigbar; kein Polling, keine Blockade des Kerns durch dieses Paket.

Urteil: OK
