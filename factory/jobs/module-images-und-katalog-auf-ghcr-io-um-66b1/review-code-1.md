# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (im WT selbst gelaufen, Exit 0, Web-Tests 102/102)

Geprüft: Commit 858b354e7 gegen spec.md und build.md.

## Befunde
1. [niedrig] build.md, Release-Liste Schritt 7/8 – Die Reihenfolge stimmt (Push, öffentlich stellen, ohne Login prüfen, Pins per PR, signieren, Abnahme, externer Katalog, Codeberg zuletzt). Es steht aber nicht ausdrücklich da, dass der Pins-PR gemergt sein muss, bevor `scripts/catalog-sign` läuft. Die Doku sagt das mit der Begründung „damit catalog-sign dieselben Pins hat“ → In Schritt 7 ergänzen: „PR mergen, bevor signiert wird“. Nichts Gefährliches in der Liste: Der Token läuft nur über `--password-stdin`, die Löschung der Codeberg-Pakete steht erst nach der Abnahme.
2. [niedrig] build.md „Annahme der Spec stimmt nicht: Digests ändern sich“ – Das ist richtig. `modules/<id>` steht in `Dockerfile.inputs`, also ändert die `module.json` die Epoche. Die Folge (Abweichung von `packaging/module-images.json`, danach PR) ist in der Liste enthalten. Auch `docs/installation.md` beschreibt den Fall schon. Kein Handlungsbedarf, nur zur Kenntnis: Akzeptanzkriterium 6 („Datei unverändert“) gilt für diesen Job, die Datei wird erst im Release-Lauf angepasst.
3. [niedrig] core/internal/supervisor/{catalog,publishers,signedcatalog}_test.go – Die Abweichung von der Spec (Log-Prüfung nun auf `"ghcr.io"` statt `"codeberg.org"`) ist begründet und richtig: Sonst prüfte der Test nichts mehr. Die Fälle mit bewusst fremdem Host bleiben. Kein Handlungsbedarf.
4. [niedrig] packaging/pins_test.go `TestReleaseTagMissing` – Tabellengetrieben über zwei Registries (ghcr.io, `codeberg.org/acme/…`). Die Fälle decken alles aus Kriterium 5 ab: `not found`, `manifest unknown`, `name unknown` pushen. `denied`, `unauthorized`, Netzfehler, fremde Referenz und 403 ohne Referenz pushen nicht. Die Tests prüfen das Verhalten der Shell-Funktion, nicht ihre Implementierung. Kein Handlungsbedarf.

## Weitere Prüfungen
- Vollständigkeit: `git grep 'codeberg.org/oerm/vereinos-'` außerhalb von `factory/` ist leer. Die Treffer von `codeberg.org/oerm` sind bewusste Reste: Go-Modulname (`go.mod`, `architektur.md:121`, `sbom_test.go`, ldflags in `scripts/release:249`), Stockkarte-Links (`modules/imkerei/NOTICE`, README) und Forgejo-Workflows. Das passt zum Abschnitt „Nicht im Umfang“.
- `docker login codeberg.org` kommt nirgends mehr vor. `installation.md` nennt `docker login ghcr.io` mit `write:packages`, `--password-stdin`, den Absatz „Pakete öffentlich stellen“ und die Abnahme nach `docker logout`. Die Doku in `CONTRIBUTING.md`, `architektur.md`, `supervisor.md` und `supervisor-schnittstelle.md` ist stimmig.
- `manifest_test.go` (`TestImage`): ghcr.io-Beispiel und `codeberg.org/acme/x` sind gültig, und jede Image-Fehlermeldung nennt das ghcr.io-Beispiel (Kriterium 4).
- `packaging/module-images.json` ist unverändert. `scripts/release`: nur Kommentare geändert, die Logik ist gleich geblieben, Zugangsdaten werden nirgends gelesen.
- Goldens: Der Test vergleicht gegen die frische Ausgabe und ist im grünen `./scripts/check` enthalten, also stimmen die Goldens.

Urteil: OK
