## Runde 1
Status: FERTIG
Commits: 467cc3235 Add a module template, changelogs and the explain-why rule
Geändert:
- `templates/module/go.mod` – eigenes Go-Modul `example.org/vereinos-beispiel`, nur `require` des SDK, `replace … => ../../sdk`.
- `templates/module/cmd/beispiel/main.go` – Pflicht-Endpunkte; jeder `/vos`-Aufruf zuerst über `vosauth.VerifyCall`, sonst `vosauth.Reject`; JWKS über `vosauth.NewCache(<VOS_CORE_URL>/oidc/jwks)`; `net/http` mit Zeitlimits, `slog`, Logs nur mit Pfad; `/vos/records` in `vos-records.v2` mit Zweck und Löschfrist (ereignisabhängig, `retention_days: null`); Konfiguration aus `VOS_OIDC_ISSUER`, `VOS_MODULE_ID`, `VOS_CORE_URL` (Pflicht, sonst Exit 2), `VOS_DATA_DIR` (Vorgabe `/data`).
- `templates/module/cmd/beispiel/store.go` – Platzhalter: je Subject der Tag „zuerst gesehen“ in `first-seen.json`, atomar geschrieben (Temp-Datei + Rename).
- `templates/module/cmd/beispiel/main_test.go` – `conformtest.Run` mit `Raw`, `Issuer`, `Kid`, `RequireRecordsV2` gegen einen Fake-Kern, der nur den JWKS liefert; Store-Persistenz, Konfiguration (tabellengetrieben), 404 außerhalb `/vos`.
- `templates/module/module.json`, `Dockerfile`, `README.md` – Manifest (`contract: 1`, `permissions: []`, `egress: false`), mehrstufiges Dockerfile mit gepinntem Bau-Image und Laufzeit als 65532 auf `scratch`, deutsche Anleitung zum Kopieren mit Verweisen und Hinweis auf Stufe 3.
- `scripts/check` – `templates` in `gofmt`, `go -C templates/module vet`/`test`, Manifest-Prüfung der Vorlage (sichtbar als eigene `→`-Zeilen).
- `scripts/ci` – Windows-`vet` der Vorlage.
- `packaging/digest_test.go` – Muster `templates/*/Dockerfile*`.
- `packaging/template_test.go` (neu) – `go.mod` und Importe der Vorlage nur Standardbibliothek und SDK; `module-images.json`, `write-catalog`, `write-pins`, `unreleased-modules`, `scripts/release` nennen weder `templates/` noch `beispiel`; tabellengetriebene Fälle für beide Prüfer.
- `docs/versionen.md`, `SECURITY.md` (Zeile „Übergang“), `docs/projektfuehrung.md` – `2026.12.6` übereinstimmend als einmalige Ausnahme mit Umbau, kein reines Sicherheitsupdate; Sicherheitsupdates danach `2026.12.7` usw.; Stand-Datum 2026-12-17; neue feste Regel „Erklärt, warum“.
- `docs/erklaert-warum.md` (neu, 22 Zeilen) – Regel, Geltung je Stufe, keine Rechtsberatung, Beispiele Rücklastschriftgebühr und keine Tracker.
- `docs/module-anbieten.md` – Satz zu Stufe 3 und Vorlage in der Einleitung.
- `CONTRIBUTING.md` – Verweis auf „Erklärt, warum“ im Abschnitt „Beitragen“, auf die Vorlage unter „Neues Modul“.
- `CHANGELOG.md`, `modules/{beitraege,chat,finanzen,imkerei,spenden}/CHANGELOG.md` (neu) – Änderungen seit `v2026.12.5` aus `git log v2026.12.5..HEAD` ohne Fabrik-, Backlog- und reine Test-Commits.

Prüfungen: ./scripts/check – grün („✓ all checks passed“, Ausgabe auf FAIL durchsucht: keine). Zusätzlich von Hand: `go -C templates/module build ./cmd/beispiel` gelingt (AK 4); Import von `vereinos.org/vereinos/core/internal/version` in die Vorlage lässt `TestTemplateModule` fehlschlagen (AK 3); `FROM … golang:1.27` ohne Digest lässt `TestImagesPinned` fehlschlagen (AK 6); beide Änderungen danach zurückgenommen. `grep -rn "Community/\|Standard/Community" docs SECURITY.md CONTRIBUTING.md` findet nichts (AK 7). `fab scan` (Teil von check) grün; `fab scan` über die neuen und geänderten Dateien ohne Treffer. Ein Scan von ganz `docs/` meldet Treffer, aber nur in Dateien, die dieser Job nicht anfasst (`konfiguration.md`, `konzept-systemlandschaft.md`, `stand.md`, `hilfe/*/ki.md`, `hilfe/*/konfiguration.md`); dieselben Treffer gibt es ohne die Änderungen, `scripts/check` scannt `docs/` als Ganzes nicht.

Review-Punkte: – (Runde 1)

Abweichungen von der Spec (begründet):
- **`ingress` im Manifest** (`{"port": 8080, "path": "/"}`) statt „kein ingress“: Der Kern ruft `/vos/*` nur über die Upstreams des Ingress auf (`erasure.RunOnce`, `dataexport`, `ropa` lesen `ingress.List`), und den Rückweg zu `VOS_CORE_URL` (JWKS) haben laut `sdk/kern-erreichen.md` nur Module mit `ingress`. Ohne `ingress` würde ein installiertes Modul nie exportiert oder gelöscht und könnte kein Token prüfen. Eine Oberfläche bekommt die Vorlage trotzdem nicht: außerhalb `/vos` antwortet sie `404 not_found`; `/vos` von außen sperrt der Kern selbst.
- **`"database": "sqlite"`**, obwohl die Vorlage eine JSON-Datei schreibt: Der Container ist schreibgeschützt, ein Volume unter `/data` (das auch gesichert wird) gibt der Supervisor nur bei `database: sqlite` oder `postgres` (`core/internal/supervisor/compose.go`). Im README unter „Warum die Vorlage so ist“ erklärt.
- **Port fest `:8080`** statt Variable: passt zu `ingress.port`; die Spec nennt keine Adress-Variable, und `VOS_ADDR` ist schon die Variable des Kerns.
- **Modul-Changelogs: zweite Überschrift mit der tatsächlich veröffentlichten Version** (`## 2026.11.25`, `2026.11.11`, `2026.11.79`, `2026.11.22`, `2026.11.21`) statt `## 2026.12.0`: Mit Kern 2026.12.5 erschienen laut `git show v2026.12.5:packaging/module-images.json` diese Versionen; 2026.12.0 ist noch unveröffentlicht (Pins leer, Anhebung in c2782b373 nach dem Tag). Der Eintrag `## Unveröffentlicht (2026.12.6)` nennt die Kernversion und sagt, dass das Manifest zurzeit 2026.12.0 trägt.
- **Zeile unter „Nachträglich prüfen“** für `SECURITY.md` nicht im Worktree angelegt: Diese Zeilen schreibt `factory/tools/merge-job` beim Merge (`factory/tools/fab/backlog.go`), und `factory/backlog.md` ist im Hauptcheckout gerade ungesichert geändert; ein Eintrag hier gäbe einen Konflikt. Bitte beim Merge die Kategorie so wählen, dass `SECURITY.md` (Maintainer-Datei) auf die Liste kommt.

Zuordnung Changelog → Commits (AK 9):
- Kern/Paket Neu: contract (af7fd06c3), Format 2 + Ersatzschlüssel Anbieter + Prüfprotokoll/Benachrichtigung (af7fd06c3, d5d09baad), `browser_origins` (10a6b645f), Assistent nennt Netz/Ziele (5a4324122, 161d4adb0), Release-Ersatzschlüssel (c1112de3b/2f63728ec), Wiki (a21f58caf).
- Geändert: Text „Braucht Internet“ (10a6b645f), Format 2 strenger (d5d09baad), Modulpfad (536a41d29, fca4c8dad), UI-Ordner (be53ab7b6, c25c19f3e), vite (ec790333a).
- Sicherheit: CSP-Obergrenze (10a6b645f), Service Worker / 1xx (5a4324122), react-router (c2782b373).
- SDK: eigenes Go-Modul und `$id` (39ff19101, Bezug d5e658a72/5f444babc), Schema `contract`/`browser_origins` (af7fd06c3, 10a6b645f), Vorlage (467cc3235).
- Module: contract (af7fd06c3), UI-Ordner/Modulpfad/SDK (be53ab7b6, c25c19f3e, fca4c8dad, 39ff19101), vite (ec790333a), react-router/zod und Version 2026.12.0 (c2782b373); Imkerei zusätzlich `browser_origins` (10a6b645f) und zod ohne JIT (feb106d38).
- Bewusst ausgelassen: reine Tests (0f8ffcf0d, 9712c51c2 Druck-Poll nur im Testabbau), CI/Fabrik/Werkzeuge (0ab54fefc, 2eaba08cb, 91b8a7277, 7a138c11a, fc54dc5a8, 4849fbcb3, wiki-sync-Korrekturen), Backlog- und `factory:`-Commits, Doku-Nachträge ohne Verhaltensänderung (b91c2d309, b50a45920).

Hinweise für Reviewer:
- Die Vorlage ist kein Teil des Wurzelmoduls; `go test ./...` im Wurzelverzeichnis erreicht sie nicht, `scripts/check` ruft sie einmal über `go -C templates/module` auf.
- Das `Dockerfile` baut nur in einer Kopie (nach Ersatz des `replace`), nicht im Repository; so im Kopfkommentar und im README gesagt. CI baut kein Image der Vorlage (laut Spec nicht im Umfang).
- `Remember` ruft in der Vorlage nur der Test auf (keine Anmeldung, kein Schreibweg); der Kommentar sagt das.
- `docs/erklaert-warum.md` erwähnt, dass es das Info-Symbol noch nicht gibt (Spec: nicht im Umfang).
- Keine neue Abhängigkeit, keine Migration; `CLAUDE.md`, `.claude/`, `docs/architektur.md` unverändert.

## Runde 2
Status: FERTIG
Commits: 0b9b8f430 Commit template store changes only after saving, fix changelog claims
Geändert:
- `templates/module/cmd/beispiel/store.go` – `Remember` und `Erase` ändern eine Kopie der Map (`maps.Clone`), speichern sie und übernehmen sie erst nach erfolgreichem Speichern (`commitLocked`); Speichern über eine feste Temp-Datei `first-seen.json.tmp` (bei Fehler entfernt, von jedem Speichern überschrieben, beim Start von `openStore` gelöscht).
- `templates/module/cmd/beispiel/main_test.go` – `TestStoreFailedSave` (Datenordner entfernt: zweimal `Erase` und zweimal `Remember` scheitern, im Speicher bleibt der Stand der Platte), `TestStoreRemovesStaleCopy`.
- `templates/module/.dockerignore` (neu) – Allowlist `*`, `!go.mod`, `!go.sum`, `!cmd`, `**/*_test.go`.
- `templates/module/README.md` – Sätze zu `ingress` und `404` beim Öffnen (eigene Seite unter `/` in der Kopie) und zur Allowlist.
- `CHANGELOG.md` – CSP-Zusage auf das begrenzt, was `docs/ingress.md` hält; Hinweis zur Imkerei (Karte und Adresssuche leer bis zum Update mit Zustimmung); Hinweis, nach Modul-Updates nicht von Hand auf 2026.12.5 zurückzugehen.
- `modules/imkerei/CHANGELOG.md` – dieselbe Folge für Karte und Adresssuche, mit Zustimmung unter Verwaltung → Module.
Prüfungen: ./scripts/check – grün („✓ all checks passed“, Ausgabe auf FAIL durchsucht: keine; Vorlage mit vet, test und Manifest-Prüfung).
Review-Punkte:
- Code 1 [hoch] Store übernimmt erst nach dem Speichern – behoben, mit Test (mit dem alten Code meldete das zweite `Erase` Erfolg, der Test verlangt einen Fehler).
- Code 2 [mittel] Imkerei-Folge in Kern- und Imkerei-Changelog – behoben.
- Code 3 [mittel] CSP-Zusage – behoben, mit Link auf „CSP der Modul-Seiten“.
- Code 4 [niedrig] Hinweis kein Rückgang von Hand auf 2026.12.5 – behoben.
- Code 5 [niedrig] liegenbleibende Temp-Dateien – behoben (fester Name, Entfernen bei Fehler und beim Start).
- Code 6 [niedrig] README-Satz zu ingress/404 – behoben.
- Security 1 [niedrig] `.dockerignore` als Allowlist mit README-Satz – behoben. Name `.dockerignore` statt `Dockerfile.dockerignore`, weil der Build-Kontext der Ordner der Kopie ist und Docker dort `.dockerignore` liest (auch der Legacy-Builder).
Hinweise für Reviewer: `save` ist jetzt eine Funktion ohne Empfänger; `commitLocked` ersetzt `s.seen` nur nach Erfolg. Die Zeile unter „Nachträglich prüfen“ für `SECURITY.md` bleibt beim Merge zu prüfen.

## Testkorrektur (CI, Pull Request 14)
Status: FERTIG
Commits: 057ab764c Make the unreachable module in the ropa test deterministic
Geändert: core/internal/ropa/ropa_test.go – `TestBuild` schloss den Testserver von „gone“ und gab damit seinen Port frei; der direkt danach gestartete Server von „liar“ oder „broken“ konnte ihn übernehmen, dann antwortete „gone“ ungültig statt unerreichbar (CI: `module 2 = gone … invalid`). Der Server bleibt jetzt offen und trennt jede Verbindung ohne Antwort (Hijack + Close); Kern-Code unverändert.
Prüfungen: `go test ./core/internal/ropa -count=50` – grün; ./scripts/check – grün (kein FAIL; Web-Teil übersprungen, pnpm fehlt lokal).
