## Runde 1
Status: FERTIG
Commits:
- 4d26abfa core: club name for modules (vos-club.v1), shown on finanzen printouts
- 45e4720a finanzen: ask an older core for the club name only every 60 s
- 51d5b772 Merge branch 'main' into factory/kern-ks2-vereinsname-93b9 (F10-iii, d9ce486e)

Entscheidungen (Offene Fragen der Spec, Maintainer am 2026-11-27): (1) Weg über die Rückweg-Route `GET /api/v1/module/club`, Vertrag `vos-club.v1`, nur `name` – ja; (2) ohne neue Berechtigung, nur der Name – ja; (3) Architektur-Absatz im Wortlaut der Spec – übernommen in `docs/architektur.md` Abschnitt 4 (Spiegelpunkt „Vereinsname“, vor „Härtung“).

Geändert:
- Kern
  - `core/internal/club/module.go` (neu): Handler `ModulePath` = `/api/v1/module/club`, `NewModuleHandler(svc, clients, log)`; Authentifizierung, 404 außerhalb des Rückwegs, 405 mit `Allow: GET, HEAD`, 401 `invalid_client` über `moduledir.Authenticate`; Query → `400 invalid_request`; Antwort nur `{"name":…}` über `moduledir.WriteJSON` (starkes ETag, 304, `Cache-Control: private, no-cache`). Kein Berechtigungs-Check, kein Log je Abruf, nie Name oder Secret im Log.
  - `core/internal/club/module_test.go` (neu): AK 1 und 2 als Tabellentest, Modul ganz ohne Berechtigungen; Antwort gültig gegen `vos-club.v1`, ohne Farbe/Gäste/Anschrift; Name mit `<`, `&`, `"`; ETag-Wechsel nach `Service.Update`; HEAD; Log-Zeilen nur bei Ablehnungen.
  - `core/cmd/vos-core/backchannel.go`, `main.go`, `clubmodule_wiring.go` (neu): `backRoutes.club`, nur im Rückweg eingehängt.
  - `core/cmd/vos-core/clubmodule_wiring_test.go` (neu): AK 3 über Socket und TCP (`overBoth`): über den Rückweg 200 für ein Modul mit `permissions: nil`, 304, fremder Client 401, Haupt-Handler 404 (Modul-Basic und Admin-Sitzung), Name und Secret nicht im Log.
  - `sdk/contracts/vos-club.v1.json` (neu), `sdk/vosconform/validate_test.go`: Vertrag (`name` 0–100 Zeichen, `additionalProperties: false`) und Schema-Test.
  - `core/cmd/vos-testcore/{register,testcore,testcore_test}.go`: Testkern antwortet mit „Musterverein Testhausen e. V.“ hinter dem Client-Secret.
- finanzen (2026.11.31 → 2026.11.32)
  - `internal/coredir/club.go` (neu), `coredir.go`: `ClubName(ctx) string` mit Cache ≤ `MaxAge` (60 s) und `If-None-Match`; jeder Fehler → `""`; 404 (alter Kern) nur Debug-Log und erst nach 60 s neu gefragt; andere Fehler höchstens eine Warnung je 10 min, neuer Versuch nach 3 s; Name nie im Log. Neues Feld `Config.Logger`.
  - `internal/coredir/club_test.go` (neu): AK 4 gegen `fakecore`: Cache, 304, Namenswechsel; 404, 500, 401, kaputtes JSON, fehlendes/falsches Feld, Name über 100 Zeichen → `""`; Pausen je Fall; Zeitüberschreitung.
  - `internal/fakecore/fakecore.go`: Route mit `ClubName`, `SetClubRoute(false)` für den alten Kern, `SetClubAnswer`, `ClubCalls`.
  - `internal/printout/{report,overview,audit,day}.go`: Parameter `club`, Feld `Club`; `{{if .Club}}<p class="club">…</p>{{end}}` als erste Zeile im `<header>`, über `html/template` escaped. `report.css`: `.club { font-weight: 600; overflow-wrap: anywhere; }`.
  - `internal/printout/club_test.go` (neu), `testdata/report_club.html` (neu): AK 5 für alle Blätter (Kassenbericht, Jahresübersicht, Prüfbericht und Entwurf, Kassenbericht Tag, Zählprotokoll): escaped Zeile über der `<h1>`, ohne Namen byteweise gleich und kein Element.
  - `internal/api/{server,overview,audit,counts,ui}.go`: `Directory.ClubName`, Name auf allen Druckseiten, `clubName` in `GET /api/me`; `internal/api/club_test.go` (neu, AK 6), `ui_test.go`, `overview_test.go`, `env_test.go` angepasst.
  - `cmd/finanzen/main.go`: Logger an `coredir`.
  - `web/finanzen/src/pages/closing.tsx`, `types.ts`, `test/fake-server.ts`, `closing.test.tsx`: Komponente `ClubName` (`data-print-club`) nur im Druck über „Gedruckt am“, ohne Namen kein Element; zwei Vitest-Fälle.
  - `module.json`, `README.md`, `docs/finanzen-verfahren.md` (Änderungszeile), `docs/hilfe/{de,en}/finanzen-abschluss.md`: Version und Satz „Vereinsname auf Ausdrucken ab dem ersten Kern-Release nach 2026.11.14, sonst ohne“.
- Doku: `sdk/kern-erreichen.md` (Tabellenzeile, Abschnitt „Vereinsname“ mit Form, Fehlern, ETag, keine Berechtigung, älterer Kern, Datenschutz), `docs/verein.md` (Abschnitt „Vereinsname für Module“, alter Satz „Module sehen diese Daten nicht“ ersetzt), `docs/datenschutz/verein.md` (Zeile „Module“ korrigiert), `docs/architektur.md` (Spiegelpunkt im Wortlaut der Spec). Kein Vergleich mit Home Assistant in der Repo-Doku.
- Browserprüfung: `web/e2e/flows/finanzen-vorjahr/abschluss.spec.ts` (ein neuer Test „Druckansicht mit Vereinsname“ vor „Druckansicht hell“: Name im Druck sichtbar, über dem Druckdatum, am Bildschirm verborgen), `docs/browserpruefung.md` (jetzt „Neun kurze Tests“ und Ablaufzeile ergänzt).

Prüfungen:
- `./scripts/check` – grün nach dem Merge: „✓ all checks passed“, `# skipped 0`.
- `./scripts/browsercheck --module finanzen` – grün nach dem Merge (`.cache/browsercheck/20261127T185822Z`), wörtlich:
  - `| **Summe** 72/72 grün | 18/18 | 18/18 | 18/18 | 18/18 |`
  - `Tests: 149 bestanden, bekannte Fehler: 2`
  - `Durchgänge: Abläufe grün (Exit 0, 88 s) · Vorjahr grün (Exit 0, 82 s, vorjahr/report.md)`
  - `Aufbau Vorjahr (finanzen-vorjahr/setup, Projekt finanzen-vorjahr-setup): grün.`
  - `- finanzen-vorjahr/uebertrag „Kassenbericht Y-1 ohne Überlauf“ (mobile-dunkel, mobile-hell): Finanzen F4a-iv, …` – einziger bekannter Fehler, weiter nur mobil rot, Desktop grün; der Vereinsname ändert daran nichts (Überlauf kommt aus der Tabelle „Bestände der Konten“).
- `./scripts/browsercheck --core` – grün nach dem Merge (`.cache/browsercheck/20261127T190121Z`, Exit 0), wörtlich:
  - `| **Summe** 156/156 grün | 39/39 | 39/39 | 39/39 | 39/39 |`
  - `Tests: 252 bestanden`
  - Vor dem Merge ebenso grün (`.cache/browsercheck/20261127T184947Z`, 156/156, 252 bestanden).

Screenshots (angesehen):
- `.cache/browsercheck/20261127T184643Z/vorjahr/screenshots/finanzen-vorjahr/abschluss/mobile-dunkel/nachweis-und-wiederoffnen/02-druckansicht-2024.png`: Druck des Abschlussnachweises, „Musterverein Testhausen e. V.“ direkt über „Gedruckt am 27.11.2026, 19:48“, darunter der Nachweis; dunkel auf hell, ohne Leiste, Menü und Knöpfe.
- `.cache/browsercheck/20261127T185822Z/vorjahr/screenshots/finanzen-vorjahr/uebertrag/mobile-dunkel/ubertragskorrektur-y-1-sichtbar/03-druckfenster-kassenbericht.png`: Server-Kassenbericht bei 360 px, Vereinsname als erste Zeile über „ENTWURF“ und „Kassenbericht 2025“; die Tabelle darunter zeigt den bekannten Fehler F4a-iv unverändert.
- `.cache/browsercheck/20261127T184643Z/vorjahr/screenshots/finanzen-vorjahr/pruefung/mobile-hell/prufvermerk-y-3/03-druckfenster-prufbericht.png`: Prüfbericht bei 360 px, Vereinsname über der Überschrift, kein Überlauf.
- Die Zeile `.club` hat `font-weight: 600`; in den Screenshots wirkt sie wie normaler Text, ebenso die `th` der Tabellen (Schrift im Container ohne Fettschnitt).

Review-Punkte: – (Runde 1)

Abweichungen und Begründungen:
- Rückweg-Test in `clubmodule_wiring_test.go` mit `overBoth` (Muster `roledir_wiring_test.go`) statt in `backchannel_test.go`: Diese Datei hat das Build-Tag `unix`, so läuft der Test auch über TCP und auf jedem System.
- Club-Zeile steht als erste Zeile im Header, also auch über „Entwurf“/„Arbeitsstand“ (die Spec sagt „über der `<h1>`“; der Name gehört an den Kopf des Blattes).
- Neue CSS-Regel `.club` (Umbruch langer Namen auch bei 360 px): Die Golden-Dateien enthalten das CSS nicht, sie bleiben byteweise gleich; der Style-Hash der CSP wird wie bisher berechnet.
- Versionsangabe „ab dem ersten Kern-Release nach 2026.11.14“, weil die Nummer des nächsten Releases noch nicht feststeht (letzter Tag `v2026.11.14`).
- 404 (alter Kern) wird nach Hinweis des Koordinators nur alle 60 s neu gefragt, andere Fehler nach 3 s (wie `RolesOf`).
- `docs/datenschutz/verzeichnis.md` unverändert: Dort stehen Verarbeitungen, keine Datenflüsse des Kerns an Module; Vereinsdaten sind ausdrücklich ohne Eintrag.

Hinweise für Reviewer:
- `moduledir.Authenticate` ohne Berechtigungsprüfung ist gewollt (Entscheidung 2): Test mit `permissions: nil` in `clubmodule_wiring_test.go`.
- Merge mit main (F10-iii): Konflikt nur in `docs/browserpruefung.md` (Tabellenzeilen `finanzen-vorjahr/setup` und `…/abschluss`), main übernommen (Sperre `finanzen-vorjahr-y1`, K1-Locator, `uebertrag`/`known.ts`, F4a-iv), dann meine Ergänzung „mit Vereinsname“ und die Zählung (neun kurze Tests) wieder eingesetzt. `abschluss.spec.ts` ließ sich automatisch zusammenführen.

Folgezeilen fürs Backlog:
- Finanzen F4c-v: Zeile „Geprüft am ____ / Unterschrift ____“ (Kassenprüfer) unter dem Abschlussnachweis, nur im Druck (≤ 4 AK).
- Spenden/Beiträge: `club_name` in den Einstellungen beim ersten Einrichten aus `GET /api/v1/module/club` vorbelegen, mit Hinweis bei Abweichung; die Pflege im Modul bleibt (rechtlich genauer Name für Zuwendungsbestätigung und Mandat).
- Kern K4: Anschrift des Vereins als Stammdatum, danach eigene Berechtigung `core.club.address` mit Zustimmung und Mindest-Kernversion.

## Runde 2
Status: FERTIG
Commits: 0d360762 finanzen: ask the core for the club name for at most 2 s
Geändert:
- `modules/finanzen/internal/coredir/club.go`: `ClubName` hält den Mutex nicht mehr während des Abrufs; genau ein Abruf gleichzeitig (`fetching`), mit eigenem Limit `ClubTimeout` = 2 s (`context.WithTimeout`, unabhängig von den 15 s des HTTP-Clients); wer währenddessen fragt, bekommt sofort den bisherigen Namen (bei der Neuprüfung nach 60 s) oder `""`. Bricht das ctx des Aufrufers ab, gibt es keine Pause, keine Warnung und der Cache bleibt; der nächste Aufruf fragt selbst – die anderen haben nie gewartet, also kein serielles Nachholen. Ein Ablauf des eigenen 2-s-Limits zählt als Fehler (3 s Pause, Warnung wie bisher).
- `modules/finanzen/internal/coredir/club_test.go`: `TestClubNameTimeout` jetzt mit hängendem Fake-Kern und 15-s-Client – Antwort nach ≈ 2 s (zwischen `ClubTimeout` und `ClubTimeout+1s`), Warnung, kein zweiter Abruf in der Pause; neu `TestClubNameConcurrent` (20 Goroutinen während eines hängenden Abrufs, je für Erstabruf und Neuprüfung: keine wartet > 1 s, alle `""` bzw. alter Name, `ClubCalls` = 1 bzw. 2); neu `TestClubNameCanceled` (abgebrochenes ctx endet sofort, kein Log, danach ein neuer Abruf mit Namen).
- `modules/finanzen/internal/fakecore/fakecore.go`: `HoldClub()` lässt die Club-Route hängen (zählt sofort), für die neuen Tests.
- `modules/finanzen/README.md`: Obergrenze 2 s und „nie zwei Abrufe gleichzeitig“ genannt.
- `docs/hilfe/{de,en}/finanzen-abschluss.md`: Herkunft des Namens mit genauem Ort **Verwaltung → Verein → Verein einrichten**, Schritt **Dein Verein**, Feld **Name des Vereins** (en: Administration → Club → Set up the club / Your club / Name of the club; aus `web/app/src/pages/admin-club.tsx` und `locales/*.json` `clubWizard.menu`, `clubWizard.club.title`, `clubWizard.club.nameLabel`), was bei fehlendem Namen zu tun ist, und der Klammersatz ersetzt durch „Das gilt, sobald VereinOS auf dem Server aktualisiert ist; bis dahin fehlt der Name auf den Ausdrucken.“ Beide Seiten weiter 60 Zeilen. Einen Hilfe-Link gibt es nicht: Zum Einrichtungsassistenten des Vereins existiert keine Hilfeseite unter `docs/hilfe/` (geprüft, nur Unterseiten wie e-mail, domain, ki, mitglieder-angaben).
- `web/finanzen/src/pages/closing.tsx`: doppeltes `hidden print:block` an `ClubName` entfernt (der Wrapper trägt es); `closing.test.tsx` prüft am Element nur noch `break-words`, am Wrapper weiter `hidden print:block`.

Prüfungen:
- `./scripts/check` – grün: „✓ all checks passed“, `# skipped 0`.
- `./scripts/browsercheck --module finanzen` – grün, Exit 0 (`.cache/browsercheck/20261127T192137Z`), wörtlich:
  - `| **Summe** 72/72 grün | 18/18 | 18/18 | 18/18 | 18/18 |`
  - `Tests: 149 bestanden, bekannte Fehler: 2`
  - `Durchgänge: Abläufe grün (Exit 0, 88 s) · Vorjahr grün (Exit 0, 83 s, vorjahr/report.md)`
  - `Aufbau Vorjahr (finanzen-vorjahr/setup, Projekt finanzen-vorjahr-setup): grün.`
  - einziger bekannter Fehler weiter F4a-iv „Kassenbericht Y-1 ohne Überlauf“ (mobile-dunkel, mobile-hell).
- `--core` nicht erneut: kein Kern-Code geändert.
- `go test -race` nicht möglich (golang:1-alpine ohne cgo/gcc, kein lokales Go); die neuen Tests liefen 5× hintereinander grün (`-count=5`).

Klärung Testzahl 145 vs. 149: Auf dem aktuellen Stand des Worktrees stimmt **149** (eben erneut gemessen). Der Review-Lauf lief nicht in diesem Worktree, sondern im Hauptcheckout: Sein Bericht liegt unter `/home/[geschwärzt]/vereinos/.cache/browsercheck/20261127T191028Z` (145 bestanden), und dessen `report.json` enthält den Test „Druckansicht mit Vereinsname“ nicht (0 Treffer; im Worktree-Bericht 4 Treffer = 1 Test × 4 Durchgänge mobil/desktop × hell/dunkel). Die `abschluss.spec.ts` in `main` hat den Test nicht. 149 − 4 = 145; die Summe 72/72 ist gleich, weil die Summenzeile Abläufe (Spec-Dateien) zählt, nicht einzelne Tests.

Review-Punkte:
- Code 1 [mittel] (Zeitlimit): behoben (2 s, `ClubTimeout`, Test, README und Kommentar).
- Code 2 [niedrig] (ctx-Abbruch, serielles Nachholen): behoben – Wartende warten nicht mehr; Abbruch setzt keine Pause und keine Warnung, behält den Cache; Test `TestClubNameCanceled`.
- Code 3 [niedrig] (Test für gleichzeitige Aufrufe): behoben, `TestClubNameConcurrent`.
- Code 4 [niedrig] (doppeltes `hidden print:block`): behoben.
- Security 1 [niedrig]: behoben mit Code 1/2 (beide Vorschläge umgesetzt: kurzes Limit und sofortige Antwort für Wartende).
- UX 1 [mittel] (Herkunft, was tun bei fehlendem Namen): behoben; Hilfe-Link nicht möglich, s. o.
- UX 2 [mittel] (Klammersatz): behoben mit dem vorgegebenen Satz, ohne Versionsnummer. README/Release-Satz für Entwickler behalten die technische Angabe.
- UX 3, 4, 6, 7 [niedrig]: nicht in diesem Job (Auftrag), als Folgezeilen unten.
- UX 5, 8 [niedrig]: kein Änderungsbedarf bzw. bekannter Fehler F4a-iv.

Folgezeilen:
- coredir Rollenverzeichnis (`RolesOf` in `modules/finanzen/internal/coredir/coredir.go`, für Teilkassen): hält den Mutex zwar nicht während des Abrufs und Wartende enden mit ihrem ctx, aber (a) kein eigenes kurzes Limit – ein hängender Kern hält die Teilkassen-Anfrage und alle Wartenden bis zum Client-Limit (15 s) auf; (b) bricht das ctx des abrufenden Aufrufers ab, setzt `failed` nicht, und die Wartenden wachen auf (`continue`) und rufen nacheinander selbst ab – bei hängendem Kern serielles Nachholen. `RoleKnown`, `Roles`, `Departments` haben ebenfalls nur das 15-s-Limit (Einrichtungsseiten, weniger kritisch). Nicht geändert.
- Vereinsname als Blattkopf ganz oben im Abschlussnachweis, wie auf den Server-Druckseiten (UX 4).
- Hinweis in der Oberfläche der Kasse, wenn kein Vereinsname vorliegt; „kein Name eingetragen“ und „Kern zu alt“ unterscheiden (UX 7).
- Name auf Ausdrucken etwas größer bzw. echte Fettschrift für `.club` (UX 3).
- Optional Browser-Test mit 100-Zeichen-Namen bei 360 px (UX 6).
- Hilfeseite zum Assistenten „Verein einrichten“ im Kern, damit Modul-Hilfen dorthin verlinken können.

Hinweise für Reviewer: In `ClubName` die drei frühen Ausgänge (frisch, Pause, Abruf läuft) und dass nach dem Abruf `fetching` in jedem Pfad zurückgesetzt wird; Abbruch des Aufrufers (`ctx.Err() != nil`) gegen Ablauf des eigenen Limits (`ctx.Err() == nil`, zählt als Fehler). `TestClubNameTimeout` dauert bewusst ≈ 2 s, um das echte Limit zu belegen.
