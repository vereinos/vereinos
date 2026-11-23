# Konzept: Vereinsstruktur, Gruppen und Rechte mit Geltungsbereich

Stand 2026-11-13, überarbeitet nach Security- und Code-Review (Abschnitt 10). Grundlage: Maintainer-Entscheidungen 2026-11-13 (Vereinsstruktur; Beiträge; Module aktivieren – `factory/backlog.md`), `docs/architektur.md`, `docs/rollen.md`, `docs/mitglieder.md`, Kern-Pakete `members`, `roles`, `access`, `memberdir`, `roledir`, `oidc`, `clubimport`, `clubexport`, `dataexport`, `records`, `stand`, `transport`, Kalender (`audience`), Chat (Rollengruppen). Baufertige Spec für Teil 1: `spec.md` daneben.

## 1. Kern oder Modul?

**Abteilungen, Beitragsarten, Zugehörigkeiten, Gruppen und Rechte mit Geltungsbereich gehören in den Kern.** Begründung aus `docs/architektur.md`:

- **Abschnitt 3** zählt „Mitglieder: Stammdaten, Status, Eintritt/Austritt, **Gruppen**“ und „Rollen und Rechte“ ausdrücklich zum Kern.
- **Rechteprüfung liegt im Kern** (`access`, `roles.NewAuthorizer`). Teil 3 (Rollen über Gruppen) und Teil 4 (Abteilungsleitung) ändern, *wer welches Recht hat*. Läge die Struktur in einem Modul, müsste der Kern bei jeder Anfrage ein Modul fragen – gegen Leitplanke 1–3. Ein ausgefallenes Modul würde Rechte entziehen oder falsch gewähren.
- **Mitgliederdaten liegen im Kern** (SQLite, `members`). Eine Zugehörigkeit verweist per Fremdschlüssel auf ein Mitglied; Module haben keine Fremdschlüssel über Grenzen (Abschnitt 4) und kennen heute nur paarweise `sub` von *Konten*. Mitglieder ohne Konto (die Mehrheit) könnte ein Modul gar nicht zuordnen.
- **DSGVO im Kern:** Auskunft, Löschfrist und Löschung auf Antrag laufen über `members` (Kaskade, `secure_delete`, `erasure`).
- **Module sprechen nur über die Kern-API** und lesen die Struktur über den Rückweg (Abschnitt 5), wie heute `GET /api/v1/module/roles`.

**Als Modul (entschieden 2026-11-13): Beitragszahlung und Abrechnung** – eigene Module im Katalog, nur zu aktivieren. Beträge, Fälligkeiten, Ermäßigungen, SEPA-Mandate, IBAN, Sollstellungen, Rechnungen, pain.008 und die Fristen nach § 147 AO sind ein eigener Zweck mit eigener Frist. **Der Kern speichert an einer Beitragsart nur Kennung und Namen, keinen Betrag.** Ebenso als Modul denkbar: Trainingsgruppen mit Anwesenheit, Mannschaftsmeldungen.

## 2. Datenmodell (Zielbild über alle Teile)

```
departments (T1)             id UUIDv4, parent_id → departments, name     Baum, Tiefe ≤ 5, ≤ 200 Knoten
fee_types (T1)               id UUIDv4, department_id → departments, name  Beitragsart je Abteilung
department_memberships (T1)  id UUIDv4, member_id → members (CASCADE),     mehrere je Mitglied, Historie
                             department_id, fee_type_id?, started_on, ended_on?
groups (T2)                  id, key, name, kind manual|rule              Art fest (Trigger)
group_rules (T2)             group_id (CASCADE), department_id, subtree,   Regel als Tabelle statt JSON: Fremdschlüssel
                             fee_type_id? (beide RESTRICT)                 halten genannte Abteilungen/Beitragsarten
group_members (T2)           group_id, member_id (CASCADE), added_at       nur bei kind=manual (Trigger)
role_group_assignments (T3)  role_id, group_id                             Trigger lehnt role_id='admin' ab
scoped_role_assignments (T4) principal_id, role_id, department_id          eigene Tabelle; Trigger lehnt 'admin' und nicht scopable Rechte ab
```

- **Gruppen enthalten Mitglieder, nicht Konten.** Rollen über eine Gruppe wirken auf das aktive Konto des Mitglieds. Konten ohne Mitglied (Ersteinrichtung) bekommen Rollen nur direkt.
- **Wirksamkeit wird berechnet, nicht gespeichert:** wirksam am Tag `d`, wenn `started_on ≤ d`, `ended_on` leer oder `d ≤ ended_on` und das Mitglied an `d` aktiv ist (`left_on` leer oder `d < left_on`, wie `members.Status`). „Heute“ in der Zeitzone des Servers (Go, kein SQL-View).
- **Regelgruppen werden beim Lesen ausgewertet**, nicht materialisiert (wie `roledir`).
- **Wechsel der Beitragsart** beendet die Zugehörigkeit am Vortag und legt eine neue an (eine Transaktion).
- **Kennungen** von Abteilungen, Beitragsarten und Zugehörigkeiten sind UUIDv4 wie bei Mitgliedern. Import und Oberfläche arbeiten mit Namen bzw. Pfad („Fußball / Jugend“).
- **Geltungsbereich in eigener Tabelle (T4):** Bestehender Code liest nur `role_assignments` und sieht abteilungsgebundene Rollen nicht – ungeprüfte Stellen versagen sicher. Das wird nicht angenommen, sondern je Pfad getestet (Abschnitt 6, „Lesen von Rechten“).
- **`admin` nur direkt und vereinsweit (E4), in der Datenbank durchgesetzt:** je ein Trigger `BEFORE INSERT/UPDATE` auf `role_group_assignments` (T3) und `scoped_role_assignments` (T4) lehnt `role_id = 'admin'` ab, der Dienst meldet vorher `admin_not_allowed`. Wie Trigger 0036 („Immer ein Admin“).

## 3. Rollenvorschläge und Einrichtungs-Assistent der Module (Entscheidung 2026-11-13)

**Rollenvorschläge im Manifest** – neues optionales Feld `provides.role_hints` in `sdk/module.schema.json`:

```json
"role_hints": [{ "role": "kassenwart", "name": {"de": "Kassenwart", "en": "Treasurer"},
                 "rights": ["beitraege.lesen", "beitraege.einziehen"] }]
```

- **Schema und Manifest-Prüfung:** `role` mit dem Muster der Rollen-Kennungen; `admin` wird abgelehnt. `rights` nur **eigene Rechte** des Moduls (`<id>.*` aus `provides.rights`); `core.*` oder fremde Rechte werden abgelehnt. `name` je Sprache 1–64 Zeichen ohne Steuerzeichen.
- **Wo:** im Zustimmungsdialog der Installation (*Verwaltung → Module*) als Abschnitt „Vorgeschlagene Rollen“ unter den Berechtigungen, jede Zeile abwählbar („Rolle *Kassenwart* anlegen“ bzw. hervorgehoben „Rolle *Vorstand* bekommt zusätzlich 2 Rechte – wirkt für N Personen“). N zählt direkte Zuweisungen und, ab T3/T4, Personen über Gruppen und mit Geltungsbereich. Ebenso beim Update, wenn `provides` neue Rechte bringt.
- **Wie:** nach erfolgreicher Installation, mit derselben frischen Bestätigung, über `roles.ApplyDefinitions` (wie der Transport): eine Transaktion, Regeln gegen Rechteausweitung mit der bestätigenden Person, nie eingebaute Rollen, **nie Zuweisungen**. **Erweitern einer bestehenden Rolle** verlangt zusätzlich, dass die bestätigende Person alle Rechte der Zielrolle hat (Regel 3 wie beim Zuweisen, nicht nur Regel 4). Wer das nicht erfüllt, sieht die Zeile deaktiviert mit Begründung. Prüfprotokoll `role.create`/`role.right_grant` mit `source=module_hint`.
- **Vorher nötig:** Bezeichnungen für Modul-Rechte im Manifest (Lücke in `docs/rollen.md`). Gehört in denselben Job. *Erledigt:* `provides.right_names` gibt es; die Vorschläge zeigen diese Namen. Umgesetzt als Teil 1 von „Rollenvorschläge“ (siehe [Rollen](rollen.md#vorgeschlagene-rollen-aus-modulen)).

**Einrichtungs-Assistent der Module** – SDK-Muster, zuerst für Beiträge:

- Manifest `provides.setup: {"path": "/einrichtung", "right": "beitraege.einrichten"}`. **Schema:** `path` passt auf `^/[A-Za-z0-9/_-]*$`, enthält weder `//` noch `..`; `right` ist ein eigenes Recht des Moduls (`<id>.*` aus `provides.rights`). Der Kern baut die URL selbst aus der Ingress-Adresse des Moduls und `path` – kein offener Redirect.
- Optionaler Endpunkt `GET /vos/setup` → Vertrag `vos-setup.v1` `{"state": "open|later|dismissed|done"}` (Aufruf-Token, Zeitlimit, Circuit-Breaker wie `/vos/*`).
- Assistent und Zustand liegen **im Modul**; `web/ui` bringt eine gemeinsame Komponente mit „Später“ und „Jetzt nicht“. Der Kern zeigt bei `open`/`later` einen Hinweis auf der Verwaltungs-Startseite und in der Modulübersicht, nur für Konten mit `provides.setup.right`, und führt nach der Installation direkt hinein.

## 4. Teile, Reihenfolge, Migrationen

Migrationsnummern = nächste freie **zur Bauzeit**; heute ist 0040 frei.

| # | Job | Inhalt | Migration | braucht |
|---|---|---|---|---|
| 1 | **VS Teil 1a** | Abteilungen, Beitragsarten, Zugehörigkeiten: Migration, Dienst mit Guards, API, Recht, Prüfprotokoll, Auskunft, Verzeichnis, Löschfrist. Notfalls intern teilbar: Migration + Dienst, dann API + Protokoll + DSGVO | `0040_departments.sql` | – |
| 2 | **VS Teil 1b** | Oberfläche, Assistent, Import/Export, Hilfe, Browserprüfung | – | 1 |
| 3 | **Module: Rollenvorschläge + Einrichtungs-Muster** | `provides.role_hints`, Rechte-Bezeichnungen, Zustimmungsdialog, `provides.setup`, `vos-setup.v1`, `web/ui`-Komponente | – | – |
| 4 | **VS Teil 1c: Struktur für Module** | Rückweg-API (Abschnitt 5), Mitglieds-Pseudonym, `subject_kind=member` mit allen Auslösern | ggf. `0041` | 1 |
| 5 | **Modul Beiträge: Konzept + Teil 1** | Beitragssätze je Beitragsart, Sollstellung, Mandate, Einrichtungs-Assistent | Moduldatenbank | 3, 4 |
| 6 | **VS Teil 2** | Gruppen von Hand und als Regel, Oberfläche, Liste/Export/Auskunft | nächste freie | 1 |
| 7 | **VS Teil 3** | Rollen über Gruppen, Herkunft, Pflichten aus Abschnitt 6 | nächste freie | 6 |
| 8 | Sammeljob | Folgen aus 1–7 (Regel 2026-11-03) | – | – |
| 9 | **VS Teil 4a/4b** | Rechte mit Geltungsbereich im Kern (4a), danach für Module über SDK (4b) | nächste freie | 1 |
| 10 | **VS Teil 5** | Gruppen für Module: `vos-groups.v1`, Chat, Kalender-Zielgruppe `group` (Tabellenumbau wegen `CHECK`), Postfach-Verteiler | nächste freie | 6 |
| 11 | Modul Beiträge, weitere Teile | SEPA pain.008, Rechnungen, Abrechnung je Abteilung (mit 4b) | Moduldatenbank | 5, 9 |

Begründung: Teil 1 zuerst. Beiträge kommen laut Entscheidung „nach Vereinsstruktur Teil 1“ und brauchen 3 und 4. Teil 4 hängt nur an Teil 1 und kann vorgezogen werden (E1); dann gelten die Pflichten für T4 aus Abschnitt 6 vor dem ersten Handler mit `Scope`.

## 5. Kern-API der Vereinsstruktur für Module (Job 4)

Alle Pfade nur über den Rückweg des Moduls (öffentlich `404`), mit dem Secret des OIDC-Clients, Ratenbegrenzung wie `memberdir`/`roledir`, Logs ohne Kennungen und Namen, Erteilung nur über das bestätigte Manifest.

| Pfad | Berechtigung (Manifest) | Inhalt | Personenbezug |
|---|---|---|---|
| `GET /api/v1/module/departments` | `core.departments.read` | Baum (`id`, `parent_id`, `name`) und Beitragsarten | keiner |
| `GET /api/v1/module/memberships?department=&since=` | `core.memberships.read` | je Zugehörigkeit `member` (Pseudonym), `department_id`, `fee_type_id`, `started_on`, `ended_on` (wirksames Ende inkl. Austritt); seitenweise, `ETag` | ja |
| `GET /api/v1/module/register` | `core.register.read` (eigene, hervorgehobene Zustimmung) | je Mitglied Pseudonym, Vor-/Nachname, `joined_on`, `left_on`, ggf. `sub`; **keine Kontaktdaten** | ja |

- **Mitglieds-Pseudonym je Modul:** eigener Schlüssel, abgeleitet wie in `oidc/keys.go`: `deriveKey(core.key, "vereinos member pseudonym v1")`; `member = HMAC-SHA256(k, module_id ‖ 0x00 ‖ member_id)`. Der eigene Schlüssel verhindert, dass ein Pseudonym je mit einem `sub` übereinstimmt; das Trennbyte macht die Eingabe eindeutig. Das Pseudonym ändert sich, wenn `core.key` wechselt. Der Kern führt **keine Tabelle** Pseudonym → Mitglied; für Erase/Export rechnet er es je Modul neu.
- **Erase und Auskunft für Mitglieder (`subject_kind=member`)**, additiv zu `vos-erase.v1`/`vos-export.v1` (Feld `subject_kind`, Vorgabe `account`) oder als v2. **Pflicht-Auslöser:** jede Mitgliedslöschung – auf Antrag, durch den Fristlauf, beim Nachholen aus `erasure_replays` nach einem Restore und über `vos members erase`. Hat das Mitglied ein Konto, laufen Auskunft und Löschung mit `sub` **und** Pseudonym. Aufgerufen werden alle Module mit `core.memberships.read` oder `core.register.read` und solche, denen eine dieser Berechtigungen entzogen wurde, solange sie Daten haben können (wie die Liste entfernter Module in `docs/datenschutz/loeschung.md`). Die Manifest-Prüfung lehnt diese Berechtigungen ab, solange das Modul den Vertrag nicht anmeldet.
- **Datensparsamkeit:** keine Konto-IDs, keine Mitglieds-IDs, keine Rollen; nur aktive und innerhalb der Kern-Frist ausgetretene Mitglieder; das Modul nennt Gespeichertes unter `/vos/records`.
- Später (4b): `GET /api/v1/module/scopes?sub=` – Geltungsbereich eines Kontos je Modul-Recht.

## 6. Schnittstellen und Pflichten (Kern intern)

**T1 → T2/T4/1c (Paket `core/internal/departments`):** `Subtree(ctx, q, id) []string`, `MembersIn(ctx, q, deptIDs, feeTypeIDs []string, day string) []memberID`, `DepartmentsOf(ctx, q, memberID, day) []string`; `q` ist `*sql.Tx` oder `*sql.DB`.

**Mitgliederfilter ohne Paketabhängigkeit `members → departments`:** `members` definiert `type MemberFilter func(ctx, departmentID string, subtree bool) ([]string, error)` und `Service.SetDepartmentFilter`; `main.go` verdrahtet es mit `departments`. `members` schränkt mit `id IN (SELECT value FROM json_each(?))` ein; unbekannte oder falsch geformte Kennung → `400 fields.department = unknown|invalid`.

**Guard-Vertrag (in T1 festgelegt, ungesetzt):**

- `SetMembershipGuard(func(ctx, tx *sql.Tx, by, memberID string, before, after []Membership) error)` – Aufruf in der schreibenden Transaktion nach dem Schreiben, vor dem Commit, mit allen Zugehörigkeiten des Mitglieds vorher und nachher; Fehler → Rollback.
- `SetStructureGuard(func(ctx, tx *sql.Tx, by string, change StructureChange) error)` – für Verschieben und Löschen von Abteilungen sowie Löschen von Beitragsarten; `StructureChange` nennt Art, Abteilung bzw. Beitragsart, alten und neuen `parent_id`.
- Es gibt **genau eine** Dienstfunktion je Art (Zugehörigkeit schreiben, Struktur ändern); API, Import, „Neues Mitglied“ mit Abteilung und Beitragsart-Wechsel rufen nur sie auf.

**Regel für T3 („erreicht“):** Eine Gruppe – und damit ihre Rolle – gilt für die Prüfung als erreicht, wenn das Mitglied an **irgendeinem Tag ab heute** in ihr ist, nicht nur heute. Künftige `started_on`, `PATCH started_on` und `fee-change` mit künftigem `on` werden so beim Schreiben geprüft. Neu erreichte Rollen (nachher ohne vorher) muss `by` nach den Regeln von `role.assign` vergeben dürfen, sonst `403 forbidden` ohne `rights`.

**Abschließende Liste der Wege, die T3 prüfen muss** (alle in derselben Transaktion, gleicher Guard):
1. Zugehörigkeit anlegen, ändern, löschen, Beitragsart wechseln (MembershipGuard).
2. Abteilung verschieben oder löschen, Beitragsart löschen (StructureGuard); mit gebundenen Rollen nur vereinsweit.
3. `members.joined_on`, `left_on`, Austritt und „Austritt zurücknehmen“ (macht Zugehörigkeiten wieder wirksam).
4. Mitglied anlegen (Oberfläche, mit Abteilung) und Import.
5. Gruppe von Hand ändern, Gruppenregel ändern, Gruppe löschen (T2).
6. **Kontobindung:** Einladung erzeugen, Einladung einlösen, Konto entsperren, Konto löschen und neu einladen. Die einladende bzw. entsperrende Person muss **alle** über Gruppen erreichbaren Rollen des Mitglieds selbst vergeben dürfen. Beim Einlösen läuft die Prüfung erneut gegen die einladende Person, weil sich Gruppen inzwischen geändert haben können. Den Satz „Eine Einladung vergibt keine Rolle …“ in `docs/rollen.md` mit T3 anpassen.
7. Rolle an Gruppe binden oder Rechte einer gebundenen Rolle erweitern (Rollenverwaltung, Transport von Rollendefinitionen, Rollenvorschläge).

**Weitere Pflichten T3:** Trigger gegen `admin` (Abschnitt 2); `LeaveGuard` und Sperre `member_leaving` schließen Gruppenrollen ein; Rollen mit `core.roles.write` oder `core.accounts.*` an eine **Regel**gruppe nur mit hervorgehobener Bestätigung. Akzeptanzkriterien mit Tabellentest für künftiges `started_on` und für Einladen/Einlösen/Entsperren.

**T2 → T3/T5:** `groups.MembersOf(ctx, q, groupID, day)`, `GroupsOfMember(ctx, q, memberID, day)`.

**T3 → access:** wirksame Rollen = direkt ∪ über Gruppen; `GET /api/v1/me/rights` und `GET /api/v1/roles?principal=` nennen die Herkunft (`direct` | `group:<id>`).

**T4 → access und Lesen von Rechten:** `Authorizer.Scope(principal, right) (all bool, departments []string)` ist der **einzige** Leser von `scoped_role_assignments`. `HasRight`/`Require` und alle Prüfungen in `roles` (Eskalation, `effective_admins`), die Rechte im ID-Token (`oidc`, `HasRight`) und `roledir` lesen nur vereinsweite Zuweisungen (direkt und über Gruppen). Je Pfad ein Test, dass eine Zuweisung mit Geltungsbereich dort **kein** Recht ergibt. Handler werden einzeln auf `Scope` umgestellt.

**Stand Teil 4-i (Kern und Rechteprüfung, 2026-11-19):** Migration `0046_scoped_roles.sql`, `access.Scopable` (`core.members.read`, `core.members.write`; seit K5-ii-a mit Migration 0047 auch `core.mail.broadcast`, nur an Abteilungen im Bereich, Gruppen nur vereinsweit; seit K5-ii-d mit Migration 0051 auch `core.mail.mandatory` für Pflichtmitteilungen an Abteilungen im Bereich), `roles.Service.Scope` und `access.ScopeAuthorizer` als einziger Weg von einer Zuweisung mit Geltungsbereich zu einem Recht; nur `core/internal/roles/scoped*.go` lesen die Tabelle (Quelltext-Test). Umgestellt sind nur lesende Handler: Mitgliederliste, ein Mitglied, Zugehörigkeiten eines Mitglieds, Abteilungen. Schreiben blieb vereinsweit (fail-closed), Pflichten (a)–(c) für Schreibpfade kamen mit 4-iii, die Oberfläche mit 4-ii, Module folgen mit 4b. Verschieben unter einen Bereich prüft der StructureGuard, eine Abteilung mit Zuweisung lässt sich nicht löschen. Abweichend von der Skizze oben heißt die Funktion `Scope(ctx, principal, right) (access.Scope, error)` und gehört zu `roles.Service`; Einzelheiten in [Rollen mit Geltungsbereich](rollen.md#rollen-mit-geltungsbereich).

**Stand Teil 4-iii (Schreiben im Bereich, 2026-11-20):** `core.members.write` wirkt im Bereich für `POST /api/v1/members` (nur mit `department_id` im Bereich; Mitglied und Zugehörigkeit in einer Transaktion über `departments.Service.AddNewTx`, gesetzt als Callback `members.SetAddMembership`), `PATCH /api/v1/members/{id}` (nur Mitglieder, deren Zugehörigkeiten alle im Bereich liegen, auch beendete, und die kein Konto haben) und die vier schreibenden Aufrufe unter `/api/v1/members/{id}/departments`. `departments.MemberScope(ctx, q, memberID, deptIDs, day) (in, outside bool, err error)` beantwortet „im Bereich“ und „nur im Bereich“ in einer Abfrage, auch in der schreibenden `*sql.Tx`; `members` bekommt sie als Callback (`SetMemberScope`) ohne Abhängigkeit `members → departments`. `Add`, `UpdateMembership`, `RemoveMembership` und `ChangeFee` haben den Bereich als Parameter (`access.Scope{All: true}` = vereinsweit) und prüfen (a) und (b) in der Transaktion. Austritt, Löschen, Import, Export, Mitgliedsfelder und Nummernvorschlag bleiben vereinsweit (c). `joined_on` braucht keinen eigenen Wächter: Regelgruppen hängen an Zugehörigkeiten und Austritt, und keine Zugehörigkeit beginnt vor dem Eintritt. Keine Migration. Oberfläche folgt mit 4-iv. Einzelheiten in [Schreiben mit Geltungsbereich](rollen.md#schreiben-mit-geltungsbereich).

**Pflichten T4:**
- (a) Eine Zugehörigkeit zu einem **bestehenden** Mitglied legt nur an, wer das Mitglied schon im Bereich hat oder das Recht vereinsweit hat; neue Mitglieder legt eine Abteilungsleitung nur zusammen mit einer Zugehörigkeit in ihrem Bereich an.
- (b) Zugehörigkeiten außerhalb des Bereichs sind weder sichtbar noch änderbar; Zugehörigkeiten werden immer mit `WHERE id = ? AND member_id = ?` geladen (schon T1).
- (c) **Nur vereinsweit** (Katalog-Kennzeichen `scopable=false`, im Trigger von `scoped_role_assignments` durchgesetzt): Austritt, Löschen auf Antrag, Einladung, vereinsweite Mitgliedsfelder bei Mitgliedern mit Zugehörigkeit außerhalb des Bereichs, alle `core.roles.*`, `core.accounts.*`, `core.privacy.manage`, `core.modules.manage`, `core.ai.manage`, `core.terminal.use`, `core.transport.apply`, `core.club.write`, `core.departments.write`, `core.guests.invite` (Gäste, [Konzept Gastkonten](konzept-gastkonten.md); Gast-Rechte liegen außerhalb der Wegeliste in Abschnitt 6). Ebenso `core.groups.read` und `core.groups.write`: Eine Gruppe (von Hand oder nach Regel) kann Mitglieder aus jeder Abteilung enthalten, mit Geltungsbereich würden also Namen außerhalb des Bereichs sichtbar. Die `requires`-Prüfung einer Zuweisung mit Geltungsbereich verlangt, dass jede Voraussetzung eines Rechts **vereinsweit** wirkt (z. B. `core.members.read` vereinsweit für `core.groups.read`); eine Voraussetzung nur im Bereich genügt nicht.

## 7. Risiken

1. **Rechteausweitung über Datenpflege (T3, T4, hoch).** Wer eine Abteilung einträgt, vergibt über Regelgruppen eine Rolle; „Tennis unter Fußball verschieben“ erweitert Gruppe und Geltungsbereich. Gegenmittel: Guards aus T1 mit Vorher/Nachher, Regel „erreicht ab heute“, abschließende Wegeliste (Abschnitt 6). `core.departments.write` ist ab T1 „nur Vorstand/Administration empfohlen“.
2. **Rechteausweitung über Kontobindung (T3, hoch).** Ab T3 bekommt ein Konto die Gruppenrollen seines Mitglieds. Wer mit `core.accounts.invite` für „Kassenwart Müller“ einlädt und den Link selbst annimmt, hätte dessen Rechte. Gegenmittel: Weg 6 in Abschnitt 6.
3. **„Immer ein Admin“** bleibt einfach, weil `admin` per Trigger nie über Gruppen oder mit Geltungsbereich vergeben wird.
4. **Geltungsbereich als vereinsweites Recht gezählt (T4).** Gegenmittel: nur `Scope` liest `scoped_role_assignments`, Fail-closed je Pfad getestet.
5. **IDOR über Datenpflege (T4):** Mitglied in eigenen Bereich ziehen; Gegenmittel: Pflichten (a)–(c).
6. **Rollenvorschläge als Hintertür:** nur eigene Modul-Rechte, nie Zuweisungen, `admin` abgelehnt, Erweitern mit Regel 3 und Zahl der Betroffenen.
7. **Mitglieder ohne Konto in Modulen (Job 4):** neuer Abfluss von Namen; ohne `subject_kind=member` mit allen Auslösern wären Löschung und Auskunft unvollständig.
8. **Leistung:** wirksame Rollen je Anfrage über Mitglied → Gruppen → Regeln; bei ≤ 5 000 Mitgliedern und ≤ 200 Abteilungen mit Indizes unkritisch. Kein Cache in T3, Messung nach `docs/tests-unter-last.md`.
9. **Besondere Kategorien (Art. 9 DSGVO):** Abteilungsnamen können sensibel sein („Rehasport“). Hinweis im Verzeichnis und in der Hilfe; nie in Logs. Prüfprotokoll-Einträge `member.department_*` verknüpfen Mitglieds- und Abteilungs-Kennung und bleiben bis zum Ende der Frist des Prüfprotokolls stehen (Muster wie `member.*`); das steht in `docs/datenschutz/abteilungen.md` und im Eintrag in `records.Core`.
10. **Tabellenumbau Kalender (T5):** SQLite ändert kein `CHECK`; Umbau mit Kopie und Triggern.

## 8. Entscheidungen für den Maintainer (mit Empfehlung)

| # | Frage | Empfehlung (Review-Auflagen eingearbeitet) |
|---|---|---|
| E1 | Teil 4 vor Gruppen ziehen? | Nein; nur, wenn ein Pilotverein Abteilungsleitungen vor Gruppen braucht. Dann gelten die Pflichten T4 und der Fail-closed-Beleg vor dem ersten `Scope`-Handler. |
| E2 | Vereinsweiter Grundbeitrag? | Kein Sonderfall: Abteilung „Gesamtverein“ mit Beitragsart „Grundbeitrag“; der Assistent schlägt sie vor. |
| E3 | Beitragsart Pflicht je Zugehörigkeit? | Nein; Vorauswahl, wenn es genau eine gibt. |
| E4 | `admin` über Gruppen oder mit Geltungsbereich? | Nie; per Trigger auf `role_group_assignments` und `scoped_role_assignments` durchgesetzt, Fehler `admin_not_allowed`. |
| E5 | Wer sieht den Abteilungsbaum? | T1: `core.members.read` oder `core.departments.write`, Zahlen nur mit `core.members.read`. „Meine Abteilungen“ (T5) zeigt nur die eigenen Abteilungen, nie den ganzen Baum (Art. 9). |
| E6 | Sieht eine Abteilungsleitung ehemalige Mitglieder? | Nein, nur wirksame und künftige Zugehörigkeiten. |
| E7 | Transport von Abteilungen, Beitragsarten, Gruppen? | **Entschieden 2026-11-13 (Maintainer), abweichend von der ersten Empfehlung: Ja, nach SAP-Muster.** Transportiert wird die Berechtigungslogik: Rollendefinitionen, Gruppen-Definitionen mit Regel, Zuweisungen Rolle → Gruppe, optional Abteilungsbaum und Beitragsarten als Struktur. Nie transportiert werden Personen: Mitglieder, Konten, Zugehörigkeiten, Mitglieder in Gruppen, die von Hand gepflegt werden, und direkte Rollenzuweisungen. Abteilungen und Gruppen bekommen dafür einen festen Kurzschlüssel (`key`, `^[a-z0-9-]{1,64}$`, eindeutig), Abgleich nur über den Schlüssel. Fehlt der Schlüssel im Ziel, zeigt die Vorschau das an und überspringt den Eintrag. Beim Einspielen laufen die Guards aus Abschnitt 6: Die einspielende Person muss jede betroffene Rolle selbst vergeben dürfen, `admin` lehnt der Trigger ab, und die Vorschau zeigt je Zuweisung „wirkt für N Personen“ mit Bestätigung. Eigener Job nach Teil 3 („Transport Teil 3b“). **Teil 3b-i (Kern und CLI) erledigt 2026-11-19:** Format `vereinos-stand/2` mit `departments` und `groups`, Schritte `department_*`, `fee_type_*`, `group_*`, `role_group_bind` (Abteilungen nur mit `with_departments`), Hinweise statt Löschen, Reichweite je Schritt mit `confirm_structure`/`confirm_reach`, alles in einer Transaktion mit den Guards ([Stand](stand.md#vereinsstruktur-anwenden)). **Teil 3b-ii (Oberfläche) erledigt 2026-11-19:** Abschnitt „Vereinsstruktur“ auf *Verwaltung → Transport* mit Schalter für Abteilungen, Hinweisen mit Vorschlag und einem Kästchen je Reichweite; dieselbe Bestätigung neben dem Web-Terminal für `vos stand apply` ([Stand](stand.md#vereinsstruktur-anwenden)). |
| E8 | Löschfrist beendeter Zugehörigkeiten eines aktiven Mitglieds? | `member_retention_years` volle Kalenderjahre nach dem Jahr des Endes. Zweck im Verzeichnis: „Nachweis der Zugehörigkeit (Abteilungsbeiträge, Ansprüche nach § 195 BGB)“. |
| E9 | Namen von Mitgliedern ohne Konto an Module (`core.register.read`)? | Ja, nur als eigene, hervorgehobene Berechtigung, erst mit `subject_kind=member` samt allen Auslösern; Felder nur Name, Eintritt, Austritt, `sub`. |
| E10 | Rollenvorschläge: bestehende Rollen erweitern? | Ja, einzeln abwählbar und hervorgehoben; Erweitern nur, wenn die bestätigende Person alle Rechte der Zielrolle hat (Regel 3), mit „wirkt für N Personen“. |
| E11 | Wann enden Rollen über Gruppen eines Mitglieds mit Austrittsdatum? | **Entschieden 2026-11-19 (Maintainer): am Austrittstag**, wie direkte Rollen und wie die Gruppenzugehörigkeit, nicht schon beim Eintragen. Die Sperre `member_leaving` (Migration 0026) bleibt bei direkten Zuweisungen; Rollen über Gruppen eines Mitglieds mit Austrittsdatum laufen über die Prüfungen aus Abschnitt 6 (wer bindet oder aufnimmt, muss die Rolle vergeben dürfen; wer den Austritt einträgt, ändert oder zurücknimmt, muss sie verwalten dürfen). Umgesetzt in Teil 3-i, siehe [Rollen über Gruppen](rollen.md#rollen-über-gruppen). |

## 9. Teil 1 im Überblick

Siehe `spec.md`: festgelegt sind UUIDv4, `{mid}`-Bindung an `{id}`, beide Guards (ungesetzt), Mitgliederfilter per Callback, eigener Fristlauf, Abgrenzung `club.structure_wizard` zu `club.wizard`.

## 10. Review 2026-11-13: eingearbeitet

- **Security hoch 1** (Einladung): Risiko 2, Weg 6 in Abschnitt 6. **Hoch 2** (künftige Zugehörigkeiten): Guard mit Vorher/Nachher, Regel „erreicht ab heute“.
- **Mittel 3** StructureGuard und abschließende Wegeliste; „Neues Mitglied“ mit Abteilung über dieselbe Dienstfunktion. **4** `{mid}`-Bindung, UUIDv4, Protokoll-Ziel aus der Zeile (spec.md). **5** Pflichten T4 (a)–(c), `scopable`. **6** nur `Scope` liest Geltungsbereiche, Fail-closed-Test je Pfad. **7** Trigger gegen `admin`, `LeaveGuard`, Bestätigung bei Regelgruppen. **8** abgeleiteter Schlüssel, Kodierung mit 0x00, keine Zuordnungstabelle. **9** alle Auslöser für `subject_kind=member`.
- **Niedrig 10** `setup.path`-Muster, URL vom Kern, `setup.right` eigenes Recht. **11** `role_hints`: Muster, `admin` abgelehnt, Namenslänge, „wirkt für N Personen“. **12** Prüfprotokoll-Verknüpfung dokumentiert. **13** `400` bei falschem Abteilungsfilter.
- **Auflagen E1–E10** in Abschnitt 8.
- **Code-Review:** 1 Mitgliederfilter per Callback in `main.go`, keine Abhängigkeit `members → departments`; 2 Abgrenzung zu `club.wizard`; 3 Akzeptanzkriterium Löschung getrennt, eigener Fristlauf; 4 Teil 1a intern teilbar markiert.
