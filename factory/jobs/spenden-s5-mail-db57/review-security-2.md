# Security-Review Runde 2
Geprüft wurde nur die Nacharbeit (8650a445) und JOB/build.md „Runde 2“.

## Befunde
Keine.

## Ohne Befund geprüft
- **`description` in `GET /api/my` gehört nur dem eigenen Spender:** Die Bezeichnung kommt aus derselben Abfrage wie die übrige Liste: Unterabfrage `in_kind_details.details_enc` je `d.id`, `WHERE ownDonor` mit dem Mitglied aus `memberOf(sess)`, parametrisiert. Keine Eingabe aus Pfad, Query oder Body. `TestMyInKind` zeigt: M sieht „Pflegebett …“ und nie „Rasenmäher Nachbar“ von N, N sieht nur die eigene Bezeichnung.
- **Nur mit Schlüssel `ok`:** `keyOK := s.CheckKey() == nil`. `CheckKey` gibt nur bei `KeyOK` nil zurück, bei `key_unavailable` und `key_changed` also nicht. `inKindKey` wird nur bei `KeyOK` gesetzt (store.go:129-133). Ein Fehler beim Öffnen (AES-GCM mit AD `inKindAD(id)`) oder ungültiges JSON ergibt `nil`. Das scheitert geschlossen, es gibt keinen 500 und keine Fehlermeldung mit Inhalt. Getestet wurde der Fall ohne Schlüssel: Die Liste bleibt, `description` ist `null`.
- **Keine weiteren Sachangaben:** Nur `inKindText.Description` wird herausgegeben, nicht Alter, Zustand oder `valuation_note`. Die Negativliste im Test deckt „3 Jahre“, „gut, gebraucht“, Anschrift, Kaufpreis „200000“, „INVOICE“ und die fremde ID ab. Das deckt sich mit docs/datenschutz/spenden.md. Es entsteht keine neue Datenart, und `/vos/export` enthielt die Sachangaben schon bisher.
- **Logs und Audit:** In store/mine.go und api/mine.go gibt es kein `slog`. `logged` schreibt nur Muster, Status und Dauer. `GET /api/my` erzeugt keinen Audit-Eintrag (wie in Runde 1), der Klartext liegt nur im Arbeitsspeicher der Anfrage.
- **no-store:** `logged` (server.go:317) setzt `Cache-Control: no-store` und `nosniff` für alle Antworten. Für `/api/my` ist das getestet (mine_test.go:287).
- **Abschrift `SINGLE_IN_KIND`:** `MemberCopy` filtert weiter nur nach `id`, `state = ISSUED` und eigenem Spender, die Art spielt keine Rolle. Laut Test hat die Seite die Fußzeile „Abschrift …“, aber kein „Zweitschrift“ und schreibt genau einen `RECEIPT_SELF_VIEWED`. Ein fremdes Mitglied bekommt `404 not_found`, das sind dieselben 404-Regeln wie bei Geld.
- **Security 1 aus Runde 1 behoben:** `TestMineOtherRoutes` vergleicht jetzt die Muster mit `right == ""` per `slices.Equal` mit genau `GET /api/me`, `GET /api/my` und `POST /api/my/receipts/{id}/copy`.
- **Content-Length in `writeReceipt`:** `len(page)+len(footer)` zählt Bytes, nicht Zeichen. Bei Multibyte (Umlaute, „–“) wird also nichts abgeschnitten. Die Funktion schreibt genau diese beiden Slices und sonst nichts. Kompression oder ein Writer, der den Body verändert, gibt es nicht (`statusWriter` reicht nur durch). Das gilt für alle Aufrufer: Vorschau, Ausstellen, Druck/Zweitschrift, Nachweise, Abschrift. Die Tests der Druckpfade sind grün.
- **coredir, dasselbe Mitglied doppelt:** Das bleibt fail-closed. `p,p` ergibt `p`. `p,q` ergibt `""`. `p,q,p` ergibt `""`, denn `have == ""` ist ungleich `p` und bleibt deshalb `""`. Das Zusammenführen über Seiten nutzt dieselbe Regel. Ein leeres Pseudonym lehnt `decodeMembers` vorher ab, und `MemberOfSub` behandelt `""` als „keins“.
- **Oberfläche:** Die Bezeichnung landet über i18n-Interpolation als React-Textknoten, es gibt kein `innerHTML`.
- **Lieferkette:** Keine neue Abhängigkeit (nur `encoding/json` und `slices` aus der Standardbibliothek), keine Änderung am Manifest.
- **Tests:** `go test ./modules/spenden/...` ist grün.

Urteil: OK
