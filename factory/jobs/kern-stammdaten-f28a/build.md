## Runde 1
Status: FERTIG
Commits: 4695f7d core: optional member details with field switches (K4 part 1)
Geändert:
- `core/internal/store/migrations/0045_member_details.sql` – 8 nullable Spalten in `members` mit CHECKs (inkl. `birth_date <= joined_on`, Domain klein, keine Steuer-/Leerzeichen in E-Mail), eindeutiger Index `member_number COLLATE NOCASE` (nur nicht NULL), einzeilige `member_field_config` (`fields` leer, `wizard` open).
- `core/internal/members/fields.go` (neu) – Feldregeln (`checkOptional`), `Details`-Struct (Member bleibt vergleichbar), `Fields`, `SetFields` (Dry-Run, Ausschalten leert Spalten in derselben Tx, braucht frische Sitzung, `member.fields_set` mit enabled/disabled/erased, danach WAL-Checkpoint), Hinweis-Zustand, `NextNumber` (math/big, max. 20 Zeichen).
- `core/internal/members/countries.go` (neu) – ISO-3166-1-alpha-2-Liste (249 Codes).
- `core/internal/members/members.go` – Create/Update/Scan mit optionalen Feldern; Prüfung „eingeschaltet“ vor der Validierung und erneut in der Tx; `taken` aus dem Unique-Index; `after_joined`; Audit nennt nur Feldnamen.
- `core/internal/members/http.go`, `fields_http.go` (neu) – Antworten zeigen nur eingeschaltete Felder (ein, aber leer: `null`), `birth_date` nur mit `core.members.birthdate` (Schreiben ohne → 403 mit `rights`); neue Routen `next-number`, `fields`, `fields/wizard`; `GET …/fields` geht mit `members.read` oder `club.write` (Einstellungsseite für Vorstand ohne Mitgliederrecht). Änderungen in `http.go` additiv (Aufrufstellen `toJSON` → `writeMember`).
- `core/internal/access/access.go` – neues Recht `core.members.birthdate` (am Ende von `CoreRights`, setzt `members.read` voraus; Admin hat es implizit).
- `core/internal/records/records.go` – Records je Feld/Feldgruppe (`member_number`, `member_email`, `member_phone`, `member_address`, `member_birth_date`) außerhalb von `records.Core`, `MemberFields`, `WithMemberFields`.
- `core/internal/ropa/ropa.go` + `cmd/vos-core/records_wiring.go` – `Options.MemberFields`: eingeschaltete Datenarten direkt nach „members“; neue Golden-Dateien `register-fields-{de,en}.golden.md`.
- `core/internal/dataexport/collect.go` + `cmd/vos-core/dataexport_wiring.go` – gesetzte Felder in `core/person.json`, Bericht (de/en) nennt die Verarbeitungen der gesetzten Felder.
- Tests: `members/fields_test.go` (Regeln tabellengetrieben, DB-CHECKs ohne Service, disabled, taken, next-number, Ausschalten mit reauth/dry_run/Audit, Recht Geburtsdatum, keine Werte in Audit/slog, keine Spur auf Platte), `store` Migration 0045, `records`, `ropa`, `dataexport`, angepasste Rechte-Listen in `access`/`roles`; Tests mit `INSERT INTO members VALUES` auf Spaltenliste umgestellt.
- Web: `lib/member-fields.ts`, `lib/countries.ts` (neu), `lib/members.ts` (Details), `components/member-form.tsx` (Felder je Typ, Land als Auswahl, feldeigene Fehlertexte), `member-new.tsx` (Nummernvorschlag), `member-edit.tsx`, `pages/admin-member-fields.tsx` (neu, Schalter mit Zweck, Bestätigungsdialog mit Anzahl, `useReauth`), `components/member-fields-hint.tsx` (neu, „Einrichten“/„Später“/„Jetzt nicht“), Kachel unter Verwaltung → Verein, Route, Recht im Rollen-Editor, i18n de/en, Tests `pages/member-fields.test.tsx`; Test-Stub `test/members.tsx` kennt die neuen Endpunkte.
- E2E: Einrichtung schaltet alle Felder ein, gibt Anna Werte, lässt den Hinweis offen; Ablauf `core/mitglieder` prüft Liste mit Hinweis, Mitgliedsseite mit Angaben und die Einstellungsseite (lesend, parallel-sicher).
- Doku: `docs/mitglieder.md` (Abschnitt „Angaben zu Mitgliedern“, API, Fehlercodes), `docs/rollen.md`, `docs/datenschutz/mitglieder-angaben.md` (neu), `verzeichnis.md`, `pruefprotokoll.md`, `docs/browserpruefung.md`, Hilfe `docs/hilfe/{de,en}/mitglieder-angaben.md`.
Prüfungen: ./scripts/check – gofmt, vet, Go-Tests (alle Pakete), Fuzz, Release-/Katalog-Signatur, Modul-Manifeste, i18n, shellcheck, typecheck, Web-Pakete ui/chat/topbar/imkerei und e2e-unit (`# skipped 0`) grün; im Paket app scheiterten in drei Läufen jeweils andere, fremde Dateien (admin-modules*, admin-export, departments-wizard, member-access) mit „Test timed out in 5000ms“ und Folgefehlern bei Load-Average 110–125 durch parallele Fabrik-Jobs. Jede dieser Dateien ist einzeln grün, `member-fields.test.tsx` und alle geänderten Tests ebenso; der vollständige app-Lauf war vor der Lastspitze bis auf eine solche Zeitüberschreitung grün. Bitte bei ruhiger Maschine `./scripts/check` wiederholen. ./scripts/browsercheck --core --flow core/mitglieder – grün (4/4, 360 px/Desktop, hell/dunkel, axe, Konsole).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Fehlercode für Geburtsdatum in der Zukunft ist `invalid_date` (Spec nennt keinen eigenen Code).
- „Später“ blendet den Hinweis bis zur nächsten Anmeldung aus: Kern speichert `later`, der Browser-Tab merkt sich das Verschieben in `sessionStorage` (`vos.memberFields.later`, kein Wert). Ein neuer Tab gilt damit als neue Anmeldung – bewusste Vereinfachung ohne Server-Zustand je Sitzung.
- Der Bericht der Auskunft zeigt keine Werte (wie bisher bei Name/Datum), sondern die Verarbeitungen der gesetzten Felder; die Werte stehen in `core/person.json`.
- `PUT …/fields` setzt den Hinweis auf `done`, außer er war `dismissed`. Geänderte Feldmenge ohne Unterschied schreibt nichts und protokolliert nichts.
- Import (clubimport) ändert `joined_on` ohne Blick aufs Geburtsdatum; liegt ein Geburtsdatum danach, greift der DB-CHECK (Fehler statt stiller Daten). Spalten für Import/Export sind Teil 2.
- Das neue Recht steht am Ende von `CoreRights`/`CORE_RIGHTS` (weniger Konflikte mit parallelen Jobs).

## Runde 2
Status: FERTIG
Commits: 8acbdbf Merge branch 'main' into factory/kern-stammdaten-f28a · 56dc473 members: refuse earlier joined_on without the birth date right
Geändert:
- Merge mit main (Kalender-Termine): Konflikte nur in Rechte-Listen, Hilfe-Liste und i18n; `core.members.birthdate` steht jetzt nach `core.calendar.manage` (Index 21, 27 Rechte im Katalog mit Imkerei), Hilfeseite `mitglieder-angaben` nach `konfiguration`; beide Rechte in `docs/rollen.md`, de/en-Locales, `roles.ts`. `role-edit.test.tsx` zählt jetzt 22 Kern-Rechte (Folge des Merges).
- `core/internal/members/members.go` – `Changes.BirthDateHidden`: im Schreib-Tx wird ein `joined_on` früher als der gespeicherte Wert abgelehnt (`access.Forbidden(MembersBirthdate)`), solange `birth_date` eingeschaltet ist (Konfiguration in derselben Tx gelesen) – vor jeder Prüfung, die das Geburtsdatum berührt, also unabhängig von dessen Wert.
- `core/internal/members/http.go` – `update` setzt `BirthDateHidden`, wenn `joined_on` im Body steht und der Aufrufer das Recht nicht hat.
- `core/internal/members/fields.go` – fehlgeschlagener WAL-Checkpoint nach dem Commit wird nur per `slog.ErrorContext` geloggt, die Antwort bleibt normal.
- `core/internal/members/fields_test.go` – `TestBirthDateJoinedOnOracle`: ohne Recht liefern Kandidat vor und nach dem Geburtsdatum sowie ein Mitglied ohne Geburtsdatum dieselbe Antwort (`403 {"error":"forbidden","rights":["core.members.birthdate"]}`), nichts wird geändert; späteres/gleiches `joined_on` geht; Anlegen ohne Recht mit beliebigem Eintritt geht und zeigt kein Geburtsdatum; ausgeschaltetes Feld → kein 403; mit Recht weiter `after_joined`.
- `web/app/src/pages/admin-member-fields.tsx` + Locales – Frist je Feld (unter dem Zweck, statt einmal unter der Liste); bei 0 Betroffenen eigener Titel/Text/Knopf („Angaben ausschalten?“, „Bei keinem Mitglied ist dazu etwas gespeichert …“, „Ausschalten“); „Gespeichert.“ mit Folge; alle Knöpfe der Seite und des Dialogs mit `wrapButtonClass`.
- Hinweis-Karte (`memberFields.hint.text`) nennt, dass man es auch nach „Jetzt nicht“ unter Verwaltung → Verein → Angaben zu Mitgliedern findet.
- `docs/hilfe/{de,en}/mitglieder-angaben.md` – „Passkey oder Bestätigungscode“; `docs/mitglieder.md`, `docs/rollen.md` – neue 403-Regel für früheres `joined_on`.
- `web/app/src/pages/member-fields.test.tsx` – Tests für Frist je Feld, Text bei 0 Betroffenen, „Gespeichert.“ mit Folge, Hinweistext.
Prüfungen: ./scripts/check – Go (alle Pakete, `# skipped 0`), gofmt, vet, i18n, Manifeste, typecheck, Web-Pakete ui/topbar/chat/imkerei grün. Paket app: zwei Läufe bei Load-Average 106–140 (parallele Fabrik-Jobs) mit „Test timed out in 5000ms“ in jeweils anderen fremden Dateien (Lauf 1: domain-setup, admin-modules-manage; Lauf 2: role-origins, admin-export, admin-modules). Lauf 1 zeigte zusätzlich einen echten Merge-Fehler (role-edit „0 von 21“ → 22), behoben. Danach: die betroffenen Dateien einzeln mit Standard-Timeout grün, ganzes Paket app mit `--testTimeout=30000` grün (88 Dateien, 2187 Tests). Bitte bei ruhiger Maschine `./scripts/check` wiederholen.
./scripts/browsercheck --core --flow core/mitglieder – grün (4/4, 360 px/Desktop, hell/dunkel).
Review-Punkte:
- Security 1 [mittel] Geburtsdatum-Orakel über `joined_on` – behoben (siehe oben, Test `TestBirthDateJoinedOnOracle`). Anlegen: ohne gespeichertes Geburtsdatum gibt es nichts zu verraten; `POST` ohne `birth_date` bleibt ohne Recht erlaubt, mit `birth_date` 403 (bestehender Test). „joined_on neu setzen, wenn vorher keins war“ kommt beim Bearbeiten nicht vor (`joined_on` ist `NOT NULL`).
- Security 2 [niedrig] Import ändert `joined_on` ohne Blick aufs Geburtsdatum – **Teil 2** (Import-Spalten): beim Abgleich wie Befund 1 zeilenweise ablehnen (ohne Geburtsdatum-Recht früheren Eintritt bei eingeschaltetem Feld nicht übernehmen), ohne den Wert preiszugeben. Bis dahin greift der DB-CHECK (ganzer Import scheitert allgemein).
- Code 1 [niedrig] Checkpoint-Fehler nach Commit – behoben (nur geloggt). Kein eigener Test: `store.Checkpoint` ist nicht injizierbar, ein Fehlschlag außer „busy“ lässt sich im Test nicht ohne Umbau erzeugen.
- Code 2 [niedrig] NextNumber O(n) – Hinweis, keine Änderung (Reviewer: nicht nötig).
- Code 3 [niedrig] Konflikte mit Job 4-i – Hinweis für den später gemergten Job, nichts zu tun.
- UI 1 [niedrig] nativer Schalter statt M3-Switch – nicht übernommen: `web/ui` hat keinen Switch; eigenen Baustein zu ergänzen ist nicht Teil dieses Jobs (Ziel ≥ 48 px, Tastatur und Fokus stimmen laut Review).
- UI 2 [niedrig] `wrapButtonClass` – behoben (Speichern, Zurück, Abbrechen, Bestätigen).
- UI 3 – kein Mangel.
- UX 1 Frist je Feld – behoben. UX 2 Text bei 0 – behoben. UX 3 „Gespeichert.“ mit Folge – behoben. UX 4 „Jetzt nicht“ – behoben. UX 5 Hilfe Passkey/Code – behoben.
- UX 6 [niedrig] Anschrift als Gruppe – nicht übernommen: betrifft Bedienlogik, nicht nur Text; Spec verlangt Schalter je Feld. Kandidat für später.
Hinweise für Reviewer:
- Die 403-Prüfung liegt in der Schreib-Transaktion (gespeichertes `joined_on` und Feld-Konfiguration aus derselben Tx) und kommt vor `after_left`, Abteilungs- und Geburtsdatumsprüfung. Formatfehler anderer Felder (400) kommen weiterhin vorher; sie hängen nicht vom Geburtsdatum ab.
- Mit Recht oder bei ausgeschaltetem Geburtsdatum ändert sich nichts.
- Die Frist steht jetzt in jedem der acht Feldkästen (im `aria-describedby` zusammen mit dem Zweck); der Sammelsatz unter der Liste entfällt.
