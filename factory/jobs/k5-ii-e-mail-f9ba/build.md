## Runde 1
Status: FERTIG
Commits: b8328203 Add vos mail, kinds of module mail and the shared Select
Geändert:
- `core/cmd/vos/mail.go` (neu), `mail_test.go` (neu): `vos mail broadcast|broadcasts|cancel|pause|resume` über die vorhandene Rundmail-API, lokale Prüfungen (Exit 2 ohne Aufruf), targets → Postfach-Prüfung (Exit 1) → Zielauflösung (Exit 2 mit Kandidaten, ohne das Eingegebene zu wiederholen) → preview (Zahlen auf stderr) → `--dry-run`/ohne `--yes` (Exit 2 „add --yes to send“) → POST mit `withReauth`, `id` auf stdout; eigene Meldungen für `not_configured`, `password_missing`, `no_recipients`, `rate_limited` (Zahl aus `fields.max`), `403` mit `core.mail.mandatory`, `400` bei `subject`/`text`/`basis`, `409 finished`
- `core/cmd/vos/main.go`: Hilfe, `commands`/`withSubcommand` um `mail`, `errNoInput` (Text über stdin + Rückfrage nach Code ergibt eine klare Meldung statt „no input on stdin“)
- `core/cmd/vos/client.go`: `fields` einer Fehlerantwort dürfen Zahlen sein (`fields.max` der Rundmail war bisher eine Zahl, an der das Dekodieren der ganzen Fehlerantwort scheiterte)
- `core/internal/manifest/manifest.go`, `mail_test.go` (neu), `sdk/module.schema.json`, `sdk/testdata/mail/{ok,refused}` (neu), `scripts/check`: `provides.mail` (`MailKind`, `HasMailKind`, `MailKindName`, `MaxMailKinds` = 20), Schema-Regel per `allOf`; Test prüft Go und Schema auf allen Testdaten, `scripts/check` validiert sie mit `vos module validate`
- `core/internal/modmail/{modmail,http}.go` + Tests, `sdk/contracts/mail-message.v1.json`: optionales `kind`, `400 fields.kind = invalid|unknown`, Speicherung, Auskunft mit `kind`/`kind_name` (`Options.Manifests`)
- `core/internal/store/migrations/0052_mail_module_kind.sql`, `store/mailmodulekind_test.go` (neu): Spalte `kind TEXT NULL` mit `CHECK`
- `core/internal/records/records.go`, `ropa/ropa.go` + Tests, `core/cmd/vos-core/{records,modmail}_wiring.go` + Tests: Verzeichnis nennt je Modul mit `core.mail.send` die Arten (`records.WithMailKinds`, `ropa.Options.MailModules`); Datenarten des Eintrags `mail_module` um die Art ergänzt
- `core/internal/i18n/locales/{de,en}.json`, Golden-Dateien der Auskunft: Hinweistext nennt jetzt auch die Art
- `web/app/src/...` (8 Dateien): `Select` aus `@vereinos/ui/components/select` statt nacktem `<select>`, Attribute unverändert; `selectClass` (department-dialogs, admin-import) als toter Code entfernt; `select-pages.test.ts` deckt alle Seiten ab und prüft, dass unter `web/app/src` außer in Tests kein `<select` mehr steht. `web/ui` unverändert
- Kleinkram: `holdsMandatoryRight` in `admin-broadcast.tsx`, Kommentar-Umbruch in `core/internal/mail/pacer.go`
- Doku: `docs/cli.md`, `docs/e-mail.md` (Mailarten, „Später“ → K5-ii-f), `sdk/mail.md`, `docs/datenschutz/modulmail.md`, `docs/hilfe/{de,en}/rundmail.md` (Abschnitt Kommandozeile)

Prüfungen: `./scripts/check` – grün (nach `pnpm install --frozen-lockfile`). `./scripts/browsercheck --core` (alle Abläufe): 142/144 grün; alle geforderten Abläufe grün in allen vier Projekten (`core/mitglieder`, `core/import`, `core/rollen`, `core/rollen-gruppen`, `core/gruppen`, `core/kalender`, `core/abteilungen`, `core/abteilungsleitung`, `core/rundmail`, `core/e-mail`). Rot nur `core/gaeste-modul` in den beiden dunklen Projekten (Konsolenfehler `401` auf `/api/v1/club/wizard`), im Einzellauf grün in allen vier Projekten – wackelig und ohne Bezug zu diesem Job, siehe Hinweise. Bericht: `.worktrees/k5-ii-e-mail-f9ba/.cache/browsercheck/k5-ii-e/report.md`.

Abweichungen von der Spec (Entscheidung Orchestrator, „Erweiterungen nur additiv“, weil `mail-message.v1` und das Manifest mit 2026.11.13 ausgeliefert sind):
- `kind` in `POST /api/v1/module/mail` ist **optional**. Fehlt es, ist die Mail eine „Mitteilung des Moduls ohne angemeldete Art“ (Auskunft `kind: null`, `kind_name` mit diesem Text; Verzeichnis „keine angemeldete Art (allgemeine Mitteilungen)“). Ist es gesetzt, muss es in `provides.mail` stehen. AK 7 entsprechend: ohne `kind` → `202`, Spalte `NULL`; nicht angemeldet → `fields.kind = unknown`, nichts gespeichert.
- Statuscode: **`400`** mit `{"error":"invalid","fields":{"kind":"unknown"|"invalid"}}`, nicht `422`. Begründung: Spec-AK 7 nennt `400`, der Vertrag `mail-message.v1` und `sdk/mail.md` führen jeden Feldfehler (auch `to = unknown`) als `400 invalid` mit `fields`; ein `422` nur für `kind` wäre ein zweites Fehlerformat für Module. Die Weisung „422 (invalid/unknown)“ habe ich so gelesen, dass es um die Codes `invalid`/`unknown` geht; sollte wirklich `422` gewollt sein, ist es eine Zeile in `modmail/http.go`.
- Manifest: `provides.mail` verlangt `core.mail.send` (eine Richtung); `core.mail.send` ohne `provides.mail` bleibt gültig (`sdk/testdata/mail/ok/without-kinds.json`). AK 6 entsprechend.
- Migration heißt **0052** (nicht 0053): Der Kern verlangt lückenlose Nummern, V2 braucht keine Migration (Weisung Orchestrator). Spalte `kind` ist `NULL`-bar (`NULL` = ohne Art, auch für alle älteren Zeilen; `CHECK` 1–64 Zeichen), AK 8 entsprechend.
- `provides.mail: []` lehnen Go und Schema ab („at least one kind, or leave it out“), damit beide sich einig sind.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- `core/gaeste-modul` (dunkel) rot mit `401 /api/v1/club/wizard` im Gesamtlauf: kommt vom Einrichtungsassistenten des Vereins, den ein Gast im Modul-Kontext abfragt; keine Datei dieses Jobs berührt das. Der Einzellauf `./scripts/browsercheck --core --flow core/gaeste-modul` war in allen vier Projekten grün (`.cache/browsercheck/k5-ii-e-gaeste/report.md`), also wackelig (Zeitpunkt der Abfrage). Möglicher Backlog-Punkt außerhalb dieses Jobs.
- CLI und stdin: Kommt der Text über `--text-file -`, ist stdin danach leer; braucht der Kern dann eine frische Bestätigung, endet `vos` mit einer Erklärung (Datei nehmen oder frisch `vos login`), statt einen Code zu lesen.
- Unbekanntes Ziel: Kandidatenliste nennt IDs und Namen der erlaubten Ziele (höchstens 20), nie den eingegebenen Wert (könnte ein Name sein).
- `--json` von `vos mail broadcasts` gibt die Antwort Byte für Byte aus (plus Zeilenende).
- `statusError` in `client.go` betrifft alle Befehle: String-Felder wie bisher, Zahlen als Text.
- `Select` hat `min-h-12` statt `min-h-14` der alten `selectClass` (Höhe von `Input`, gewollt durch das gemeinsame UI).

## Runde 2
Status: FERTIG
Commits: 777a5fdf Add inbox browser flow, align mail kind names with schema
Geändert:
- `web/e2e/flows/core/posteingang.spec.ts` (neu): Ablauf `core/posteingang` – „Dokument zustellen“ mit kleiner PDF → Titel → Schritt 3 → „Mehr Optionen“ → Select „Aufbewahrung des Nachweises“ (3 → 10 Jahre) → „Jetzt nicht“; stellt nichts zu
- `docs/browserpruefung.md`: Zeile `core/posteingang` in der Ablauftabelle
- `sdk/module.schema.json`: Namen in `provides.mail` schließen jetzt auch alle Formatzeichen (Cf) der BMP aus (U+00AD, U+0600–0605, U+061C, U+06DD, U+070F, U+0890/0891, U+08E2, U+180E, U+200B–200F, U+202A–202E, U+2060–2064, U+2066–206F, U+FEFF, U+FFF9–FFFB, Liste aus `unicode.Cf`); Beschreibung nennt, was nur der Kern prüft
- `sdk/testdata/mail/refused/{name-format,duplicate-kind-other-name,name-format-astral}.json` (neu), `core/internal/manifest/mail_test.go`: Paritätstest mit Feld `schemaAccepts` für die zwei Fälle, die JSON-Schema nicht ausdrücken kann (gleiches `kind` mit anderem Namen – `uniqueItems` vergleicht ganze Objekte; Cf außerhalb der BMP, z. B. U+E0041 – Pattern ohne u-Flag); Kommentar begründet beides
- `sdk/mail.md`: Namen ohne Steuer- und Formatzeichen
- `core/cmd/vos/mail.go` + `mail_test.go`: unbekannter `mailbox`-Wert → „the club's mailbox is not ready; check it in the browser under Administration → Club → Email“; „E-mail“ → „Email“ wie in der Oberfläche (en `menu`); Tests für `password_missing` und unbekannten Wert
- `core/cmd/vos/main.go`: Hilfe nennt Exit 2 ohne `--yes` und `--dry-run` (nur Zahlen, Exit 0)
- `docs/hilfe/{de,en}/rundmail.md`: Kommandozeile – ohne `--yes` nichts gesendet/Exit 2, `--dry-run`, für den Text lieber Datei statt `-` (Code-Rückfrage)

Prüfungen: `./scripts/check` – grün. `./scripts/browsercheck --core --flow core/posteingang` – grün in allen vier Projekten (4/4, Bericht `.worktrees/k5-ii-e-mail-f9ba/.cache/browsercheck/20261123T122343Z/report.md`; Typkorrektur am Hilfs-Lambda danach ohne Verhaltensänderung).

Review-Punkte:
- UI 1 (mittel, kein Ablauf core/posteingang): behoben, siehe oben. Das Select mit voller Breite passt zum Textfeld darunter (Screenshot 360 px dunkel geprüft).
- UI 2 (`core/gaeste-modul` wackelig): kein Code dieses Jobs; als Backlog-Punkt für den Orchestrator vorgeschlagen (backlog.md liegt im Hauptcheckout, den ich nicht ändere).
- UI 3, 4: kein Handlungsbedarf laut Review.
- Security 1: behoben – Schema bei Formatzeichen der BMP angeglichen; Rest (gleiches kind/anderer Name, Cf außerhalb der BMP) im Paritätstest als `schemaAccepts` ausdrücklich dokumentiert, mit Testdaten.
- UX 1, 2, 3, 4: behoben.
- UX 5 (lange Arten-Liste im Verzeichnis): Später-Punkt, nicht umgesetzt – Vorschlag für den Backlog.
- Code 1 (`null` in `fields`): begründet nicht übernommen – `json.Unmarshal("null", &string)` ist ein No-op ohne Fehler, es entsteht also `""`, nicht der Text „null“; folgenlos.
- Code 2, 3: kein Handlungsbedarf laut Review.

Hinweise für Reviewer:
- `provides.notifications` hat dieselbe Schema-Lücke (Cf, gleiches kind); bewusst nicht angefasst (außerhalb des Jobs), möglicher Backlog-Punkt.
- Der Ablauf wählt eine Datei nur im Browser; nichts wird hochgeladen.
