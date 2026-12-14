# Konzept K6: Beiträge und SEPA-Lastschrift (Modul `beitraege`)

## Ziel
Kassenwartinnen führen Beiträge heute in Excel und Bank-Software; IBANs liegen ungeschützt auf privaten Rechnern, und VereinOS hat für Beiträge nur Beitragsarten ohne Betrag. Dieser Job liefert ein geprüftes Konzept für das Katalog-Modul `beitraege` (Sollliste, Mandate, pain.008, Rücklastschriften, Zahlungseingang, Abrechnung je Abteilung) mit klaren Mensch-Prüfpunkten und baufertigen Jobs. Danach kann B1 ohne Grundsatzfragen spezifiziert werden.

## Umfang
- **Neu:** `docs/konzept-beitraege.md` (Deutsch, ≤ ~250 Zeilen) mit den Abschnitten Ziel, Begriffe, Abgrenzung Kern ↔ Modul, Datenmodell, Abläufe, Rechte, Rechtsrahmen mit Mensch-Prüfpunkten R1…R10, DSGVO, Sicherheit, Aufteilung in Jobs, Entscheidungen mit Empfehlung (Stil wie `docs/konzept-imkerei-etappe3.md`). Entwurf liegt im Worktree.
- **Kernnutzen zuerst:** Sollliste je Mitglied aus Beitragsart (Jahr/Halbjahr/Quartal/Monat, Familienbeitrag über Beitragsarten + Zahler, Ermäßigung), Mandatsverwaltung (IBAN nur im Modul, verschlüsselt, Mandatsreferenz, Gläubiger-ID), Datei `pain.008.001.08` zum Hochladen ins Online-Banking, Rücklastschriften, Zahlungen von Hand; E-Mail-Mahnung (K5) und CAMT-Abgleich als eigene spätere Jobs.
- **Annahmen** (im Konzept als Entscheidungen E1–E11 mit Empfehlung):
  - Modul kennt Mitglieder nur als Pseudonym über die Rückweg-API aus Vereinsstruktur Abschnitt 5; Namen live, nur Kontoinhaber wird gespeichert.
  - IBAN mit AES-256-GCM und einem vom Kern je Modul abgeleiteten Datenschlüssel (neuer Kern-Job V3), nicht mit einem Schlüssel im Modul-Volume.
  - Format `pain.008.001.08` nach DFÜ-Abkommen Anlage 3 (3.9/3.10, GBIC_5); `.02` läuft im November 2026 aus. Immer `RCUR`, Umlaute transliteriert. Mensch prüft die aktuelle Version.
  - Keine Buchhaltung, keine Bankverbindung (FinTS/EBICS); DATEV optional wie Imkerei 3e-iii.
  - K4 (Stammdaten) läuft parallel; das Modul braucht daraus nur Mitgliedsnummer und für B7 die E-Mail.
- **Jobs:** Voraussetzungen V1 (VS 1c Rückweg-API und `subject_kind=member`), V2 (Einrichtungs-Assistent, schon im Backlog), V3 (Modul-Datenschlüssel). Modul-Jobs B1–B8, jeder mit ≤ 12 Akzeptanzkriterien.
- **Backlog:** Die Zeilen „Modul Beiträge und Abrechnung“ und „Kern K6“ verweisen auf das Konzept. V1, V3 und B1–B8 werden als Zeilen vorgeschlagen; eingetragen werden sie erst nach der Entscheidung des Maintainers.

## Nicht im Umfang
Code, Migrationen, Manifest, Oberfläche; die Spec für B1; Änderungen an `docs/architektur.md` (Modul-Datenschlüssel nur als Vorschlag); Rechtsprüfung selbst (R1–R10 sind Aufgaben für Menschen); Quittungen und Zuwendungsbestätigungen, „Meine Beiträge“, Online-Mandat (stehen unter „Später“ im Konzept).

## Akzeptanzkriterien
1. `docs/konzept-beitraege.md` existiert, ist Deutsch, hat ≤ 250 Zeilen und alle Abschnitte aus „Umfang“.
2. Das Datenmodell nennt je Tabelle die Spalten. Beträge sind Cent-`INTEGER`, Sollposten und Zahlungen unveränderlich (Storno statt Ändern). Kern-Kennungen stehen ohne Fremdschlüssel. Im Kern liegt kein Betrag.
3. Die Abläufe Einrichtung, Sollstellung, Mandat, Einzugslauf, Vorabankündigung, Rücklastschrift, Zahlung, Erinnerung und Abrechnung je Abteilung sind beschrieben, jeweils mit Vorschau bzw. Bestätigung. Der Assistent hat „Später“ und „Jetzt nicht“.
4. Die Rechte `beitraege.lesen|verwalten|einziehen|einrichten` sind mit Rollenvorschlag „Kassenwart“ beschrieben. Die volle IBAN gibt es nur mit `einziehen`. Kein Recht steht in `guest_rights`.
5. Jede Rechtsfrage (SEPA-Regelwerk, Vorabankündigung, Mandatsform, Dateiformat, Gläubiger-ID, Aufbewahrung, DSGVO für IBAN, Rücklastschriftgebühren, Mahnung, Steuer/Zuwendung) steht als R-Punkt mit fachlicher Annahme und dem Job, vor dem sie geprüft sein muss.
6. Die DSGVO-Tabelle nennt je Datenart Zweck, Rechtsgrundlage und Frist. Das Erase-Verhalten für `subject_kind=member` ist festgelegt (Mandat gesperrt bis 14 Monate nach dem letzten Einzug, Belege 8 Jahre unter Pseudonym). Logs ohne IBAN, Namen und Beträge.
7. Im Abschnitt Sicherheit stehen Datenschlüssel, Pseudonym-Stabilität bei Wechsel von `core.key`, XML-Erzeugung ohne Templating, XSD-Prüfung im Test, Idempotenz von Sollstellung und Einzugslauf sowie der Restore-Hinweis.
8. Jeder Job in der Aufteilung hat Inhalt und Voraussetzung, ist mit ≤ 12 Akzeptanzkriterien baubar und hat B1 als ersten Modul-Job.
9. Jede Entscheidung E1–E11 hat eine Empfehlung.
10. Review durch Sicherheit und Code ist eingearbeitet; das Konzept endet mit „Review <Datum>: eingearbeitet“.
11. `./scripts/check` ist grün (nur Doku geändert).

## Sicherheit & Datenschutz
Das Konzept führt neu Bankdaten ein (IBAN, Kontoinhaber, oft eine dritte Person). Die Modulgrenze wird eingehalten: Bankdaten nur im Modul, Mitglieder nur als Pseudonym, Lesen nur über die Kern-API mit eigener Zustimmung im Manifest. Die Fristen folgen § 147 AO und dem SEPA-Regelwerk und stehen als Mensch-Prüfpunkte im Konzept, nicht als gesicherte Rechtsauskunft. Die Review muss insbesondere E1 (Schlüssel) und E2 (keine Namen im Modul) bestätigen.

## Vorbild
OpenJVerein (Architektur Abschnitt 11): Beitragsgruppen mit Zahler/Familienangehörigen, Mandatsverwaltung, Abrechnungslauf mit Lastschriftdatei. Übernommen haben wir das Fachmodell. Anders als dort liegen die Mitglieder im Kern, das Modul sieht nur Pseudonyme, die IBAN ist verschlüsselt und die Belege sind unveränderlich. Muster für Unveränderlichkeit, Fristlauf und DATEV: Imkerei Etappe 3 (3e-i, 3e-iii).

## Später
Spec B1 nach Entscheidung E1–E11; Kern-Jobs V1 und V3; Rechtsprüfung R1–R10 vor den genannten Jobs.
