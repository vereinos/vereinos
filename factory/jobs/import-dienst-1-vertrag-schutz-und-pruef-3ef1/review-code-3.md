# Code-Review Runde 3
Prüfungen: ./scripts/check – grün (selbst ausgeführt auf 73b169979, Arbeitsbaum vorher sauber).

Umfang: nur Commit 73b169979 (Empfängertext de/en zum Verzeichniseintrag `member_register` in `core/internal/records/records.go`).

Der Text stimmt sachlich:
- Die beiden Berechtigungen (`core.register.read`, `core.memberships.read`) sind unverändert genannt. Das „Nur“ ist zu Recht entfallen, weil ein weiterer Empfängerkreis folgt.
- Module mit Import-Liste mit Mitgliedsfeld erhalten laut Vertrag aus dem Register nur das Pseudonym (Zellen vom Typ `member`), weder Namen noch andere Registerangaben. Die übrigen Zellen stammen aus der eingelesenen Tabelle, nicht aus dem Register.
- de und en sagen dasselbe. Der Satz zur Löschung in `Retention` passt dazu.
- Einschränkung: Noch ruft kein Kern den Import auf. Der Satz beschreibt den Vertrag; Job 2 muss ihn beim Mitgliederabgleich einhalten.

## Befunde
Keine.

Urteil: OK
