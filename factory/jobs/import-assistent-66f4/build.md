## Runde 1
Status: FERTIG
Commits: fb391c1 Add import wizard for the member list from CSV
Geändert:
- `core/internal/clubimport/clubimport.go` – Zielfelder, Grenzen, Synonym-Vorschlag, Zeilenprüfung (Datum `JJJJ-MM-TT`/`TT.MM.JJJJ`, Status gegen `left_on`, Zellen > 200 Zeichen), Duplikate, Vorschau mit `digest`, `Import`.
- `core/internal/clubimport/csv.go` – CSV-Leser (`encoding/csv`): Trennzeichen-Erkennung aus der Kopfzeile, BOM, Windows-1252-Tabelle, leere Zeilen überspringen, Grenzen als `FileError` (422).
- `core/internal/clubimport/http.go` – API `/api/v1/club-import` (preview, members, wizard), Multipart nur über `MultipartReader`, `MaxBytesReader`, `no-store`, Fehlercodes ohne Werte.
- `core/internal/clubimport/wizard.go`, `desk.go` – Assistenten-Stand (Schritt, Trennzeichen, Zuordnung) wie beim Export, Schreibtisch-Quelle `core.import`.
- `core/internal/clubimport/*_test.go` – Tabellentests CSV/Vorschlag/Datum, Analyse, Rundlauf mit `clubexport`, Grenzen, Rechte/Frische/Digest, Rollback per Trigger, Logs/Prüfprotokoll ohne Namen, kein Temp-File, Assistent.
- `core/internal/members/import.go` (+ Test) – `ImportMember`, `CheckImport`, `ImportKey` (Unicode-Simple-Fold, Leerraum zusammengefasst), `ImportKeys`, `Import` in einer Transaktion mit `member.create` `source=import` und Abschluss-Eintrag.
- `core/internal/store/migrations/0033_import_wizard.sql` – Tabelle `import_wizard` (siehe Hinweis zur Nummer).
- `core/cmd/vos-core/clubimport_wiring.go` (+ Test), `main.go`, `desk_wiring.go`, `dataexport_wiring.go` – API, Bereinigung beim Start, Schreibtisch, Auskunft (`core/desk.json` → `import_wizard`).
- `core/internal/records/records.go`, `core/internal/dataexport/records.go` (+ Test) – Eintrag `import_wizard` im Verarbeitungsverzeichnis und in der Auskunft.
- `web/app/src/lib/club-import.ts`, `pages/admin-import.tsx` (+ Test) – Seite `/verwaltung/import` mit drei Schritten, Fehlertabelle, Bestätigungsdialog (useReauth), Ergebnis mit Link zur Mitgliederliste.
- `web/app/src/app.tsx`, `components/destinations.ts`, `components/desk-wizards.tsx`, `lib/roles.ts`, `admin-area.test.tsx` – Route mit `core.members.write`, Kachel „Import“ neben Export, Karte „Import fortsetzen“ mit „Jetzt nicht“.
- `web/app/src/locales/de.json`, `en.json` – Texte `clubImport.*`, `nav.import`, `admin.home.import`, `desk.text.import.*`.
- `web/e2e/flows/core/import.spec.ts` – Ablauf Datei → Zuordnung → Vorschau mit Testdatei, ohne Import und ohne „Später“.
- `docs/import.md`, `docs/datenschutz/import.md`, Verweise in `docs/mitglieder.md`, `docs/schreibtisch.md`, `docs/datenschutz/{pruefprotokoll,auskunft,verzeichnis}.md`.
Prüfungen: ./scripts/check – grün; ./scripts/browsercheck --core – grün (40/40, core/import in allen vier Ansichten; nur die üblichen Hinweise: Radio 20 px im 48-px-Label, axe ungeprüft für eine Zelle im waagrecht scrollenden Muster), Bericht in `.cache/browsercheck/20261109T101841Z`.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Migrationsnummer:** Die Datei heißt im Worktree `0033_import_wizard.sql`, damit der Runner lückenlos läuft; reserviert ist 0034. Mergt i18n-kern-5048 vorher seine 0033, beim Merge auf `0034_import_wizard.sql` umbenennen (Inhalt gleich) und die Nennungen in `docs/import.md` und `docs/datenschutz/import.md` (Abschnitt Technik bzw. Datenarten) mitziehen.
- **Abweichung von der Signatur der Spec:** `members.Service.Import(ctx, by, []ImportMember, summary ImportSummary)` hat einen vierten Parameter. Grund: `import.members` soll in derselben Transaktion stehen, `members` kennt aber weder Aktion noch Zielfelder; `summary` liefert den Eintrag mit den Zahlen der Transaktion (nil = kein Abschluss-Eintrag).
- **Zeilennummer** = Zeile der Datei, in der der Datensatz beginnt (`csv.Reader.FieldPos`), also auch mit Leerzeilen gleich der Zeile der Tabellenkalkulation; nur bei Zeilenumbrüchen in Zellen weicht sie ab (dokumentiert).
- **Zellen > 200 Zeichen** sind nur in zugeordneten Spalten ein Fehler (eine lange, nicht übernommene „Bemerkung“ blockiert den Import nicht); in der Fehlerliste wird jede Zelle auf 200 Zeichen + „…“ gekürzt.
- **Export-Rundlauf:** Der Formelschutz des Exports (`'=`, `'-`, `'+`, `'@`) wird beim Lesen wieder entfernt; der Test `TestRoundTripWithExport` deckt `-Anna`/`=Formel` mit beiden Trennzeichen ab.
- **Digest** umfasst Zuordnung und die getrimmten Werte der zugeordneten Spalten aller Zeilen, nicht das Trennzeichen und nicht ungenutzte Spalten.
- **Stand nach „Später“:** Die Seite startet immer bei Schritt 1 (ohne Datei geht es nicht weiter) und schickt die gespeicherte Zuordnung mit; passt sie nicht zur neuen Datei (400 `invalid`), gilt wieder der Vorschlag. Der Kern löscht den Stand nach erfolgreichem Import selbst.
- **CSRF:** Multipart-POSTs brauchen keinen Preflight; geschützt sind sie über die bestehende Origin-/Sec-Fetch-Site-Prüfung in `auth.Service.Authorize` für unsichere Methoden, der Import zusätzlich über die frische Bestätigung.
- Tests in `clubimport` nehmen ihre Daten relativ zum laufenden Jahr (`year()`), weil `members.Service` die echte Uhr liest.

## Runde 2
Status: FERTIG
Commits: 986a055 Announce chosen import file and warn about erased members
Geändert:
- `web/app/src/pages/admin-import.tsx` – „Gewählt: …“ steht jetzt in einem immer vorhandenen `<p role="status">` (leer und per `empty:hidden` verborgen, solange keine gültige Datei gewählt ist), damit Screenreader die Auswahl ansagen; neuer Hinweis `clubImport.file.erased` im Schritt „Datei wählen“.
- `web/app/src/locales/de.json`, `en.json` – `file.hint`/`file.size` „2 MB“ → „2 MiB“ (wie Code und Doku); `preview.errorsIntro` ergänzt um „Trennzeichen und Zuordnung bleiben dabei erhalten“; neuer Text `file.erased` (auf Antrag Gelöschte vorher aus der Datei nehmen).
- `web/app/src/pages/admin-import.test.tsx` – prüft MiB-Text, Löschhinweis, `role="status"`, leeren Status nach „Andere Datei wählen“ und den Zusatz in `errorsIntro`.
- `docs/import.md`, `docs/datenschutz/import.md` – Abschnitt zu auf Antrag (Art. 17) gelöschten Personen: würden bei erneutem Import einer alten Liste wieder angelegt, Quelldatei vorher bereinigen; Verweis auf den Hinweis im Assistenten.
Prüfungen: ./scripts/check – grün; ./scripts/browsercheck --core --flow core/import – grün (4/4, Exit 0; Protokolle in WT/.cache/check-r2.log, WT/.cache/browsercheck-r2.log)
Review-Punkte:
- review-ux-1 #1 (aria-live für „Gewählt: …“): behoben.
- review-ux-1 #2 (Zuordnung bleibt erhalten): behoben in `errorsIntro` (de+en). Die Zuordnung bleibt erhalten, solange sie zur neuen Datei passt; sonst greift wie bisher der Vorschlag.
- review-ux-1 #3 (MB vs. MiB): behoben, UI sagt jetzt „2 MiB“ wie die Doku.
- review-security-1 [niedrig] (Art. 17 / Wiederanlage): Doku in beiden Dateien ergänzt, Hinweistext im Schritt „Datei wählen“ (de+en). Technische Sperre (Hash mit Frist) bleibt wie vom Review vorgeschlagen ein späterer Job.
Hinweise für Reviewer: Der Status-Absatz ist bewusst immer im DOM, weil eine mit Text eingefügte Live-Region oft nicht angesagt wird.

## Merge mit main
Status: FERTIG
Commits: 841cc56 Merge branch 'main' into factory/import-assistent-66f4
Konflikte:
- web/app/src/app.tsx, web/app/src/components/destinations.ts: Import von `EXPORT_RIGHTS` (main) und `IMPORT_PATH` (Job) beide behalten; Export-Route und -Kachel mit `EXPORT_RIGHTS` aus main, Import-Route und -Kachel (`core.members.write`) aus dem Job.
- web/app/src/locales/de.json, en.json: Export-Texte von main (Fortsetzen-Text ohne „der Mitgliederliste“, Kachel-Hinweis mit XLSX/Rollen), Import-Texte (`desk.resume.import`, `admin.home.import`) des Jobs daneben.
Weitere Anpassungen:
- Migration per `git mv` von `0033_import_wizard.sql` nach `core/internal/store/migrations/0034_import_wizard.sql` (Inhalt unverändert), da main `0033_account_language.sql` hat; Verweise in docs/import.md und docs/datenschutz/import.md nachgezogen. Kein Test nannte die Nummer.
- core/internal/clubimport/http_test.go: semantischer Konflikt – `clubexport.Columns` gibt es auf main nicht mehr und `clubexport.New` verlangt eine `RoleSource`; der Rundlauf-Test nimmt jetzt `KindOf(KindMembers).Columns` und eine leere Rollenquelle `noRoles`.
Prüfungen: ./scripts/check – grün (.cache/merge-check.log im WT); ./scripts/browsercheck --core – grün, 40/40 (.cache/merge-browsercheck.log, .cache/browsercheck/20261109T103305Z)
Hinweise für Reviewer: Import-Kachel steht nach der Export-Kachel; Fortsetzen-Text des Imports nennt weiter „der Mitgliederliste“, weil der Import nur Mitglieder kennt.
