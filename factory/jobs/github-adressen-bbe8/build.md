## Runde 1
Status: FERTIG
Commits: 13dd4b830 Move project addresses from Codeberg to GitHub
Geändert:
- `core/internal/config/config.go`: `DefaultReleaseURL` = `https://github.com/vereinos/vereinos/releases/download`, damit der nächste Kern seine Updates bei GitHub sucht; `config_test.go` und `edit_test.go` passend (der http-Fall bleibt http, also weiter abgelehnt); Kommentar in `coreupdate/fetch.go` (GitHub leitet auf seinen Asset-Speicher um, 5 Weiterleitungen reichen).
- `packaging/get.sh`: Download, `allowed_signers` (raw.githubusercontent.com am Tag), Hilfe-Link `…/blob/v$VOS_VERSION/…`, `ping -c 1 github.com`; get.sh enthält kein „codeberg“ mehr.
- `packaging/getsh_test.go`, `packaging/guide_test.go`: genau die drei GitHub-Präfixe sind erlaubt, gleich streng wie vorher; neue `signers`-Adresse, Erwartungstexte.
- `packaging/install.sh` (GUIDE), `packaging/maintscripts/postinst`, 17 `packaging/systemd/*` (`Documentation=`): `…/blob/main/docs/…`. Wirkt ab dem nächsten Release; `dist/2026.12.4` ist unberührt.
- `packaging/build-deb`: Maintainer `VereinOS <[geschwärzt]>` (öffentliche Adresse aus SECURITY.md), Upstream-Contact/Source/Homepage und Changelog-Link auf GitHub.
- `README.md`: Issues und Klon auf GitHub, ein Satz unter „Mitmachen“: „Entwickelt wird auf GitHub; frühere Heimat war Codeberg.“
- `CONTRIBUTING.md`: Issues, Fork, PR, SSH (`[geschwärzt]`), Klon, noreply im GitHub-Schema; Schritt 6 und „zweiter Rechner“ nutzen optional `gh auth login` statt Codeberg-Token (kein Token-Ablageort mehr); Weblate-Einrichtung: Quell-Repo GitHub, PR-Integration GitHub, Webhook `https://translate.codeberg.org/hooks/github/` (JSON, Push). Codeberg Translate bleibt als Plattform.
- `CLAUDE.md`, `.claude/skills/factory/SKILL.md`: PR, Push und Issues auf GitHub; Issue-Kommentar per `gh issue comment` statt Codeberg-Token-API (auch Zeile 8 „main nach GitHub pushen Menschen“, in der Spec nicht genannt, gleiche Klasse).
- `docs/installation.md`: Blöcke zu 2026.12.4 laden von `github.com/…/releases/download/v$v` und `raw.githubusercontent.com/…/v$v/packaging/allowed_signers`; get.sh-Adressen, Vertrauens- und Fehlertexte, Release-Hinweis nennen GitHub.
- `docs/hilfe/{de,en}/` (backup-wiederherstellen, kern-update, module-anbieter, transport): Links `…/blob/main/docs/…` (eingebettet, wirkt ab nächstem Release).
- `docs/architektur.md` (Release-Quelle GitHub, „Wiki-Quellen“), `browserpruefung.md` („CI“ ohne Anbieter), `abnahme-debian-vm.md`, `marke/README.md`, `module-anbieten.md`, `projektfuehrung.md`, `versionen.md`: GitHub.
- `docs/konfiguration.md` (23, 327), `docs/stand.md` (404): neuer Standard `release_url` mit „Bis 2026.12.4 war der Standard Codeberg.“
- `web/app/src/pages/admin-transport-core.test.tsx`, `web/e2e/flows/core/kern-update.spec.ts`: Test-Release-Quelle auf GitHub, passend zum neuen Standard (in der Spec nicht genannt; das sind keine Image-Adressen, also nicht Klasse L).
Prüfungen: ./scripts/check – grün (gofmt, vet, Go-Tests inkl. TestGetSh/TestGetShText/TestInstallGuide/Config, Fuzz, Manifeste, i18n, shellcheck, Web-Typecheck und -Tests). `git diff main -- .forgejo go.mod modules/*/module.json packaging/module-images.json` ist leer. Alle `…/blob/main/<pfad>`-Ziele existieren (docs, backup.md, installation.md, mitglieder.md, module-anbieten.md, supervisor.md).
Review-Punkte: – (Runde 1)

Restliste `git grep -n -i codeberg -- ':!factory/jobs'` (alles Klasse L bzw. bewusst):
- **Go-Modulname** `codeberg.org/oerm/vereinos`: `go.mod`, alle Importe, ldflags in `scripts/release` und `Dockerfile.browsercheck`, `version.go`, Build-Pfade in Integrationstests, Import-Prüfungen in Modul-/SDK-Tests, `members/departments_test.go`, `packaging/notices` und `packaging/sbom` samt Tests, `sdk/datenschluessel.md`, `sdk/pflicht-endpunkte.md`, `architektur.md` 121, `modules/imkerei/README.md` 24. Grund: eigener Auftrag (Vanity-Pfad).
- **Image-Adressen** `codeberg.org/oerm/vereinos-*` bzw. Registry-Beispiele `codeberg.org/x/…`: `modules/*/module.json`, Chat-Dockerfile/README, `packaging/module-images.json`, Testdaten, Go-Tests mit `Image:`, `supervisor_test.go`, `pins_test.go`, `manifest.go`, Web-Tests/e2e mit `image:`, `architektur.md` 94, `supervisor.md`, `supervisor-schnittstelle.md`, `CONTRIBUTING.md` 217, `installation.md` 479/507/512 (`docker login codeberg.org`). Grund: Registry zieht mit der nächsten Backlog-Zeile um.
- **Schema-`$id`** in `sdk/module.schema.json`, `sdk/contracts/*.json`, `vosconform/validate_test.go`. Grund: Bezeichner, wechseln mit dem Modulnamen.
- **CI** `.forgejo/workflows/check.yml`. Grund: eigener Auftrag.
- **Codeberg Translate** als Plattform: `CONTRIBUTING.md` 290–309, 332 (Webhook-Host translate.codeberg.org), `architektur.md` 160, `docs/hilfe/hilfe.go`, `translations_test.go`. Grund: eigener Dienst, offen (siehe Spec „Später“).
- **Historisch/fremd**: „Codeberg #46“ in `packaging_test.go` und `abnahme-debian-vm.md` 99 (Issue-Nummern ziehen nicht mit); Stockkarte-Link in `modules/imkerei/NOTICE` und `README.md` 3 (fremdes Projekt); `catalog_test.go`, `publishers_test.go`, `signedcatalog_test.go`, `update_test.go`, `notices_test.go` prüfen, dass „codeberg.org“ fehlt.
- **Bewusster Hinweis** (Klasse U, von der Spec verlangt): „Bis 2026.12.4 war der Standard Codeberg.“ in `konfiguration.md` 23/327 und `stand.md` 404; „frühere Heimat war Codeberg“ in `README.md`.
- **Verlauf**: `factory/backlog.md`, `backlog-archiv.md`, `ideen.md`.

Für das nächste Release:
- Installationen mit 2026.12.4 haben die Codeberg-`release_url` (`https://codeberg.org/oerm/vereinos/releases/download`) fest eingebaut und suchen Kern-Updates dort. Das nächste Release muss deshalb zusätzlich auf Codeberg liegen, solange Codeberg das zulässt; Hinweis in die Release-Notizen. (Bewusst kein Hinweis in `docs/installation.md` oder `docs/versionen.md`.)
- Das signierte `dist/2026.12.4/install.sh` nennt weiter den Codeberg-GUIDE; erst das nächste Paket bringt die GitHub-Links in install.sh, postinst und systemd-Units.
- Damit die Blöcke für 2026.12.4 in `docs/installation.md` funktionieren, müssen Tag `v2026.12.4` und die Release-Dateien auf GitHub liegen (Maintainer-Schritt).

Hinweise für Reviewer:
- `TestGetShText`: Präfixe `…/releases/download/v`, `raw.githubusercontent.com/vereinos/vereinos/v`, `…/blob/v` (nur Hilfe). Sicherheitsanker bleibt `allowed_signers` am Git-Tag.
- `config_test.go`: der http-Fall heißt jetzt `http://github.com/…` und bleibt `false`.
- Zwei Fundstellen über die Spec hinaus (SKILL.md 8, Web-Test-Release-Quelle), siehe oben.

## Runde 2
Status: FERTIG
Commits: eb29579c2 Explain issues and a contact without account in README
Geändert:
- `README.md`: Satz „frühere Heimat war Codeberg“ gestrichen; „Issue“ erklärt (Meldung im Projekt: Fehler, Frage oder Wunsch; öffentlich; kostenloses GitHub-Konto nötig); Weg ohne Konto per E-Mail an das Projektpostfach aus SECURITY.md; Sicherheitslücken nur dorthin, nie öffentlich; „Ihr möchtet zu den ersten gehören?“ verweist auch auf die E-Mail.
- `CONTRIBUTING.md`: neuer erster Abschnitt „Ein Problem melden oder etwas vorschlagen“ für Nicht-Entwickler (Issue erklärt, Konto nötig, E-Mail ohne Konto, Sicherheitslücken nur per E-Mail); Satz, dass der Rest der Seite für Mitarbeit am Code und an der Doku ist; „Pull Request (ein Änderungsvorschlag am Code)“; bei „Modul-Image festlegen“ ein Satz, dass die Modul-Images vorerst noch in der Codeberg-Registry liegen und der Code auf GitHub (Adresse unverändert, Klasse L); unter „Codeberg Translate einrichten“ ein Satz, dass das nur das Übersetzungs-Werkzeug ist und das Projekt auf GitHub liegt.
Prüfungen: ./scripts/check – grün
Review-Punkte (review-ux-1.md):
1. [mittel] „frühere Heimat“: behoben (gestrichen; der nötige Hinweis steht bei `release_url` in konfiguration.md/stand.md).
2. [mittel] Issue erklärt, Konto, Weg ohne Konto: behoben in README und CONTRIBUTING (nur die schon in SECURITY.md veröffentlichte Adresse).
3. [mittel] Einstieg für Nicht-Entwickler, Pull Request erklärt: behoben.
4. [niedrig] Image-Adresse und Translate-Abschnitt: behoben durch erklärende Sätze; die Adresse bleibt (Registry zieht in eigener Backlog-Zeile um). `docs/hilfe/hilfe.go` nennt Codeberg nur als Übersetzungsplattform im Kommentar, bleibt.
5. [niedrig] Hilfe-Links erst nach Veröffentlichung des Repos nutzbar: keine Änderung verlangt; Repo ist inzwischen öffentlich.
6. [niedrig] Optionaler Laien-Einleitungssatz in installation.md: nicht übernommen, Review sagt „keine Änderung nötig“, und der Kasten ist schon als Hintergrund markiert.
7. [niedrig] keine Änderung verlangt.
Hinweise für Reviewer: „frühere Heimat“ steht jetzt in keiner Datei mehr; die E-Mail-Adresse ist die öffentliche aus SECURITY.md.

## Runde 3
Status: FERTIG
Commits: 5d44737d6 Use [geschwärzt] as public project address
Geändert:
- `SECURITY.md`: Kontakt für Sicherheitslücken ist [geschwärzt] (dort stand kein Schlüssel und kein Hinweis zur alten Adresse, nichts weiter zu ändern).
- `README.md`: Adresse ersetzt; Zeile 36 nennt die E-Mail direkt und erklärt „Issue“ dort, wo es zuerst vorkommt (öffentliche Meldung, kostenloses GitHub-Konto), statt „siehe unten“.
- `CONTRIBUTING.md`: Adresse im Abschnitt „Ein Problem melden oder etwas vorschlagen“ ersetzt.
- `packaging/build-deb`: Maintainer `VereinOS <[geschwärzt]>` (wirkt ab dem nächsten Paket).
Prüfungen: ./scripts/check – grün
Review-Punkte: Vorgaben des Maintainers über den Koordinator: (1) Adresse ersetzt, `git grep -n -i proton` findet außerhalb von factory/ nichts mehr (in factory/backlog.md nur „MS365/Proton“ als Bedienvorbild, keine Adresse); keine private Adresse im Repo. Kein Test prüfte die Adresse. (2) README-Reihenfolge behoben. (3) SECURITY.md behoben.
Hinweise für Reviewer: Das Paket 2026.12.4 in dist/ nennt als Maintainer noch die frühere noreply-Adresse von Codeberg; dist/ bleibt unberührt.
