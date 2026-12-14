## Runde 1
Status: FERTIG
Commits: 0e8c4b8 Add the record of processing activities from core and modules
Geändert:
- `core/internal/records/records.go` (neu): Typen `Doc`, `Record`, `Text` (mit `In`) und `Core` aus `dataexport/records.go` umgezogen (Inhalt per sed nur umbenannt), dazu die Records `backups`, `member_directory`, `data_exports`, `erasures` am Ende, Texte aus den jeweiligen `docs/datenschutz/*.md`.
- `core/internal/records/records_test.go` (neu): `Core` besteht `vosconform.Records`, IDs eindeutig, die vier neuen enthalten, `Text.In`, alle Texte zweisprachig und verschieden.
- `core/internal/dataexport/{records,collect,report}.go`: nutzen `records`; `coreRecordsJSON` nimmt nur noch die Records aus `baseRecords`/`sectionRecords` in Kern-Reihenfolge (`reportRecords`), so bleibt `core/records.json` der Auskunft byteweise gleich; lokale Variable `records` in `collectModule` zu `recordsBody` umbenannt (Schatten des Pakets). `classify` bleibt in dataexport, ropa hat ein schlankes `decode`.
- `core/internal/dataexport/sections_test.go`: neuer Test, dass die Auskunft genau die 17 bisherigen Records in alter Reihenfolge enthält und keine der vier neuen.
- `core/internal/ropa/ropa.go` (neu): `Builder.Build(ctx, lang)` → `Register{GeneratedAt, Lang, Controller{ClubName}, Core, Modules, TOMs}`; je Modul `modcall` an `RecordsPath` mit `MaxRecordsBody`, höchstens 4 parallel, je Modul 10 s, insgesamt 30 s; Status `ok|unreachable|invalid|too_large`; Log nur Modul-ID und Status; Module nach Name sortiert.
- `core/internal/ropa/toms.go` (neu): TOM-Absätze de/en (TLS, Passkey/zweiter Faktor, Rollen und Rechte, Prüfprotokoll, verschlüsselte Backups, Container-Härtung, Löschfristen) und Verweis auf `/hilfe/verarbeitungsverzeichnis`.
- `core/internal/ropa/markdown.go` (neu): Markdown mit Kopf (Verein, leere Zeilen für Anschrift/Vertretung/DSB, Stand, eine Zeile je Modul ohne `ok`), Tabelle je Verarbeitung, TOMs; Maskierung von `\`, `|`, `<`, `[`, `` ` ``, Zeilenumbrüchen und führendem `#`.
- `core/internal/ropa/http.go` (neu): `GET /api/v1/privacy/records?lang=` und `…/download?format=md|json&lang=`, beide `core.privacy.manage`, `no-store`; Download schreibt vor der Auslieferung `privacy.records_download` mit Detail `format`.
- `core/internal/ropa/*_test.go` (neu): AK 1, 2, 4, 5 und Escaping.
- `core/cmd/vos-core/records_wiring.go` (neu), `main.go`: Builder in `newCore` (eigener Call-Signer wie dataexport/erasure, Module über `exportModules`), Handler unter `ropa.Prefix`.
- `core/cmd/vos-core/records_wiring_test.go` (neu): echter Kern, AK 6 (eindeutige Mitglieds- und Kontonamen tauchen weder in JSON noch Markdown auf), 401, Modul ohne Upstream `unreachable`, genau ein Prüfprotokolleintrag.
- `core/internal/access/access.go`, `docs/rollen.md`, Locale `roles…core_privacy_manage`: Recht nennt jetzt auch das Verzeichnis.
- `web/app/src/lib/records.ts`, `pages/admin-records.tsx` (+ Test, neu): Seite mit Kopf, Hinweis „Angaben zum Verantwortlichen ergänzen“ (leere Zeilen nur im Druck), Warnfeld für fehlende Module, Kern- und Modulabschnitte als Karten, TOMs, Drucken/Markdown/JSON; Ladeanzeige mit Hinweis auf bis zu 30 s, Anfrage-Timeout 45 s.
- `web/app/src/app.tsx`, `components/destinations.ts`: Route hinter `RequireRight [RIGHT_PRIVACY_MANAGE]`, Kachel auf der Verwaltungs-Startseite (`ADMIN_RIGHTS` enthielt `core.privacy.manage` schon).
- `web/app/src/index.css`: Druck-CSS der Druckliste gilt auch für `[data-print-records]`.
- `web/app/src/locales/{de,en}.json`: `nav.records`, `admin.home.records`, `records.*`.
- `web/app/src/admin-area.test.tsx`: erwartet jetzt 8 Kacheln-Links statt 7 (neue Kachel).
- `docs/hilfe/{de,en}/verarbeitungsverzeichnis.md` (neu), `docs/hilfe/hilfe_test.go`, `web/app/src/lib/help.ts`: Hilfeseite mit festen Abschnitts-IDs.
- `docs/datenschutz/verzeichnis.md` (neu): Ablauf, Abbildung auf Art. 30 Abs. 1 lit. a–g mit Lücken, API, Datenschutz; `docs/architektur.md` verlinkt sie.
Prüfungen: ./scripts/check – grün
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Backlog (vom Orchestrator beim Merge einzutragen):** Prüfseite `/verwaltung/verarbeitungsverzeichnis` für die Kern-Browserprüfung vormerken (Job browsercheck-kern-3788). `factory/backlog.md` habe ich wie vorgegeben nicht angefasst.
- Schreib-Zeitlimit: Der Server hat `WriteTimeout` 30 s, der Aufbau darf laut Spec bis 30 s dauern. Der Handler verschiebt deshalb per `http.ResponseController.SetWriteDeadline` die Frist auf Gesamtlimit + 15 s (best effort; die Kette aus Middlewares wrappt den Writer nicht bzw. mit `Unwrap`). Die Grenzen selbst entsprechen der Spec.
- `lang` ohne Wert ergibt Deutsch, ein anderer Wert als `de|en` `400 invalid_lang`; ein fehlendes `format` ebenso `400 invalid_format` wie `xml`.
- Nicht-200-Antworten eines Moduls (auch `vos-error.v1`) gelten als `invalid`, weil die Spec nur vier Status kennt und eine solche Antwort `vosconform.Records` nicht besteht.
- Module mit ungültiger ID (oder `core`) werden ohne Aufruf `invalid`, ohne Upstream ohne Aufruf `unreachable`.
- `records` ist in JSON für Module ohne `ok` `[]` (nicht `null`); Modulnamen fallen auf de, dann jede Sprache, dann die ID zurück.
- Der Hinweis zum Verantwortlichen ist ein Infotext (`role="note"`); die leeren Zeilen für Anschrift/Vertretung/DSB sind auf dem Bildschirm verborgen und erscheinen nur im Druck (`hidden print:contents`).
- Datum im Dateinamen und „Stand“ im Markdown sind UTC; die Seite zeigt den Stand in der lokalen Zeit des Browsers.

## Runde 2
Status: FERTIG
Commits: d677414 Share concurrent register builds and clarify times
Geändert:
- `core/internal/ropa/ropa.go` – `Build` bündelt gleichzeitige Aufrufe je Sprache (eigenes kleines singleflight mit `sync.Mutex` + `map[string]*flight`, keine neue Abhängigkeit); der gemeinsame Aufbau läuft mit `context.WithoutCancel` und ist durch `TotalTimeout` begrenzt, das jetzt auch die Abfrage von Vereinsname und Modulliste umfasst (vorher begrenzte die Anfrage sie); wer wartet und dessen Anfrage endet, bekommt `ctx.Err()`.
- `core/internal/ropa/http.go` – ist die Anfrage schon beendet, wird kein Fehler geloggt und nichts geschrieben (sonst Log-Rauschen „building failed: context canceled“).
- `core/internal/ropa/ropa_test.go` – Tests: 8 gleichzeitige Aufrufe → Modul genau einmal gefragt, danach fragt der nächste Aufruf neu; Abbruch des ersten Aufrufers beendet den Aufbau für die anderen nicht; de und en laufen getrennt.
- `core/internal/ropa/markdown.go`, `markdown_test.go` – Kopfsatz erklärt wie die Oberfläche, dass VereinOS die drei Angaben nicht kennt und sie in die leeren Zeilen gehören (de+en); die Zeit stand schon als „… UTC“ da, JSON als RFC 3339 mit `Z` (bestehender Test).
- `web/app/src/pages/admin-records.tsx`, `admin-records.test.tsx`, `locales/de.json`, `locales/en.json` – Stand mit Zeitzonenname (`timeZoneName: 'short'`, dafür Einzeloptionen statt `dateStyle`/`timeStyle`); Warnfeld verlinkt zusätzlich `/hilfe/verarbeitungsverzeichnis#fehlende-module` (neuer Tab, sr-only-Hinweis, neuer Schlüssel `records.missing.help`); Test prüft Link und Zone zeitzonenunabhängig.
- `docs/hilfe/{de,en}/verarbeitungsverzeichnis.md` – Satz: Seite in eigener Zeitzone, Dateien in UTC.
- `docs/datenschutz/verzeichnis.md` – Bündelung gleichzeitiger Aufrufe dokumentiert.
Prüfungen: ./scripts/check – grün; `go test -race -count=5 ./core/internal/ropa/...` im golang:1-alpine-Image – grün.
Review-Punkte:
- Security 1 (gleichzeitige Aufrufe) – behoben (singleflight je Sprache).
- UX 1 (Hilfelink im Warnfeld) – behoben.
- UX 2 (Markdown-Kopf) – behoben.
- UX 3 (Zeitzone) – behoben: Seite nennt die Zone, Markdown/JSON waren schon als UTC kenntlich, Hilfe erklärt den Unterschied.
- Code 1/2, UI 1/2 – reine Hinweise ohne Änderungsbedarf laut Review; nicht geändert.
Hinweise für Reviewer: Der gemeinsame Aufbau überlebt bewusst den Abbruch der auslösenden Anfrage (höchstens `TotalTimeout`), sonst würde ein geschlossener Tab allen Wartenden den Aufbau abbrechen. Das geteilte `Register` wird von Handler/Markdown nur gelesen. Der Hilfelink im Warnfeld ist ein schlichtes `<a>` statt `HelpLink`, weil `HelpLink` ein eigenes `<p>` und `text-primary` mitbringt (verschachteltes `<p>`, Kontrast auf `error-container`).
