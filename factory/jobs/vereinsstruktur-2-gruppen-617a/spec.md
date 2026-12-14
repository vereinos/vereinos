# Vereinsstruktur Teil 2a: Gruppen im Kern (von Hand und als Regel)

## Ziel
Vorstände wollen Mitglieder zusammenfassen, etwa als „Übungsleiter“ von Hand oder als „Alle Jugendlichen im Fußball“ per Regel aus Abteilung und Beitragsart. Bisher geht das nicht. Danach gibt es Gruppen im Kern mit API, Recht, Prüfprotokoll, Auskunft und Verzeichniseintrag. Regelgruppen sind ohne Pflege immer aktuell. Damit stehen die Grundlagen für Rollen über Gruppen (T3) und den Transport (T3b, E7). **Schnitt:** Das Konzept fasst Gruppen in Job 6 zusammen. Dieser Job (2a) baut Kern und API. Oberfläche, Liste und Export folgen in 2b (siehe „Später“).

## Umfang
- **Migration `core/internal/store/migrations/0043_groups.sql`** (STRICT, Kommentare je Spalte wie 0040):
  - `groups`: `id` UUIDv4, `key` UNIQUE mit `CHECK` wie `departments.key` (`^[a-z0-9-]{1,64}$`), `name` mit 1–64 Zeichen, `kind` mit `CHECK IN ('manual','rule')`, `created_at`, `updated_at`. Ein Trigger verbietet, `kind` zu ändern.
  - `group_rules`: `group_id` mit Verweis auf `groups` (CASCADE), `department_id` mit Verweis auf `departments` (RESTRICT), `subtree` 0/1, `fee_type_id` NULL mit Verweis auf `fee_types` (RESTRICT). Ein Trigger prüft dreierlei: Die Gruppe ist eine Regelgruppe, die Beitragsart gehört zur Abteilung, und mit Beitragsart ist `subtree = 0`.
  - `group_members`: `group_id` (CASCADE), `member_id` mit Verweis auf `members` (CASCADE), `added_at`, PK über beide Spalten. Ein Trigger lehnt Einträge bei `kind='rule'` ab.
  - **Abweichung vom Konzept:** Die Regel liegt als Tabelle statt als JSON. Grund sind die Fremdschlüssel: Eine Abteilung oder Beitragsart, die in einer Regel steht, lässt sich so nicht löschen, und keine Regel zeigt still ins Leere.
- **Paket `core/internal/groups`** (darf `departments` importieren, umgekehrt nicht):
  - Dienst mit `Create`, `Update` (Name, Key, Regel; die Art bleibt fest), `Delete`, `AddMember` und `RemoveMember` (nur bei Gruppen von Hand).
  - Je Art des Schreibens gibt es genau eine Dienstfunktion. Name und Key müssen eindeutig sein; der Name wird ohne Groß-/Kleinschreibung verglichen. `SuggestKey` kommt aus `departments`.
  - Grenzen: höchstens 200 Gruppen und höchstens 20 Regelzeilen je Gruppe.
- **Regel:** Ein Mitglied ist am Tag `d` in der Gruppe, wenn mindestens eine Regelzeile passt. Eine Zeile passt, wenn das Mitglied an `d` eine wirksame Zugehörigkeit in der Abteilung hat (mit `subtree` auch in einer Unterabteilung) und, falls die Zeile eine nennt, mit dieser Beitragsart. Ausgewertet wird über `departments.Subtree` und `MembersIn`, das schon die Wirksamkeit samt Austritt prüft.
- **Gruppen von Hand:** Auch hier zählen an `d` nur aktive Mitglieder (gleiche Regel wie `members.Status`).
- **Berechnen statt speichern** (wie Konzept Abschnitt 2 und `roledir`):
  - Es gibt keine materialisierte Liste, die veralten, beim Verschieben einer Abteilung nachgezogen oder für Auskunft und Löschung zusätzlich behandelt werden müsste.
  - Bei ≤ 5 000 Mitgliedern und ≤ 200 Abteilungen ist eine indizierte Abfrage je Regelzeile billig.
  - T3 braucht ohnehin die Auswertung für jeden Tag ab heute („erreicht“); eine gespeicherte Liste für heute würde dort nicht reichen.
- **Schnittstelle für T3/T5:** `MembersOf(ctx, q, groupID, day) []memberID` und `GroupsOfMember(ctx, q, memberID, day) []groupID`. `q` ist `*sql.Tx` oder `*sql.DB`.
- **Guard für T3 (Weg 5, Abschnitt 6):**
  - `SetGroupGuard(func(ctx, tx *sql.Tx, by string, change GroupChange) error)` wird in jedem Schreibvorgang aufgerufen: anlegen, umbenennen, Regel ändern, löschen, Mitglied hinzufügen oder entfernen.
  - Der Aufruf liegt in derselben Transaktion, nach dem Schreiben und vor dem Commit. Ein Fehler löst ein Rollback aus.
  - `GroupChange` enthält die Aktion, die Gruppe, die Regel vorher und nachher sowie die betroffenen Mitglieder.
  - In T2 ist der Guard nicht gesetzt. Weil noch keine Rolle an Gruppen hängt, gilt in T2 von Weg 5 nur diese Vorbereitung; die Prüfung auf Rechteausweitung folgt in T3.
- **Rechte (`access`):**
  - Neu sind `core.groups.read` (Gruppen und ihre Mitglieder sehen) und `core.groups.write` (anlegen, ändern, löschen, Mitglieder pflegen).
  - `requires`: `groups.write` braucht `groups.read`, und `groups.read` braucht `members.read`, weil dort Mitgliedsnamen erscheinen.
  - Beide Rechte kommen in `CoreRights` und `AdminRights`. `admin` hat sie implizit; andere eingebaute Rollen bleiben unverändert.
  - Die Rollen-Seite zeigt beide Rechte mit Namen und Beschreibung: `web/app/src/lib/roles.ts`, `lib/admin.ts`, Locales de und en.
- **API `GET|POST /api/v1/groups`, `PATCH|DELETE /api/v1/groups/{id}`:**
  - Die Liste nennt `id`, `key`, `name`, `kind`, `rule` und `count` (für heute).
  - `GET /api/v1/groups/{id}/members?on=YYYY-MM-DD` liefert `id`, Vor- und Nachname sowie `source` (`manual` oder `rule`).
  - `POST /api/v1/groups/{id}/members {member_id}` und `DELETE /api/v1/groups/{id}/members/{mid}` antworten bei einer Regelgruppe mit `409 rule_group`.
  - `GET /api/v1/members/{id}/groups` liefert die Gruppen eines Mitglieds.
  - Fehlerformen wie bei `departments` (`400 fields`, `404`, `409 conflict|in_use`).
  - Lesen braucht `groups.read`, alles andere `groups.write`. Die Rechte werden geprüft, bevor der Pfad ausgewertet oder der Body gelesen wird (Muster `departments/http.go`). Der Body ist auf 16 KiB begrenzt.
- **`departments.Delete`/`DeleteFeeType`** antworten mit `409 in_use`, Grund `group_rules`, wenn eine Regel die Abteilung oder Beitragsart nennt.
- **Prüfprotokoll:** `group.create|update|delete|member_add|member_remove`. Ziel ist die Gruppe, bei Mitgliedern steht zusätzlich die Mitglieds-ID in den Details. Es werden keine Namen protokolliert.
- **Auskunft:** In `exportSections` kommt der Abschnitt `groups` (nur mit Mitglied). Er nennt die Gruppen von Hand mit `added_at` und die Regelgruppen, die heute greifen, mit Hinweis „aus Regel“.
- **Verzeichnis:** `records.Core` bekommt den Eintrag `group_members` mit Zweck, Datenarten, Hinweis auf Art. 9 und Frist.
- **Neue Datei `docs/datenschutz/gruppen.md`;** dazu ein Abschnitt in `docs/rollen.md` mit den neuen Rechten und den API-Pfaden.

## Nicht im Umfang
Oberfläche, Hilfe-Seite, Filter `?group=` in der Mitgliederliste, Druckliste, Exportart und CLI (alles Teil 2b). Rollen über Gruppen und alle Prüfungen aus Abschnitt 6 (T3). Transport der Gruppen (T3b). `vos-groups.v1` für Module (T5). Kein Status-Filter in Regeln außer „aktiv“. Regeln über Alter oder Felder kommen nicht.

## Akzeptanzkriterien
1. Die Migration 0043 läuft auf einer Datenbank mit 0040–0042. Store-Tests prüfen jede Trigger-Ablehnung: `kind` ändern, Mitglied in einer Regelgruppe, Beitragsart einer fremden Abteilung, Beitragsart mit `subtree=1`, ungültiger `key`.
2. Gruppe von Hand: Anlegen, Mitglied hinzufügen, `GET …/members` und Entfernen funktionieren. Ein doppelter Name, auch mit anderer Groß-/Kleinschreibung, oder ein doppelter Key ergibt `409 conflict`.
3. Ein Tabellentest prüft die Regelgruppe über diese Fälle: Abteilung ohne und mit `subtree`, Abteilung mit Beitragsart, mehrere Zeilen als Oder, Zugehörigkeit künftig, beendet oder aktiv, Mitglied ausgetreten. `MembersOf` gibt je `day` das erwartete Ergebnis.
4. Regelgruppen aktualisieren sich selbst: Wird eine Zugehörigkeit angelegt, eine Beitragsart gewechselt oder eine Abteilung unter eine andere verschoben, ändert sich `GET …/members` ohne Schreibzugriff auf `groups`.
5. Ausgetretene Mitglieder erscheinen ab `left_on` nicht mehr in Gruppen von Hand. Ihre Zeile bleibt erhalten; wird der Austritt zurückgenommen, sind sie wieder in der Gruppe.
6. Eine Abteilung oder Beitragsart, die eine Regel nennt, lässt sich nicht löschen (`409 in_use`, Grund `group_rules`). Das Löschen der Gruppe entfernt Regel und Einträge.
7. Rechte: ohne `groups.read` gibt es `403` auf alle Pfade, mit `groups.read` und ohne `groups.write` `403` auf alles Schreibende. Eine Rolle mit `groups.write` ohne `groups.read` wird abgelehnt, ebenso `groups.read` ohne `members.read`. `GET /api/v1/roles/rights` nennt beide Rechte mit `requires`.
8. Ein gesetzter Guard, der einen Fehler liefert, verhindert jede der sechs Schreibarten vollständig (Rollback). Das prüft ein Tabellentest.
9. Das Prüfprotokoll enthält die fünf Aktionen mit Ziel. Kein `slog`-Eintrag des Pakets enthält Namen von Gruppen oder Mitgliedern.
10. Wird ein Mitglied gelöscht (auf Antrag oder durch den Fristlauf), verschwinden seine `group_members`-Zeilen (Kaskade). Ein Verdrahtungstest in `core/cmd/vos-core` prüft das.
11. Die Auskunft eines Mitglieds enthält den Abschnitt `groups` mit Gruppen von Hand und den heute greifenden Regelgruppen. `GET /api/v1/records` enthält `group_members`.
12. `./scripts/check` ist grün; `i18ncheck` deckt die neuen Rechtenamen in de und en ab.

## Sicherheit & Datenschutz
- Die Zugehörigkeit zu einer Gruppe ist personenbezogen. Namen von Gruppen und Abteilungen können auf besondere Kategorien hinweisen (Art. 9, etwa „Rehasport“). Deshalb erscheinen sie nie in Logs, und Verzeichnis und `docs/datenschutz/gruppen.md` weisen darauf hin.
- **Löschfrist für Gruppen von Hand:** Entfernen löscht sofort, es gibt keine Historie. Sonst bleibt die Zeile, solange das Mitglied gespeichert ist, also bis zur Löschung samt Kaskade nach `member_retention_years`. So kann ein zurückgenommener Austritt nichts verlieren.
- Das Prüfprotokoll verknüpft Gruppe und Mitglied bis zum Ende seiner eigenen Frist, wie bei `member.department_*`.
- Regelgruppen speichern keine Personendaten; die Zugehörigkeit leitet sich aus `department_memberships` ab, deren Frist gilt.
- Modulgrenzen: Module sehen Gruppen erst in T5. Hier gibt es keinen Rückweg-Pfad.
- **„Nur am Computer“ (`useDesktopOnly`):** In T2 nicht vorgesehen, denn Gruppen vergeben noch keine Rechte; das Risiko entspricht dem Pflegen von Mitgliedsdaten. In T3 wird es Pflicht für das Ändern und Löschen von Gruppen, an denen eine Rolle hängt.
- In T4 wird `core.groups.write` als nur vereinsweit (`scopable=false`) geführt.

## Vorbild
- **hitobito:** Gruppen als eigene Objekte mit stabilem Schlüssel; Mitglieder kommen über Filter dazu statt über Kopien (Abos, Personenfilter).
- **Microsoft Entra / AD, dynamische Gruppen:** Die Regel ist Teil der Gruppe, die Mitgliedschaft wird ausgewertet; Gruppen von Hand und Regelgruppen sind feste Arten, die sich nicht ineinander umwandeln.

## Später
- **2b Oberfläche:**
  - Seite *Verwaltung → Gruppen* (unter 600 px über „Mehr“) mit Liste, Anlegen, Regel-Editor als Abteilungsbaum mit Beitragsarten und der Anzeige „wirkt für N Mitglieder“, ein Assistent mit „Später“ und „Jetzt nicht“.
  - Auf der Mitgliederseite ein Abschnitt „Gruppen“, in der Mitgliederliste der Filter `?group=`, Druckliste und Exportart `groups` bzw. eine Spalte `groups` (`clubexport`), dazu `vos groups` in der CLI.
  - Hilfe `docs/hilfe/{de,en}/gruppen.md`, Browserprüfung.
- **T3:** Rollen über Gruppen. Dazu gehören der Guard, `useDesktopOnly` für Gruppen mit Rolle und die Bestätigung bei Regelgruppen.
- **T3b:** Transport über `key`.
- **T5:** `vos-groups.v1`.
