# Modul-Images auf ghcr.io umstellen

## Ziel
Release 2026.12.5 ist das erste öffentliche Release und soll ohne Codeberg auskommen. Heute zeigen `module.json`, Pins, Release-Skript und Doku auf `codeberg.org/oerm/vereinos-<modul>`: Wird das Codeberg-Projekt gesperrt, lassen sich keine Module mehr installieren. Danach zeigt alles auf `ghcr.io/vereinos/vereinos-<modul>`, und der Maintainer hat eine kurze Liste für den Release-Lauf.

## Umfang
Bestand (per `git grep -n -i 'codeberg.org/oerm'`) und Entscheidung je Gruppe:

**A) Image-Adressen und Pins**
- `modules/{beitraege,chat,finanzen,imkerei,spenden}/module.json`: `"image": "ghcr.io/vereinos/vereinos-<id>"`. Die Modulversionen bleiben, denn der Repository-Name gehört nicht zum Image-Inhalt. Annahme: Der Digest bleibt gleich. Ändert er sich doch, schreibt `scripts/release` wie gewohnt neue Pins (PR auf `packaging/module-images.json`).
- `packaging/module-images.json`: unverändert. Die Datei enthält nur Version und Digest, keinen Host (geprüft).
- `scripts/release`: Der Ablauf bleibt (lokal bauen, `imagetools inspect`, Push, Digest vergleichen). Kopfkommentar und Fehlermeldungen nennen `docker login ghcr.io` (ergibt sich schon aus `${image%%/*}`, nur prüfen). `tag_missing` muss die Antwort von ghcr.io auf einen fehlenden Tag oder ein noch nicht vorhandenes Paket erkennen (`manifest unknown`/`name unknown`/`not found`). Alles andere, etwa `denied` oder `unauthorized`, bricht weiterhin vor dem Push ab. Das Skript liest, speichert und zeigt nie Zugangsdaten.
- Kommentare und Beispiele: `modules/chat/Dockerfile`, `modules/chat/README.md`, `docs/supervisor.md:491`, `CONTRIBUTING.md:220–223`.

**B) Prüfungen im Code.** Eine Allowlist für Registry-Hosts gibt es nicht: `manifest.ValidImage` (`imagePattern`) erlaubt jeden Host, und Supervisor, Store und Schema prüfen keinen Host. Codeberg bleibt also für Fremdanbieter erlaubt. Zu ändern:
- `core/internal/manifest/manifest.go:531`: Beispiel in der Fehlermeldung auf `ghcr.io/vereinos/vereinos-imkerei`.
- Neue Testfälle: `ghcr.io/vereinos/vereinos-imkerei` ist gültig, `codeberg.org/acme/x` bleibt gültig.
- `consentChanges` (`supervisor/update.go:485`) stuft einen Image-Wechsel als zustimmungspflichtig ein. Das bleibt so. Weil die Modulversionen gleich bleiben, bietet der Supervisor bestehenden Installationen (nur die Test-VMs) kein Update an. Dort laufen die Codeberg-Images weiter, bis neu installiert wird. Das ist bewusst so, weil es keine Nutzer gibt.

**C) Doku**
- `docs/installation.md:479, 507, 512`: `docker login ghcr.io` mit einem GitHub-Token (classic) mit `write:packages`, eingegeben über `--password-stdin`. Die Abnahme nutzt `ghcr.io/vereinos/vereinos-imkerei`. Neuer Schritt des Maintainers „Pakete öffentlich stellen“: Ein neues Paket ist auf ghcr.io zuerst privat. Unter github.com/orgs/vereinos/packages → Paket → Package settings → Change visibility → Public stellen und das Repository `vereinos/vereinos` verknüpfen. Öffentliche ghcr.io-Pakete lassen sich ohne Anmeldung ziehen. Prüfung nach `docker logout ghcr.io`: `docker buildx imagetools inspect ghcr.io/vereinos/vereinos-<id>:<v>`. Für Vereine ist keine Anmeldung nötig.
- `docs/architektur.md:94`, `docs/supervisor-schnittstelle.md:116,121`: Beispiele umstellen. Den Satz zum Go-Modulnamen (`architektur.md:121`) nicht ändern.

**Testdaten (mechanisch):** In Testdaten wird `codeberg.org/oerm/vereinos-<x>` durch `ghcr.io/vereinos/vereinos-<x>` ersetzt: `core/internal/supervisor/testdata/*` (Goldens werden neu erzeugt), `sdk/testdata/**`, `web/app/src/**/*.test.ts(x)`, `web/e2e/flows/core/*.spec.ts`. In `packaging/pins_test.go` bekommt `TestReleaseTagMissing` dieselben Fälle zusätzlich mit einer ghcr.io-Referenz. Tests, die bewusst einen fremden Host prüfen (`codeberg.org/x/y` in `supervisor_test.go`, `codeberg.org` in `catalog_test`, `publishers_test`, `signedcatalog_test`, `update_test`), bleiben.

**E) Katalog/Demo:** Im Repository gibt es keinen Testverein-Katalog. `testverein-katalog` liegt außerhalb und gehört in die Liste unten.

## Nicht im Umfang
- **D) Go-Modulname** `codeberg.org/oerm/vereinos`: Imports, ldflags in `scripts/release:248` und `Dockerfile.browsercheck:41`, `version.go`, `$id` der Schemas in `sdk/`, SBOM-Tests. Bleibt unverändert.
- `docker push` oder ein Login: Dieser Job veröffentlicht nichts.
- `.forgejo/workflows`, Codeberg Translate, Stockkarte-Links (`modules/imkerei/NOTICE`, `README`).
- Löschen der Codeberg-Pakete.

## Akzeptanzkriterien
1. `./scripts/check` ist grün.
2. `git grep -n 'codeberg.org/oerm/vereinos-'` findet nichts mehr. Ausnahme: ausdrücklich historische Sätze in der Doku, falls nötig mit „bis 2026.12.4“ gekennzeichnet.
3. `vos module validate modules/*/module.json` ist grün, und alle fünf Manifeste haben `image` = `ghcr.io/vereinos/vereinos-<id>`.
4. Ein Manifest-Test belegt: `ghcr.io/vereinos/vereinos-imkerei` und `codeberg.org/acme/x` sind gültig. Die Fehlermeldung nennt das ghcr.io-Beispiel.
5. `TestReleaseTagMissing` deckt ghcr.io-Referenzen ab: Bei `manifest unknown`/`name unknown`/`not found` wird gepusht. Bei `denied`, `unauthorized`, Netzfehler oder einer fremden Referenz wird nicht gepusht.
6. `packaging/module-images.json` ist unverändert, und `pins_test`/`write-catalog` sind grün.
7. `docs/installation.md` nennt `docker login ghcr.io` und den Schritt „Paket öffentlich stellen“. Hinweise auf `docker login codeberg.org` gibt es nicht mehr.

## Sicherheit & Datenschutz
- Es sind keine personenbezogenen Daten betroffen.
- Das Token gibt der Maintainer nur über `docker login --password-stdin` ein (Credential-Store von Docker). Es landet nie in einem Skript, Log, `dist/` oder in Git.
- Der Supervisor zieht weiterhin nur per Digest. Der Wechsel des Hosts ändert nichts am Vertrauensmodell (Pin im signierten Paket).
- Image-Wechsel bleibt zustimmungspflichtig (`consentChanges`).

## Vorbild
Home Assistant und YunoHost veröffentlichen ihre Add-on-/App-Images öffentlich auf ghcr.io und pinnen sie im Katalog. Von dort übernehmen wir: öffentliche Pakete unter der Org, mit dem Repository verknüpft, ohne Anmeldung ziehbar.

## Später
- Schritte für den Release-Lauf 2026.12.5 (Maintainer, nach diesem Job):
  1. Classic-Token mit `write:packages` anlegen, dann `docker login ghcr.io -u <github-name> --password-stdin`.
  2. `./scripts/release 2026.12.5` (pusht die fünf Images).
  3. Für jedes Paket `vereinos-<id>`: Visibility Public und Repository verknüpfen.
  4. `docker logout ghcr.io` und dann für jedes Modul `docker buildx imagetools inspect ghcr.io/vereinos/vereinos-<id>:<v>`: Der Digest ist gleich dem in `dist/2026.12.5/module-images.json`, und amd64 und arm64 sind vorhanden.
  5. Weicht `module-images.json` ab: Pull Request.
  6. Frische VM mit get.sh: Imkerei installieren, ohne `not_pinned`/`pull_failed`.
  7. `testverein-katalog` (extern) auf ghcr.io-Adressen umstellen und neu signieren.
  8. Codeberg-Pakete erst nach erfolgreicher Abnahme mit Hinweisseite entfernen.
- `scripts/release` prüft nach dem Push selbst, dass die Images ohne Anmeldung lesbar sind.
- Go-Modulname auf einen Vanity-Pfad der Projektdomain, ldflags und `$id` der Schemas.
- CI auf GitHub Actions.
- cosign-Signaturen für die Images.
