## Runde 1
Status: FERTIG
Commits: 50c9790e catalog-sign: keep the catalog importable by the floor core
Geändert:
- `packaging/catalog-floor` (neu): Untergrenze `2026.11.14`.
- `packaging/catalogfloor_test.go` (neu): `TestCatalogFloor` (Datei = genau `2026.11.14\n`, Anheben erzwingt bewusste Teständerung) und tabellengetriebenes `TestCheckFloor` (leer, zwei Zeilen, ohne Zeilenende, `v…`, `2026.11`, Monat 13, führende Null usw. abgelehnt).
- `scripts/catalog-sign`: unreleased-Prüfung, Untergrenze, Prüfung mit dem Tag, Weglassen, Probe-Import, Schutz der Testvariablen.
- `core/internal/supervisor/catalogsign_test.go`: `TestCatalogSign` umgebaut (Helfer `runCatalogSign`, `importCatalog`), 15 Teiltests inkl. echtem Tag.
- `CONTRIBUTING.md` „Katalog signieren“, `docs/supervisor-schnittstelle.md` „Signierter Katalog“ (Absatz Untergrenze), `docs/installation.md` „Neue Modul-Versionen ohne neues Paket“ (erst Kern, dann Katalog; Bedeutung der Meldung).
Prüfungen: ./scripts/check – grün (2 min 6 s; „→ test release-sign, catalog-sign (ssh-keygen of this system)“ lief, Teiltest `floor tag` lief mit dem echten Tag, nichts übersprungen außer dem vorhandenen „web: übersprungen (pnpm/node_modules fehlt)“). shellcheck v0.11.0 (Docker) grün.
Review-Punkte: – (Runde 1)

### Was catalog-sign jetzt tut (Schritt für Schritt)
1. Argumente, `module-images.json`, Ausgabeordner, allowed_signers, `ssh-keygen -Y` prüfen (wie bisher); öffentlichen Schlüssel lesen.
2. **Schutz der Testvariablen:** Ist `VOS_CATALOG_ROOT`, `VOS_ALLOWED_SIGNERS`, `VOS_CATALOG_FLOOR_VALIDATE` oder `VOS_CATALOG_FLOOR_IMPORT` gesetzt und steht der Schlüssel in `packaging/allowed_signers` des Repositorys (egal welcher Namensraum), Exit 2 „…are only for tests; unset them to sign with a release key“. Damit kann eine vergessene Variable einen echten Katalog nicht an Prüfung oder Vertrauensanker des Tags vorbeischleusen. Das Skript liest dafür nur den öffentlichen Schlüssel.
3. Schlüssel steht mit Namensraum `vereinos-catalog` in allowed_signers (wie bisher, sonst Exit 1 mit fertiger Zeile).
4. `packaging/catalog-floor` lesen: fehlt → Exit 1 „…does not exist“; nicht genau eine Zeile `YYYY.M.N` → Exit 1.
5. Alle Pins lesen (Zeilenform, Modul vorhanden, **Modul in `unreleased-modules` → Exit 1**, Version passt), Manifeste in ein Arbeitsverzeichnis `.cache/catalog-floor/run.XXXXXX/<id>.json` kopieren (trap räumt es bei jedem Ausgang ab). Keine Pins → Exit 2 wie bisher.
6. Tag `v<floor>` per `git -C <root> rev-parse refs/tags/v<floor>^{commit}`; fehlt er → Exit 1 „…is missing in <root>; run git fetch --tags (a shallow clone has no tags)“. Quellen per `git archive | tar -x` nach `.cache/catalog-floor/<floor>/` (Marker `.commit`; wiederverwendet, solange der Tag auf denselben Commit zeigt). Entfällt nur, wenn **beide** Ersatzvariablen gesetzt sind.
7. Ein Aufruf `scripts/go-run go -C .cache/catalog-floor/<floor> run ./core/cmd/vos module validate <alle Manifeste>`. Je Datei: `✓ <pfad>` → bleibt; `✗ <pfad>` → wird weggelassen, Meldung mit ID, Version und erster Fehlerzeile; weder noch (Go/Docker kaputt) → Exit 1, nichts signiert.
8. Bleibt kein Eintrag → Exit 2 „…takes none of the pinned manifests; nothing to sign“, keine Datei.
9. Katalog aus den verbliebenen Einträgen schreiben – byte-gleich zum bisherigen Format (`format:1`, dieselben Felder, Manifest roh eingebettet; im Test geprüft) –, signieren, mit `ssh-keygen -Y verify` prüfen (wie bisher).
10. **Probe:** `.json`/`.sig` in `run.XXXXXX/probe/` kopieren, `scripts/go-run go -C … run ./core/cmd/vos-supervisor catalog import … --signers packaging/allowed_signers --dir …/probe/state` (allowed_signers **des Tags**). Scheitert sie: Ausgabe des Supervisors auf stderr, `.json` und `.sig` gelöscht, Exit 1.
11. Bei weggelassenen Einträgen Zusammenfassung „N of M pinned modules signed, K left out (see above)…“, dann die ✓-Zeile.

Laufzeit (diese Maschine, ohne lokales Go, Docker): erstes Auspacken des Tags 0,1 s (35 MB); ganzer echter Lauf kalt 2,4 s, warm ~1,1 s (zwei `go run` im Container mit gemeinsamem Build-Cache von `scripts/go-run`). `TestCatalogSign` gesamt 1,4 s.

### Beispielausgabe (Teiltest `floor tag`: Pins von heute + `spenden 2026.11.14`)
```
catalog-sign: left out spenden 2026.11.14: needs a core newer than 2026.11.14: manifest: json: unknown field "self_service"
Signing file …/vereinos-catalog.json
Write signature to …/vereinos-catalog.json.sig
Good "vereinos-catalog" signature for release@vereinos with ED25519 key SHA256:…
catalog-sign: 2 of 3 pinned modules signed, 1 left out (see above); installations on 2026.11.14 or newer take the catalog
✓ …/vereinos-catalog.json and …/vereinos-catalog.json.sig signed, verified and imported by the supervisor of v2026.11.14; import them with vos-supervisor catalog import vereinos-catalog.json
```
Handprobe der Probe selbst (Validator per Ersatz „alles ✓“, Import echt aus dem Tag, spenden gepinnt): `vos-supervisor: catalog import: invalid signed catalog: module spenden: invalid manifest; nothing was changed` → `catalog-sign: the supervisor of v2026.11.14 refuses the catalog; removed …json and …json.sig`, Exit 1, beide Dateien weg.

### Was der Maintainer beim nächsten echten Signieren anders sieht
- Beim ersten Lauf eine Zeile „extracting v2026.11.14 to …/.cache/catalog-floor/2026.11.14“ und ein paar Sekunden mehr (Docker bzw. lokales Go nötig, Tag muss lokal vorhanden sein – sonst `git fetch --tags`).
- Mit den heutigen Pins (chat, imkerei) keine Weglassen-Meldung; sobald spenden festgelegt wird, die Zeile „left out spenden …“ und die Zusammenfassung „2 of 3 …“; spenden kommt dann erst mit dem nächsten Paket bzw. auf neueren Servern über den Paket-Katalog.
- Die Erfolgszeile sagt jetzt „signed, verified and imported by the supervisor of v2026.11.14“.
- Ein Pin für finanzen (unreleased) bricht mit Exit 1 ab.

### Tests (Abdeckung der Vorgaben)
`TestCatalogSign` (läuft in `./scripts/check` über das Host-Testbinary mit `VOS_TEST_RELEASE_SIGN=1`; im Go-Container wie bisher als Ganzes übersprungen, weil dort `ssh-keygen` fehlt – keine neue Top-Level-Skip):
- `signed`, `all compatible` (1): vollständig, Einträge byte-gleich, Import im aktuellen Supervisor.
- `one left out` (2, AK 3): Ersatz-Validator lehnt chat mit `unknown field "self_service"` ab → chat fehlt, Meldung mit ID/Version, imkerei byte-gleich, Signatur gültig (Import), Exit 0.
- `all left out` (AK 4): Exit 2, keine `.json`/`.sig`.
- `unreleased pin` (3, AK 2): Exit 1, keine Dateien.
- `probe fails` (4, AK 5): Exit 1, `.json`/`.sig` gelöscht.
- `no floor`, `floor of two lines`, `floor not a version`, `floor tag missing` (5, AK 6): Exit 1, nichts signiert; „git fetch --tags“.
- `test variables with a release key`: Schutz aus Schritt 2 (mit dem öffentlichen Schlüssel aus `packaging/allowed_signers`, ohne private Hälfte).
- `floor tag` (AK 7): echter Tag, echte `vos module validate` und `vos-supervisor` von v2026.11.14 via `scripts/go-run`; Test-Root ist ein `git init` mit `objects/info/alternates` auf das Repository und nur der Tag-Referenz (keine Historie kopiert). Übersprungen nur, wenn der Klon den Tag nicht hat (flacher Klon) – in diesem Repository läuft er immer.
- Bisherige Fälle (Namensraum fehlt, keine Pins, falsche Version) unverändert enthalten; `signedcatalog_test.go` unverändert grün (AK 8).

### Sicherheit
- Kein echter Schlüssel gelesen oder benutzt; alle Läufe mit `ssh-keygen` in `t.TempDir()`/Scratchpad erzeugten Wegwerf-Schlüsseln. Nichts signiert/veröffentlicht, kein Push, kein Tag gesetzt; der Tag wird nur per `git archive`/`rev-parse` gelesen.
- **Grenze der Injektion:** Für den echten Teiltest muss `VOS_ALLOWED_SIGNERS` auch die allowed_signers des Tags für die Probe ersetzen (sonst kann kein Wegwerf-Schlüssel die Probe bestehen). Das ist durch Schritt 2 abgesichert: Mit irgendeiner Testvariable wird jeder Schlüssel aus `packaging/allowed_signers` des Repositorys verweigert. Verbleibende Lücke, die keine Hintertür ist: Wer das Skript selbst ändert oder einen Release-Schlüssel nutzt, der (noch) nicht in `packaging/allowed_signers` steht, kann die Variablen setzen – ein solcher Schlüssel wird von keinem Server akzeptiert.
- Code aus dem Tag läuft wie jeder Go-Aufruf über `scripts/go-run` (gepinntes Image bzw. lokales Go); keine neue Abhängigkeit.

### Vorschlag Release-Hinweis (AK 9)
„Signierter Modul-Katalog: Er bleibt für Installationen ab 2026.11.14 nutzbar. Module, die einen neueren Kern brauchen, fehlen darin und kommen mit dem nächsten Paket. Lehnt `vos-supervisor catalog import` den Katalog mit ‚invalid manifest‘ ab, zuerst den Kern aktualisieren, dann den Katalog erneut einspielen.“
Bei einem späteren Anheben: „Installationen unter <X>: erst den Kern aktualisieren, dann den Katalog einspielen.“

### Vorschlag für den Maintainer (architektur.md nicht geändert)
`docs/architektur.md` erwähnt die Untergrenze nicht; falls dort der signierte Katalog beschrieben ist, könnte ein Satz ergänzt werden: „Der signierte Katalog bleibt für Kerne ab `packaging/catalog-floor` lesbar; `scripts/catalog-sign` prüft das mit dem Code dieses Tags.“

Hinweise für Reviewer:
- Pfade für `go-run`: Ohne lokales Go mountet `go-run` nur das Repository; deshalb liegen Tag-Quellen, Manifest-Kopien und Probe-Zustand unter `<repo>/.cache/catalog-floor/` und werden relativ zum Tag-Verzeichnis übergeben (`../run.XXXXXX/<id>.json`). `VOS_CATALOG_ROOT` darf außerhalb liegen, weil die Manifeste vorher kopiert werden.
- Zuordnung ✓/✗ über die exakt übergebenen Pfade; die Ersatzbefehle sprechen dasselbe Protokoll (`module validate <files>` bzw. `catalog import <file> --signers … --dir …`), so dass die Auswertung im Test mitläuft.
- macOS/Git Bash nicht ausgeführt (nur Linux); `go -C` braucht Go ≥ 1.20, das gepinnte Image hat 1.27. Der Supervisor prüft beim Probe-Import, dass der Zustandsordner dem aufrufenden Benutzer gehört (`go-run` startet mit `-u uid:gid`); unter Docker Desktop (macOS) ungetestet.
- `.cache/catalog-floor/<floor>/` bleibt als Cache liegen (~35 MB, in `.gitignore` über `/.cache/`).

## Runde 2
Status: FERTIG
Commits: 09eca3ea catalog-sign: run the floor code sandboxed and pin its commit
Geändert:
- `scripts/catalog-sign`: frischer Arbeitsordner je Lauf unter `$TMPDIR`, Tag-Code nur in Docker (Bau mit fester Go-Umgebung, Lauf ohne Netz/Capabilities/beschreibbare Wurzel), Prüfsummen-Abgleiche, Katalog aus den Originalen, Commit-Pin, find-principals nach dem Signieren, Weglassen auf stdout, Zielort erst nach bestandener Probe.
- `packaging/catalog-floor`: jetzt `2026.11.14 9c0a6852d09f49cea02bc674b02f994f735e23e6` (mit `git rev-parse 'v2026.11.14^{commit}'` ermittelt; `git cat-file -t` = commit, „packaging: pin beitraege …, from release 2026.11.14“).
- `packaging/catalogfloor_test.go`: Form `<version> <commit>` (40 oder 64 Hex), Vergleich mit dem Tag, wenn git und Tag da sind.
- `scripts/check`: `TestCatalogFloor` läuft im Host-Zweig mit (dort gibt es git und den Tag; im Go-Image fehlt beides, dann nur Formtest + Log).
- `core/internal/supervisor/catalogsign_test.go`: 25 Teiltests (10 neu), Helfer `tagRepo`, `commitOf`, `onlyFiles`, `sameFile`; toter Helfer `noFile` entfernt.
- `CONTRIBUTING.md`, `docs/installation.md`, `docs/supervisor-schnittstelle.md`: neuer Ablauf, Docker-Pflicht, Release-Hinweis für weggelassene Module, Verhalten alter Installationen, „mit Testvariablen signierte Dateien nie aufbewahren“.
Prüfungen: ./scripts/check – grün (1 min 45 s; Host-Zweig lief, shellcheck v0.11.0 Docker grün; nur „web: übersprungen (pnpm/node_modules fehlt)“ wie bisher).

### Ablauf von catalog-sign jetzt (Schritt für Schritt)
1. Argumente, Pins-Datei, Ausgabeordner, allowed_signers, `ssh-keygen -Y`, `sha256sum`/`shasum` prüfen; öffentlichen Schlüssel lesen.
2. Testvariablen gesetzt und `.pub` steht in `packaging/allowed_signers` des Repositorys → Exit 2 (Vorab-Prüfung wie bisher).
3. Schlüssel mit Namensraum `vereinos-catalog` in allowed_signers, sonst Exit 1.
4. `packaging/catalog-floor` lesen: genau eine Zeile `YYYY.M.N <commit>`, sonst Exit 1.
5. Arbeitsordner `mktemp -d "$TMPDIR/catalog-sign.XXXXXX"` (trap EXIT löscht ihn; HUP/INT/TERM → exit 1 → trap).
6. Pins parsen (Form, Modul vorhanden, nicht unreleased, Version passt). Die Pin-Liste bleibt in einer Shell-Variable (keine Datei); Kopien der Manifeste nach `$work/in/` nur für den Prüfer. SHA-256 von Pins, allen Manifesten, `$signers` und Repo-`allowed_signers` → Shell-Variable `before`.
7. Wenn mindestens ein Befehl des Tags echt läuft: `rev-parse refs/tags/v<floor>^{commit}` (fehlt → Exit 1 „git fetch --tags“), ≠ Commit der Datei → Exit 1 „points to …, but packaging/catalog-floor names …“. Kein `docker` → Exit 1 (siehe Entscheidung unten). `git archive --format=tar -o $work/src.tar <commit>` (über den Hash, nicht den Tag-Namen), dann `tar -xf` – Fehler beider Schritte werden erkannt (kein Pipe mehr).
8. Bau im Image von `scripts/go-run` (GO_IMAGE wird aus go-run gelesen, Digest-gepinnt): Quellen `:ro`, Ausgabe `$work/bin`, gemeinsamer Go-Cache; Umgebung fest: `GOENV=off GOFLAGS="-mod=readonly -buildvcs=false" GOTOOLCHAIN=local GOWORK=off CGO_ENABLED=0 GOPROXY=https://proxy.golang.org GOSUMDB=sum.golang.org GONOSUMDB= GOPRIVATE= GONOPROXY= GOINSECURE= HOME=/tmp`. Hier läuft nur die Go-Toolchain des Images, kein Code des Tags (kein cgo, kein generate).
9. `vos module validate` des Tags im Sandbox-Container: `--network none --read-only --cap-drop ALL --security-opt no-new-privileges --tmpfs /tmp`, `-u uid:gid`, Binaries `:ro`, Manifest-Kopien `:ro`. Danach Abgleich der Prüfsummen (Abweichung → Exit 1, nichts signiert, nichts geschrieben).
10. Auswertung ✓/✗/weder-noch wie bisher; Grund „unknown …“ → „needs a core newer than <floor>“, sonst „refused by the core <floor>“. Nichts übrig → Exit 2 mit eigener Meldung „…; nothing to sign“ (ohne usage-Zeile; ebenso bei leerer Pins-Datei).
11. Katalog aus den **Originalen** (`$root/modules/<id>/module.json`) nach `$work/sign/` – diesen Ordner sieht kein geprüftes Programm. Abgleich der Prüfsummen erneut.
12. `ssh-keygen -Y sign` und `-Y verify` auf `$work/sign/…`. Mit Testvariablen: `ssh-keygen -Y find-principals -s <sig> -f <repo>/packaging/allowed_signers` – Treffer → Dateien gelöscht, Exit 2. Prüfsummen von Katalog und Signatur → `signed`.
13. Probe: Kopien nach `$work/probe/in/` (`:ro`) mit den allowed_signers **des Commits** (bzw. `VOS_ALLOWED_SIGNERS`), Zustand in `$work/probe/state` (einziger beschreibbarer Mount). Scheitert sie → Exit 1. Danach Abgleich Originale und `signed`.
14. Zielort: `mktemp "$out.XXXXXX"` / `mktemp "$out.sig.XXXXXX"` (gleiches Dateisystem), kopieren, Prüfsummen gegen `signed`, dann bei ignorierten Signalen `mv .sig`, `mv .json`. Begründung der Reihenfolge: Beide Umbenennungen sind einzeln atomar; dazwischen gibt es kurz ein nicht zusammenpassendes Paar, das `catalog import` in jeder Reihenfolge ablehnt („nothing was changed“). Bleibt es (Absturz zwischen beiden), ist eine neue `.sig` neben der alten `.json` harmlos und sichtbar unfertig, während die `.json` die Datei ist, die man weitergibt. Vor diesem Schritt bleibt ein vorhandener Katalog bei jedem Fehler unangetastet.
15. stdout: `✓ … signed, verified and imported by the supervisor of v2026.11.14; left out: spenden 2026.11.14 (needs a core newer than 2026.11.14); import them …` (Exit 0, kein neuer Exit-Code).

### Entscheidung: ohne Docker abbrechen
`scripts/go-run` würde mit lokalem Go den Tag-Code direkt auf dem Host ausführen. catalog-sign ruft go-run deshalb nicht mehr auf, sondern `docker` selbst (Image aus go-run gelesen) und bricht ohne Docker mit Exit 1 ab: „Docker is needed: the code of v… runs only in a container without network, never on this system with the release key at hand“. Eine bereinigte Host-Umgebung (`env -u SSH_AUTH_SOCK …`) hätte nicht gereicht: Der Code liefe weiter als Maintainer mit Lesezugriff auf `~/.ssh` und Schreibzugriff auf Repository und Home. go-run selbst ist unverändert.

### Review-Punkte
Security:
1. [hoch] behoben: kein Cache, kein `.commit`; frisches Auspacken je Lauf in mktemp-Ordner außerhalb des Repositorys; Prüfer und Probe sehen nur lesbare Kopien und keinen Teil des Repositorys; Katalog aus Originalen; Prüfsummen vorher/nachher (Originale nach Prüfung, Bau und Probe; Katalog+Signatur vor/nach Probe und nach dem Kopieren an den Zielort). Die Frage „nur lesbar einbinden“ ist damit beantwortet: statt go-run (beschreibbares Repo) ein eigener `docker run` mit `:ro`-Mounts, ohne Netz.
2. [mittel] behoben: `packaging/catalog-floor` = Version + voller Commit, Skript und `TestCatalogFloor` vergleichen mit dem Tag, ausgepackt per Hash; feste Go-Umgebung im Container (Host-Variablen kommen nie hinein, auch nicht `SSH_AUTH_SOCK`); ohne Docker Abbruch.
3. [niedrig] behoben: find-principals nach dem Signieren, Exit 2, Dateien gelöscht; Vorab-Prüfung bleibt. Hinweis: Den Fall „falsche `.pub` neben dem privaten Schlüssel“ lehnt `ssh-keygen -Y sign` selbst ab („Public key … doesn't match private …“, ausprobiert); der neue Test nutzt deshalb eine Zeile mit Prinzipal-Liste (`other@example.org,release@vereinos …`), die die awk-Vorab-Prüfung nicht erkennt. CONTRIBUTING: „Mit Testvariablen signierte Dateien nie aufbewahren“.
4. [niedrig] behoben: weggelassene Module in der Erfolgszeile auf stdout; Exit 0; CONTRIBUTING-Absatz „Weggelassene Module gehören in den Release-Hinweis“. Aussage des Reviews am Code geprüft und bestätigt: `catalogImport` ersetzt den gespeicherten signierten Katalog ganz, `mergeCatalogs` nimmt bei fehlendem signiertem Eintrag den Paket-Eintrag (`signedcatalog.go:476-508`). Ergänzt in `docs/installation.md`: Eine installierte neuere Version bleibt (Update geht nie zurück, `update.go:265`), `updateOffer` bietet bei älterer Katalogversion kein Update an (`catalog.go:427-428`).
5. [niedrig] behoben: Bauen, Signieren, Verifizieren, Probe in `$work`; Zielort erst danach (Schritt 14); vorhandener Katalog bleibt bei Fehler, `set -e`-Abbruch und Signal unverändert; trap räumt `$work` und die Zwischen-Dateien neben dem Ziel.
Code (niedrig): 1 behoben (Archiv in Datei, dann tar); 2 erledigt (kein geteilter Cache mehr); 3 behoben (Meldung nur bei „unknown …“); 4 behoben (`nothing()` ohne usage-Zeile); 5 behoben (Test „checker checks nothing“); 6 erledigt (Probe-Signers: `VOS_ALLOWED_SIGNERS`, sonst die des Commits, sonst `$signers`; immer als Kopie in `probe/in`).

### Tests (Host-Binary, `VOS_TEST_RELEASE_SIGN=1 ../../../.cache/supervisor.test -test.run '^TestCatalogSign$' -test.v`)
`--- PASS: TestCatalogSign (3.34s)`, alle 25 Teiltests PASS, keiner übersprungen: signed, all compatible (mit altem Katalog am Ziel → ersetzt), one left out, left out on stdout, refused for another reason, all left out, **checker checks nothing**, **checker changes a manifest**, **checker changes the pins**, probe fails, **probe changes the catalog**, **killed during the probe** (Ersatz-Supervisor schickt dem Skript SIGTERM), unreleased pin, key without catalog namespace, no pins, pin for another version, no floor, floor of two lines, floor not a version, **floor without commit**, floor tag missing, test variables with a release key, **signed by a release key** (find-principals), **floor tag moved** (Tag in einem Test-Repo auf `9c0a6852^`), **floor tag** (echt, 2,25 s).
Jeder Teiltest prüft zusätzlich: `$TMPDIR` danach leer; bei Fehler am Zielort nur die alten Dateien mit altem Inhalt (bzw. gar keine), keine Zwischen-Dateien. Gegenprobe: Mit ausgeschalteten Prüfsummen-Abgleichen und ohne Signal-trap scheitern „checker changes a manifest/the pins“, „probe changes the catalog“ und „killed during the probe“.
`packaging.test -test.run 'TestCatalogFloor|TestCheckFloor' -test.v`: beide PASS (auf dem Host mit echtem Tag-Vergleich).

Ausgabe `floor tag` (echter Lauf, ohne lokales Go, Docker 29.1.3, warmer Go-Cache: **2,2 s** gesamt, davon Bau ~2 s, jeder Sandbox-Lauf <1 s):
```
catalog-sign: building vos and vos-supervisor of v2026.11.14 (9c0a6852d09f49cea02bc674b02f994f735e23e6)
catalog-sign: left out spenden 2026.11.14: needs a core newer than 2026.11.14: manifest: json: unknown field "self_service"
Signing file …/catalog-sign.qSNN3q/sign/vereinos-catalog.json
Write signature to …/catalog-sign.qSNN3q/sign/vereinos-catalog.json.sig
Good "vereinos-catalog" signature for release@vereinos with ED25519 key SHA256:…
catalog-sign: 2 of 3 pinned modules signed, 1 left out (see above); installations on 2026.11.14 or newer take the catalog
✓ …/vereinos-catalog.json and …/vereinos-catalog.json.sig signed, verified and imported by the supervisor of v2026.11.14; left out: spenden 2026.11.14 (needs a core newer than 2026.11.14); import them with vos-supervisor catalog import vereinos-catalog.json
```

### Restrisiko (Angreifer mit Schreibzugriff auf das Arbeitsverzeichnis/Repository)
- **Das Skript selbst, `scripts/go-run` (GO_IMAGE), `packaging/allowed_signers`, `packaging/catalog-floor`, Pins und Manifeste** sind Eingaben aus dem Checkout. Wer sie ändert, ändert, was signiert wird – das war vorher genauso.
- **`.git` und der Benutzer** (Konfiguration, `info/attributes`, Ersatzobjekte, Hooks, lose Objekte; `~/.bashrc`, `~/.ssh/config`, Docker-Konfiguration): *Berichtigt in Runde 3* – die frühere Aussage, das zeige `git status`, war falsch. `git status` zeigt Änderungen in `.git` und im Home-Verzeichnis nicht. Seit Runde 3 holt das Skript den Tag in ein frisches Repository und packt dort aus, Filter, Attribute und Ersatzobjekte des Checkouts wirken auf die Quellen des Tags also nicht mehr. Wer aber `.git` oder den Checkout beschreiben kann, kann ebenso das Skript, die Pins oder `catalog-floor` ändern. Schutz ist nur ein frischer Klon von Codeberg außerhalb der Fabrik-Ordner, in dem keine Agenten arbeiten (steht jetzt in CONTRIBUTING.md). Die Fabrik-Agenten laufen unter dem Benutzer des Maintainers und können das gemeinsame `.git` des Hauptcheckouts beschreiben.
- **Der Code des Tags** läuft nur noch ohne Netz, ohne Capabilities, mit nur lesbarer Wurzel und nur lesbaren Eingaben; beschreibbar sind nur `/tmp` (tmpfs) und bei der Probe der Wegwerf-Zustandsordner. Er kann das Ergebnis seiner Prüfung beeinflussen (✓ für ein unverträgliches Manifest melden, die Probe bestehen lassen) – dann signiert der Maintainer einen Katalog, den alte Server ablehnen; das ist ein Ausfall („nothing was changed“ auf alten Servern), keine Fremdsignatur. Er kann **nicht** ändern, was signiert wird (eigener Ordner, Prüfsummen), und erreicht weder `SSH_AUTH_SOCK` noch `~/.ssh` noch das Repository. Verbleibend ist die allgemeine Container-Grenze (Kernel-/Docker-Lücke; der Container läuft mit der UID des Maintainers, bei Docker mit Root-Daemon ist ein Ausbruch entsprechend gewichtig) – der Code des Tags ist zudem eigener, per Commit festgelegter Code.
- **Go-Cache** (`~/.cache/vereinos/go`, auch für `scripts/go-run`): Der Modul-Cache wird seit Runde 3 vor dem Bau mit `go mod verify` gegen `go.sum` geprüft. Den Build-Cache beschreiben auch Läufe aus Fabrik-Worktrees, und Go prüft dessen Einträge nicht. Ein vergifteter Eintrag kann `vos`/`vos-supervisor` des Tags verfälschen. Folge: Prüfung und Probe bestehen fälschlich, alte Server lehnen den Katalog ab. Das ist ein Ausfall, keine Fremdsignatur. Ein eigener Build-Cache je Lauf kostet etwa 7 s (gemessen 2,0 s gegen 9,3 s, auch in jedem Host-Lauf von `./scripts/check`), deshalb nur dokumentiert.
- **Ersatzbefehle der Tests** laufen ohne Container mit vollen Rechten; sie sind nur mit Testvariablen aktiv, und dann verweigert das Skript jede Signatur eines Release-Schlüssels (vorher und nachher). Ein Hintergrundprozess eines Ersatzbefehls könnte nach den Abgleichen noch Dateien ändern – nur im Testmodus relevant.
- **`$TMPDIR`**: Der Arbeitsordner ist `0700` (mktemp). Ein anderer lokaler Benutzer kommt nicht hinein; derselbe Benutzer schon – das ist der Maintainer selbst.

Hinweise für Reviewer:
- Ohne Docker kein Signieren mehr (vorher reichte lokales Go). Für den Maintainer heute ohnehin so (kein lokales Go).
- macOS/Git Bash nicht ausgeführt: `$TMPDIR` unter `/var/folders` ist bei Docker Desktop standardmäßig freigegeben; Git Bash über `pwd -W` und `MSYS_NO_PATHCONV=1` nur für `docker`. `sha256sum` oder `shasum -a 256` nötig.
- Die Probe nutzt jetzt `--dir /state/dir` in einem vorher mit 0700 angelegten Mount, damit der Supervisor den Zustandsordner als dem Aufrufer gehörend anlegt.
- Der echte Lauf baut die Programme bei jedem Aufruf neu (mit Cache ~2 s); ohne Cache lädt der Bau Module über `proxy.golang.org` (geprüft gegen `go.sum` des Commits und sumdb). Strenger (`GOPROXY=off`) funktioniert nur mit vollem Cache; da beim Bau kein Code des Tags läuft, ist das Netz dort vertretbar.

## Runde 3
Status: FERTIG
Commits: c94add82 catalog-sign: export the floor sources from a fresh repository
Geändert:
- `scripts/catalog-sign`: `rev-parse` im Checkout mit `--no-replace-objects`. Die Quellen kommen nicht mehr aus `git archive` im Checkout. Stattdessen: `git init --bare --template=` in `$work/git`, `git fetch --depth=1 --no-tags <root> refs/tags/v<floor>`, Tag dort erneut gegen den Commit prüfen, dann `git archive`. Alles über `fresh_git`: Subshell, eigenes leeres `HOME`/`XDG_CONFIG_HOME`/`GIT_CONFIG_GLOBAL`, `GIT_CONFIG_NOSYSTEM=1`, `GIT_ATTR_NOSYSTEM=1`, `GIT_NO_REPLACE_OBJECTS=1`, git-Umgebungsvariablen wie `GIT_DIR`/`GIT_CONFIG_PARAMETERS`/`GIT_ATTR_SOURCE` entfernt. Vor dem Bau `go mod verify`. Kommentare: Kopf (frisches Repository), Go-Cache, SIGKILL/Stromausfall zwischen den Umbenennungen ausgenommen.
- `core/internal/supervisor/catalogsign_test.go`: neuer Teiltest `floor sources` mit `filter` (`.git/info/attributes` `* filter=evil` plus `git config filter.evil.smudge`, der eine Markierungsdatei anlegt und `module` durch `EVIL` ersetzt) und `replace` (`git replace` des Blobs von `go.mod`). Beide prüfen zuerst, dass die Vergiftung bei einfachem `git archive` wirkt. Ein `docker`-Ersatz im `PATH` vergleicht beim Bau `go.mod` mit dem Original und bricht dann ab. Erwartet: „go.mod as committed“, die Markierung fehlt (Filter lief nicht), `$TMPDIR` leer.
- `CONTRIBUTING.md`: Auspacken aus frischem Repository. Neuer Absatz „Restrisiko: aus einem frischen Klon signieren“ (`git status` zeigt Konfiguration, Attribute, Ersatzobjekte, Hooks nicht; frischer Klon von Codeberg außerhalb der Fabrik-Ordner ohne Agenten; Tag gegen festgeschriebenen Commit; `go mod verify`; Build-Cache kann nur zu einem abgelehnten Katalog führen, mit Laufzeit). Weggelassenes Modul, das es nur im signierten Katalog gab: verschwindet.
- `docs/installation.md`: Modul nur im signierten Katalog verschwindet beim Weglassen aus dem Katalog, eine installierte Version läuft weiter.
- `build.md`: Restrisiko berichtigt (`.git`/Benutzer, Go-Cache).

Prüfungen: ./scripts/check – grün („✓ all checks passed“, shellcheck sauber; web übersprungen, pnpm fehlt). Host-Test `VOS_TEST_RELEASE_SIGN=1 supervisor.test -test.run '^TestCatalogSign$' -test.v`: 29 PASS (1 Eltern- plus 28 Teiltests, darunter `floor_sources`, `floor_sources/filter`, `floor_sources/replace`), 0 SKIP, 0 FAIL. `floor_tag` mit echtem Tag und Docker 2,95 s.
Gegenprobe: Mit dem alten `git -C <root> archive` schlagen `filter` und `replace` fehl („go.mod differs“). Mit `git --no-replace-objects -C <root> archive` besteht `replace`, `filter` schlägt weiter fehl: Der Filter läuft auf dem Host, der Inhalt ändert sich. `--no-replace-objects` allein reicht also nicht. Gegen `.git/info/attributes` hilft keine Umgebungsvariable (`GIT_ATTR_NOSYSTEM` betrifft nur die Systemdatei). Deshalb das frische Repository.

Review-Punkte:
- Security 1 (a) `--no-replace-objects`: behoben und darüber hinaus. Auspacken im frischen Repository, dort kein Filter, kein Attribut und keine Ersatzreferenz des Checkouts. Der Fetch prüft jedes Objekt per Hash (index-pack, Konnektivität). Der `upload-pack` im Checkout liest dessen Konfiguration, führt aber keinen Befehl daraus aus (`uploadpack.packObjectsHook` gilt nur aus System-/globaler Konfiguration, beide sind leer). Eine nachträgliche Prüfung der ausgepackten Dateien per `hash-object` gegen `ls-tree` ist deshalb nicht nötig und würde an `export-subst`/`eol` der `.gitattributes` des Baums scheitern.
- Security 1 (b) CONTRIBUTING.md: behoben (Absatz Restrisiko).
- Security 1 (c) build.md: berichtigt.
- Security 2 Go-Cache: `go mod verify` eingebaut. Eigener Build-Cache gemessen (+7 s je Lauf), nur dokumentiert (CONTRIBUTING.md, Skript-Kommentar, build.md).
- Code 1 SIGKILL: Kommentar im Skript ergänzt.
- Code 4 Modul nur im signierten Katalog: in docs/installation.md und CONTRIBUTING.md ausdrücklich.
- Code 2, 3, 5 (niedrig, optional, kein Text-/Doku-Befund): nicht Teil des Auftrags, unverändert.

Hinweise für Reviewer:
- Der Fetch aus einem lokalen Pfad nutzt `--depth=1` (rund 0,4 s, 10 MB), Alternates des Quell-Repositorys funktionieren (Testrepos nutzen sie).
- `git init --template=` (leer) legt keine Hooks oder Vorlagen an. `GIT_CONFIG_GLOBAL` zeigt auf eine leere Datei in `$work` statt auf `/dev/null`, wegen Git Bash. Nicht auf macOS/Git Bash ausgeführt.
- Ein Restrisiko bleibt, wie in CONTRIBUTING.md beschrieben: Wer Checkout oder Benutzer kontrolliert, kontrolliert die Signatur. Das Skript kann das nicht verhindern.
