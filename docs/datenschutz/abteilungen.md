# Verarbeitungsverzeichnis: Abteilungen und Zugehörigkeiten (Kern)

**Zweck:** Nachweis der Zugehörigkeit (Abteilungsbeiträge, Ansprüche nach § 195 BGB): welches Mitglied von wann bis wann in welcher Abteilung des Vereins ist und welche Beitragsart dort gilt. Grundlage für das Modul Beiträge und für spätere Gruppen und Abteilungsleitungen (siehe [Konzept Vereinsstruktur](../konzept-vereinsstruktur.md)).

**Betroffene:** Mitglieder des Vereins, die einer Abteilung zugeordnet sind.

**Datenarten:**

| Daten | Zweck | Frist |
| --- | --- | --- |
| Abteilungen (Tabelle `departments`, Migration `0040_departments.sql`): Kennung, Kurzschlüssel, übergeordnete Abteilung, Name, Anlage- und Änderungszeitpunkt | Aufbau des Vereins | bis die Verwaltung sie löscht; Organisationsdaten ohne Personenbezug |
| Beitragsarten (Tabelle `fee_types`): Kennung, Abteilung, Kurzschlüssel, Name, Anlage- und Änderungszeitpunkt | benannte Beitragskategorie je Abteilung; Beträge führt das Modul Beiträge | bis die Verwaltung sie löscht |
| Zugehörigkeiten (Tabelle `department_memberships`): Kennung, Mitglied, Abteilung, Beitragsart, Beginn, Ende, Anlage- und Änderungszeitpunkt | Nachweis der Zugehörigkeit und Grundlage der Abteilungsbeiträge | solange sie läuft; eine beendete Zugehörigkeit eines aktiven Mitglieds so viele **volle Kalenderjahre nach dem Jahr des Endes**, wie für Mitglieder eingestellt ist (`member_retention_years`, Standard 3, §§ 195, 199 BGB); spätestens mit dem Mitglied |

Der **Kurzschlüssel** (`a-z`, `0-9`, `-`) wird beim Anlegen aus dem Namen vorgeschlagen und kann geändert werden. Er dient später dem Transport von Vereinsdaten zwischen Test und Produktion und wird nie aus Personendaten gebildet.

**Besondere Kategorien (Art. 9 DSGVO):** Der Name einer Abteilung kann zusammen mit der Zugehörigkeit auf Gesundheitsdaten oder andere besondere Kategorien hindeuten (z. B. „Rehasport“, „Herzgruppe“). Legt der Verein solche Abteilungen an, braucht er dafür eine Ausnahme nach Art. 9 Abs. 2 DSGVO, in der Regel die Einwilligung des Mitglieds. Der Kern behandelt alle Zugehörigkeiten deshalb so, als wären sie sensibel: Namen von Abteilungen und Beitragsarten stehen nie in Logs oder im Prüfprotokoll.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. b DSGVO (Mitgliedschaft nach der Satzung, Beitragspflicht in der Abteilung).

**Wirksamkeit:** Eine Zugehörigkeit ist am Tag d wirksam, wenn sie begonnen und nicht geendet hat (`started_on ≤ d`, `ended_on` leer oder `d ≤ ended_on`) und das Mitglied an d noch Mitglied ist (`left_on` leer oder `d < left_on`, wie der Status des Mitglieds, Zeitzone des Servers). Der Status `current`, `future` oder `past` wird daraus berechnet; ein Austritt ändert keine Zeile, „Austritt zurücknehmen“ macht die Zugehörigkeiten wieder wirksam.

**Empfänger:** keine. Einsicht nur für berechtigte Personen im Verein: Zugehörigkeiten lesen mit `core.members.read`, ändern mit `core.members.write`; die Abteilungen selbst ändern mit `core.departments.write` (siehe [Rollen](../rollen.md)). Module sehen weder Abteilungen noch Zugehörigkeiten.

**Prüfprotokoll:** Jede Änderung wird in derselben Transaktion protokolliert, nur mit Kennungen und Feldnamen (siehe [Prüfprotokoll](pruefprotokoll.md)). Die Einträge `member.department_*` verknüpfen die Kennung des Mitglieds mit der Kennung der Abteilung bis zum Ende der Frist des Prüfprotokolls (Standard 365 Tage), auch wenn die Zugehörigkeit oder das Mitglied schon gelöscht ist – wie die Einträge `member.*`. Nach der Löschung des Mitglieds kennt der Kern die Zuordnung Kennung → Person nicht mehr.

**Export und Import:** Mit `core.members.read` lassen sich die Abteilungen und die Zugehörigkeiten (mit Namen der Mitglieder) als Datei herunterladen, die Mitgliederliste mit der Spalte „Abteilungen“ (siehe [Export](../export.md)). Der Assistent weist darauf hin, dass Zugehörigkeiten Gesundheit andeuten können. Jeder Download steht als `export.departments` bzw. `export.department_memberships` mit Format, Spalten, Filter und Anzahl im Prüfprotokoll, ohne Inhalte. Der [Import](../import.md#abteilungen) der Mitgliederliste legt Zugehörigkeiten nur zu vorhandenen Abteilungen an, über dieselbe Dienstfunktion wie die Oberfläche (`member.department_add`, Zähler `count_departments` in `import.members`); Abteilungen legt er nie an.

**Auskunft (Art. 15):** Die [DSGVO-Auskunft](auskunft.md) enthält die Datei `core/department_memberships.json`: je Zugehörigkeit Kennung, Abteilungspfad (z. B. „Rehasport / Herzgruppe“), Beitragsart, Beginn, Ende und Status. Der Bericht nennt die Zahl der Zugehörigkeiten und diese Verarbeitung.

**Löschung:**

- Mit dem Mitglied (Fristablauf oder Löschen auf Antrag) per Fremdschlüssel mit `ON DELETE CASCADE`, in derselben Transaktion.
- Beendete Zugehörigkeiten **aktiver** Mitglieder löscht ein eigener täglicher Lauf (`departments.PurgeExpired`), sobald die Frist abgelaufen ist: `Jahr(ended_on) + member_retention_years < aktuelles Jahr`. Jede Löschung steht als `member.department_remove` mit `reason=retention` (Auslöser System `departments`) im Prüfprotokoll; das Log nennt nur die Anzahl. Zugehörigkeiten ausgetretener Mitglieder bleiben bis zur Löschung des Mitglieds, weil sie zum Nachweis der Mitgliedschaft gehören.
- Ein Fehleintrag kann sofort gelöscht werden (`DELETE …/departments/{mid}`); eine beendete Zugehörigkeit wird beendet, nicht gelöscht.
- `secure_delete` der Datenbank überschreibt gelöschte Inhalte.

**Nicht** gespeichert: Beträge, Bankverbindungen, Gründe für eine Zugehörigkeit.
