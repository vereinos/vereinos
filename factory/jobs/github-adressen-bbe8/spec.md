# Adressen auf GitHub umstellen

## Ziel
Der Maintainer hat entschieden: Ab sofort wird auf GitHub entwickelt (`https://github.com/vereinos/vereinos`). Grund ist die Codeberg-Regel gegen überwiegend KI-geschriebene Projekte. Texte, Skripte und die Standard-Downloadadresse zeigen aber noch auf `codeberg.org/oerm/vereinos`. Nach diesem Job finden Vereine, Mitwirkende und das nächste Release alles bei GitHub. Die Anleitung für 2026.12.4 stimmt dann mit dessen Dateien bei GitHub überein. Was noch auf Codeberg zeigt, bleibt dort aus einem bestimmten Grund, und dieser Grund steht in `build.md`.

## Umfang
Adressschema (Annahme, wie in der Backlog-Zeile): Code `…/blob/main/<pfad>` (Ordner `/tree/main/`), am Tag `…/blob/v<version>/<pfad>`, Issues `…/issues`, Release-Dateien `…/releases/download/v<version>/<datei>`, Release-Seite `…/releases/tag/v<version>`, rohe Dateien `https://raw.githubusercontent.com/vereinos/vereinos/v<version>/<pfad>`. Anker (`#löschfrist`, `#update` …) bleiben unverändert, denn GitHub bildet sie aus den Überschriften genauso. Die Fundstellen stammen aus `git grep -n -i codeberg` ohne `factory/jobs`. Jede ist einer von drei Klassen zugeordnet: **U** = jetzt umstellen, **R** = umstellen im Quelltext, wirkt erst mit dem nächsten Release (die Kopie in 2026.12.4 bleibt, wie sie ist), **L** = bewusst lassen.

**U – Doku und Anleitungen:**
- `README.md` 36, 40 (Issues), 63 (clone): auf GitHub. Dazu ein Satz unter „Mitmachen“ o. Ä.: „Entwickelt wird auf GitHub; frühere Heimat war Codeberg.“
- `CONTRIBUTING.md` 5, 6, 9, 43, 46, 50, 130, 185, 188, 259: Issues, Fork, PR, SSH und Klon auf GitHub (`[geschwärzt]:vereinos/vereinos.git`). Bei 40 die noreply-Adresse im GitHub-Schema (`<id>+<name>@users.noreply.github.com`). Schritt 6 und Zeile 135: Annahme, statt Codeberg-Token nimmt man optional `gh auth login`. Den Abschnitt zu Codeberg Translate (293–335) siehe unten.
- `CLAUDE.md` 55 und `.claude/skills/factory/SKILL.md` 92: „Pull Request auf GitHub“ bzw. „GitHub-Issue (`#NN`)“. `Closes #NN` funktioniert auf GitHub genauso.
- `docs/installation.md`:
  - 59, 66, 329, 334: Blöcke zu 2026.12.4. `base=https://github.com/vereinos/vereinos/releases/download/v$v`, `allowed_signers` von `https://raw.githubusercontent.com/vereinos/vereinos/v$v/packaging/allowed_signers`.
  - 107, 113: get.sh-Adresse.
  - 98, 139, 450: Vertrauens- und Fehlertexte nennen GitHub.
  - 520: Release bei GitHub.
- `docs/hilfe/{de,en}/` in backup-wiederherstellen (46, 51), kern-update (11), module-anbieter (53) und transport (47): Links auf `…/blob/main/docs/…`. Die Hilfe ist im Binary eingebettet und gilt also ab dem nächsten Release.
- `docs/architektur.md` 164 (Release-Quelle GitHub) und 214 (Annahme: „Wiki-Quellen“ ohne Ziel eines Spiegels). `docs/browserpruefung.md` 327: „CI“ ohne Anbieter. `docs/abnahme-debian-vm.md` 255: GitHub-Issue. `docs/marke/README.md` 27, `docs/module-anbieten.md` 15, `docs/projektfuehrung.md` 7, 15, 58, `docs/versionen.md` 12, 90, 95, 98: GitHub.
- `docs/konfiguration.md` 23, 327 und `docs/stand.md` 404: neuer Standard für `release_url`, mit dem Satz „Bis 2026.12.4 war der Standard Codeberg.“

**U – Code und Skripte, die nicht in 2026.12.4 stecken:**
- `packaging/get.sh` 4, 36, 57, 71, 92/93, 138/139, 187, 195: Download und `allowed_signers` wie oben. `HELP=https://github.com/vereinos/vereinos/blob/v$VOS_VERSION/docs/installation.md#fehlersuche`, `ping -c 1 github.com`. get.sh ist nicht in 2026.12.4 enthalten.
- `packaging/getsh_test.go` 96–110 (die zulässigen Präfixe werden zu den drei GitHub-Präfixen), 180, 337, 367. `packaging/guide_test.go` 98: neue `signers`-Adresse.
- Annahme: `core/internal/config/config.go` 89 `DefaultReleaseURL` wird `https://github.com/vereinos/vereinos/releases/download`. Grund: Sonst sucht der nächste Kern seine Updates auf Codeberg. Dazu `config_test.go` 794/795 und `edit_test.go` 162 sowie der Kommentar in `coreupdate/fetch.go` 20 (GitHub leitet auf den Asset-Speicher um; 5 https-Weiterleitungen reichen).
- `CONTRIBUTING.md` 313, 335: Quell-Repo `https://github.com/vereinos/vereinos.git`, Webhook `https://translate.codeberg.org/hooks/github/`.

**R – im Quelltext umstellen, wirkt ab dem nächsten Release:**
- `packaging/install.sh` 29: `GUIDE=https://github.com/vereinos/vereinos/blob/main/docs`. Das signierte `dist/2026.12.4/install.sh` bleibt unberührt.
- `packaging/build-deb` 29: Maintainer `VereinOS <[geschwärzt]>` (Annahme: die Adresse aus SECURITY.md). 74, 75, 131 auf GitHub, 105 `…/releases/tag/v$version`.
- `packaging/maintscripts/postinst` 113 und `packaging/systemd/*` (17 Dateien, jeweils `Documentation=`): `…/blob/main/docs/…`.

**L – bewusst lassen:**
- Go-Modulname `codeberg.org/oerm/vereinos`: `go.mod`, alle Importe, ldflags in `scripts/release` 248 und `Dockerfile.browsercheck` 41, `version.go` 5, `ownModule` in `packaging/notices` und `packaging/sbom` samt Tests, `sdk/datenschluessel.md` 43, `sdk/pflicht-endpunkte.md` 46, `architektur.md` 121, `modules/imkerei/README.md` 24. Grund: eigener Auftrag (Vanity-Pfad).
- Image-Adressen `codeberg.org/oerm/vereinos-*`: alle `modules/*/module.json`, `modules/chat/Dockerfile` und `README.md`, `packaging/module-images.json`, Testdaten unter `sdk/testdata`, `core/internal/supervisor/testdata`, alle Go-`*_test.go` mit `Image:`, `manifest.go` 531 (Beispiel im Fehlertext), `pins_test.go`, `web/**/*.test.tsx`, `web/e2e`, `architektur.md` 94, `supervisor.md` 63, 491, `supervisor-schnittstelle.md` 116, 121, `CONTRIBUTING.md` 220, `installation.md` 479, 507, 512 (`docker login codeberg.org`). Grund: Die Registry zieht erst mit der nächsten Backlog-Zeile um.
- JSON-Schema-`$id` in `sdk/module.schema.json` und `sdk/contracts/*.json` sowie `vosconform/validate_test.go` 203. Grund: Das sind Bezeichner, keine Downloadadressen. Sie wechseln zusammen mit dem Modulnamen.
- `.forgejo/workflows/check.yml`: Die CI zieht in einem eigenen Auftrag um.
- Codeberg Translate als Plattform: `CONTRIBUTING.md` 293–312, `architektur.md` 160, `docs/hilfe/hilfe.go` 5, `translations_test.go` 22. Grund: Das ist ein eigener Dienst, siehe „Später“.
- Historische Verweise „Codeberg #46“ in `packaging_test.go` 217 und `abnahme-debian-vm.md` 99, denn Issue-Nummern ziehen nicht mit. Stockkarte-Link in `modules/imkerei/NOTICE` 7 und `README.md` 3, denn das ist ein fremdes Projekt auf Codeberg. `catalog_test.go`, `publishers_test.go`, `signedcatalog_test.go` und `update_test.go` prüfen, dass „codeberg.org“ im Image-Text fehlt.
- `factory/backlog.md`, `backlog-archiv.md`, `ideen.md`: Das ist Verlauf und Planung, auch die Zeilen dieses Auftrags.
- `dist/` (nicht in Git), vor allem das signierte `install.sh` von 2026.12.4 mit Codeberg-GUIDE.

## Nicht im Umfang
Go-Modulname, Image-Registry, CI, Übersetzungsplattform und GitHub-Einstellungen selbst (Repo, Release-Upload, Tags). Ebenfalls nicht: alles unter `dist/`, ein Push.

## Akzeptanzkriterien
1. `./scripts/check` ist grün, darunter `TestGetSh`, `TestGetShText`, `TestInstallGuide` und die Config-Tests.
2. `TestGetShText` erlaubt nur noch die drei GitHub-Präfixe. `get.sh` enthält kein `codeberg`.
3. Die Blöcke in `docs/installation.md` für `v=2026.12.4` laden von `https://github.com/vereinos/vereinos/releases/download/v2026.12.4/…` und `allowed_signers` von `https://raw.githubusercontent.com/vereinos/vereinos/v2026.12.4/packaging/allowed_signers`.
4. `git grep -n -i codeberg -- ':!factory/jobs'` liefert nur Fundstellen der Klasse L. `build.md` führt diese Restliste gruppiert, mit Grund je Gruppe.
5. `git diff main -- .forgejo go.mod modules/*/module.json packaging/module-images.json` ist leer.
6. README und CONTRIBUTING nennen GitHub für Entwicklung und Issues. „Frühere Heimat: Codeberg“ steht höchstens einmal je Datei.
7. Jeder umgestellte Doku-Link zeigt auf eine vorhandene Datei im Repo (Pfad nach `/blob/main/` existiert).

## Sicherheit & Datenschutz
Der Vertrauensanker bleibt `allowed_signers` am Git-Tag, nur der Host ändert sich (TLS zu raw.githubusercontent.com). get.sh lädt weiterhin nur über feste https-Präfixe; die Prüfung im Test bleibt so streng wie bisher. Es entstehen keine neuen personenbezogenen Daten. Die Maintainer-Adresse im Paket ist das Projektpostfach, keine Privatadresse.

## Später
- Installationen mit 2026.12.4 suchen Kern-Updates weiterhin auf Codeberg (`release_url`). Deshalb muss das nächste Release zusätzlich dort liegen, solange Codeberg das zulässt; ein Hinweis darauf gehört in die Release-Notizen.
- Images nach ghcr.io (nächste Backlog-Zeile), Go-Vanity-Pfad und neue Schema-`$id`, CI auf GitHub Actions.
- Übersetzungsplattform klären: Ob Codeberg Translate ein GitHub-Projekt mit überwiegend KI-geschriebenem Code annimmt, ist offen.
