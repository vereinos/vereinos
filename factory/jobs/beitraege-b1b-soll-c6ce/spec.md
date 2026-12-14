# Beiträge B1b: Sollstellung, Storno/Korrektur, Zahlungen von Hand, offene Posten, Aufbewahrung

## Ziel
Die Kassenwartin hat mit B1a Sätze, Ermäßigungen und Zahler, kann aber noch nicht sagen, wer was schuldet. Danach erzeugt sie für einen Zeitraum die Sollposten mit Vorschau, storniert und korrigiert sie nachvollziehbar, erfasst Überweisungen und Barzahlungen, verrechnet oder erstattet Guthaben und sieht die offenen Posten. Sollposten und Zahlungen sind unveränderliche Belege mit einer Frist nach R6 (`docs/konzept-beitraege.md` Abschnitte 4, 5.2, 5.7, 8, 9).

## Umfang
- **Manifest:** Version **2026.11.2**, `permissions` zusätzlich `core.memberships.read`. `packaging/unreleased-modules` bleibt.
- **`internal/coredir`:** `Memberships(ctx)` liest `GET /api/v1/module/memberships` seitenweise mit ETag (je Lauf frisch, kein 30-s-Cache). Der Testkern `fakecore` liefert Zugehörigkeiten.
- **Migration `0002_charges.sql`** (alle `STRICT`):
  - `charges` wie Konzept Abschnitt 4 mit beiden `UNIQUE`-Teilindizes. `base_cents` ist der Grundbetrag nach Anteil, `reduction` die JSON-Kopie (Name, Art, Wert) oder NULL.
  - `payments`: `method` in B1b nur `TRANSFER|CASH|OTHER|OFFSET|REFUND`. Das CHECK lässt `DEBIT|RETURN` schon zu, die API nimmt sie nicht an (kommen mit B3). `collection_item_id` bleibt immer NULL.
  - `member_holds(member PK, held_since)`: Sperre nach `/vos/erase`.
  - **Trigger:** `UPDATE` auf `charges`/`payments` bricht ab. Einzige Ausnahme: `created_by_sub` wird NULL, alle anderen Spalten bleiben gleich. `DELETE` bricht ab, solange `retain_until >= date('now')` (Muster Imkerei `0018_sales.sql`).
- **Fristregel an genau einer Stelle:** `store.RetainUntil(dates ...time.Time) string`. Sie gibt den 31.12. des Jahres zurück, das 8 Jahre nach dem spätesten übergebenen Datum liegt. Übergeben werden bei Posten `created_at` und `due_on`, bei Zahlungen `created_at` und `paid_on`. Die Jahreszahl 8 steht als Konstante `RetainYears` daneben. Den Wert schreibt der Store beim Anlegen, die API nimmt ihn nie entgegen.
- **Fristlauf:** `Store.PurgeCharges(ctx)` löscht einen Schlüssel `(member, fee_type_id, period)` samt Zahlungen erst, wenn **alle** Zeilen des Schlüssels abgelaufen sind. Sonst stimmt die Summe nicht mehr, weil zum Beispiel ein Storno länger bleibt als der Ursprungsposten. Danach löscht er Sperren ohne verbleibende Posten. `main` ruft ihn täglich auf und loggt nur Anzahlen.
- **Sollstellung (Rechenregeln, Annahmen):**
  - Eingabe `period` in einer der vier Formen (`2027`, `2027-H1`, `2027-Q2`, `2027-03`).
  - Je Beitragsart entstehen alle Zeiträume der Art (`period_kind`) des Satzes, die ganz im angefragten Zeitraum liegen. Es gilt der Satz, der am ersten Tag des Zeitraums gilt.
  - Ein Mitglied ist dabei, wenn eine Zugehörigkeit mit dieser `fee_type_id` den Zeitraum überschneidet. `department_id` wird aus dieser Zugehörigkeit kopiert.
  - `proration` (E4), wenn der Eintritt im Zeitraum liegt:
    - FULL: voller Betrag.
    - MONTHS: Betrag × verbleibende Monate einschließlich Eintrittsmonat / Monate des Zeitraums, kaufmännisch auf Cent gerundet.
    - NEXT: kein Posten.
  - Ein Austritt im Zeitraum zählt voll.
  - Die Ermäßigung gilt, wenn sie am ersten Tag der Mitgliedschaft im Zeitraum wirksam ist. PERCENT wird auf den anteiligen Betrag angewandt (gerundet), FIXED abgezogen, das Ergebnis ist mindestens 0.
  - `due_on` ist das spätere von Beginn + `due_offset_days` und dem Eintritt.
- **API.** Lesen braucht `beitraege.lesen`, alles Schreibende `beitraege.verwalten`. Es gelten Prüfreihenfolge, Origin-Prüfung und 64 KiB wie in B1a.
  - `POST /api/charge-runs/preview {period}` liefert `count`, `total_cents`, Summen je `department_id` und Hinweise mit Anzahl und Pseudonymen:
    - `fee_type_without_rate`
    - `member_without_payer_row`
    - `proof_missing_or_old` (Nachweis fehlt oder ist älter als 12 Monate vor Beginn)
    - `held_skipped`
  - `POST /api/charge-runs {period, expect:{count,total_cents}}` legt in einer Transaktion (`_txlock=immediate`) nur Schlüssel an, die noch gar keinen Posten haben. Weicht das Ergebnis von `expect` ab, kommt `409 preview_changed` und es wird nichts angelegt.
  - **Pseudonym-Sperre** (Abschnitt 9b) bei Vorschau und Lauf: Bekannt sind die Pseudonyme aus `charges` ohne Sperre. Fehlen davon in Zugehörigkeiten und Register zusammen mehr als 20 % und mindestens 5, kommt `409 pseudonyms_unresolved`. Ist der Kern nicht erreichbar, kommt `503 core_unavailable`.
  - `GET /api/charges?member=&period=&fee_type_id=` und `GET /api/charges/{id}` (mit Zahlungen)
  - `POST /api/charges/{id}/cancel` legt das Storno an (gleiche `revision`, Betrag negativ).
    - `409 already_cancelled`, wenn der Posten schon storniert ist; `409 is_cancellation`, wenn er selbst ein Storno ist.
  - `POST /api/charges/{id}/correct {amount_cents, due_on?}` legt in einer Transaktion Storno und Neuposten mit `revision+1` an, nur auf der höchsten nicht stornierten Revision (sonst `409 not_latest`).
  - `POST /api/payments {charge_id, amount_cents>0, paid_on, method TRANSFER|CASH|OTHER, note≤200}`. Das Ziel ist ein Posten, der kein Storno ist.
  - `POST /api/offsets {from_charge_id, to_charge_id, amount_cents}` legt das `OFFSET`-Paar −x/+x an. Beide Posten gehören zum selben Mitglied. Am Ursprung muss Guthaben ≥ x sein, am Ziel offen ≥ x, sonst `409 insufficient`.
  - `POST /api/refunds {charge_id, amount_cents, paid_on}` legt eine negative `REFUND`-Zahlung an; Guthaben ≥ Betrag ist nötig.
  - `GET /api/open-items?state=open|credit|all&department=&period=&fee_type_id=&member=` liefert je Schlüssel Soll, Ist, Saldo, `due_on` und den aktuellen Posten.
  - Beträge rechnet der Server als `int64` mit Überlaufprüfung.
- **Gesperrte Mitglieder** (`member_holds`): Sollstellung überspringt sie, Korrektur ergibt `409 member_held`. Storno, Zahlung, Verrechnung und Erstattung bleiben erlaubt, damit die Kasse abgewickelt werden kann.
- **Doku:** `docs/datenschutz/beitraege.md` und `/vos/records` bekommen die Einträge `charges`, `payments` und `member_holds`. Die Frist ist als Regel in Worten formuliert, mit Beispiel und mit „Prüfpunkt R6“. Im README stehen die neuen Routen.

## Nicht im Umfang
Mandate, `key_check`, `409 key_changed` (B2a). Einzugsläufe, `charge_in_collection`, `DEBIT`/`RETURN` (B3). Oberfläche (B4a/B4b), CSV/Druck, Abrechnung je Abteilung (B6). Kern-Änderungen, auch nicht für „Daten bleiben nach Entfernen des Moduls“.

## Akzeptanzkriterien
1. `./scripts/check` ist grün: Manifest 2026.11.2 mit `core.memberships.read`, `TestImports` unverändert. Store-Test: Migration 0002 auf B1a-Datenbank und leerer Datenbank, zweiter Start ohne Änderung, alle neuen Tabellen `STRICT`.
2. Trigger-Test:
   - `UPDATE` jeder Spalte von `charges`/`payments` bricht ab, außer `created_by_sub → NULL`.
   - `DELETE` vor `retain_until` bricht ab, danach geht es.
   - `PurgeCharges` löscht einen Schlüssel erst, wenn alle Zeilen abgelaufen sind (Test: Posten 2027 mit Storno 2030) und mit eingestellter Uhr.
3. Tabellentest `RetainUntil`: zum Beispiel erstellt 2026-12-30 mit Fälligkeit 2027-01-15 → `2035-12-31`, Zahlung 2031-01-02 → `2039-12-31`. Grep-Test: `retain_until` wird nur über diese Funktion gesetzt. `TestRecordsDocumented` deckt die neuen Einträge ab.
4. Tabellentest der Berechnung:
   - FULL/MONTHS/NEXT mit Eintritt im Zeitraum; Austritt im Zeitraum zählt voll
   - PERCENT/FIXED (auch unter 0 → 0)
   - Satzwechsel mitten im Jahr: es gilt der Satz zum Beginn
   - alle vier Zeitraumformen; Jahressatz bei angefragtem Quartal ergibt 0 Posten
   - Rundung
5. Sollstellung über die API:
   - Ein zweiter Lauf legt 0 an.
   - Ein stornierter Schlüssel entsteht nicht neu.
   - Ein Satzwechsel ändert bestehende Posten nicht.
   - Ein abweichendes `expect` ergibt `409 preview_changed` ohne Zeilen.
   - Zwei parallele Läufe ergeben keine doppelten Schlüssel.
   - Die Hinweise der Vorschau sind mit Anzahlen geprüft.
6. Pseudonym-Sperre (Tabelle):
   - 4 von 10 unauflösbar → erlaubt
   - 5 von 20 → `409`
   - 5 von 30 → erlaubt
   - gesperrte Mitglieder zählen nicht
   - Kern 5xx → `503`, nichts geschrieben
7. Storno und Korrektur:
   - Storno ergibt eine Zeile mit negativem Betrag und gleicher Revision.
   - Ein zweites Storno ergibt `409 already_cancelled`, ein Storno eines Stornos `409 is_cancellation`.
   - Korrektur ergibt Storno und `revision+1` atomar.
   - Korrektur auf eine alte Revision ergibt `409 not_latest`.
   - `created_by_sub` ist das Subject der Sitzung.
8. Offen/Guthaben je Schlüssel:
   - Zahlungen auf älteren Revisionen zählen mit.
   - Storno nach Zahlung ergibt Guthaben.
   - Verrechnung und Erstattung mit `409 insufficient` an beiden Grenzen; Verrechnung über verschiedene Mitglieder ergibt `409`.
   - `GET /api/open-items` filtert nach jedem Parameter.
9. Rollen-Tabellentest über alle neuen Routen: 401 ohne Sitzung, 403 ohne Recht bzw. mit nur `.lesen` beim Schreiben, 403 bei fremder Origin, 413 über 64 KiB. Ungültige Eingaben ergeben `400 invalid`: Betrag, Datum, `method` `DEBIT`, Notiz > 200.
10. `/vos/erase` mit `subject_kind=member` und Posten:
    - Der Mitgliedsteil aus B1a wird gelöscht.
    - Posten und Zahlungen bleiben und `member_holds` wird angelegt.
    - `retained` = `["charges","member_holds","payments"]` (sortiert); ohne Posten ist es leer.
    - Danach überspringt die Sollstellung das Mitglied, und Korrektur ergibt `409 member_held`.
    - `conformtest.Run` ist grün mit `Retained`/`RetainedData`.
11. Export:
    - `member`: eigene Posten und Zahlungen ohne `created_by_sub`.
    - `account`: Posten und Zahlungen mit eigenem `created_by_sub`, ohne Pseudonyme.
    - `erase` mit `account` setzt dort `created_by_sub = NULL` (über die Trigger-Ausnahme), `retained` bleibt leer.
12. Ein Log-Test über Lauf, Storno, Zahlung, Export, Löschung und Fristlauf: keine Pseudonyme, Subjects, Beträge oder Zeiträume. `docs/datenschutz/beitraege.md` enthält den Abschnitt „Prüfpunkt R6“ mit den Fragen unten.

## Sicherheit & Datenschutz
- **Rechte** nur aus dem ID-Token. Kein `guest_rights`. Nur Kern-API über `sdk/`, kein `core/internal`.
- **Personenbezug:**
  - Posten und Zahlungen hängen nur am Pseudonym. Rechtsgrundlage lit. c, § 147 AO.
  - **Erase innerhalb der Frist ist eine Sperre, keine Löschung** (Art. 17 Abs. 3 lit. b, Art. 18). Gesperrte Posten dienen nur noch der Aufbewahrung und der Abwicklung der Kasse.
  - Die Pseudonyme aus den Zugehörigkeiten bleiben nur während des Laufs im Arbeitsspeicher; ein Record-Eintrag `memberships_read` mit `memory` beschreibt das.
- **Integrität:** Die Unveränderlichkeit sichern Trigger in der Datenbank, nicht nur die API. Jede Korrektur ist ein neuer Beleg.
- **Logs:** nur Routenmuster, Status, Anzahlen und Fehlercodes.

## Prüfpunkt R6 (Maintainer vor Merge, nicht blockierend für den Bau)
1. Sind Sollposten und Zahlungen eines Vereinsnebenbuchs Buchungsbelege nach § 147 Abs. 1 Nr. 4 AO mit 8 Jahren (BEG IV) oder 10 Jahre (Nr. 1, Bücher)?
2. Ist der Fristbeginn richtig gewählt: spätestes Jahr aus Erstellung und Fälligkeit bzw. Zahlung?
3. Ist es vertretbar, einen Schlüssel erst nach Ablauf aller Zeilen zu löschen (Folge: länger aufbewahrt)?
4. Darf `created_by_sub` (wer gebucht hat) bei Kontolöschung entfallen, oder gehört es zum Beleg?
5. Wie weit reicht die Sperre (Zahlungen und Erstattung nach Erase erlaubt)?
6. Daten bleiben nach Entfernen des Moduls bis Fristende: Das sichert heute nur ein behaltenes Volume. Ob der Kern das erzwingen muss, ist ein Kern-Job.

## Vorbild
- **OpenJVerein:** Sollbuchungen, Istbuchungen und Zuordnung von Zahlungen zu Sollbuchungen.
- **Technisch:** Imkerei 3e-i (`0018_sales.sql`: Trigger, `retain_until`, `PurgeSales`, `retained` in `vos.go`).

## Später
- Verrechnung über Mitglieder hinweg (Familie, gleicher Zahler).
- Hinweis „Zahler fehlt“ nach Löschung des Zahlers: ab B2a über `mandate_id`.
- Wettlauf Schreiben/Erase aus Security-Review B1a (Erase-Generation).
- Ein Hinweis, falls `proof_missing_or_old` eine Einstellung braucht.
