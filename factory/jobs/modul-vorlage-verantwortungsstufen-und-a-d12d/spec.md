# Modul-Vorlage, Verantwortungsstufen und Änderungsprotokoll (2026.12.6, Phase 2d)
## Ziel
Wer ein neues Modul anfängt, schaut heute bei den fünf offiziellen Modulen ab und zieht dabei leicht Kern-Abhängigkeiten mit. Eine kleine Vorlage, die nur das SDK nutzt und die CI mitprüft, gibt einen sicheren Anfang. Dazu kommen die Doku-Regeln, die mit 2026.12.6 gelten sollen: Zyklus-Ausnahme überall gleich, Grundsatz „Erklärt, warum“ und ein Änderungsprotokoll für Kern und Module.

## Umfang
1. **`templates/module/`**, eigenes Go-Modul (`go.mod`: `module example.org/vereinos-beispiel`, `require vereinos.org/vereinos/sdk`, `replace … => ../../sdk`, `go 1.27`), nur Standardbibliothek und `vereinos.org/vereinos/sdk/...`:
   - `cmd/beispiel/main.go`: `net/http` mit Zeitlimits, `log/slog`, Konfiguration aus `VOS_OIDC_ISSUER`, `VOS_MODULE_ID`, `VOS_CORE_URL`, Datenordner aus `VOS_DATA_DIR` (Vorgabe `/data`). JWKS über `vosauth.NewCache`, jeder `/vos/*`-Aufruf über `vosauth.VerifyCall`, sonst `vosauth.Reject`.
   - Pflicht-Endpunkte `/vos/health`, `/vos/export`, `/vos/erase`, `/vos/records` nach `sdk/pflicht-endpunkte.md`. Als Platzhalter speichert das Modul je Subject genau ein Feld (etwa „zuerst gesehen am“) in einer JSON-Datei im Datenordner. `/vos/records` nennt diese Datenart mit Zweck und Löschfrist.
   - `main_test.go`: `conformtest.Run` mit `vosauthtest` (Subject mit Daten wird vorher über den Store angelegt).
   - `module.json`: `"contract": 1`, `id` `beispiel`, `version` `2026.12.0`, `image` `ghcr.io/example/vereinos-beispiel`, `permissions: []`, kleine `resources`, kein `ingress`, keine Oberfläche.
   - `Dockerfile` (mehrstufig, Bau-Images per Digest gepinnt, Laufzeit ohne root) und `README.md` (Deutsch): Kopieren, Modulpfad und ID ändern, `replace` durch eine SDK-Version ersetzen, Verweise auf `docs/module-anbieten.md`, `sdk/pflicht-endpunkte.md`, `docs/erklaert-warum.md`; Hinweis, dass ein kopiertes Modul Stufe 3 ist.
2. **Prüfung:** `scripts/check` nimmt `templates` in `gofmt` auf, ruft `go -C templates/module vet ./...` und `test ./...` auf und validiert `templates/module/module.json`. `scripts/ci` ergänzt den Windows-`vet` für die Vorlage. `packaging/digest_test.go` nimmt `templates/*/Dockerfile*` in seine Muster auf. Neuer Test in `packaging/` (wie `sdkmodule_test.go`): die Vorlage importiert nur Standardbibliothek und `vereinos.org/vereinos/sdk/...`, und weder `packaging/module-images.json` noch `packaging/write-catalog`/`scripts/release` nennen `templates/`.
3. **Verantwortungsstufen:** Stehen schon in `docs/projektfuehrung.md` („Wer verantwortet was“, Stufen 1 Kern und SDK, 2 offizieller Katalog, 3 fremde Module). Der alte Wortlaut „Standard/Community/Fremd“ (Entscheidungszeile in `factory/backlog.md`) ist überholt und wird nicht übernommen. Im Job nur: Datum „Stand“ nachführen und in `docs/module-anbieten.md` einen Satz mit Verweis auf Stufe 3 und die Vorlage ergänzen.
4. **Zyklus-Ausnahme:** `docs/projektfuehrung.md` hat sie schon. Ergänzt wird `docs/versionen.md` (Abschnitt „Wunschliste und Zyklus“ und der Satz zu `2026.12.6` im Versionsschema: einmalige Ausnahme mit Umbau, kein reines Sicherheitsupdate) und in `SECURITY.md` die Zeile „Übergang“ um denselben Hinweis (Maintainer-Datei, Zeile unter „Nachträglich prüfen“).
5. **`docs/erklaert-warum.md`** (neu, unter 40 Zeilen): Wo VereinOS bewusst etwas nicht kann oder eng regelt, steht die Begründung an Ort und Stelle: Kurztext am Info-Symbol, ausführlich in der Hilfe. Pflicht für Stufe 1 und 2, Empfehlung für Stufe 3. Keine Rechtsberatung, sondern Gründe und Quellen. Zwei kurze Beispiele aus dem Bestand (etwa Rücklastschriftgebühr in Beiträge, keine Tracker). Verweis aus `CONTRIBUTING.md` (Abschnitt zu Beiträgen) und eine Zeile in `docs/projektfuehrung.md` unter „Feste Regeln“.
6. **Änderungsprotokoll:** `CHANGELOG.md` im Wurzelverzeichnis (Kern, Paket, SDK als eigener Unterabschnitt) und `modules/<id>/CHANGELOG.md` für beitraege, chat, finanzen, imkerei, spenden. Auf Deutsch, neueste Version oben, Gruppen „Neu“, „Geändert“, „Behoben“, „Sicherheit“. Erster Eintrag `## Unveröffentlicht (2026.12.6)` mit den Änderungen seit `v2026.12.5` aus `git log v2026.12.5..HEAD` (ohne Fabrik-, Backlog- und reine Test-Commits), dazu eine Zeile `## 2026.12.5` bzw. für Module `## 2026.12.0` „Erste veröffentlichte Version“. Kurze Kopfzeile, was hineingehört.

## Nicht im Umfang
- Info-Symbol in der Oberfläche, Oberfläche (`web/`) und Anmeldung (OIDC-Code-Flow) in der Vorlage.
- Bau des Vorlagen-Images in CI, Prüfung des Änderungsprotokolls im `merge-job`.
- Änderungen an `CLAUDE.md`, `.claude/`, `docs/architektur.md`; Aufnahmeregeln für Community-Module.
- Versionsnummern der Module anheben (Phase 3).

## Akzeptanzkriterien
1. `./scripts/check` ist grün und führt sichtbar `go -C templates/module vet`, `… test` und die Manifest-Prüfung der Vorlage aus.
2. `go -C templates/module test ./...` läuft `conformtest.Run` erfolgreich durch, auch die Fälle ohne und mit gefälschtem Token (`Raw`).
3. Fügt man in `templates/module` testweise einen Import von `vereinos.org/vereinos/core/...` ein, schlägt der neue `packaging`-Test fehl.
4. `go build ./cmd/beispiel` in `templates/module` gelingt; `go test ./...` im Wurzelverzeichnis berührt die Vorlage nicht doppelt.
5. `scripts/release` und `packaging/write-catalog` nehmen nur `modules/*` auf; der neue Test belegt, dass `beispiel` in keinem Katalog und keiner Pin-Datei vorkommt.
6. Ein `FROM` ohne `@sha256:` in `templates/module/Dockerfile` lässt `packaging/digest_test.go` fehlschlagen.
7. `docs/versionen.md`, `docs/projektfuehrung.md` und `SECURITY.md` nennen `2026.12.6` übereinstimmend als einmalige Ausnahme vom Halbjahres-Zyklus; `grep -rn "Community/\|Standard/Community" docs SECURITY.md CONTRIBUTING.md` findet nichts.
8. `docs/erklaert-warum.md` existiert, `CONTRIBUTING.md` und `docs/projektfuehrung.md` verlinken sie, Links lösen auf.
9. `CHANGELOG.md` und fünf `modules/<id>/CHANGELOG.md` existieren; jeder Eintrag unter „Unveröffentlicht“ lässt sich einem Commit seit `v2026.12.5` zuordnen.
10. `go run ./factory/tools/fab scan` und der Scan von `docs/` bleiben grün (keine privaten Daten).

## Sicherheit & Datenschutz
- Die Vorlage zeigt den sicheren Standard: `/vos/*` nur mit gültigem Aufruf-Token, keine personenbezogenen Daten in Logs, Subjects nie geloggt, Löschfrist in `/vos/records`, `permissions` leer, kein `egress`.
- Modulgrenze: nur SDK, durch Test erzwungen. Eigenes `go.mod` verhindert Zugriff auf `core/internal`.
- Die Vorlage wird nie veröffentlicht: kein Eintrag in Katalog, Pins oder Release.
- `SECURITY.md` ist Maintainer-Datei (CODEOWNERS): Zeile unter „Nachträglich prüfen“ in `factory/backlog.md`.
- Changelog nennt keine Ausnutzungsdetails und keine Personen.

## Vorbild
Home Assistant (Integration-Scaffold `script.scaffold`) und YunoHost (`example_ynh`): eine kleinste, lauffähige Vorlage, die selbst geprüft wird. Changelog nach „Keep a Changelog“, auf Deutsch.

## Später
- Vorlage mit Oberfläche (`web/`, i18n, Material-3-Tokens) und Anmeldung; Image-Bau der Vorlage in CI.
- Prüfung im `merge-job`, dass Änderungen am Kern/Modul einen Changelog-Eintrag haben.
- Eigenes `sdk/CHANGELOG.md` mit den SDK-Tags; Info-Symbol in `web/ui`.
