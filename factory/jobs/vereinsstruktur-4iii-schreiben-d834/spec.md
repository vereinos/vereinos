# Vereinsstruktur Teil 4-iii: Mitglieder und Zugehörigkeiten im Geltungsbereich schreiben

## Ziel
Seit 4-i/4-ii liest eine Abteilungsleitung mit `core.members.read` im Bereich ihre Mitglieder, aber jedes Anlegen oder Ändern braucht `core.members.write` vereinsweit. Dann sieht und ändert sie alle Mitglieder (Art. 9 bei Abteilungen wie „Rehasport“). Danach pflegt sie mit `core.members.write` im Bereich (Abteilung samt Unterabteilungen) Mitglieder und Zugehörigkeiten ihres Bereichs. Die Pflichten (a)–(c) aus `docs/konzept-vereinsstruktur.md` Abschnitt 6 werden im Kern durchgesetzt, und alles außerhalb des Bereichs bleibt verschlossen. Dazu kommt der Kleinkram aus 4-i.

## Umfang
- **Begriffe:** „im Bereich“ = wie `MembersInScope` (wirksame oder künftige Zugehörigkeit in einer Bereichsabteilung, Mitglied nicht ausgetreten). „Nur im Bereich“ = **jede** Zugehörigkeit des Mitglieds liegt im Bereich, auch beendete. Annahme: Beendete zählen mit, denn sonst verraten Fehler wie `after_department_start` Daten außerhalb des Bereichs.
- **`departments`, neue Abfrage (ersetzt Einzelprüfungen):** `MemberScope(ctx, q Querier, memberID string, deptIDs []string, day string) (in, outside bool, err error)` mit einer SQL-Abfrage (`EXISTS`), auch in einer `*sql.Tx` nutzbar. `members.InScope` und der Handler `memberships` prüfen damit, statt `MembersInScope` und `slices.Contains` zu nutzen. `main.go` verdrahtet sie per Callback in `members` (keine Abhängigkeit `members → departments`).
- **`members` (http.go, scope.go, members.go):** Schreibende Anfragen lesen `access.AuthorizeScope(MembersWrite)`. Ist das Recht vereinsweit, ändert sich nichts.
  - `POST /api/v1/members`: neue optionale Felder `department_id` und `fee_type_id`. Mitglied und Zugehörigkeit (`started_on` = `joined_on`) entstehen in **einer** Transaktion über `departments.AddTx`, das als Callback gesetzt wird. Das ist dieselbe Dienstfunktion wie beim Import, MembershipGuard eingeschlossen. Wer nur im Bereich schreibt, muss `department_id` angeben (`400 fields.department_id=required`). Eine Abteilung außerhalb des Bereichs ergibt `400 fields.department_id=unknown`. Vereinsweit Berechtigte dürfen die Felder ebenfalls nutzen.
  - `PATCH /api/v1/members/{id}` im Bereich nur, wenn das Mitglied „im Bereich“ ist (sonst `404 not_found`), „nur im Bereich“ ist (sonst `403 forbidden`, Pflicht c) und **kein Konto** hat (sonst `403`). Annahme: Bei einem Konto entscheiden Name und E-Mail-Adresse über Einladung und Anmeldung, das bleibt vereinsweit. Geprüft wird in der Schreibtransaktion über den Callback. Die K4-Regel gilt unverändert: `mayBirthDate` prüft nur vereinsweit, deshalb führt ein früheres `joined_on` bei eingeschaltetem Geburtsdatum zu `403 core.members.birthdate`.
  - Nur vereinsweit bleiben (Pflicht c): `POST`/`DELETE /{id}/leave`, `POST /self`, `GET /next-number`, Löschung (schon `core.privacy.manage`), Felder-Einstellungen, Import und Export.
- **`departments` (memberships.go, http.go):** `POST /members/{id}/departments`, `PATCH`/`DELETE …/{mid}` und `POST …/{mid}/fee-change` gelten mit Bereich. Die Dienstfunktionen `Add`, `UpdateMembership`, `RemoveMembership` und `ChangeFee` bekommen den Bereich als Parameter, `access.Scope{All:true}` bedeutet vereinsweit. Sie prüfen in der Schreibtransaktion gegen `before`:
  - Pflicht (a): Das Mitglied ist schon im Bereich, sonst `404`.
  - Die Zielabteilung liegt im Bereich, sonst `400 fields.department_id=unknown`.
  - Pflicht (b): Die Zugehörigkeit `{mid}` liegt im Bereich und wird weiter mit `id = ? AND member_id = ?` geladen, sonst `404`.
  - Fehlerfelder beziehen sich nie auf eine Zugehörigkeit außerhalb des Bereichs.
- **Unverändert wirksam:** Der MembershipGuard bzw. `rolereach` prüft die Wege 1, 3 und 4 der Wegeliste. Erreicht eine Änderung im Bereich eine Rolle über eine Regelgruppe, die die schreibende Person nicht vergeben darf, folgt `403`. Das Prüfprotokoll nutzt die bestehenden Aktionen `member.*` und `membership.*` mit der Person als Akteur.
- **Kleinkram 4-i:**
  - `DeleteFeeType` verliert die tote Abfrage `scopedRoles(…, <fee_type_id>)`, weil Zuweisungen an Abteilungen hängen, nicht an Beitragsarten.
  - Neu `vos departments list [--json]` in `core/cmd/vos/departments.go` auf `GET /api/v1/departments`: ID, Pfad („Fußball / Jugend“), Zahl der Mitglieder, falls geliefert. Mit Bereich sind nur die Abteilungen des Bereichs sichtbar.
- **Doku:** `docs/rollen.md` (Rollen mit Geltungsbereich: was im Bereich schreibbar ist, was nicht), `docs/mitglieder.md` (`department_id` beim Anlegen), `docs/abteilungen.md`, `docs/cli.md`, `docs/konzept-vereinsstruktur.md` (Stand 4-iii).
- Keine Migration und keine neue Datenart.

## Nicht im Umfang
Oberfläche (Bearbeiten-Knöpfe und „Neues Mitglied“ für Abteilungsleitungen, `hasRightSomewhere(core.members.write)`), Hilfe und Browserprüfung, `next-number` im Bereich, Gruppen, Import, Export, Rundmail (K5-ii), Module/SDK (4b), Löschung und Auskunft (V1-2: `core/internal/erasure`, `dataexport` werden nicht berührt).

## Akzeptanzkriterien
Testaufbau: Konto L hat nur die Bereichsrolle `core.members.read`+`write` auf „Fußball“ (mit „Fußball / Jugend“). Daneben gibt es „Tennis“ und eine Regelgruppe mit gebundener Rolle.
1. **Fail-closed (Tabellentest, L):**
   - `POST`/`DELETE /{id}/leave`, `POST /self`, `GET /next-number`, `PUT /fields`, Import und `POST /{id}/erase` ergeben `403`.
   - `POST /members` ohne `department_id` ergibt `400 fields.department_id=required`.
   - Ein Konto nur mit Bereichs-`read` (ohne `write`) bekommt auf jedem Schreibpfad `403`.
2. **Anlegen:** `POST /members` von L mit `department_id`=„Fußball / Jugend“ ergibt `201`. Das Mitglied steht danach in `GET /members` von L, das Prüfprotokoll hat `member.create` und `membership.add`.
   - Mit „Tennis“ folgt `400 fields.department_id=unknown`.
   - Mit einer Beitragsart einer anderen Abteilung folgt ein Fehler.
   - Bei beiden Fehlern ist danach **keine** Mitgliedszeile vorhanden (eine Transaktion).
   - Vereinsweit funktioniert `POST` mit und ohne `department_id`.
3. **Ändern (Pflicht c):** `PATCH /members/{id}` von L ergibt:
   - Mitglied nur in Fußball: `200`.
   - Fußball und Tennis, auch mit beendeter Tennis-Zugehörigkeit: `403`, nichts geändert.
   - Nur Tennis oder ausgetreten: `404`.
   - Mitglied mit Konto: `403`.
4. **K4-Regel im Bereich:** Bei eingeschaltetem Geburtsdatum ergibt ein früheres `joined_on` von L `403 core.members.birthdate`, ob ein Geburtsdatum gespeichert ist oder nicht. `birth_date` im Body (`POST`/`PATCH`) ergibt `403`.
5. **Zugehörigkeit anlegen (Pflicht a):** `POST /members/{id}/departments` von L ergibt:
   - Mitglied im Bereich, Abteilung „Fußball / Jugend“: `201`.
   - Mitglied nur in Tennis, auch mit Abteilung „Fußball“: `404`.
   - Abteilung „Tennis“ bei einem Mitglied im Bereich: `400 fields.department_id=unknown`.
6. **Zugehörigkeit ändern (Pflicht b):** Ein Mitglied hat Fußball und Tennis. `PATCH`, `DELETE` und `fee-change` von L auf die Tennis-Zugehörigkeit ergeben `404`, nichts geändert. Auf die Fußball-Zugehörigkeit gelingen sie, und Antworten und Fehlerfelder nennen Tennis nicht. Ein `{mid}` eines anderen Mitglieds ergibt `404`.
7. **In der Transaktion:** Service-Tests rufen `Add`, `UpdateMembership`, `RemoveMembership`, `ChangeFee` und `members.Update` direkt mit einem Bereich auf, der die Zugehörigkeit bzw. Abteilung nicht enthält. Sie belegen die Ablehnung ohne Handler-Vorprüfung, mit Rollback.
8. **Wegeliste:** Würde L mit einer Zugehörigkeit (Anlegen mit Abteilung, `POST`, `PATCH started_on`, `fee-change`) oder mit `joined_on` eine Regelgruppe mit gebundener Rolle erreichen, die L nicht vergeben darf, folgt `403`, nichts geschrieben.
9. **Kleinkram:**
   - `members.InScope` und der Handler `memberships` nutzen `MemberScope` (Test plus Prüfung, dass `MembersInScope` dort nicht mehr aufgerufen wird).
   - Eine Beitragsart in einer Abteilung mit Bereichszuweisung lässt sich löschen, wenn sie unbenutzt ist.
   - `DeleteFeeType` ruft `scopedRoles` nicht mehr auf.
10. `vos departments list` und `--json` funktionieren gegen einen Test-Kern (ID, Pfad). Mit einem Bereichskonto zeigt der Befehl nur den Bereich. `docs/cli.md` beschreibt den Befehl.
11. Die Doku aus „Umfang“ ist aktualisiert. Die Fail-closed-Tests aus 4-i (AC 2) bleiben grün, Quelltext-Test inklusive: Nur `roles/scoped*.go` lesen `scoped_role_assignments`.
12. `./scripts/check` grün.

## Sicherheit & Datenschutz
- **Sicherheitskritisch.** Jede Bereichsprüfung läuft in der schreibenden Transaktion, nicht nur im Handler (kein TOCTOU mit Verschieben oder Austritt). Fehler beim Bereich ergeben keinen Zugriff.
- Was außerhalb des Bereichs liegt, antwortet wie „nicht vorhanden“ (`404` bzw. `unknown`). Ausnahme ist Pflicht c: Bei Mitgliedern mit Zugehörigkeit außerhalb antwortet der Kern mit `403`, weil L das Mitglied ja sieht.
- Kein Weg zu Rechten: `admin` gibt es nie im Bereich (E4). Regelgruppen-Rollen prüft `rolereach` wie bisher, Konten-, Rollen- und Gruppenpfade bleiben vereinsweit.
- Mitglieder mit Konto ändert nur, wer das Recht vereinsweit hat. So kann niemand über die E-Mail-Adresse Einladungslinks zu einem bestehenden Konto auf sich umleiten.
- **Restrisiko:** Bei Mitgliedern **ohne** Konto darf L die Adresse setzen. Eine später vereinsweit verschickte Einladung geht dann an diese Adresse. Das Prüfprotokoll nennt `email` in `fields` mit L als Akteur, siehe „Später“.
- `member_number=taken` verrät nur, dass eine Nummer vergeben ist, keine Personendaten.
- Keine neue Datenart, keine neue Frist, keine Kennungen oder Namen in Logs.

## Vorbild
hitobito: Schreibrechte „layer_and_below_full“ gelten nur für Personen in der eigenen Ebene. Neue Personen entstehen immer mit einer Rolle in einer Gruppe. Wir übernehmen „Anlegen nur zusammen mit einer Zugehörigkeit im Bereich“. Strenger als hitobito sind wir bei Personen mit Zugehörigkeit außerhalb und bei Personen mit Konto: Diese bleiben vereinsweit.

## Später
- **4-iv Oberfläche:** Bearbeiten und „Neues Mitglied“ mit Abteilungsauswahl für Abteilungsleitungen (`hasRightSomewhere(core.members.write)`), Hilfe de+en, Browserprüfung, `next-number` im Bereich.
- Einladungsdialog: Hinweis, wenn die E-Mail-Adresse zuletzt von einer Person mit Bereichsrecht geändert wurde.
- Lockerung prüfen: Beendete Zugehörigkeiten außerhalb nach Ablauf einer Frist nicht mehr als „außerhalb“ werten.
