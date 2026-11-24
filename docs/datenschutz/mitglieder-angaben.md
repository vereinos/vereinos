# Verarbeitungsverzeichnis: Angaben zu Mitgliedern (Kern)

Optionale Felder des Mitglieds (Tabelle `members`, Migration `0045_member_details.sql`), siehe [Angaben zu Mitgliedern](../mitglieder.md#angaben-zu-mitgliedern). **Ab Werk ist jedes Feld aus**; nur die Administration (`core.club.write`) schaltet einzeln ein. Was aus ist, wird weder gezeigt noch gespeichert. Das [Verarbeitungsverzeichnis](verzeichnis.md) zeigt genau die eingeschalteten Datenarten, jeweils direkt nach „Mitglieder“.

**Betroffene:** Mitglieder des Vereins.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. b DSGVO (Mitgliedschaft nach der Satzung).

| Datenart (Kennung im Verzeichnis) | Felder | Zweck |
| --- | --- | --- |
| Mitgliedsnummer (`member_number`) | `member_number` | das Mitglied in Listen, auf Papier und in Schreiben eindeutig finden |
| E-Mail (`member_email`) | `email` | Einladungen (z. B. zur Mitgliederversammlung) und Mitteilungen des Vereins |
| Telefon (`member_phone`) | `phone` | bei kurzfristigen Änderungen erreichen |
| Anschrift (`member_address`) | `street`, `postal_code`, `city`, `country` (soweit eingeschaltet) | Einladungen und Schreiben per Brief |
| Geburtsdatum (`member_birth_date`) | `birth_date` | Jugend- und Altersgruppen, Ehrungen |

**Frist:** wie das Mitglied – bis zum Austritt, danach `member_retention_years` volle Kalenderjahre nach dem Austrittsjahr (Standard 3), auf Antrag sofort ([Löschung](loeschung.md)). **Beim Ausschalten sofort:** Der Kern leert das Feld in derselben Transaktion bei allen Mitgliedern (SQLite `secure_delete`, danach WAL-Checkpoint); das braucht eine frisch bestätigte Sitzung, die Oberfläche nennt vorher die Zahl der betroffenen Mitglieder. Backups enthalten die Werte bis zu 14 Tage länger ([Backup](backup.md)).

**Empfänger:** keine. Einsicht nur für berechtigte Personen im Verein: lesen mit `core.members.read`, ändern mit `core.members.write`. Das **Geburtsdatum** zusätzlich nur mit `core.members.birthdate`, weil Name, Anschrift und Geburtsdatum zusammen der klassische Datensatz für Identitätsmissbrauch sind; ohne das Recht fehlt es in jeder Antwort (siehe [Rollen](../rollen.md)). **Module** bekommen keines der Felder, auch nicht über das [Mitgliederverzeichnis](mitgliederverzeichnis.md). Einzige Ausnahme ist die Anschrift: ein Modul mit `core.register.address` und eigener Zustimmung der Administration liest sie einzeln je Mitglied für einen Beleg, siehe [Anschrift für Belege](rueckweg-mitglieder.md#anschrift-für-belege).

**Prüfprotokoll und Logs:** `member.create` und `member.update` nennen nur Feldnamen, `member.fields_set` die ein- und ausgeschalteten Felder und die Zahl der Mitglieder, deren Werte gelöscht wurden – nie Werte ([Prüfprotokoll](pruefprotokoll.md)). Fehlermeldungen wiederholen die Eingabe nicht.

**Auskunft (Art. 15):** Die [DSGVO-Auskunft](auskunft.md) enthält gesetzte Felder in `core/person.json` (Objekt `member`); der Bericht (de/en) nennt die Verarbeitungen dieser Felder.
