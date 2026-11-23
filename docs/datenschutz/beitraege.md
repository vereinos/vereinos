# Verarbeitungsverzeichnis: Beiträge (Modul)

**Zweck:** Beitragsberechnung und Nebenbuch „Mitgliedsbeiträge“ des Vereins: Beitragssätze je Beitragsart, Ermäßigungen, Ermäßigungen je Mitglied, wer für ein Mitglied zahlt, Sollposten und Zahlungen. Siehe [Konzept](../konzept-beitraege.md) und [Modul Beiträge](../../modules/beitraege/README.md). Stand: B1b (ohne Oberfläche; Mandate und Einzug folgen mit B2a bis B3b und bringen weitere Datenarten).

**Betroffene:** Mitglieder des Vereins, auch ohne Konto (über ihr Pseudonym); Konten, die Zahler ändern oder Posten und Zahlungen erfassen (Kassenwartin, Kassenwart).

**Datenarten:** Das Modul kennt Mitglieder nur unter ihrem **Mitglieds-Pseudonym** für dieses Modul (Kern, [Rückweg](../../sdk/kern-erreichen.md#mitgliederregister)), Konten unter ihrer pseudonymen Kennung (`sub`). Namen, Anschriften oder Mitgliedsnummern speichert es nicht (Entscheidung E2); beim Lesen des Mitgliederregisters übernimmt es nur die Pseudonyme. Beitragssätze und Ermäßigungsarten haben keinen Personenbezug; über ihre Frist entscheidet die Kassenwartin.

| Eintrag in `/vos/records` | Daten | Zweck, Rechtsgrundlage | Frist | Empfänger |
| --- | --- | --- | --- | --- |
| `member_reductions` | Pseudonym des Mitglieds, Ermäßigung (Name, Prozent oder Betrag), gültig von/bis, Datum „Nachweis geprüft am“ – **nie der Nachweis selbst** | Beitragsberechnung; Art. 6 Abs. 1 lit. b DSGVO | bis die Kassenwartin den Eintrag löscht oder der Kern das Mitglied löscht (`/vos/erase` mit `subject_kind=member`) | Konten mit `beitraege.lesen` (Kassenwart, Vorstand) |
| `payers` | Pseudonym des Mitglieds, Pseudonym des zahlenden Mitglieds oder „zahlt selbst“, Zahlweg (Lastschrift, Überweisung) | Beitragsberechnung; Art. 6 Abs. 1 lit. b DSGVO | wie oben; wird ein zahlendes Mitglied gelöscht, wird bei den Mitgliedern, für die es zahlt, nur der Verweis geleert („Zahler fehlt“) | wie oben |
| `payers_updated_by` | pseudonyme Kennung des Kontos, das einen Zahler zuletzt geändert hat (`updated_by_sub`) | Nachvollziehbarkeit der Kassenführung; Art. 6 Abs. 1 lit. f DSGVO | bis zur nächsten Änderung der Zeile, mit der Zeile, oder bis der Kern das Konto löscht (`/vos/erase`, das Feld wird geleert) | wie oben |
| `charges` | Sollposten: Pseudonym des Mitglieds, Beitragsart, Abteilung, Zeitraum, Revision, Fälligkeit, Grundbetrag, Kopie der Ermäßigung, Betrag; Storno und Korrektur als eigene Posten; pseudonyme Kennung des Kontos, das den Posten angelegt hat (`created_by_sub`) | Buchungsbeleg des Nebenbuchs; Art. 6 Abs. 1 lit. c DSGVO mit § 147 AO | Frist für Belege (unten) | wie oben |
| `payments` | Zahlungen zu einem Sollposten: Betrag, Zahltag, Zahlweg (Überweisung, bar, sonstiges, Verrechnung, Erstattung), Notiz (höchstens 200 Zeichen), `created_by_sub` | wie `charges` | Frist für Belege (unten) | wie oben |
| `member_holds` | Pseudonym eines vom Kern gelöschten Mitglieds mit Sollposten, Zeitpunkt der Sperre | Sperre statt Löschung, solange Belege aufbewahrt werden (Art. 17 Abs. 3 lit. b, Art. 18 DSGVO) | bis der Fristlauf den letzten Sollposten des Mitglieds gelöscht hat | wie oben |
| `memberships_read` | Zugehörigkeiten aus dem Kern (`core.memberships.read`): Pseudonym, Abteilung, Beitragsart, Beginn, Ende | Sollstellung: wer in einem Zeitraum welche Beitragsart hat; Art. 6 Abs. 1 lit. b DSGVO | **nur im Arbeitsspeicher** und nur während Vorschau oder Lauf einer Sollstellung; nicht zwischen zwei Läufen gehalten | niemand |
| `register_cache` | Pseudonyme aller Mitglieder aus dem Mitgliederregister des Kerns (`core.register.read`), ohne Namen, Daten und Nummern; dazu die Kennungen der Beitragsarten (`core.departments.read`, kein Personenbezug) | prüfen, ob ein Pseudonym beim Speichern ein Mitglied ist, und vor einer Sollstellung, ob der Kern die Pseudonyme mit Sollposten noch kennt; Art. 6 Abs. 1 lit. b DSGVO | **nur im Arbeitsspeicher**, ersetzt bei jedem Abruf (bei Bedarf, höchstens alle 30 Sekunden), verworfen beim Neustart | niemand |
| `sessions` | pseudonyme Kennung und Rechte des angemeldeten Kontos | Anmeldung über den Kern und Rechteprüfung | **nur im Arbeitsspeicher**, höchstens 60 Minuten, bei Abmeldung, Löschung des Kontos oder Neustart sofort | niemand |

**Frist für Belege (`charges`, `payments`):** Ein Sollposten oder eine Zahlung bleibt bis zum 31.12. des Jahres, das **8 Jahre** nach dem spätesten Datum aus Erstellung und Fälligkeit (bei Zahlungen: Erstellung und Zahltag) liegt – Beispiel: erstellt am 30.12.2026, fällig am 15.01.2027, aufbewahrt bis 31.12.2035; Zahlung am 02.01.2031 bis 31.12.2039 (Prüfpunkt R6).
Gelöscht wird je Schlüssel aus Mitglied, Beitragsart und Zeitraum, und zwar erst, wenn **alle** Posten und Zahlungen des Schlüssels abgelaufen sind: Sonst stimmte der Saldo nicht mehr, etwa wenn ein Storno länger bleibt als der stornierte Posten. Das prüft der tägliche Fristlauf; die Datenbank verhindert ein früheres Löschen und jede Änderung (Trigger), einzige Ausnahme ist das Leeren von `created_by_sub` bei Löschung des Kontos. Die Frist legt das Modul beim Anlegen fest, nie die Kassenwartin. Weil ein Vertipper (2207 statt 2027) die Frist um Jahrhunderte verschöbe, nimmt das Modul einen Zahltag nur vom 01.01.2000 bis ein Jahr nach heute (in der Zeitzone des Vereins), bei einer Korrektur eine Fälligkeit nur vom 01.01.2000 bis zwei Jahre nach Ende des Zeitraums und für eine Sollstellung einen Zeitraum nur mit einem Jahr von 2000 bis zwei Jahre nach heute an, sonst `400 invalid`.

**Auskunft (`/vos/export`):** Für ein Mitglied (`subject_kind=member`) die eigenen Ermäßigungen mit Name und Wert, die eigene Zahlart und ob ein anderes Mitglied zahlt, aber **nicht wer**, sowie für wie viele Mitglieder es zahlt, aber **nicht für wen**; dazu die eigenen Sollposten und Zahlungen (mit Notiz) ohne `created_by_sub` und, falls gesperrt, seit wann. Für ein Konto die Zahler-Zeilen, die es zuletzt geändert hat (Zahlart, „zahlt selbst“, `updated_by_sub`), sowie die Sollposten und Zahlungen, die es angelegt hat, jeweils ohne die Pseudonyme der Mitglieder und ohne Notiz.

**Löschung (`/vos/erase`):** Für ein Mitglied werden die eigenen Ermäßigungen und die eigene Zahler-Zeile gelöscht; wo es für andere zahlt, wird `payer_member` geleert. Hat das Mitglied Sollposten, ist die Löschung innerhalb der Frist für Belege **eine Sperre, keine Löschung** (Art. 17 Abs. 3 lit. b, Art. 18 DSGVO): Posten und Zahlungen bleiben unter dem Pseudonym, `member_holds` bekommt einen Eintrag, und `retained` ist `["charges","member_holds","payments"]`. Gesperrte Posten dienen nur noch der Aufbewahrung und der Abwicklung der Kasse: Die Sollstellung überspringt das Mitglied, eine Korrektur ergibt `409 member_held`; Storno, Zahlung, Verrechnung und Erstattung bleiben möglich. Ohne Sollposten bleibt nichts zurück (`retained` ist leer). Für ein Konto werden `updated_by_sub` und `created_by_sub` geleert, und seine Sitzungen enden sofort; `retained` ist leer.

**Herkunft:** die Kassenwartin (Sätze, Ermäßigungen, Zahler, Zahlungen, Storno, Korrektur) und der Kern (Pseudonyme aus dem Mitgliederregister, Zugehörigkeiten für die Sollstellung, Kennungen der Beitragsarten, Kennung bei der Anmeldung).

**Logs:** nur Methode, Route (Muster, nie der Pfad mit Pseudonym), Status, Dauer, Anzahlen und Fehlercodes; keine Pseudonyme, Kennungen, Beträge, Zeiträume oder Namen von Ermäßigungen. Sollstellung und Fristlauf loggen nur Anzahlen. Ein Test prüft das.

**Technische Maßnahmen:** kein Internetzugang (`egress: false`), Container read-only und ohne Root-Rechte, Schreiben nur von Seiten des Moduls (Prüfung derselben Origin), Rechte nur aus dem ID-Token des Kerns, keine Gast-Rechte.

**Daten nach Entfernen des Moduls:** Sollposten und Zahlungen müssen bis Fristende bleiben. Das sichert heute nur ein behaltenes Volume (Modul entfernen ohne `--purge`); ob der Kern das erzwingen muss, ist Frage 6 unten.

## Prüfpunkt R6

Offene Fragen an den Maintainer vor dem Merge von B1b (nicht blockierend für den Bau). Eine andere Frist ist eine Zeile: die Konstante `RetainYears` in `modules/beitraege/internal/store/charges.go` und die Zahl im Absatz „Frist für Belege“ oben mit ihrem Beispiel; `/vos/records` liest die Konstante.

1. Sind Sollposten und Zahlungen eines Vereinsnebenbuchs Buchungsbelege nach § 147 Abs. 1 Nr. 4 AO mit 8 Jahren (BEG IV) oder 10 Jahre (Nr. 1, Bücher)?
2. Ist der Fristbeginn richtig gewählt: spätestes Jahr aus Erstellung und Fälligkeit bzw. Zahlung?
3. Ist es vertretbar, einen Schlüssel erst nach Ablauf aller Zeilen zu löschen (Folge: länger aufbewahrt)?
4. Darf `created_by_sub` (wer gebucht hat) bei Kontolöschung entfallen, oder gehört es zum Beleg?
5. Wie weit reicht die Sperre (Zahlungen und Erstattung nach Erase erlaubt)?
6. Daten bleiben nach Entfernen des Moduls bis Fristende: Das sichert heute nur ein behaltenes Volume. Ob der Kern das erzwingen muss, ist ein Kern-Job.
