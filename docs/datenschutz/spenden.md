# Verarbeitungsverzeichnis: Spenden (Modul)

**Zweck:** Zuwendungsbestätigungen des Vereins vorbereiten und belegen: Vereinsdaten, Bescheide des Finanzamts und die Frist, bis zu der der Verein Bestätigungen ausstellen darf (§ 63 Abs. 5 AO); später Spender, Zuwendungen, Bestätigungen und vereinfachte Nachweise. Siehe [Konzept](../konzept-spenden.md) und [Modul Spenden](../../modules/spenden/README.md). Stand: **S1a** (Gerüst, Einstellungen, Bescheide mit Fristregel, Benachrichtigung, Pflicht-Endpunkte; ohne Oberfläche). Spender und Zuwendungen kommen mit S1b, Bestätigungen mit S2a.

**Betroffene:** die unterzeichnende Person des Vereins; Konten, die Vereinsdaten speichern oder Bescheide eintragen (Kassenwartin, Vorstand). Ab S1b Spenderinnen und Spender (Mitglieder und Externe).

**Datenarten:** Vereinsname, Anschrift des Vereins, Finanzamt, Steuernummer und die Bescheide gehören dem Verein und haben keinen Personenbezug. Personenbezogen sind in S1a nur der Name der unterzeichnenden Person (`signer_name`) und die pseudonymen Kennungen der Konten (`sub`) in `created_by_sub`, `updated_by_sub` und `audit`. Das Modul speichert **keine Steuer-ID, keine E-Mail-Adressen und keine Namen von Mitgliedern**. Das Rollenverzeichnis des Kerns (`core.roles.read`) liest es nur, um beim Speichern die Rolle für Benachrichtigungen zu prüfen; Namen und Inhaber der Rollen behält es nicht und loggt sie nicht.

| Eintrag in `/vos/records` | Daten | Zweck, Rechtsgrundlage | Frist | Empfänger |
| --- | --- | --- | --- | --- |
| `signer_name` | Name der Person, die Zuwendungsbestätigungen unterschreibt (`settings.signer_name`) | Pflichtangabe der Bestätigung; Art. 6 Abs. 1 lit. c DSGVO mit § 50 EStDV | bis die Einstellungen mit einem anderen Namen gespeichert werden; in ausgestellten Bestätigungen (ab S2a) so lange wie deren Doppel | Konten mit `spenden.lesen`; das Finanzamt auf Anforderung |
| `settings_updated_by` | pseudonyme Kennung des Kontos, das die Vereinsdaten zuletzt gespeichert hat (`updated_by_sub`), Zeitpunkt | Nachvollziehbarkeit; Art. 6 Abs. 1 lit. f DSGVO | bis ein anderes Konto speichert oder der Kern das Konto löscht (`/vos/erase`, das Feld wird geleert) | Konten mit `spenden.lesen` |
| `exemptions_created_by` | pseudonyme Kennung des Kontos, das einen Bescheid eingetragen hat (`created_by_sub`) | Nachvollziehbarkeit; Art. 6 Abs. 1 lit. f DSGVO | bis der Bescheid gelöscht wird oder der Kern das Konto löscht (das Feld wird geleert) | Konten mit `spenden.lesen` |
| `audit` | Prüfprotokoll: Zeitpunkt, pseudonyme Kennung des Kontos (`sub`), Aktion (`EXEMPTION_CHANGED`, `SETTINGS_CHANGED`), Kennung des Bescheids bzw. `settings`, Art der Änderung (`CREATED`, `CHANGED`, `DELETED`) – **keine Inhalte** | Kassenprüfung: wer wann Bescheide eingetragen oder gelöscht und Vereinsdaten gespeichert hat; Art. 6 Abs. 1 lit. f DSGVO | **2 Jahre** (`audit`) nach dem Eintrag, taggenau; die Datenbank verhindert jede Änderung und ein früheres Löschen (Trigger). Löscht der Kern das Konto, bleibt `sub` bis dahin (`retained` nennt `audit`) | Konten mit `spenden.lesen` |
| `role_directory` | Kennungen der Rollen des Vereins; Namen und Kennungen der Inhaber kommen mit der Antwort des Kerns und werden sofort verworfen | Prüfen, ob `notify_role` eine Rolle des Vereins ist; Art. 6 Abs. 1 lit. f DSGVO | **nur im Arbeitsspeicher**, nur während der Anfrage | niemand |
| `donors` | ab S1b: Mitglieder als Pseudonym; Externe mit Name, Anschrift (verschlüsselt) und Prüfwert für den Dubletten-Hinweis | Spender zuordnen und bestätigen; Art. 6 Abs. 1 lit. c DSGVO | Externe ohne Zuwendung **1 Jahr** ab Erfassung, taggenau (29.02.2028 → 28.02.2029); mit Zuwendungen bis zum spätesten Fristende ihrer Zuwendungen | Konten mit `spenden.lesen`; das Finanzamt auf Anforderung |
| `donations` | ab S1b: Spender, Tag des Eingangs, Betrag oder Wert, Art, Zweckbindung | Aufzeichnung nach § 50 Abs. 7 EStDV; Art. 6 Abs. 1 lit. c DSGVO | bis 31.12. des Eingangsjahres + **8 Jahre** (Eingang 02.01.2027 → 31.12.2035); eine bestätigte Zuwendung so lange wie das Doppel ihrer Bestätigung, wenn das länger ist | wie oben |
| `receipts` | ab S2a: Doppel der Zuwendungsbestätigung mit Nummer, Name und Anschrift des Spenders, Beträgen, Tagen und Bescheid (verschlüsselt) | Aufbewahrung nach § 50 Abs. 7 EStDV; Art. 6 Abs. 1 lit. c DSGVO | bis 31.12. des Ausstellungsjahres + **10 Jahre** (ausgestellt 31.12.2026 → 31.12.2036; Entscheidung E3), auch nach Löschung des Spenders (Art. 17 Abs. 3 lit. b DSGVO) | wie oben |
| `simple_proofs` | ab S2b: Doppel des vereinfachten Nachweises bis 300 € (verschlüsselt) | § 50 Abs. 4 EStDV; Art. 6 Abs. 1 lit. c DSGVO | wie `receipts` | wie oben |

**Empfänger außerhalb des Vereins:** das Finanzamt, nur auf Anforderung (etwa bei einer Außenprüfung). Keine Übermittlung in Drittländer. Weitere Maßnahmen: Das Modul läuft ohne Internetzugang (`egress: false`); Anschriften externer Spender (ab S1b) und Doppel (ab S2a) werden ab ihrer Erhebung mit AES-256-GCM verschlüsselt – S1a verschlüsselt noch nichts –, der Schlüssel kommt aus dem Datenschlüssel des Kerns ([sdk/datenschluessel.md](../../sdk/datenschluessel.md)). Schon S1a schreibt beim ersten Start mit Schlüssel einen Prüfwert (`key_check`) und meldet danach in `GET /api/settings`, ob der Schlüssel derselbe ist (`key_state`: `ok`, `key_unavailable`, `key_changed`) und ob die Daten nach der letzten Bestätigung aus einem Backup zurückgespielt wurden (`restore_pending`). Die Sperren dazu kommen mit S2a.

**Auskunft und Löschung:** `/vos/export` nennt einem Konto die Bescheide, die es eingetragen hat (Kennung, Art, Datum), wann es die Vereinsdaten zuletzt gespeichert hat und seine Zeilen in `audit`. `/vos/erase` leert `created_by_sub` und `updated_by_sub`; `audit.sub` bleibt bis zum Ende der Frist. Mitglieder (`subject_kind=member`) haben in S1a keine Daten im Modul: Die Auskunft ist leer, die Löschung hat nichts zu tun.

**Logs:** nur Methode, Routenmuster, Status, Dauer und beim täglichen Lauf Zustand des Bescheids, Statuscode und Anzahlen – keine Kennungen, Rollennamen, Steuernummer, Unterzeichner, Vereinsnamen oder Schlüssel der Benachrichtigung.

## Fristregel des Bescheids (§ 63 Abs. 5 AO)

Die Regel steht in `internal/exemption` des Moduls, die Fristen der Daten in `internal/retention`; eine Änderung nach der Prüfung ist dort je eine Konstante.

- Gibt es einen Bescheid der Art `FREISTELLUNG` (Freistellungsbescheid) oder `ANLAGE_KST` (Anlage zum Körperschaftsteuerbescheid), gilt nur der neueste davon (nach Datum, bei gleichem Datum der zuletzt eingetragene): Bestätigungen gehen bis einschließlich **5 Jahre** ab dem Datum des Bescheids am selben Kalendertag. Fehlt dieser Tag (29.02.), zählt der letzte Tag des Monats.
- Nur wenn es keinen solchen Bescheid gibt (auch keinen abgelaufenen), gilt eine Feststellung nach § 60a AO (`FESTSTELLUNG_60A`) bis zum 31.12. des dritten Kalenderjahres nach ihrem Jahr.
- **6 Monate** vor dem letzten gültigen Tag (gleiche Monatsende-Regel) ist der Zustand `expiring`; danach `expired`, ohne Bescheid `missing`. In beiden letzten Fällen sperrt das Modul ab S2a das Ausstellen (`409 exemption_expired`).
- „Heute“ ist der Tag in Europe/Berlin. Ein Bescheid mit Datum in der Zukunft wird abgelehnt (`400 invalid`).
- Der tägliche Lauf (beim Start und alle 24 Stunden) sendet bei `expiring` und `expired` eine Benachrichtigung `spenden.exemption` an die Rolle `notify_role` (Vorgabe `vorstand`), mit dem Schlüssel `spenden-exemption-<Zustand>-<letzter Tag>`, je Zustand und Tag einmal; bei `expired` mit Wichtigkeit `high`. Die Benachrichtigung ist nur ein Hinweis, die Sperre kommt aus der Fristregel.

## Prüfpunkte R3/R13

Ein Mensch hakt sie vor dem Merge von S1a ab (Konzept, Abschnitt 9). Die Tabellentests stehen in `modules/spenden/internal/exemption` und `modules/spenden/internal/retention`.

- [ ] **R3-a:** Gibt es mindestens einen Bescheid `FREISTELLUNG` oder `ANLAGE_KST`, gilt nur der neueste davon (nach `issued_on`, bei Gleichstand nach `created_at`). Er gilt bis einschließlich `issued_on` + 5 Jahre am selben Kalendertag: 2021-03-15 → letzter gültiger Tag 2026-03-15, ab 2026-03-16 abgelaufen.
- [ ] **R3-b:** Fehlt dieser Tag (29.02.), zählt der letzte Tag des Monats (§ 188 Abs. 3 BGB analog, die vorsichtige Lesart): 2024-02-29 → 2029-02-28.
- [ ] **R3-c:** Ein `FESTSTELLUNG_60A` gilt nur, wenn es keinen Bescheid `FREISTELLUNG` oder `ANLAGE_KST` gibt, auch keinen abgelaufenen; bis zum 31.12. des dritten Kalenderjahres nach dem Jahr von `issued_on`: 2023-05-10 → 2026-12-31. Gibt es mehrere, gilt der neueste.
- [ ] **R3-d:** Eine abgelaufene Freistellung neben einer jüngeren Feststellung ergibt `expired`; die Feststellung lebt nicht wieder auf.
- [ ] **R3-e:** `expiring` gilt ab `valid_until` − 6 Monate (gleiche Monatsende-Regel: 2029-02-28 → ab 2028-08-28) bis einschließlich `valid_until`. Ohne Bescheid ist der Zustand `missing`, Bestätigen ist dann ebenfalls gesperrt.
- [ ] **R3-f:** „Heute“ ist das Datum in Europe/Berlin. `issued_on` in der Zukunft wird abgelehnt (`400 invalid`).
- [ ] **R13-a:** `retain_until` ist inklusiv; der Fristlauf löscht erst, wenn `retain_until` < heute.
- [ ] **R13-b:** Doppel und vereinfachter Nachweis: 31.12. des Ausstellungsjahres + 10 Jahre (E3): 2026-12-31 → 2036-12-31.
- [ ] **R13-c:** Zuwendung ohne Bestätigung: 31.12. des Eingangsjahres + 8 Jahre (2027-01-02 → 2035-12-31). Eine bestätigte Zuwendung bekommt das Maximum aus diesem Wert und dem ihres Doppels.
- [ ] **R13-d:** Externer Spender ohne Zuwendung: Erfassung + 1 Jahr, taggenau (2028-02-29 → 2029-02-28); mit Zuwendungen das Maximum über seine Zuwendungen.
- [ ] **R13-e:** `audit`: 2 Jahre ab Eintrag, taggenau (2028-02-29 → 2030-02-28). Ändert die Prüfung eine Frist, wird nur die Konstante in `internal/retention` geändert; `/vos/records` liest sie von dort.
