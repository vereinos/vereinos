# Verarbeitungsverzeichnis: Beiträge (Modul)

**Zweck:** Beitragsberechnung für die Mitgliedsbeiträge des Vereins: Beitragssätze je Beitragsart, Ermäßigungen, Ermäßigungen je Mitglied und wer für ein Mitglied zahlt. Siehe [Konzept](../konzept-beitraege.md) und [Modul Beiträge](../../modules/beitraege/README.md). Stand: B1a (Gerüst ohne Oberfläche; Sollstellung, Mandate und Einzug folgen mit B1b bis B3b und bringen weitere Datenarten).

**Betroffene:** Mitglieder des Vereins, auch ohne Konto (über ihr Pseudonym); Konten, die Zahler ändern (Kassenwartin, Kassenwart).

**Datenarten:** Das Modul kennt Mitglieder nur unter ihrem **Mitglieds-Pseudonym** für dieses Modul (Kern, [Rückweg](../../sdk/kern-erreichen.md#mitgliederregister)), Konten unter ihrer pseudonymen Kennung (`sub`). Namen, Anschriften oder Mitgliedsnummern speichert es nicht (Entscheidung E2); beim Lesen des Mitgliederregisters übernimmt es nur die Pseudonyme. Beitragssätze und Ermäßigungsarten haben keinen Personenbezug; über ihre Frist entscheidet die Kassenwartin.

| Eintrag in `/vos/records` | Daten | Zweck, Rechtsgrundlage | Frist | Empfänger |
| --- | --- | --- | --- | --- |
| `member_reductions` | Pseudonym des Mitglieds, Ermäßigung (Name, Prozent oder Betrag), gültig von/bis, Datum „Nachweis geprüft am“ – **nie der Nachweis selbst** | Beitragsberechnung; Art. 6 Abs. 1 lit. b DSGVO | bis die Kassenwartin den Eintrag löscht oder der Kern das Mitglied löscht (`/vos/erase` mit `subject_kind=member`) | Konten mit `beitraege.lesen` (Kassenwart, Vorstand) |
| `payers` | Pseudonym des Mitglieds, Pseudonym des zahlenden Mitglieds oder „zahlt selbst“, Zahlweg (Lastschrift, Überweisung) | Beitragsberechnung; Art. 6 Abs. 1 lit. b DSGVO | wie oben; wird ein zahlendes Mitglied gelöscht, wird bei den Mitgliedern, für die es zahlt, nur der Verweis geleert („Zahler fehlt“) | wie oben |
| `payers_updated_by` | pseudonyme Kennung des Kontos, das einen Zahler zuletzt geändert hat (`updated_by_sub`) | Nachvollziehbarkeit der Kassenführung; Art. 6 Abs. 1 lit. f DSGVO | bis zur nächsten Änderung der Zeile, mit der Zeile, oder bis der Kern das Konto löscht (`/vos/erase`, das Feld wird geleert) | wie oben |
| `register_cache` | Pseudonyme aller Mitglieder aus dem Mitgliederregister des Kerns (`core.register.read`), ohne Namen, Daten und Nummern; dazu die Kennungen der Beitragsarten (`core.departments.read`, kein Personenbezug) | prüfen, ob ein Pseudonym beim Speichern ein Mitglied ist; Art. 6 Abs. 1 lit. b DSGVO | **nur im Arbeitsspeicher**, ersetzt bei jedem Abruf (bei Bedarf, höchstens alle 30 Sekunden), verworfen beim Neustart | niemand |
| `sessions` | pseudonyme Kennung, Anzeigename und Rechte des angemeldeten Kontos | Anmeldung über den Kern und Rechteprüfung | **nur im Arbeitsspeicher**, höchstens 60 Minuten, bei Abmeldung, Löschung des Kontos oder Neustart sofort | niemand |

**Auskunft (`/vos/export`):** Für ein Mitglied (`subject_kind=member`) die eigenen Ermäßigungen mit Name und Wert, die eigene Zahlart und ob ein anderes Mitglied zahlt, aber **nicht wer**, sowie für wie viele Mitglieder es zahlt, aber **nicht für wen**. Für ein Konto die Zahler-Zeilen, die es zuletzt geändert hat (Zahlart, „zahlt selbst“, `updated_by_sub`), ohne die Pseudonyme der Mitglieder.

**Löschung (`/vos/erase`):** Für ein Mitglied werden die eigenen Ermäßigungen und die eigene Zahler-Zeile gelöscht; wo es für andere zahlt, wird `payer_member` geleert. Für ein Konto wird `updated_by_sub` geleert, und seine Sitzungen enden sofort. Nichts bleibt zurück (`retained` ist leer).

**Herkunft:** die Kassenwartin (Sätze, Ermäßigungen, Zahler) und der Kern (Pseudonyme aus dem Mitgliederregister, Kennungen der Beitragsarten, Kennung bei der Anmeldung).

**Logs:** nur Methode, Route (Muster, nie der Pfad mit Pseudonym), Status, Dauer, Anzahlen und Fehlercodes; keine Pseudonyme, Kennungen, Beträge oder Namen von Ermäßigungen. Ein Test prüft das.

**Technische Maßnahmen:** kein Internetzugang (`egress: false`), Container read-only und ohne Root-Rechte, Schreiben nur von Seiten des Moduls (Prüfung derselben Origin), Rechte nur aus dem ID-Token des Kerns, keine Gast-Rechte.
