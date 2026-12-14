# Beiträge V1-2: Löschung und Auskunft für Mitglieder per Pseudonym, Freigabe memberships/register

## Ziel
Seit V1-1 kann der Kern Modulen Zugehörigkeiten und das Register unter dem Mitglieds-Pseudonym liefern. Die beiden Berechtigungen sind aber gesperrt, weil Module bisher nur für Konten (`sub`) löschen und Auskunft geben. Mitglieder ohne Konto wären in Modulen wie Beiträge also weder löschbar noch auskunftsfähig. Danach erreicht jede Löschung und jede Auskunft eines Mitglieds die Module auch mit dem Pseudonym (`subject_kind=member`). Damit werden `core.memberships.read` und `core.register.read` erteilbar (Konzept Beiträge Abschnitt 3, 8, 10, E2).

## Umfang
- **Vorarbeit:** Zuerst `main` in den Branch holen, denn dort liegt Migration 0047 (K5-ii-a). Die Migrationen müssen ohne Lücke laufen.
- **Migration 0048:**
  - `erasure_parts.subject_kind TEXT NOT NULL DEFAULT 'account' CHECK (subject_kind IN ('account','member'))`. Bestehende Zeilen bekommen `account`.
  - Neue Tabelle `erasure_member_modules(module_id PK, since)`. Ein Trigger auf `oidc_clients` (INSERT und UPDATE OF manifest) trägt jedes Modul ein, dessen Manifest `core.memberships.read` oder `core.register.read` enthält. Der Eintrag bleibt beim Entzug der Berechtigung und beim Entfernen ohne `purge` stehen. Nur `ModulePurged` löscht ihn.
  - Kopfkommentar: Zweck und Frist („bis die Moduldaten gelöscht sind“). Daten zum Nachtragen gibt es nicht, weil die Rechte bisher nicht erteilbar waren.
- **`core/internal/erasure`:**
  - `Subjects` bekommt `MemberPseudonym`.
  - `EnqueueTx` mit `TargetMember` legt neben `core` je Modul aus `erasure_member_modules` einen Teil an: `subject` = Pseudonym, `subject_kind=member`. Module ohne Route warten wie bisher.
  - Für `TargetAccount` bleibt alles wie heute. Bei einem Mitglied mit Konto laufen also zwei Löschungen: das Konto mit `sub` über `DeleteMemberAccountTx` und das Mitglied mit dem Pseudonym.
  - `ModulesWithData` bekommt eine Schwester `MemberModules`.
- **`modcall.Erase`/`ExportTarget`:** Bei `member` wird `&subject_kind=member` angehängt. Bei `account` gibt es keinen Parameter, die Anfrage bleibt also bytegleich wie heute.
  - Ein Teil `member` zählt nur, wenn die Antwort `vos-erase.v1` erfüllt und `"subject_kind":"member"` enthält. Sonst gilt `invalid_response`, damit ein Modul ohne Unterstützung nicht still nichts löscht.
- **Auslöser:** Alle gehen über `EnqueueTx(TargetMember)`: Antrag (`EraseNow`/`eraseNowHook`), Fristlauf (`eraseHooks`) und `vos members erase` (über die API).
  - `replayErasures`: Ist ein Mitglied verschwunden, wird `er.Enqueue(TargetMember, restore)` aufgerufen statt `DropReplay`. Das Pseudonym braucht keine Zeile.
- **Vorschau:** `erasePreview` liefert die Module auch ohne Konto, als Vereinigung von Konto- und Mitglieds-Modulen. `member-erase-section.tsx` zeigt sie unabhängig von `preview.account`. Der Text in `vos members erase` und `dataExport.noAccount` (de/en) wird angepasst.
- **`dataexport`:**
  - Für jede Person mit Mitglied (mit oder ohne Konto) werden installierte Module ∩ `erasure_member_modules` mit Pseudonym und `subject_kind=member` gefragt. Die Antwort muss `"subject_kind":"member"` enthalten.
  - Im ZIP liegt das unter `modules/<id>/member/…`, getrennt vom Konto-Teil. Bericht und `manifest.json` führen die Teile getrennt.
- **Verträge (additiv):**
  - `vos-erase.v1`/`vos-export.v1` bekommen eine optionale Eigenschaft `subject_kind` (`account`|`member`).
  - In `sdk/pflicht-endpunkte.md` steht: Parameter fehlt = `account`, ein unbekannter Wert ergibt `400 invalid`, `member` muss zurückgemeldet werden.
  - `conformtest.Options` bekommt `MemberSubject`/`UnknownMemberSubject`. Sind sie gesetzt, laufen Export, Erase, gleiche Form und unbekannter Wert auch für `member`.
- **Freigabe:**
  - `core.memberships.read`/`core.register.read` kommen in `CorePermissions` und ins Schema-Enum. Die Testdaten wandern von `sdk/testdata/permissions/refused` nach `ok`.
  - `modules.ts` und die Locales bekommen Texte de/en. Der Register-Text nennt ausdrücklich „Namen, Ein-/Austritt und Mitgliedsnummer aller Mitglieder“.
  - Der Text bei `core.departments.read` bekommt den Zusatz „keine Personendaten“.
- **Doku:**
  - Neue Datei `docs/datenschutz/rueckweg-mitglieder.md` mit Zweck, Empfängern und Frist. Dort steht auch: `sub` im Register gibt es auch für gesperrte Konten.
  - Eintrag `member_register` in `core/internal/records/records.go` (Muster `member_directory`).
  - Ergänzt werden `loeschung.md`, `auskunft.md` und `sdk/kern-erreichen.md`: Dort fallen „Ab V1-2“ und anderer Backlog-Jargon weg, gesperrte Konten werden genannt.
- **Kleinkram V1-1:** Ein ungültiger Cursor in `structdir` ergibt `400 invalid_request` wie der Rest von `Authorize`. Der Test und `kern-erreichen.md` werden angepasst.

## Nicht im Umfang
- Das Modul Beiträge selbst (B1a ff.) und Änderungen an `modules/chat`/`modules/imkerei`. Sie fordern die Rechte nicht an und bekommen darum keine Mitglieds-Teile.
- Schreibpfade für Mitglieder (4-iii), `since`-Filter, E-Mail und Anschrift im Register (E9/B7), Rotation von `core.key`
- Leistung des Seitenabrufs in `structdir` (siehe Später)

## Akzeptanzkriterien
1. Der Migrationstest von 0047 auf 0048 mit offenen Konto-Teilen prüft: Die Teile bleiben erhalten und haben `subject_kind='account'`. Der Trigger trägt ein Modul ein, sobald das Manifest eines der beiden Rechte bekommt. Der Eintrag bleibt bei einem Update ohne das Recht und beim Entfernen ohne purge, und er geht mit `ModulePurged`.
2. `EnqueueTx(TargetMember)` legt je Modul aus `erasure_member_modules` einen Teil mit `subject_kind=member` und `subject = MemberPseudonym(modul, member)` an, auch für ein Modul ohne Route (das wartet). Ein Modul ohne das Recht bekommt keinen Teil. Bei `TargetAccount` ist alles unverändert, die bestehenden Tests sind grün.
3. Der Worker ruft einen Mitglieds-Teil mit `?subject=<pseudonym>&subject_kind=member` auf. Fehlt in der Antwort `subject_kind:"member"` oder ist sie falsch, gilt der Teil als `invalid_response` und bleibt offen. Konto-Teile haben keinen neuen Parameter (Tabellentest über das Anfrageziel).
4. Wiring-Tests für Antrag (HTTP), Fristlauf und `vos members erase`: Ein Mitglied ohne Konto erzeugt Mitglieds-Teile. Ein Mitglied mit Konto erzeugt einen Konto-Teil (`sub`) und einen Mitglieds-Teil (Pseudonym) im selben Modul.
5. `replayErasures`: Ein noch vorhandenes Mitglied wird gelöscht und eingereiht. Ein fehlendes Mitglied wird mit Mitglieds-Teilen eingereiht. In beiden Fällen ist die Zeile in `erasure_replays` danach weg.
6. Die Löschvorschau zeigt für ein Mitglied ohne Konto die Module mit Mitglieds-Daten (API, Oberfläche und CLI-Text). Der vitest von `member-erase-section` und die i18n-Prüfung (de und en) sind grün.
7. Die Auskunft für ein Mitglied ohne Konto fragt jedes Modul aus `erasure_member_modules`, das installiert ist, mit Pseudonym und `subject_kind=member`. Bei einem Mitglied mit Konto kommen beide Teile getrennt ins ZIP. Das Anfrageziel enthält nie die Mitglieds- oder Konto-ID. Eine Antwort ohne Rückmeldung von `subject_kind` ergibt den Status `error`.
8. `vosconform` akzeptiert `vos-erase.v1`/`vos-export.v1` mit und ohne `subject_kind` und lehnt andere Werte ab (Tabellentest). `pflicht-endpunkte.md` beschreibt Parameter, Vorgabe und Rückmeldung.
9. `conformtest` mit `MemberSubject` lässt ein Testmodul durchfallen, das `subject_kind` ignoriert oder nicht zurückmeldet. Ein korrektes Testmodul besteht. Ohne die Option läuft alles wie bisher.
10. `vos module validate` akzeptiert jetzt `core.memberships.read` und `core.register.read`. Der Schema-Enum gleicht `CorePermissions`, der Installationsdialog zeigt beide mit Text de/en, und der Text von `departments` sagt „keine Personendaten“.
11. Verzeichnis und Doku sind vollständig: `/vos/records` des Kerns enthält `member_register` mit Zweck und Frist. `docs/datenschutz/rueckweg-mitglieder.md` nennt `sub` auch für gesperrte Konten. In `sdk/` steht kein „V1-2“ mehr. Ein ungültiger Cursor ergibt `400 invalid_request`.
12. Ein Log-Test für Worker, Replay und Auskunft zeigt: Es steht kein Pseudonym, keine Mitglieds- oder Konto-ID und kein Anfrageziel darin. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- **Zu erteilende Rechte:** Personenbezogen sind `memberships` und `register`. Sie werden erst erteilbar, wenn Löschung (Art. 17) und Auskunft (Art. 15) für Mitglieder ohne Konto die Module erreichen.
- **Wer Mitglieds-Teile bekommt:** Nur Module, die je eines der Rechte hatten, und zwar dauerhaft bis zum Purge. So bleiben entzogene oder entfernte Module mit Daten nicht ohne Löschung. Andere Module erfahren nichts von gelöschten Mitgliedern.
- **Rückmeldung:** Die Pflicht, `subject_kind` zurückzumelden, verhindert, dass ein Modul ein Pseudonym als `sub` deutet und „gelöscht“ meldet, ohne etwas gelöscht zu haben.
- **Pseudonym:** Es wird nur in `erasure_parts.subject` gespeichert und geht mit dem Teil. Danach folgt wie bisher ein WAL-Checkpoint. Es steht nie in Logs, im Prüfprotokoll oder in Fehlermeldungen.
- **Prüfprotokoll:** `erasure.start` zählt die Module wie bisher. `subject_kind` steht nicht im Protokoll, weil der Zieltyp es schon sagt.
- **Modulgrenze:** Module bekommen nur ihr eigenes Pseudonym über `modcall` und keinen Zugriff auf Kern-Tabellen.

## Bedienung
Die Oberfläche ändert sich nur bei bestehenden Texten: Löschvorschau, Hinweis zur Auskunft und Berechtigungstexte im Installationsdialog. Alles läuft über i18n (de und en). Einen neuen Assistenten gibt es nicht.

## Vorbild
OIDC Pairwise Subject (wie `sub`). Die Löschwarteschlange mit Teilen je Modul kommt aus dem eigenen `erasure`-Paket. Wie bei hitobito wirken Löschungen auf Personen ohne Login auch in verbundenen Diensten.

## Später
- Der Seitenabruf von `structdir` liest je Seite alle Zeilen (O(n²) für einen ganzen Durchlauf). Das wird nach den ersten Beiträge-Installationen beobachtet. Falls nötig, kommt ein Pseudonym-Cache je Modul.
- `since`-Filter für `memberships`, E-Mail im Register (E9/B7)
