# Spenden S7-i: Feed für die Vereinskasse (provides.ledger)

## Ziel
Der Kassenwart tippt Geldspenden heute ein zweites Mal ins Kassenbuch. Nach S7-i bietet `spenden` der Kasse (`finanzen`, Eingangskorb F8) über den Kern-Vertrag `vos-ledger.v1` Tagessummen der Geldspenden je Zahlart und „zweckgebunden ja/nein“ als Buchungsvorschläge an. Spender, Einzelspenden und Pseudonyme verlassen das Modul dabei nicht.

## Umfang
- **Migration `0009_ledger.sql`:** `ledger_state` (eine Zeile, `epoch` mit 16–64 Zeichen `[A-Za-z0-9_-]`, zufällig aus `crypto/rand`) und `ledger_feed` (`seq INTEGER PRIMARY KEY AUTOINCREMENT`, `id` UUID, `rev` 1–1000, `kind`, `date`, `direction`, `amount_cents` > 0, `account_hint`, `text`, `count` ≥ 1, `reverses`; dazu interne Schlüsselspalten `method`, `earmarked`, die nie ausgeliefert werden; `UNIQUE(id, rev)`). Trigger: kein `UPDATE`, `DELETE` nur für Zeilen, deren Frist abgelaufen ist (wie `donations_retained`).
- **Arten (`provides.ledger.kinds`, alle `personal: true`):** `donations.free` „Geldspenden (frei)“/„Donations (unrestricted)“, `donations.earmarked` „Geldspenden (zweckgebunden)“/„Donations (earmarked)“, `donations.refund.free` und `donations.refund.earmarked` „Rückzahlung Geldspenden (frei/zweckgebunden)“/„Donation refunds (unrestricted/earmarked)“.
- **Schlüssel eines Eintrags:** (Tag, Art, Zahlart). Geldspenden `kind = MONEY`: Tag = `received_on`, zweckgebunden = `earmark IS NOT NULL` (der Zwecktext geht nicht hinaus). `account_hint`: `CASH` für `CASH`, sonst `BANK` (`TRANSFER`, `DEBIT`, `BANK_DEPOSIT`, `OTHER`). `direction` `IN`, `area_hint` `IDEELL`, `category_hint` `donations`; Rückzahlungen `OUT`, `IDEELL`, ohne `category_hint`. Kein `bank_ref`, kein `doc_ref`.
- **Fortschreiben in derselben Transaktion** wie das fachliche Ereignis (`addDonationsTx` mit Erfassung und CSV-Import, `CancelDonation`): je betroffenem Schlüssel Summe und Zahl aus `donations` neu berechnen; weicht sie vom letzten Eintrag ab, entsteht eine neue `rev` derselben `id`. Fällt die Summe auf 0, entsteht ein Eintrag mit neuer `id`, `reverses` = alte `id`, Betrag und Zahl des letzten Eintrags, Richtung umgekehrt. Kommt danach wieder etwas hinzu, beginnt eine neue `id` mit `rev` 1; ebenso nach `rev` 1000. Je Transaktion höchstens eine neue Revision je Schlüssel (ein Import mit 500 Zeilen schreibt nicht 500 Revisionen).
- **Storno:** `ENTRY_ERROR` und `OTHER` korrigieren die ursprüngliche Tagessumme (Revision bzw. `reverses`). `RETURNED` lässt sie stehen und zählt in die Rückzahlungssumme am Tag der Storno-Erfassung (`created_at`, Europe/Berlin), weil das Geld wirklich geflossen ist und der Kontoauszug beides zeigt.
- **Texte aus festen Vorlagen in Go** (deutsch, ≤ 140 Zeichen), etwa „Geldspenden, Überweisung, zweckgebunden (3)“ bzw. „Rückzahlung Geldspenden, Lastschrift (1)“.
- **Ersteinrichtung:** Beim ersten Start nach 0009 legt das Modul in einer Transaktion `epoch` an und schreibt für alle vorhandenen Geldspenden je Schlüssel einen Eintrag `rev` 1 (Tage mit Summe 0 entfallen), sortiert nach Tag. Den Stichtag setzt die Kasse.
- **Endpunkte** in `internal/api/vos.go` hinter `vosauth.CallGuard`: `GET /vos/ledger?after=&limit=` und `GET /vos/ledger/ids?year=&after=&limit=` genau nach `sdk/pflicht-endpunkte.md` (Grenzen 200/2000, `405` mit `Allow: GET`, `400 invalid`, `head` = höchste vorhandene `seq`, 0 bei leerem Feed). Solange eine Wiederherstellung unbestätigt ist (`restoreLocked`), antworten beide mit `503 {"error":"unavailable"}`. `AckRestore` setzt in seiner Transaktion eine neue `epoch`.
- **Frist:** Feed-Einträge bis 31.12. des Jahres von `date` + `retention.DonationYears` (8). Der tägliche Lauf löscht abgelaufene Einträge, ohne neue Revisionen zu schreiben. Das Löschen von Spenden (`PurgeDonations`) und `/vos/erase` ändern den Feed nicht.
- **`/vos/records`:** neuer Eintrag `ledger_feed` (Tagessummen; bei einer einzigen Spende am Tag pseudonym; Empfänger: Vereinskasse `finanzen` über den Kern, Konten mit `finanzen`-Rechten; Frist wie oben). Export und Löschung je Person enthalten den Feed nicht, weil er keinen Personenbezug speichert.
- **Manifest:** `provides.ledger`, Version `2026.12.x` (beim Bau). README und Hilfe nennen die Mindest-Kernversion (erstes Release mit K-F3) und wie die Kasse die Quelle anschließt.

## Nicht im Umfang
Sach- und Aufwandsspenden (kein Geldfluss, R9 Finanzen); Rollenvorschlag `kassenpruefer`, `provides.group`, `<vos-nav group>` (S7-ii); Oberfläche; Bankreferenzen (`line_key`); Änderungen an Kern, `sdk/`, `finanzen`.

## Akzeptanzkriterien
1. `vos module validate modules/spenden/module.json` ist grün; `provides.ledger` hat genau die vier Arten oben, alle mit `personal: true`.
2. Migration 0009 läuft auf einer Datenbank mit Stand 0008 samt Testdaten. Ein `UPDATE` auf `ledger_feed` scheitert am Trigger, ebenso ein `DELETE` einer Zeile, deren Frist noch läuft.
3. `conformtest.Ledger` mit `Raw`, `Issuer`, `Kid` besteht in `api`-Tests (Testdaten: mindestens zwei Jahre, eine Revision, ein `reverses`, eine Rückzahlung).
4. Tabellentest: Erfassung, zweite Spende am selben Tag, Storno `ENTRY_ERROR`, Storno der letzten Spende eines Schlüssels, neue Spende danach. Ergebnis: jeweils `rev` 1, `rev` 2, `rev` 3, ein `reverses`-Eintrag mit umgekehrter Richtung, neue `id` mit `rev` 1, Betrag und `count` stimmen.
5. Ein Storno `RETURNED` ändert die Tagessumme nicht und erzeugt bzw. revidiert einen Eintrag `donations.refund.*` am Tag der Storno-Erfassung (Europe/Berlin).
6. Ein CSV-Import mit mehreren Spenden je Schlüssel schreibt je Schlüssel genau eine neue Revision. Scheitert der Import, entsteht kein Feed-Eintrag (gleiche Transaktion).
7. Eigenschaftstest über zufällige Folgen von Erfassen, Importieren und Stornieren: Für jeden Schlüssel ist der jüngste nicht stornierte Eintrag gleich `SUM`/`COUNT` der zugehörigen Spenden. Sach- und Aufwandsspenden erscheinen nie.
8. Kein Feld der Antworten enthält Spender-ID, Pseudonym, Namen, Zwecktext, Spenden-ID oder Zahlart-Schlüssel außer im festen Text. Der Test prüft die Antwort gegen die Testdaten (Suche nach diesen Werten im Body).
9. Ersteinrichtung: Ein Modul mit vorhandenen Spenden (inklusive Stornos aller drei Gründe) liefert nach dem ersten Start dieselben Summen wie die laufende Fortschreibung. Ein zweiter Start ändert nichts (gleiche `epoch`, gleicher `head`).
10. Unbestätigte Wiederherstellung: beide Endpunkte `503 unavailable`. Nach `AckRestore` neue `epoch`, Einträge unverändert.
11. Der tägliche Lauf löscht Feed-Einträge erst nach Ablauf der Frist und schreibt dabei keine Revision. `PurgeDonations` und `/vos/erase` lassen `head` und Einträge unverändert.
12. `/vos/records` enthält `ledger_feed` und besteht `vos-records.v2`; `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Der Feed enthält nur Tag, Art, Zahlart (als `account_hint` und fester Text), Summe und Anzahl, aber keine direkten Identifikatoren. Lesen kann ihn nur ein Modul mit `core.ledger.read` über den Kern (Aufruf-Token). `spenden` braucht keine neue Berechtigung.
- **Kleine Tagesmengen** (`count` = 1) werden geliefert und nicht unterdrückt oder verschoben. Begründung: Das Kassenbuch braucht die echte Tagessumme für den Abgleich mit Kontoauszug und Kassenzählung (Vollständigkeit, zeitgerechte Erfassung). Wer die Kasse führt, sieht die Einzelüberweisung samt Namen ohnehin auf dem Kontoauszug. Deshalb sind alle Arten `personal: true`, und `ledger_feed` steht im Verzeichnis. Das entspricht E3 und Tabelle 3.3 im freigegebenen Konzept Finanzen.
- Nichts davon in Logs, auch keine Beträge. Die Modulgrenze bleibt gewahrt: keine Verbindung zu `finanzen`, nur Antworten auf Aufrufe des Kerns.

## Bedienung
Keine Oberfläche in S7-i. Den Anschluss der Quelle bedient die Kasse (F8).

## Vorbild
Innerhalb des Projekts: Vertrag und Beispiel `sdk/testdata/vos-ledger/valid/feed.json` (Revision mit derselben `id`). OpenJVerein bucht Spenden als Buchungsart in einem Kassenbuch. Wir übernehmen, dass das Kassenbuch führt und das Nebenbuch nur zuliefert, ohne Personenbezug in der Buchung.

## Festlegungen (nach Empfehlung)
- Schnitt S7-i/S7-ii: S7-ii (`kassenpruefer` mit `spenden.lesen`, `provides.group` mit Seite „Spenden“, `<vos-nav group="finanzen">` auf allen Seiten, Browserprüfung) muss im selben Release ausgeliefert werden. Dann gibt es für Vereine nur eine Zustimmung beim Update.
- Zahlart `OTHER` wird als `BANK` vorgeschlagen; der Mensch bestätigt im Eingangskorb.
- Rückzahlung (`RETURNED`) als eigener `OUT`-Eintrag am Tag der Storno-Erfassung statt Korrektur der Ursprungssumme.
- Feedtexte nur deutsch, wie im Vertragsbeispiel. Die Kasse zeigt die Art ohnehin zweisprachig über `provides.ledger.name`.
- Frist 8 Jahre wie Spenden ohne Bestätigung. Die Kasse hält ihre eigene Kopie 10 Jahre.
- `503` während unbestätigter Wiederherstellung, damit die Kasse nie zurückgedrehte `seq` unter der alten `epoch` liest.

## Entscheidungen für den Maintainer
- **R9 aus dem Konzept Finanzen** (Abschnitt 8: „Unbare Vorgänge – Sach- und Aufwandsspenden sind keine Zahlungen; Darstellung im Kassenbericht/EÜR“) ist **nicht freigegeben**. Der R9 aus dem Konzept Spenden (vereinfachter Nachweis, freigegeben 2026-11-24) ist ein anderer Punkt. Optionen: (a) Sach- und Aufwandsspenden bleiben außerhalb des Feeds; (b) sie kommen als eigene Arten (Einnahme und gleich hohe Ausgabe) hinzu. Empfehlung: (a). Der Bau kann damit beginnen; vor dem Merge prüft ein Mensch R9 (und klärt, ob die Kasse für Aufwandsspenden einen Hinweis braucht).

## Nicht in diesem Job
- Backlog (vorhanden, Kleinkram K-F3): `provides.ledger` und `personal` im Zustimmungsdialog anzeigen. Das sollte vor dem Release mit S7 erledigt sein, sonst sieht die Verwaltung beim Update nicht, dass Tagessummen an die Kasse gehen.

## Später
S7-ii (siehe Festlegungen); Rückzahlungsdatum aus dem Kontoauszug statt Erfassungstag (mit B8/F7); Sach-/Aufwandsspenden je nach R9.
