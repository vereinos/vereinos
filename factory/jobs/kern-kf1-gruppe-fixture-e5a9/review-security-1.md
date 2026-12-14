# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Umfang: Der Job-Commit 5525a80a ändert nur `core/cmd/vos-testcore/{testcore,group,group_test,selftest}.go` und `docs/browserpruefung.md`. `core/internal/*`, `modules/`, `sdk/`, `packaging/` und `scripts/` bleiben unberührt, Produktivcode des Kerns also auch.
- Release: `packaging/packaging_test.go` (Prüfung, dass kein Paketbestandteil `vos-testcore` nennt, ab Z. 622) ist unverändert. Der Testkern bleibt außerhalb von Release und .deb.
- Weiche in `Handler` (testcore.go): `groupProxy` gibt es nur, wenn eine Gruppen-Vorlage dieselbe ID hat wie das geprüfte Modul (`f.ID == m.ID`, also `finanzen`). Er greift nur bei `strings.HasPrefix(path, groupPath)` mit `groupPath` = Ingress-Pfad der Vorlage (`/group/`, aus der festen Testdatei, durch den Manifest-Loader geprüft) und nur am Host des geprüften Moduls (`isModuleHost`, Vergleich ohne Groß-/Kleinschreibung über Host mit Port). `/` und `/groupe` gehen weiter an das Modul, das zeigt der Tabellentest.
- Der zweite Proxy entsteht über das unveränderte `ingress.New`. Identitäts-Header, CSP und Fehlerseiten entstehen also wie beim Haupt-Ingress. Ziel ist nur der Upstream der Prüfseiten, keine neuen Rechte (`Rights` leer, wie in der Vorlage). Es gibt keinen Weg zu Docker, Host oder Supervisor.
- Eingaben: kein neuer Template-Eingang (`/group/nav.css` ist eine feste Datei, das Template bleibt `html/template`-artig mit festen Werten), keine Pfad- oder Header-Injection, keine Shell.
- Geheimnisse und DSGVO: keine Schlüssel, keine neuen Logs mit personenbezogenen Daten. Es gibt nur die erfundenen Testpersonen.
- Lieferkette: keine neue Abhängigkeit (nur `strings` aus der Standardbibliothek).
- `Close` schließt beide Proxys, es bleiben keine Verbindungen offen.
- `./scripts/go-run go test ./core/cmd/vos-testcore/` ist grün.
Urteil: OK
