# Code-Review Runde 1
Prüfungen: `./scripts/go-run go test ./core/cmd/vos-testcore/...` grün (ok). `./scripts/check` nicht erneut gelaufen (Maschine ausgelastet); der Build meldet es grün mit `# skipped 0`. Probe-Merge mit main (`git merge-tree`): sauber, keine Konflikte.

## Befunde
1. [niedrig] factory/backlog.md (Eintrag F9) – Der Hinweis „das Modul darf unter `/group/` nichts anbieten, das die Browserprüfung erreichen soll“ steht nur in `docs/browserpruefung.md`, nicht dort, wo der F9-Job startet. Zieht F9 eine Seite unter `/group/` ein, gehen die Anfragen still an die Prüfseite → einen Satz in den F9-Eintrag oder dessen Spec aufnehmen (Weiche gilt nur für Pfade ab `/group/`, `/` und `/groupe` bleiben beim Modul). Kein Blocker.
2. [niedrig] core/cmd/vos-testcore/selftest.go:86 – `/group/nav.css` ist als eigene Route neben `GET /group/{rest...}` registriert; das ist in Go 1.22+ Mux korrekt (spezifischeres Muster gewinnt), der Test deckt es ab. Kein Handlungsbedarf, nur zur Kenntnis.
3. [niedrig] core/cmd/vos-testcore/testcore.go:316 – Die Weiche hängt an `f.Ingress.Path` der Vorlage. Mit einem Pfad ohne abschließenden Schrägstrich würde `HasPrefix` auch Geschwisterpfade abfangen. Die jetzige Vorlage hat `/group/`, der Test `/groupe` sichert das ab. Kein Handlungsbedarf.

## Bewertung der Schwerpunkte
- Ursache: plausibel und belegt (Reproduktion, Bericht; Schritt „Kassenbericht“ kam erst in K-F1 Runde 2 und lief danach nur mit dem Standardmodul). Erklärung in build.md stimmig.
- Behebung: minimal und nur im Testkern (5 Dateien, +79/−7; kein Produktivcode, kein Modul, nichts unter `packaging/`; Fixtures, Ablauf, `scripts/browsercheck` unverändert). Zweiter `ingress.New` statt Eingriff in `core/internal/ingress` ist vertretbar; Header, CSP und Fehlerseiten entstehen wie bei den anderen Prüfseiten. `Close` schließt beide Proxys; Host-Vergleich mit `EqualFold` und Port korrekt.
- Test `TestGroupFixturesWithTheAnchorUnderTest`: tabellarisch, prüft Verhalten (Seite oder Modul, Status, Großschreibung des Hosts, 404 unter `/group/`, Abgrenzung `/`, `/groupe`, Stylesheet-Pfad und MIME). Ohne die Weiche scheitert er. Aussagekräftig.
- Annahme „finanzen bietet unter `/group/` nichts an“: laut Build per grep geprüft. F9 (provides.group im eigenen Manifest, Seite „/“) kollidiert nicht: `bar[0].Group` kommt weiter aus der Vorlage, die Weiche trifft nur `/group/…`. Die Seite „/“ bleibt beim echten Modul. Risiko nur, wenn F9 später Pfade unter `/group/` einführt (siehe Befund 1).
- Doku: `docs/browserpruefung.md` beschreibt das Verhalten (AK 5) und die Einschränkung für das Modul; Zeile `sdk/group` um „Kassenbericht“ ergänzt. Ausreichend.
- Konfliktrisiko: main hat seit dem Abzweig `testcore.go`, `oidc.go`, `register.go`, `testcore_test.go` und `docs/browserpruefung.md` geändert, also dieselben Dateien wie dieser Job. Der Probe-Merge ist trotzdem sauber; vor dem Merge dennoch `go test ./core/cmd/vos-testcore/...` auf dem Merge-Stand laufen lassen. Die Doku-Zeilen (Menügruppe, `sdk/group`) sind lange Tabellen-/Listenzeilen und konfliktanfällig, falls weitere Jobs sie anfassen.
- AK 1–3 (browsercheck finanzen, Standard, spenden, `--core`) laut Build grün; vom Review nicht erneut ausgeführt (Docker, Maschine ausgelastet).

Urteil: OK
