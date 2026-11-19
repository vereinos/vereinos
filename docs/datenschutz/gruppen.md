# Verarbeitungsverzeichnis: Gruppen (Kern)

**Zweck:** Organisation des Vereins. Mitglieder lassen sich zu Gruppen zusammenfassen, entweder **von Hand** (z. B. „Übungsleiter“) oder **per Regel** aus Abteilung und Beitragsart (z. B. „Alle Jugendlichen im Fußball“), etwa um sie gemeinsam anzusprechen, und Zugriffssteuerung: An eine Gruppe lassen sich Rollen binden; jedes aktive Konto eines Mitglieds der Gruppe hat sie dann (siehe [Rollen über Gruppen](../rollen.md#rollen-über-gruppen)).

**Betroffene:** Mitglieder des Vereins, die von Hand in eine Gruppe aufgenommen wurden oder auf die eine Regel zutrifft.

**Datenarten:**

| Daten | Zweck | Frist |
| --- | --- | --- |
| Gruppen (Tabelle `groups`, Migration `0043_groups.sql`): Kennung, Kurzschlüssel, Name, Art (`manual` oder `rule`), Anlage- und Änderungszeitpunkt | Aufbau des Vereins | bis die Verwaltung sie löscht; Organisationsdaten ohne Personenbezug |
| Regeln (Tabelle `group_rules`): Gruppe, Reihenfolge, Abteilung, „mit Unterabteilungen“, Beitragsart | wer zu einer Regelgruppe gehört | mit der Gruppe; keine Personendaten |
| Einträge in Gruppen von Hand (Tabelle `group_members`): Gruppe, Mitglied, Zeitpunkt der Aufnahme | wer zu einer Gruppe von Hand gehört | Entfernen löscht sofort, ohne Verlauf; sonst solange das Mitglied gespeichert ist, gelöscht mit ihm (siehe unten) |
| Bindungen von Rollen an Gruppen (Tabelle `role_group_assignments`, Migration `0044_role_groups.sql`): Rolle, Gruppe, Zeitpunkt | welche Rolle eine Gruppe gibt | bis zum Lösen der Bindung oder zum Löschen von Rolle oder Gruppe; keine Personendaten |

**Regelgruppen speichern keine Personendaten.** Wer an einem Tag dazugehört, berechnet der Kern bei jedem Abruf aus den [Zugehörigkeiten zu Abteilungen](abteilungen.md): Ein Mitglied gehört dazu, wenn mindestens eine Zeile der Regel passt, also eine an diesem Tag wirksame Zugehörigkeit in der Abteilung besteht (mit „mit Unterabteilungen“ auch in einer darunter) und, falls die Zeile eine nennt, mit dieser Beitragsart. Es gibt keine gespeicherte Liste, die veralten oder bei Auskunft und Löschung zusätzlich behandelt werden müsste; es gilt die Frist der Zugehörigkeiten.

**Gruppen von Hand** zählen an einem Tag nur Mitglieder, die an diesem Tag noch Mitglied sind (Austrittsdatum leer oder später, wie der Status des Mitglieds). Der Eintrag eines ausgetretenen Mitglieds bleibt erhalten; wird der Austritt zurückgenommen, ist es wieder in der Gruppe. Ein Mitglied mit Austrittsdatum heute oder früher lässt sich nicht neu aufnehmen.

**Besondere Kategorien (Art. 9 DSGVO):** Der Name einer Gruppe (wie der einer Abteilung) kann zusammen mit der Zugehörigkeit auf Gesundheitsdaten oder andere besondere Kategorien hindeuten (z. B. „Rehasport“, „Herzgruppe“). Legt der Verein solche Gruppen an, braucht er dafür eine Ausnahme nach Art. 9 Abs. 2 DSGVO, in der Regel die Einwilligung des Mitglieds. Der Kern behandelt alle Gruppen deshalb so, als wären sie sensibel: Namen von Gruppen und Mitgliedern stehen nie in Logs oder im Prüfprotokoll.

**Rechtsgrundlage:** Art. 6 Abs. 1 DSGVO: lit. b, soweit die Gruppe für die Mitgliedschaft nach der Satzung erforderlich ist; sonst lit. f (berechtigtes Interesse an der Organisation des Vereins, Widerspruch nach Art. 21 möglich).

**Vorschau einer Regel und Filter:** `POST /api/v1/groups/preview` beantwortet nur, für wie viele Mitglieder eine Regel heute wirkt (`{"count"}`), ohne Kennungen oder Namen, ohne zu speichern und ohne Protokolleintrag: Es wird nichts verarbeitet, was nicht über `GET /api/v1/groups` ohnehin sichtbar wäre. Weil schon eine kleine Zahl Rückschlüsse auf Einzelne zulässt, braucht die Vorschau `core.groups.write`. Der Filter der Mitgliederliste nach Gruppe (`?group=`) braucht `core.groups.read`, damit niemand ohne dieses Recht über die Liste erfährt, wer in einer Gruppe ist. Die Oberfläche trägt nur die Kennung einer Gruppe in Adressen; Namen stehen weder in Adressen noch im Speicher des Browsers (dort steht nur, ob der Hinweis auf den Assistenten erscheinen soll, Schlüssel `vos.groupsWizard`) noch in Meldungen an die Konsole.

**Export und Druck:** Der [Export](../export.md) bietet die Datenarten `groups` (Gruppen mit Regel und Zahl heute) und `group_members` (je Gruppe und Mitglied eine Zeile, Stand heute, mit Herkunft und bei Gruppen von Hand dem Zeitpunkt der Aufnahme); die Mitgliederliste hat die Spalte `groups`. Beide Arten verlangen `core.groups.read` **und** `core.members.read` und eine frische Bestätigung, die Spalte `groups` zusätzlich `core.groups.read`, damit `core.members.read` allein die Gruppenzugehörigkeit nicht offenlegt. Jeder Download steht im Prüfprotokoll (`export.groups`, `export.group_members`, `export.members`) nur mit Format, Spaltennamen und Zahl. Die Druckansicht einer Gruppe (`/verwaltung/gruppen/<id>/druck`) zeigt nur, was die Detailseite ohnehin zeigt (Name der Gruppe, Datum, Vor- und Nachnamen), und protokolliert deshalb nichts; gedruckt wird im Browser, der Kern erzeugt keine Datei. Der Titel des Browser-Tabs nennt die Gruppe nicht. Exportdateien und Ausdrucke liegen beim Verein: Wer sie bekommt, muss sie schützen und vernichten oder löschen, wenn sie nicht mehr gebraucht werden; die Exportseite weist darauf hin. Es entsteht keine neue Datenart und keine neue Frist.

**Rollen über Gruppen:** Wer eine Rolle über eine Gruppe hat, wird nie gespeichert, sondern bei jeder Rechteprüfung aus der Gruppe berechnet; die Bindung selbst nennt keine Person. Die Herkunft einer Rolle (`group:<id>`) steht in der Auskunft und in der Rollenverwaltung, nie in Logs. Logs und Fehlermeldungen der Prüfungen gegen Rechteausweitung nennen weder Namen von Gruppen oder Mitgliedern noch Kennungen von Mitgliedern.

**Empfänger:** keine. Einsicht nur für berechtigte Personen im Verein: Gruppen und ihre Mitglieder sehen mit `core.groups.read` (setzt `core.members.read` voraus), ändern mit `core.groups.write` (siehe [Rollen](../rollen.md#gruppen)). Module sehen keine Gruppen; Rollen, die ein Konto über eine Gruppe hat, erfahren sie wie direkte Rollen (Rollenverzeichnis, Rechte bei der Anmeldung), ohne Gruppe und Herkunft.

**Prüfprotokoll:** Jede Änderung wird in derselben Transaktion protokolliert, nur mit Kennungen und Feldnamen (`group.create`, `group.update`, `group.delete`, `group.member_add`, `group.member_remove`, siehe [Prüfprotokoll](pruefprotokoll.md)). Die Einträge `group.member_*` verknüpfen die Kennung des Mitglieds mit der Kennung der Gruppe bis zum Ende der Frist des Prüfprotokolls (Standard 365 Tage), auch wenn der Eintrag oder das Mitglied schon gelöscht ist – wie die Einträge `member.department_*`.

**Auskunft (Art. 15):** Die [DSGVO-Auskunft](auskunft.md) eines Mitglieds enthält die Datei `core/groups.json`: je Gruppe von Hand Kennung, Name und Zeitpunkt der Aufnahme (`source: "manual"`, `added_at`), dazu die Regelgruppen, deren Regel am Tag der Auskunft auf das Mitglied zutrifft (`source: "rule"`, „aus Regel“, nirgends gespeichert). Der Bericht nennt die Zahl der Gruppen und diese Verarbeitung.

**Löschung:**

- Entfernen aus einer Gruppe von Hand löscht den Eintrag sofort; es gibt keinen Verlauf.
- Mit dem Mitglied (Fristablauf nach `member_retention_years` oder Löschen auf Antrag) per Fremdschlüssel mit `ON DELETE CASCADE`, in derselben Transaktion. Bis dahin bleibt der Eintrag, damit ein zurückgenommener Austritt nichts verliert.
- Das Löschen einer Gruppe löscht ihre Regel, ihre Einträge und ihre Bindungen an Rollen (der Eintrag `group.delete` nennt die Rollen in `role_ids`).
- Eine Abteilung oder Beitragsart, die eine Regel nennt, lässt sich nicht löschen (`409 in_use`, Grund `group_rules`); so zeigt keine Regel still ins Leere.
- `secure_delete` der Datenbank überschreibt gelöschte Inhalte.

**Nicht** gespeichert: Gründe für eine Aufnahme, Verlauf früherer Einträge, eine Liste der Mitglieder von Regelgruppen.
