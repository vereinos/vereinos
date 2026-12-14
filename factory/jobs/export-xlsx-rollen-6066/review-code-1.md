# Code-Review Runde 1
Prüfungen: ./scripts/check – nicht erneut ausgeführt (laut Auftrag); laut build.md grün, Log in `WT/.cache/check.log`; browsercheck --core laut build.md grün (36/36).
## Befunde
Keine Befunde mit Einstufung „hoch“ oder „mittel“.
1. [niedrig] `core/internal/clubexport/write.go:128` – `count()` für `KindRoles` liest mit `ListRoles` nochmal die komplette Liste, nur um sie zu zählen (zusätzlich zum eigentlichen Export-Lauf) → unkritisch bei der erwarteten kleinen Rollenzahl eines Vereins, aber bei Bedarf könnte `write` die bereits gelesene Zeilenzahl zurückgeben, um die doppelte Abfrage zu sparen.
2. [niedrig] `core/internal/clubexport/clubexport.go:244` – `checkColumns`: `len(cols) > len(kind.Columns) → CodeDuplicate` ist eine Falls-zu-lang-Abkürzung statt eines direkten Duplikat-Fundes; korrekt (da Spalten sonst eindeutige Teilmenge sind), aber der Kommentar könnte das kurz begründen, um Verwechslung mit einem Bug zu vermeiden.

## Prüfung gegen Spec/AK
- AK1 (Rechte): `fresh()` prüft jedes Recht der Art einzeln vor Frische-Prüfung; `TestKindAccess` deckt fehlendes Recht, nur eines von beiden, fehlende Frische, jeweils auch `/check` ab. Passt.
- AK2/AK3/AK4 (XLSX-Struktur, Formelschutz, Reproduzierbarkeit): `xlsx.go` nutzt ausschließlich `archive/zip`+`encoding/xml`, nur `inlineStr`-Zellen, `xml.EscapeText` ersetzt unzulässige Steuerzeichen; `zipTime` fix auf 1980-01-01; `TestXLSXStructure`, `TestXLSXFormulasStayText`, `TestXLSXReproducible` decken das wie gefordert ab (fünf Einträge, kein `<f>`/`t="n"`, byte-gleiche Dateien bei verschobener Zeit).
- AK5/AK6 (Rollen-/Zuordnungs-Export): `roleRow`/`assignmentRow` plus `TestRolesExport`/`TestAssignmentsExport` prüfen sortierte Rechte, `builtin=true` für `admin`, Namen über das Konto, leere Namen bei Konto ohne Mitglied, nicht gewählte Spalten (`member_id`/`account_id`) erscheinen in keinem Format; seitenweises Lesen mit `PageSize=1` in `TestAssignmentsExport` deckt Vollständigkeit ab.
- AK7 (400 statt 500): `ParseRequest` deckt alle genannten Fälle ab (`format=vcard` bei Rollen, `status=` bei Rollen auch leer, unbekannte Spalte je Art); `TestKindParameters` testet das tabellengetrieben.
- AK8 (Audit/Logs ohne personenbezogene Daten): Audit-Eintrag vor erstem Byte (`download` in http.go), `TestKindAudit` prüft genau einen Eintrag mit erwarteten Details und Abwesenheit von Namen/IDs; `TestKindLogsHoldNoPersonalData` deckt den Fehlerpfad ab (Abbruch über `panic(http.ErrAbortHandler)`, Log ohne Namen).
- AK9 (Assistent-Stand): `wizard.go` prüft `columns`/`format` gegen die gespeicherte Art, `status`/`sep` bleiben Pflicht wie Teil a; `TestWizardKinds` prüft ungültige Kombination (400) und dass ein alter `members`-Stand weiterhin gelesen wird; `desk.go`/`TestDeskSourceKinds` prüfen, dass die Schreibtisch-Karte alle Rechte der gespeicherten Art braucht.
- AK10 (vitest UI): nicht im Detail nachvollzogen (kein Testlauf durchgeführt, siehe Auftrag), aber `lib/club-export.ts` (`allowedKinds`, `withKind`, `KIND_SPECS`) und `admin-export.test.tsx`-Diff passen inhaltlich zur Spec (nur erlaubte Arten in Schritt 1, vCard nur bei Mitgliedern).
- AK11 (Handprüfung LibreOffice/Excel): laut build.md bewusst offen, nicht automatisierbar; Reviewer kann das nicht ersetzen, sollte aber vor Freigabe der Fabrik nachgeholt werden (liegt außerhalb des Codereviews).
- `records.go`-Diff ergänzt die neuen Datenarten und den weiteren Rechtekreis korrekt um die Spec-Vorgabe „records-Eintrag … um die neuen Datenarten ergänzen“.

## Einfachheit / Konventionen
- Keine neue Abhängigkeit; `roles.ListAssignments`/`CountAssignments` bleiben in `package roles` und importieren wie gefordert nicht `auth`/`members` direkt, sondern lesen `accounts`/`members` per SQL-Join wie die bestehende `accountState`-Methode.
- `RoleSource`-Interface ist schmal wie `MemberSource`; `row`-Interface (`text`/`json`) vereinheitlicht die drei Zeilentypen ohne unnötige Abstraktion.
- Tabellengetriebene Tests neben dem Code (`roles_test.go`, `xlsx_test.go`, `assignments_test.go`) entsprechend CLAUDE.md.
- Kommentare erklären das Warum (z. B. doppelte Lese-Begründung für `CountAssignments` steht in den Hinweisen für Reviewer, nicht im Code – siehe Befund 1).

Urteil: OK
