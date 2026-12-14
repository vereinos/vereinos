## Runde 1
Status: FERTIG
Commits: 46225e86 Erase and export members under their pseudonym (davor Fast-Forward auf main mit 0047_mail_broadcast)
Geändert:
- core/internal/store/migrations/0048_erasure_members.sql – `erasure_parts.subject_kind`, Tabelle `erasure_member_modules` mit Triggern auf `oidc_clients` (INSERT, UPDATE OF manifest); `since` = letztes Speichern eines Manifests mit dem Recht, damit ein Purge vor einer Neuinstallation den Eintrag nicht streicht
- core/internal/store/erasuremembers_test.go – Migrationstest 0047→0048 (AC 1)
- core/internal/erasure/erasure.go, protocol.go – `Subjects.MemberPseudonym`, Mitglieds-Teile in `EnqueueTx`, `MemberModules`/`ListMemberModules`, Prüfung der Rückmeldung, `ModulePurged` streicht auch aus `erasure_member_modules`; `DropReplay` entfernt (tot)
- core/internal/erasure/member_test.go – AC 1 (Purge), 2, 3
- core/internal/modcall – `SubjectAccount/SubjectMember`, `EraseTarget`, `ExportTarget`/`ExportFileTarget` mit Art, `KindReported` (gemeinsam für Löschung und Auskunft); Konto-Ziele bytegleich (Tabellentest)
- core/internal/dataexport – Option `MemberModules`, Teile je Modul für Konto und Mitglied, ZIP `modules/<id>/member/…`, `manifest.json` `modules/<id>/member`, API-Feld `subject_kind`, Fehler `subject_kind`; Bericht „– Daten zum Mitglied“; Golden-Dateien neu
- core/cmd/vos-core/erase_now.go – Vorschau als Vereinigung, Replay eines fehlenden Mitglieds reiht ein; dataexport_wiring.go verdrahtet `MemberModules`
- core/cmd/vos-core/*_test.go – Wiring Antrag (HTTP, gleicher Weg wie `vos members erase`), Fristlauf, Replay, Log-Prüfungen (AC 4, 5, 12); structdir-Wiring prüft jetzt 200 mit Recht
- core/cmd/vos – Text von `members erase` und Hilfe
- core/internal/manifest, sdk/module.schema.json, sdk/testdata/permissions – Rechte erteilbar; refused/ enthält jetzt `unknown.json` (core.members.erase), damit die Ablehnungsprüfung in scripts/check nicht leer läuft
- core/internal/structdir – ungültiger Cursor `400 invalid_request`, Paketkommentar ohne V1-2
- core/internal/records – `member_register`
- sdk/contracts vos-erase/vos-export – optionales `subject_kind`; sdk/vosconform Tests; conformtest `MemberSubject`/`UnknownMemberSubject` (member.go) mit Referenzmodul-Varianten
- web – member-erase-section zeigt Module ohne Konto, data-export Teil des Mitglieds getrennt, Rechte-Texte de/en, noAccount-Texte
- docs – neu datenschutz/rueckweg-mitglieder.md; loeschung.md, auskunft.md, verzeichnis.md, mitglieder.md; sdk/pflicht-endpunkte.md (Abschnitt „Mitglieder ohne Konto“), sdk/kern-erreichen.md ohne V1-2
Prüfungen: ./scripts/check – grün (inkl. web, # skipped 0)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- AC 1 „geht mit ModulePurged“ ist in core/internal/erasure/member_test.go (TestMemberModulePurged) geprüft, nicht im Store-Migrationstest (store kann erasure nicht importieren).
- Konto-Teile: Ein Modul darf `"subject_kind":"account"` zurückmelden oder weglassen; `"member"` bei einem Konto gilt als ungültig.
- Auskunft holt `/vos/records` je Teil, beim Mitglied mit Konto also zweimal (getrennt im ZIP); bewusst einfach gehalten.
- Mitglieds-Teile sind ausgeschlossen vom `erasure_kept_modules`-Mechanismus: ein Modul ohne Route bekommt seinen Teil trotzdem (wartet).
- members-Paket (4-iii) nicht angefasst; nur core/cmd/vos-core/erase_now.go.

## Runde 2
Status: FERTIG
Commits: 2a7f6a13 Keep member modules reinstalled in their purge second
Geändert:
- core/internal/erasure/erasure.go – `erasure_member_modules` wird bei `ModulePurged` nur mit `since < finished` gestrichen (Gleichstand behält den Eintrag).
- core/internal/erasure/member_test.go – neuer Tabellentest `TestMemberModulePurgedSameSecond` (gleiche Sekunde bleibt, Sekunde davor bleibt, nächste Sekunde streicht); schlägt mit `<=` fehl.
- core/cmd/vos-core/inbox_wiring.go – Kommentar zu `eraseHooks` nennt jetzt die Mitglieds-Teile.
- core/cmd/vos-core/erase_now.go – zu lange Kommentarzeile bei `replayErasures` umbrochen.
- web/app/src/components/module-dialogs.tsx, module-update-dialog.tsx – `wrap-anywhere` am Rechte-`<li>` statt nur am `<code>`.
- web/app/src/locales/de.json, en.json – `dataExport.noAccount`: „etwa eine Beitragsverwaltung“ statt „etwa für Beiträge“.
- docs/datenschutz/rueckweg-mitglieder.md – Zwei-Satz-Überblick für den Vorstand vorangestellt.
- docs/datenschutz/loeschung.md – Gleichstands-Regel beim Streichen aus `erasure_member_modules` beschrieben.
Prüfungen: ./scripts/check – grün (# skipped 0). `git merge main`: bereits aktuell.
Review-Punkte:
- Security 1 (gleiche Sekunde): behoben mit `since < ?`. Der Trigger mit Sekundenbruchteil wurde bewusst nicht gewählt: `formatTime` schreibt `finished` ohne Bruchteil, und als Text gilt `…:05.123Z` < `…:05Z` ('.' < 'Z'), der Vergleich wäre also falsch. Migration 0048 bleibt unverändert. Ein zu lange gehaltener Eintrag kostet nur einen wartenden Teil.
- Security 2 (Kommentar `eraseHooks`): behoben.
- Code 1 (records zweimal je Modul): kein Handlungsbedarf laut Review.
- Code 2 (Kommentarzeile `erase_now.go`): behoben.
- Code 3 (Merge-Hinweis): main gemergt, keine Konflikte.
- UI 1 (`wrap-anywhere`): behoben. UI 2/3: kein Handlungsbedarf.
- UX 3 („etwa für Beiträge“): behoben. UX 6 (Überblick für Vorstände): behoben.
- UX 2 (Anzeigenamen statt Modul-IDs im Löschdialog): nicht übernommen, betrifft Verhalten und war schon vorher so; laut Review eigener Auftrag.
- UX 4 (Satz zu Mitgliedschaften ggf. kürzen): nicht übernommen; das Review hält ihn für vertretbar, und er nennt den Umfang, den die Freigabe braucht.
- UX 1, 5, 7: kein Handlungsbedarf.
Hinweise für Reviewer: `erasure_kept_modules` behält bewusst `since <= ?` (unverändert, nicht Teil des Befunds).
