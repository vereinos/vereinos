# Security-Review Runde 1

## Befunde
1. [niedrig] modules/imkerei/internal/store/quickchecks.go:180-193 – Wer an einem eigenen Volk Schreibrechte hat, kann mit einer fremden, ihm bekannten UUID über `409` gegen `201` erfahren, dass es diese Kennung schon gibt. Das gilt jetzt auch für Schnellkontrollen, bei Durchsichten gab es das schon vorher. Inhalt, Volk und Verfasser bleiben verborgen. Die IDs sind zufällige UUIDs mit 122 Bit und nicht erratbar. Die Spec nimmt das so hin („Eine fremde `id` verrät nur `409`“). → Keine Änderung nötig. In 2g sollte niemand Client-IDs aus der Warteschlange anderer Personen zu sehen bekommen, sonst könnte jemand eine ID vorher belegen und so eine `409` erzwingen.

## Ohne Befund geprüft
- Rechteprüfung vor dem Replay: `createInspectionTx` ruft `writableHive(…, RoleEditor)` vor der Abfrage der ID auf. `CreateQuickCheck` ruft `writableHive` bzw. `requireRole(…, RoleEditor)` vor der Abfrage der ID auf. Ein Viewer bekommt `403`, wer keinen Zugang hat `404`, und das auch bei Wiederholung (in `TestInspectionReplay`/`TestQuickCheckReplay` abgedeckt).
- Kein Leak über `200`: Eine Wiederholung braucht dasselbe `hive_id` (bei Schnellkontrollen auch `apiary_id`, aufgelöst über das Volk) und `created_by_sub` = Aufrufer. `NULL` als Verfasser ergibt `409`. Die Durchsicht liefert nur id/hiveId/status/date zurück. Die Schnellkontrolle wird über `s.QuickCheck` mit Leseprüfung neu geladen. `409` gibt einen festen Text ohne Inhalt zurück.
- Nichts doppelt: Beim Replay endet die Funktion vor INSERT, Beobachtungen, Aktionen, `applyFrameDelta` und `recomputeStatus`. `inTx` rollt bei `ErrReplay` zurück. Weil SQLite mit `_txlock=immediate` läuft, ist Prüfen und Einfügen bei parallelen Anfragen atomar. `InspectBatchHive` bricht bei `ErrReplay` die Transaktion ab und antwortet `409`, weil `ErrReplay` `ErrIDTaken` einpackt.
- Eingaben: `id` der Schnellkontrolle über `uuidField` (kleingeschrieben, `IsUUID`, sonst `400`). SQL nur mit Platzhaltern. Die Pfade im Client sind mit `encodeURIComponent` kodiert.
- Rollen im Stand-Modus: Die Route `round-page` zeigt ab `EDITOR` die Seite, sonst `ForbiddenPage`. Den Knopf am Stand gibt es nur mit `editHives(role)`. Maßgeblich bleibt der Server (Editor-Prüfung beim Speichern und Löschen).
- Browser-Speicher und Logs: kein `localStorage`/`sessionStorage`/IndexedDB, keine `console.*`, kein `innerHTML` im Diff. Keine neuen `slog`-Aufrufe. Fehlertexte aus dem Store enthalten weder Notiz noch Tags.
- Zufall: `newId()` nutzt `crypto.randomUUID`, sonst `crypto.getRandomValues` mit korrekten Bits für Version und Variante. Die Client-ID ist nicht personenbezogen.
- DSGVO: keine neue Datenart, `/vos/records`, `/vos/export` und `/vos/erase` unverändert, keine Migration.
- Modulgrenzen und Lieferkette: nur Modul-API, kein Kern-Paket, keine neuen Abhängigkeiten (weder `go.mod` noch `package.json` geändert).
- `go test ./modules/imkerei/...` grün.

Urteil: OK
