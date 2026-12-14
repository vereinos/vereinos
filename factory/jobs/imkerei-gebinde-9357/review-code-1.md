# Code-Review Runde 1
Prüfungen: ./scripts/check – grün
## Befunde
1. [niedrig] modules/imkerei/internal/store/store.go (migrateOne) – Das Wiedereinschalten der Fremdschlüssel samt Nachprüfung und Verwerfen der Verbindung ist ausführlicher als nötig, aber korrekt (frischer Kontext, `ErrBadConn`, Fehler zusammengeführt). → Keine Änderung nötig.
2. [niedrig] modules/imkerei/internal/store/containers_test.go – AK2 prüft `foreign_keys` auf einer einzigen Verbindung (`SetMaxOpenConns(1)`); das ist so gewollt und kommentiert. Der Test deckt den Fall „Verbindung nach Fehler wieder mit FK“ damit sinnvoll ab. → Keine Änderung nötig.
## Bewertung
- migrateOne: feste Verbindung, `foreign_keys=OFF` vor BEGIN, `foreign_key_check` vor COMMIT (nur Tabellennamen im Fehler, keine Werte), Rollback bei Verstoß, `ON` per defer auch im Fehlerfall. Migrationen 0001–0015 enthalten laut grep keine kaskadenabhängige DML; der Test migriert 0001–0015 und danach 0016 durch denselben Pfad.
- 0016 folgt dem 12-Schritte-Verfahren (neu anlegen, kopieren, DROP, RENAME). Verweise der Kindtabellen lauten auf `jar_types` und bleiben beim Umbenennen von `_new` unverändert; es gibt keine Indizes, Trigger oder Views auf `jar_types`. CHECK 10–40000 und `kind` stimmen mit der Spec überein.
- AK1: Test mit Daten in jar_types, jar_type_parts, honey_fillings, stock_items, stock_movements; Vorher-/Nachher-Dump je Tabelle, `kind=jar`, `foreign_key_check` = 0, zweiter Start ändert nichts. Gut.
- AK2: Rollback, `user_version` 15, Marker-Tabelle weg, `foreign_keys`=1. Gut.
- AK3–AK6 (API-Tests), AK7 (netQuantity tabellengetrieben, Komma je Sprache), AK8 (vitest), AK9 (i18n-Test, grep ohne Treffer), AK10 (Doku) sind abgedeckt. Store/API/UI-Code entspricht der Spec; `kind` bei `inUse` änderbar, Füllgewicht fest.
- Abweichungen von der Spec: `packaging/module-images.json` war schon `{}`, daher nichts zu entfernen; unkritisch. Die Lose-Meldungen mit „jars“ bleiben als feste Schlüssel, in build.md begründet.
Urteil: OK
