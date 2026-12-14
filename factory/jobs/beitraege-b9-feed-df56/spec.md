# Beiträge B9-i: Feed für die Vereinskasse (provides.ledger)

## Ziel
Die Kassenwartin tippt heute jede Sammellastschrift, jede Rücklastschrift und jede Beitragsüberweisung ein zweites Mal ins Kassenbuch. Nach B9-i bietet `beitraege` der Kasse (`finanzen`, Eingangskorb F8) diese Geldbewegungen über `vos-ledger.v1` als Buchungsvorschläge an, und zwar so, wie sie auf dem Kontoauszug stehen: ein Einzugslauf als eine Einnahme. Namen, Pseudonyme, IBAN, Mandatsreferenzen, Abteilungen und Rückgabegründe bleiben im Modul.

## Umfang
- **Migration `0009_ledger.sql`** nach Muster S7-i (`factory/spenden-s7-feed-a5da`): `ledger_state` (eine Zeile, `epoch` aus `crypto/rand`) und `ledger_feed` (`seq INTEGER PRIMARY KEY AUTOINCREMENT`, `id` UUID, `rev` 1–1000, `kind GLOB 'fees.*'`, `date`, `direction`, `amount_cents`, `account_hint`, `area_hint`, `category_hint`, `text` ≤ 140, `count`, `msg_id`, `pmt_inf_id`, `end_to_end_id`, `reverses`, `UNIQUE(id, rev)`; dazu die internen Spalten `src` (Lauf-ID, Einzugsposten-ID oder Zahlweg) und `retain_until`, die nie ausgeliefert werden). Trigger: kein `UPDATE`, `DELETE` erst nach `retain_until`. Version **2026.11.22**.
- **Arten** an einer Stelle (`store.LedgerKinds`), alle `personal: true`, Hinweise `area_hint` IDEELL:

| `kind` | Name de / en | Eintrag | Richtung, Konto, Kategorie | `bank_ref` |
|---|---|---|---|---|
| `fees.collection` | Beitragseinzug (Sammellastschrift) / Fee collection (batch direct debit) | je Lauf beim Wechsel nach `BOOKED`: `date` = Ausführungsdatum, Betrag `total_cents`, `count` = Lastschriften | IN, BANK, `membership_fees` | `msg_id`, `pmt_inf_id` |
| `fees.return` | Rücklastschrift / Returned direct debit | je zurückgebuchtem Einzugsposten, `date` = `returned_on` | OUT, BANK, keine | `end_to_end_id` |
| `fees.return-fee` | Bankgebühr für Rücklastschrift / Bank fee for returned debit | je Rücklastschrift mit eingetragener Gebühr, Betrag der ursprünglichen Gebühr | OUT, BANK, `bank_fees` | `end_to_end_id` |
| `fees.payment` | Beitragszahlungen (Überweisung, bar) / Fee payments (transfer, cash) | Tagessumme je (`paid_on`, Zahlweg) der Zahlungen `TRANSFER`, `CASH`, `OTHER` auf Beitragsposten | IN, CASH bei `CASH` sonst BANK, `membership_fees` | – |
| `fees.fee-recovery` | Ersatz von Rücklastschriftgebühren / Recovered return fees | wie `fees.payment`, aber Zahlungen auf Gebührenposten (`rf:`) | IN, wie oben, keine | – |
| `fees.refund` | Erstattung von Beiträgen / Fee refunds | Tagessumme je `paid_on` der Zahlungen `REFUND` | OUT, BANK, keine | – |

- **Nie im Feed:** `OFFSET` (kein Geldfluss), einzelne `DEBIT`/`RETURN`-Zahlungen (stecken in Lauf bzw. Rücklastschrift), Läufe `CREATED`/`SUBMITTED`/`DISCARDED`/`REJECTED`, Abteilung, Beitragsart, Zeitraum, Grundcode.
- **Fortschreiben in derselben Transaktion** wie das fachliche Ereignis: `book` (in `SetCollectionState`), `ReturnItem`, `CreatePayment`, `Refund`. Lauf, Rücklastschrift und Gebühr sind feste Einzelbuchungen (nur `rev` 1). Tagessummen: je betroffenem Schlüssel Summe und Anzahl neu aus `payments`; bei Abweichung neue `rev` derselben `id`, höchstens eine je Schlüssel und Transaktion; nach `rev` 1000 ein `reverses`-Eintrag der alten `id` und eine neue `id` mit `rev` 1 (wie S7). Zahlungen sind unveränderlich und positiv, Tagessummen fallen deshalb nie auf 0; die Logik für `reverses` bei Summe 0 bleibt trotzdem drin (wie S7). Verglichen werden nur Summe und Anzahl, nie der Text.
- **Gebühr:** Storno oder Korrektur des Gebührenpostens (`CancelCharge`, `CorrectCharge`) ändert nur, was das Mitglied schuldet, nicht die Bankbelastung. Der Feed bleibt deshalb unverändert.
- **Texte** fest in Go, deutsch, ohne Grundcode: „Beitragseinzug vom 15.03.2027, 182 Lastschriften“ / „…, 1 Lastschrift“, „Rücklastschrift aus Beitragseinzug vom 15.03.2027“, „Bankgebühr für Rücklastschrift aus Beitragseinzug vom 15.03.2027“, „Mitgliedsbeiträge, Überweisung, 3 Zahlungen“ (bar, sonstiger Zahlweg), „Ersatz Rücklastschriftgebühren, bar, 1 Zahlung“, „Erstattung Mitgliedsbeiträge, 2 Erstattungen“, Storno mit „Storno: “.
- **Ersteinrichtung** beim ersten Start nach 0009 in einer Transaktion (`ensureLedger` in `Open`): `epoch` und `rev` 1 für alle vorhandenen Läufe `BOOKED`, Rücklastschriften, Gebühren und Tagessummen, sortiert nach Tag; Schlüssel mit abgelaufener Frist entfallen. Bei einem Fehler scheitert `Open`, der nächste Start versucht es neu.
- **Endpunkte** `GET /vos/ledger` und `GET /vos/ledger/ids` in `internal/api/ledger.go` hinter `s.Calls.Wrap` nach `sdk/pflicht-endpunkte.md` (Grenzen 200/2000, strenge Parameter, `405` mit `Allow: GET`, `epoch`/`head`/Seite aus einer Anweisung). Bei unbestätigter Wiederherstellung (`checkRestore`) `503 {"error":"unavailable"}`; `AckRestore` setzt in seiner Transaktion eine neue `epoch`.
- **Frist:** 31.12. des Jahres von `date` + `RetainYears` (8). `PurgeLedger` im täglichen Lauf (`cmd/beitraege/main.go`, Log nur Anzahl) schreibt keine Revision. `updateLedger` überspringt abgelaufene Schlüssel.
- **Doku:** `/vos/records` Eintrag `ledger_feed`, `docs/datenschutz/beitraege.md`, README (Mindest-Kernversion mit K-F3, Anschluss in der Kasse), Hilfe de/en: neuer Abschnitt „Vereinskasse“ `{#vereinskasse}` in `docs/hilfe/{de,en}/beitraege-abrechnung.md` (dort ist Platz).

## Nicht im Umfang
Rollenvorschläge, `provides.group`, Menü (B9-ii); Oberfläche; `line_key` je Bankzeile (B8); Änderungen an Kern, `sdk/`, `finanzen`; ein Storno für falsch erfasste Zahlungen.

## Akzeptanzkriterien
1. `vos module validate` ist grün. `TestManifestLedger`: `provides.ledger.kinds` in `module.json` sind genau die sechs Arten aus `store.LedgerKinds` mit denselben Namen (de/en) und `personal: true`.
2. Migration 0009 läuft auf einer Datenbank mit Stand 0008 und Testdaten. `UPDATE` auf `ledger_feed` scheitert, ebenso `DELETE` vor `retain_until`.
3. `conformtest.Ledger` mit `Raw`, `Issuer`, `Kid` besteht. Die Testdaten umfassen zwei Jahre, einen Lauf, eine Rücklastschrift mit Gebühr, eine Tagessumme mit Revision, eine Erstattung und einen Gebührenersatz.
4. Der Wechsel `SUBMITTED → BOOKED` schreibt genau einen Eintrag `fees.collection`. Betrag = `total_cents` = Summe der `DEBIT`-Zahlungen des Laufs, `count` = `collections.count`, `msg_id` = `pmt_inf_id` = `MsgId` der Datei. Alle anderen Zustandswechsel schreiben nichts. Scheitert die Buchung, gibt es keinen Eintrag.
5. `ReturnItem` schreibt einen Eintrag `fees.return` (Betrag des Einzugspostens, dessen `end_to_end_id`, `date` = `returned_on`) und mit Gebühr einen Eintrag `fees.return-fee`. Ein späteres Storno oder eine Korrektur des Gebührenpostens ändert `head` nicht.
6. Tabellentest für Tagessummen: `TRANSFER`, `CASH`, `OTHER`, Zahlung auf Gebührenposten, `REFUND`, `OFFSET`, zwei Zahlungen am selben Tag. Ergebnis: richtige Art, richtiges `account_hint`, `rev` 1/2, Betrag und `count` stimmen. `OFFSET` erscheint nie. `rev` 1000 führt zu `reverses` und einer neuen `id`.
7. Eigenschaftstest über zufällige Folgen aus Lauf buchen, Rücklastschrift, Zahlung, Erstattung und Verrechnung: Der jüngste Eintrag je Schlüssel entspricht den unabhängig aus `payments`/`collections` berechneten Summen. Ein Neuaufbau ergibt dasselbe wie die laufende Fortschreibung.
8. Kein Antwortfeld enthält Pseudonym, Posten-, Zahlungs-, Lauf-, Einzugsposten- oder Mandats-ID, Mandatsreferenz, Kontoinhaber, `iban_last4`, Beitragsart-, Abteilungs-ID, Grundcode oder Notiz. Der Test sucht die Testwerte im Body. `end_to_end_id` und `msg_id` erscheinen nur in `bank_ref`.
9. Ersteinrichtung mit Bestand (Läufe in allen Zuständen, Rücklastschriften, Zahlungen) ergibt dieselben Einträge wie die Fortschreibung. Ein zweiter Start ändert weder `epoch` noch `head`. Ein abgebrochener erster Start hinterlässt nichts.
10. Bei unbestätigter Wiederherstellung antworten beide Endpunkte mit `503 unavailable`. Nach `AckRestore` gibt es eine neue `epoch`, die Einträge bleiben unverändert.
11. Der tägliche Lauf löscht Einträge erst nach Fristende und schreibt dabei keine Revision. `PurgeCharges`, `PurgeCollections` und `/vos/erase` lassen `head` unverändert.
12. `/vos/records` enthält `ledger_feed` und besteht `vos-records.v2`. Ein Test prüft, dass `/vos/records` (de/en), `docs/datenschutz/beitraege.md`, README und Hilfe (de/en) die Aussage zu den Revisionen enthalten (siehe unten). `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Lesen kann den Feed nur ein Modul mit `core.ledger.read`, über den Kern mit Aufruf-Token. `beitraege` braucht keine neue Berechtigung. Es gibt keine Verbindung zu `finanzen`. Logs enthalten keine Beträge, Texte oder Kennungen.
- **Ehrlich in allen Texten (Lehre aus S7, Security-Befund 1):** Keine Namen, IBAN, Mandatsreferenzen, Abteilungen, Rückgabegründe. Trotzdem sind alle Einträge pseudonyme personenbezogene Daten, aus folgenden Gründen: (1) Rücklastschrift und Gebühr sind Einzelposten mit `end_to_end_id`. Mit dem Kontoauszug, den die Kasse ohnehin hat, ist die Person bestimmbar, und man sieht, dass ihr Beitrag zurückging. (2) Jede Zahlung, die einzeln erfasst wird, erzeugt eine neue Revision der Tagessumme. Aus aufeinanderfolgenden Revisionen lassen sich Betrag und Reihenfolge jeder einzelnen Zahlung ablesen. Beispiel: 60 €, dann 180 € heißt, die zweite Zahlung war 120 €. Weil Beiträge oft gleich hoch sind, verrät schon die Anzahl den Betrag. (3) Ein Lauf mit wenigen Lastschriften, etwa ein Wiedereinzug, zeigt Einzelbeträge. Nichts wird unterdrückt, weil die Kasse vollständige Beträge für den Abgleich braucht (E3 Konzept Finanzen).
- Abteilung, Beitragsart und Zeitraum gehen bewusst nicht mit. Die Kasse bucht Mitgliedsbeiträge als eine Kategorie, und der Abgleich braucht den Betrag des Kontoauszugs. Die Aufteilung je Abteilung bleibt in der Abrechnung B6. Kleine Abteilungen würden sonst einzelne Rücklastschriften und Zahlungen verraten.
- Für `/vos/export` und `/vos/erase` gilt: Kein Eintrag nennt eine Person. Zuordnen lässt er sich nur mit den Posten im Modul bzw. dem Kontoauszug. Die Einträge bleiben bis Fristende (§ 63 Abs. 3, § 147 AO).

## Vorbild
S7-i (Spenden-Feed): Fortschreiben in derselben Transaktion, Revisionen, `reverses`, `epoch` nach Wiederherstellung, idempotente Ersteinrichtung, Arten an einer Stelle, Test gegen `module.json`, Texte „…, 3 Zahlungen“. Außerdem OpenJVerein/Hibiscus: Die Sammellastschrift ist dort ein Bankumsatz, die Aufteilung auf Mitglieder bleibt im Beitragsteil.

## Festlegungen (nach Empfehlung)
- Alle sechs Arten sind `personal: true`, auch `fees.collection`: Wiedereinzugsläufe haben oft nur eine Lastschrift (wie S7).
- Bankgebühren nur, soweit sie in Beiträge eingetragen sind. Bei `MD01` oder nicht weiterberechneten Gebühren bucht die Kasse vom Kontoauszug. Das sagt die Hilfe so.
- `OTHER` und `REFUND` gehen als BANK hinaus. Die Rücklastschrift trägt nur `end_to_end_id`, nicht `msg_id`; den Lauf nennt der Text über sein Datum.
- Datum der Tagessummen ist `paid_on`, auch wenn es in der Zukunft liegt; Stichtag und Bestätigung liegen bei der Kasse.
- Die Feed-Texte sind nur deutsch (wie S7). Die Kasse zeigt die Art zweisprachig über `provides.ledger.name`.

## Entscheidungen für den Maintainer
1. **Körnung des Beitragseinzugs** (verlässt das Modul): (a) eine Einnahme je Lauf mit dem Sammelbetrag und `msg_id`, wie auf dem Kontoauszug (pain.008 hat einen `PmtInf` je Lauf), ohne Abteilung; (b) Tagessumme über alle Läufe; (c) je Lauf und Abteilung. Empfehlung **(a)**, wie Konzept Finanzen 3.3. (b) passt nicht, wenn zwei Läufe am selben Tag gebucht werden. Bei (c) wird aus einer Bankzeile ein Vorschlag je Abteilung: Der Abgleich bricht, Rückschlüsse in kleinen Abteilungen werden möglich, und `vos-ledger.v1` hat keine Positionen. Der Bau kann mit (a) beginnen.
2. **Rücklastschriften:** (a) je Einzugsposten mit `end_to_end_id`; (b) je Lauf und Rückgabetag zusammengefasst. (b) ist die Lesart von Konzept 3.3 „wenn die Bank sie gesammelt belastet“, das Modul weiß das aber nicht. Empfehlung **(a)**: Die meisten Banken buchen Rücklastschriften einzeln mit EndToEndId. Weil die Kassenwartin sie einzeln erfasst, würden bei (b) die Revisionen jeden Einzelbetrag ohnehin zeigen; (b) brächte also keinen Datenschutzgewinn, aber einen schlechteren Abgleich. Der Bau kann mit (a) beginnen. Ein Wechsel vor dem ersten Release betrifft nur Gruppierung und Text. Nach der Auslieferung bräuchte er `reverses` für alle bisherigen Einträge.

## Später
- **B9-ii (Backlog-Zeile):** „Beiträge B9-ii: Rollenvorschläge `kassenpruefer` und `vorstand` (je `beitraege.lesen`), `provides.group` „finanzen“ mit den Seiten Beiträge, Einzug und Abrechnung, `<vos-nav group="finanzen">` auf allen Seiten, Browserprüfung. Muss im selben Release wie B9-i ausgeliefert werden, damit eine Zustimmung reicht – nach B9-i, K-F1 (≤ 8 AK)“
- Storno einer falsch erfassten Zahlung in `beitraege`. Heute geht das nur über eine Erstattung, und die erscheint in der Kasse als Ausgabe.
- `line_key` je Bankzeile mit B8. Feed-Texte je Sprache.
