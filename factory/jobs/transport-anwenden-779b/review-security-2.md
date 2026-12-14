# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund R1 „Katalog doppelt gelesen“ (TOCTOU) ist behoben. `transport.update` (core/internal/supervisor/transport.go:168-169) übergibt `version: u.Version`. `updateModule` (core/internal/supervisor/update.go:203-205) vergleicht die Version direkt nach dem eigenen Katalog-Lesen und vor der Pin-Prüfung, vor dem Lesen des Manifests, vor Backup/Pull/Docker und vor dem Update-Marker. Weicht die Version ab, kommt `catalog_differs` und nichts wurde geändert. Die freigegebene `plan_id`-Version und die eingespielte Version stimmen damit überein. `catalog_differs` steht in `codes.go`, ist in der Kern-Prüfung der Antwort erlaubt (modules/jobs.go:47) und wird in `vos stand apply` gemeldet (stand_apply.go:326). Der neue Test `TestUpdateModuleCatalogChanged` prüft: kein Docker-Aufruf, kein Pull, Version unverändert, kein `previous/`. Die CLI `vos-supervisor update` setzt `version` nicht, ihr Verhalten bleibt gleich.
- Die Prüfung läuft weiter unter der Modul-Sperre (`lockInstalled` in `transport.update`). Ein Parallel-Update desselben Moduls ist also ausgeschlossen. Bricht ein späterer Schritt mit `catalog_differs` ab, bleiben frühere Module auf der neuen Version, und das Backup aller Module liegt vor. Das ist dasselbe Verhalten wie bei jedem anderen Fehler mitten im Auftrag („Abbruch beim ersten Fehler“, siehe R1).
- Restgrenze „Digest-Tausch bei gleicher Version“ ist tragbar und kein Befund:
  - Der Plan und die Zustimmung des Admins binden nur Modul-ID und Versionen. Ein anderer Digest bei gleicher Version weicht von nichts ab, was der Admin gesehen hat.
  - Das eingespielte Image ist weiterhin per Digest aus `image.json` gepinnt (`not_pinned` sonst).
  - Rechte und Zustimmung prüft `updateModule` gegen das Manifest aus genau dem Katalog-Lesen, das auch den Digest liefert. Ein Rechte-Zuwachs ohne Zustimmung ist darüber nicht möglich.
  - Den Katalog zwischen den beiden Lesevorgängen zu tauschen, verlangt Schreibrecht auf das Katalog-Verzeichnis des Kern-Pakets (root bzw. Paketverwaltung). Wer das hat, kann den Katalog ohnehin vor dem Plan beliebig setzen. Das Zeitfenster bringt keinen Rechte-Gewinn.
  - Eine Bindung auch des Digests würde zusätzlich den Digest in Stand und Plan verlangen. Das ist eine fachliche Erweiterung, keine Sicherheitslücke.
- Gekürzte 202-Bestätigungsantwort (core/internal/transport/http.go:236-242): Weggefallen sind nur die konstanten Leerwerte `module:""` und `all:false`. `id`, `action`, `plan_id` und `expires_at` bleiben. Die Antwort geht nur an den aufrufenden CLI-Client (Token mit `core.transport.apply`), nicht an den Browser. Die WebSocket-Nachricht `confirm` und das Bestätigen mit `{"action","module","all","plan_id"}` ändern sich nicht. Ebenso bleiben Autorisierung, frische Sitzung, `plan_id`-Vergleich und Neuberechnung beim Bestätigen unverändert. `vos stand apply` liest nur `id` (mit `validHex` geprüft) und `expires_at` (stand_apply.go:184-190). Es werden keine zusätzlichen Daten preisgegeben und keine Prüfung entfällt.
- Übrige Änderungen (Verify-Text, docs/stand.md, docs/supervisor.md, `aria-labelledby` per `useId` im Dialog) sind ohne Sicherheitsbezug. Der Platzhalter-Text kommt fest aus dem Code, es fließt kein Pfad hinein. Die Oberfläche rendert weiterhin nur Text, kein HTML.
- Keine neuen Abhängigkeiten. Logs und Meldungen nennen nur Modul-ID und Versionen.
- `go test` für supervisor, transport und cmd/vos ist grün.

Urteil: OK
