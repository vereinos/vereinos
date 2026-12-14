# Code-Review Runde 2
Prüfungen: ./scripts/check – nicht vollständig wiederholt (Last); stattdessen `go test -count=1 ./core/... ./docs/...` grün (keine FAIL-Zeilen), vitest `member-fields` + `role-edit` mit `--testTimeout=30000` grün (2 Dateien, 39 Tests). Keine Konfliktmarker im Baum.
## Befunde
1. [niedrig] core/internal/members/members.go:660 – String-Vergleich `*c.JoinedOn < m.JoinedOn` ist korrekt, weil `checkDate` vorher das Format YYYY-MM-DD erzwingt (Z. 623). Kein Handlungsbedarf, ggf. Kommentar dort.
2. [niedrig] core/internal/members/fields.go – Checkpoint-Fehler wird nur geloggt (ohne personenbezogene Daten); kein Test, Begründung im Build nachvollziehbar.
3. [niedrig] Import-Pfad (Security 2) bleibt offen und ist als Teil 2 dokumentiert; bis dahin greift der DB-CHECK. Akzeptabel.

Prüfung der Konfliktauflösung: Rechte-Liste Go (`access.go`: CalendarManage, danach MembersBirthdate), TS (`roles.ts`: gleiche Reihenfolge), `docs/rollen.md` (beide Rechte, Voraussetzung und neue 403-Regel), Hilfeseiten und Locales sind konsistent; Katalog-/Rollen-Tests und i18n-Prüfung grün. Die 403-Prüfung liegt in der Schreib-Tx, liest die Feldkonfiguration in derselben Tx und kommt vor allen Prüfungen, die das Geburtsdatum berühren; der Test `TestBirthDateJoinedOnOracle` deckt gleiche Antwort für alle Kandidaten, spätere Daten, ausgeschaltetes Feld und das Recht ab. Web-Änderungen (Frist je Feld, 0-Betroffene-Text, „Gespeichert.“) sind durch Tests abgedeckt.
Urteil: OK
