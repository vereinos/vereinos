# Verfahrensdokumentation Vereinskasse (Modul `finanzen`)

Grundfassung nach den GoBD (BMF-Schreiben vom 28.11.2019, Rz. 151 ff.; Änderungen 2024/2025) für das Kassenbuch eines gemeinnützigen Vereins in VereinOS. Stand: **F1b-i** (Buchen über die API, Storno, Hash-Kette; noch ohne Oberfläche). Jeder weitere Job des Moduls ergänzt diese Datei und trägt sich im [Änderungsverzeichnis](#änderungsverzeichnis) ein.

Der Verein passt die mit **[Verein]** markierten Stellen an seine Satzung und seine Abläufe an. Stellen mit **[Annahme]** sind fachliche Annahmen der Entwickler und nicht geprüft; ein Mensch hakt sie als Prüfpunkte R2, R3, R4 (bis R4-r) und R14 im [Verarbeitungsverzeichnis](datenschutz/finanzen.md#prüfpunkte-r2-r4-r14) ab. Diese Datei ersetzt keine Steuerberatung.

## 1. Zweck und Geltung

Das Modul `finanzen` („Vereinskasse“) führt die ordnungsmäßigen Aufzeichnungen über Einnahmen und Ausgaben des Vereins nach § 63 Abs. 3 AO als Einnahmen-Überschuss-Rechnung, getrennt nach den vier Bereichen. **[Annahme]** Eine Buchführungspflicht nach § 141 AO besteht erst über dessen Grenzen; dann reicht das Modul nicht aus (Prüfpunkt R1).

Die Dokumentation gilt für alle Geschäftsjahre, die im Modul eröffnet sind. Für Jahre, die aus einem anderen Kassenbuch importiert werden (ab F1c), bleibt das alte Kassenbuch die Grundaufzeichnung.

Beschrieben werden: wer bucht (Abschnitt 2), wie gebucht wird (3, 4), wie die Aufzeichnungen gegen Änderung geschützt sind (5), wann zu buchen ist (6), wie lange aufbewahrt wird (7), wo die Belege liegen (8), wie gesichert wird (9), wie Jahresübersicht und Kassenbericht rechnen (10), wie Barkassen gezählt werden (11), wie ein Jahr abgeschlossen wird (12) und wie die Kassenprüfung im Modul festgehalten wird (13).

## 2. System und Rollen

**System:** VereinOS mit dem Modul `finanzen` (Version siehe `modules/finanzen/module.json`), betrieben vom Verein auf eigenem Server. Das Modul läuft als eigener Container ohne Internetzugang und speichert in einer SQLite-Datenbank (`finanzen.db`). Anmeldung und Rechte kommen vom Kern von VereinOS. Quelltext: [modules/finanzen](../modules/finanzen/README.md), Datenmodell: [Konzept, Abschnitt 4](konzept-finanzen.md#4-datenmodell-finanzen-sqlite).

**Rollen und Rechte:**

| Recht | Darf | Typische Rolle |
| --- | --- | --- |
| `finanzen.lesen` | Kassenbuch, Konten, Hash-Kette, Jahresübersicht und Kassenbericht ansehen | Vorstand, Kassenprüfung |
| `finanzen.buchen` | buchen, stornieren und Kassen zählen | Kassenwart |
| `finanzen.einrichten` | Geschäftsjahre, Konten, Kategorien, Kostenstellen einrichten | Kassenwart |
| `finanzen.abschliessen` | Jahr abschließen (Abschnitt 12), Wiederherstellung bestätigen | Kassenwart |
| `finanzen.pruefen` | Prüfseite ansehen, Prüfvermerk anlegen, unterschreiben oder verwerfen (Abschnitt 13) | Kassenprüfung |

**[Verein]** Der Vorstand weist die Rollen in VereinOS zu und hält fest, wer Kassenwart und wer Kassenprüfer ist (Satzung, Wahlprotokoll). Jede Buchung trägt die pseudonyme Kennung des buchenden Kontos; das Prüfprotokoll (`audit_log`) hält fest, wer wann gebucht, storniert oder eingerichtet hat.

## 3. Buchen und Belegnummern

Gebucht wird je **Konto** (Girokonto `BANK`, Barkasse `CASH`) und **Geschäftsjahr** (Kalenderjahr). Arten:

- **Einnahme** (`IN`) und **Ausgabe** (`OUT`) mit 1–20 **Positionen**. Jede Position hat Bereich, Kategorie, optional Kostenstelle und Betrag; der Betrag der Buchung ist die Summe der Positionen.
- **Umbuchung** zwischen zwei eigenen Konten (Bareinzahlung, Wechselgeld): zwei Buchungen `TRANSFER_OUT` und `TRANSFER_IN` mit gemeinsamer Paar-Kennung, ohne Positionen und ohne Bereich; sie zählen nicht in der Überschussrechnung.
- **Storno** (Abschnitt 5).

Pflicht sind Konto, Tag (`booked_on`), Text (1–140 Zeichen) und bei Einnahmen und Ausgaben die Positionen. Der Tag darf nicht in der Zukunft liegen (heute nach Europe/Berlin) und muss in einem eröffneten, offenen Geschäftsjahr liegen. Konto, Kategorie und Kostenstelle müssen aktiv sein, die Kategorie muss zur Richtung passen.

**Buchungstext:** so knapp wie möglich. Namen von Personen nur, wenn sie für die Nachvollziehbarkeit nötig sind; für Mitgliedsbeiträge und Spenden genügt die Belegnummer, Einzelheiten stehen in den Modulen Beiträge und Spenden.

**Belegnummer:** Jede Buchung erhält beim Speichern die nächste Nummer ihres Kontos im Jahr, lückenlos ab 1, in derselben Transaktion vergeben: `<Kürzel>-<Jahr>-<Nummer>`, z. B. `K1-2026-0001`. Auch Storno und jede Hälfte einer Umbuchung erhalten eine eigene Nummer. Nummern werden nie wiederverwendet. **[Verein]** Der Papierbeleg wird mit dieser Nummer beschriftet und nach Nummern abgelegt.

## 4. Bereiche

Jede Position einer Einnahme oder Ausgabe gehört zu genau einem der vier Bereiche eines gemeinnützigen Vereins: ideeller Bereich (`IDEELL`), Vermögensverwaltung (`VV`), Zweckbetrieb (`ZB`), wirtschaftlicher Geschäftsbetrieb (`WGB`). Der Bereich ist **Pflicht** (Entscheidung E8) und wird vom Server nie vorbelegt; Kategorie und Konto schlagen ihn in der Oberfläche nur vor. Gemischte Vorgänge werden in Positionen aufgeteilt. **[Annahme]** Die Pflicht gilt auch unterhalb der Besteuerungsgrenze des § 64 Abs. 3 AO (Prüfpunkt R5).

## 5. Unveränderbarkeit

- **Kein Ändern, kein Löschen:** Die Datenbank bricht jedes `UPDATE` auf Buchungen und Positionen ab (Trigger `entries_immutable`, `entry_lines_immutable`) und jedes `DELETE` vor Ablauf der Aufbewahrungsfrist (`entries_retained`, `entry_lines_retained`). Die Oberfläche und die API bieten weder Ändern noch Löschen an.
- **Storno:** Eine falsche Buchung wird durch eine Gegenbuchung mit eigener Belegnummer, Tag und Grund korrigiert (Einnahme ↔ Ausgabe, Umbuchung als Gegen-Paar; die Positionen werden unverändert übernommen). Das Original bleibt sichtbar und zeigt auf seine Stornobuchung. Ein Storno kann nicht storniert werden, eine Buchung nur einmal. Das Storno liegt im Jahr des Originals, nicht vor ihm und nicht in der Zukunft. Danach wird bei Bedarf richtig neu gebucht.
- **Abgeschlossene Jahre:** In ein Jahr mit Status `CLOSED` wird nicht gebucht und nicht storniert (`409 year_closed`, zusätzlich ein Trigger in der Datenbank). Korrekturen gehen dann als neue Buchung in das offene Jahr. Abschließen beschreibt Abschnitt 12.
- **Hash-Kette:** Alle Buchungen eines Jahres bilden in der Reihenfolge ihrer Speicherung eine Kette. Jede Buchung speichert den Hash der vorigen (`prev_hash`, die erste einen festen Startwert je Jahr) und ihren eigenen Hash (SHA-256) über alle Felder samt Positionen, ohne die Kennung des buchenden Kontos und das Fristende. `GET /api/years/{year}/chain` prüft die Kette und meldet `complete` oder `broken` mit der Stelle, den Kettenkopf (`head`), die Anzahl und Lücken in den Belegnummern je Konto. Seit F4a rechnet sie auch den Hash jeder Zählung des Jahres nach und sucht ihre Zeile `COUNT_SAVED` im Prüfprotokoll (solange diese noch aufbewahrt werden muss): `counts_state` (`complete` oder `broken`), `counts_broken` (höchstens 20 Kennungen), `count_count` und `counts_sha256` (Hash über die Hashes der Zählungen in der Reihenfolge Tag, Zeitpunkt, Kennung). Der Zustand der Buchungskette (`state`) hängt davon nicht ab.
- **Positionen nur mit der Buchung:** Eine Position kann nur zusammen mit ihrer Buchung entstehen. Die Datenbank bricht eine Position zu einer Umbuchung ab und jede Position, mit der die Summe der Positionen den Betrag der Buchung übersteigen würde (Trigger `entry_lines_with_entry`). Weil die Positionen einer gebuchten Buchung den Betrag schon ergeben, lässt sich nachträglich nichts anhängen.
- **Monatsanker:** Einmal im Monat schickt das Modul der Benachrichtigungsrolle (Vorgabe Vorstand) für jedes Geschäftsjahr mit Buchungen die Anzahl und den Kettenkopf (`finanzen.anchor`, „Monatsanker der Kasse <Monat>“). Ist eine Kette unterbrochen, steht die Stelle darin und die Benachrichtigung ist wichtig. Der Anker enthält keine Personen. Er gilt erst als verschickt, wenn der Kern ihn angenommen hat (Prüfprotokoll `ANCHOR_SENT`); sonst versucht es der nächste tägliche Lauf. Passen nicht alle Jahre in den Text (300 Zeichen), stehen unterbrochene Ketten und die neuesten Jahre vorn.
- **Ehrliche Grenze:** Wer Schreibzugriff auf die Datei `finanzen.db` hat (Administrator des Servers), kann Trigger entfernen und die ganze Kette neu berechnen. Das schützt die Kette allein nicht. Gegenmittel sind der **Monatsanker außerhalb der Datei** und die **Backups** (Abschnitt 9), mit denen sich ein früherer Stand vergleichen lässt. **[Annahme]** Der Anker hilft nur, wenn ihn jemand liest und aufbewahrt: Der Kern hält Benachrichtigungen nur 90 Tage, und den Vergleich mit dem aktuellen Kopf macht erst die Prüfseite (F4b). Eine Änderung vor dem ersten Anker eines Monats erkennt er nicht (Prüfpunkt R4-i). **[Verein]** Der Vorstand übernimmt den Kettenkopf aus dem Monatsanker in das Protokoll der nächsten Vorstandssitzung.

## 6. Zeitgerechtigkeit

**[Annahme]** Nach den GoBD (Rz. 46 ff.) gilt: Bargeschäfte täglich aufzeichnen, unbare Vorgänge binnen 10 Tagen, spätestens bis zum Ende des Folgemonats (Prüfpunkt R4-e).

**[Verein]** Der Kassenwart bucht die Barkasse am Tag des Vorgangs, das Girokonto mindestens wöchentlich anhand der Kontoauszüge.

Durchsetzung im Modul (seit F1b-ii, Prüfpunkt R4-g):

- **Entwürfe:** Wer einen Vorgang noch nicht vollständig buchen kann, speichert einen Entwurf. Ein Entwurf einer Barkasse gilt bis zum Ende des Tages, eines Girokontos 10 Tage; ab dem 3. Tag zeigt er eine Erinnerung. Danach ist er weg (tägliche Löschung). Ein Entwurf ist keine Aufzeichnung: Er steht nicht im Prüfprotokoll und bekommt keine Belegnummer.
- **Nachbuchung:** Liegt der Tag der Speicherung (Europe/Berlin) bei einer Barkasse mehr als 1 Tag, bei einem Girokonto mehr als 10 Tage nach dem Buchungstag, wird die Buchung als Nachbuchung markiert (`late`). Das gilt auch für Storno und Umbuchung, je Hälfte nach ihrem Konto. Importe (F1c) sind ausgenommen. Die Markierung erscheint ab F4b auf der Prüfseite; die Warnung „Folgemonat abgelaufen“ zeigt die Oberfläche ab F2a.
- **Barkasse nie negativ:** Der Bestand einer Barkasse darf an keinem Tag unter 0 liegen, auch nicht durch eine rückdatierte Ausgabe; das Modul lehnt solche Buchungen mit dem ersten betroffenen Tag ab (`cash_negative`, Prüfpunkt R4-h). Grundlage ist der Anfangsbestand des Jahres; er ist deshalb gesperrt, sobald im Jahr auf dem Konto gebucht wurde.

## 7. Aufbewahrung

**[Annahme]** Das Kassenbuch ist eine Aufzeichnung im Sinne des § 147 Abs. 1 AO und wird **10 Jahre** aufbewahrt, gerechnet ab dem Ende des Geschäftsjahres (Entscheidung E4, Prüfpunkt R2-a): eine Buchung von 2026 bis zum 31.12.2036 (`retain_until`). Die verkürzte Frist von 8 Jahren für Buchungsbelege (BEG IV) betrifft die Papierbelege beim Verein, weil VereinOS keine Belegdateien speichert (Entscheidung E12).

Vor Ablauf der Frist kann keine Buchung gelöscht werden (Trigger). Ein täglicher **Fristlauf** löscht danach (Prüfpunkt R2-c): Buchungen samt Positionen und Nummern-Untergrenzen eines Jahres erst, wenn der 31.12. + 10 Jahre vorbei ist, und dann das ganze Jahr in einem Schritt (Positionen zuerst); dazu entsteht eine Zeile `RECORDS_PURGED` im Prüfprotokoll. Als „heute“ gilt der frühere Tag von Modul und Datenbank, sodass die Trigger nie zuschlagen müssen. Das Geschäftsjahr selbst bleibt. Abgelaufene Entwürfe und Zeilen des Prüfprotokolls löscht derselbe Lauf. Das Prüfprotokoll `audit_log` wird 10 Jahre ab Eintrag aufbewahrt. Die Fristen stehen als Konstanten in `modules/finanzen/internal/retention`.

## 8. Belege, Kontoauszüge und E-Rechnungen

- **Papierbelege** (Quittungen, Rechnungen, Zählprotokolle) bleiben beim Verein. **[Verein]** Sie werden mit der Belegnummer beschriftet, nach Konto, Jahr und Nummer abgelegt und beim Kassenwart verwahrt.
- **[Annahme]** Der **Kontoauszug** ist Buchungsbeleg und bleibt beim Verein (Papier oder PDF der Bank). VereinOS ersetzt ihn nicht; der Kontoabgleich (ab F7a) liest ihn nur ein (Prüfpunkt R14-a).
- **[Annahme]** **Elektronisch empfangene Rechnungen** (E-Rechnungen, seit 2025) werden im Ursprungsformat (z. B. XRechnung, ZUGFeRD) außerhalb von VereinOS unveränderbar und revisionssicher abgelegt, etwa im Dokumentenarchiv des Vereins. Der Buchungstext bzw. die Belegnummer verweist darauf, und der Dateiname der Rechnung enthält die Belegnummer (Prüfpunkt R14-a).

## 9. Datensicherung

Die Datenbank des Moduls liegt im Volume des Moduls und wird mit der Datensicherung von VereinOS gesichert ([Backup](datenschutz/backup.md)). **[Verein]** Der Verein prüft, dass die Datensicherung läuft und Sicherungen an einem zweiten Ort liegen, und hält mindestens eine Sicherung je Jahresende 10 Jahre vor.

Wird ein Backup zurückgespielt, können Buchungen seit der Sicherung fehlen, deren Belegnummern schon auf Papier stehen. Das Modul sperrt dann Buchen, Storno und Buchen aus Entwürfen (**Restore-Sperre**, auch wenn die Markierung des Supervisors unlesbar ist), bis jemand mit `finanzen.abschliessen` die Buchungen seit der Sicherung mit Kontoauszügen und Papierbelegen abgeglichen und für jedes Konto und jedes Jahr seit der Sicherung die nächste Belegnummer bestätigt hat (höchste Nummer auf Papier + 1). Das Modul speichert diese **Untergrenzen** (`number_floors`, mit Zeitpunkt und bestätigendem Konto) und vergibt danach ab ihnen. Die übersprungenen Nummern erscheinen in der Kettenprüfung als **Lücke nach Wiederherstellung** (`after_restore`) und machen die Kette nicht ungültig. **[Verein]** Die fehlenden Buchungen werden danach mit neuen Nummern nachgebucht; der Papierbeleg bekommt die neue Nummer zusätzlich.

## 10. Jahresübersicht und Kassenbericht

Seit F1d rechnet das Modul die Zahlen des Jahres selbst; Excel braucht es dafür nicht mehr. Alles kommt aus den gespeicherten Buchungen, Anfangsbeständen, Kategorien und Kostenstellen; es entsteht kein neuer Datenbestand. Lesen dürfen alle mit `finanzen.lesen`.

- **Zuflussprinzip:** Eine Buchung zählt im Jahr ihres Buchungstags (`booked_on`), nicht im Jahr der Rechnung oder Leistung. **[Annahme]** Anschaffungen zählen voll im Jahr der Zahlung; Abschreibungen, Forderungen und Verbindlichkeiten kennt das Modul nicht (Prüfpunkt R12).
- **Einnahmen-Überschuss-Rechnung:** Es zählen nur Positionen von Einnahmen (`IN`), Tageslosungen (`TAKINGS`, ab F3a) und Ausgaben (`OUT`), je Bereich (immer alle vier), je Bereich und Kategorie und je Kostenstelle (Positionen ohne Kostenstelle gesammelt), dazu Summe und Überschuss.
- **Stornos** mindern die Seite des Originals: Das Storno einer Einnahme mindert die Einnahmen (statt die Ausgaben zu erhöhen), das Storno einer Ausgabe die Ausgaben. Es zählt im Jahr seines eigenen Buchungstags, auch wenn das Original in einem anderen Jahr liegt (heute liegt ein Storno immer im Jahr des Originals; die Regel gilt auch für spätere Wege wie den Import). Eine Summe kann dann negativ werden.
- **Umbuchungen** zwischen eigenen Konten zählen nicht in der Überschussrechnung; die Übersicht zeigt nur ihre Summe (ohne die stornierten).
- **Bestände je Konto:** Anfangsbestand zum 1.1. (fehlt er, gilt 0 und die Übersicht sagt, dass er fehlt), plus Einnahmen, Tageslosungen und Umbuchungen hinein, minus Ausgaben und Umbuchungen hinaus, ergibt den Endbestand.
- **Kettenkopf:** Die Übersicht zeigt Kopf und Anzahl der Hash-Kette des Jahres und, falls sie unterbrochen ist, die Stelle („Kette unterbrochen“).
- **Rechnen:** Alle Summen in Cent als ganze Zahlen; passt eine Summe nicht mehr hinein, bricht das Modul mit einem Fehler ab, statt ein falsches Ergebnis zu zeigen.

**Ampeln.** Die Übersicht warnt vor steuerlichen Grenzen. Grün heißt unter 80 % der Grenze, Gelb ab 80 % bis einschließlich der Grenze, Rot darüber. **[Annahme]** Die 80 % sind eine Wahl des Moduls, keine Rechtsvorschrift. Die Grenzen stehen je Jahr als Konstanten an einer Stelle im Code (`modules/finanzen/internal/limits`) mit ihrer Rechtsgrundlage; Grundlage ist das Steueränderungsgesetz 2025 (BGBl. I 2025 Nr. 363). Für ein Jahr ohne hinterlegte Grenzen ist jede Ampel grau („keine Grenzen hinterlegt“); neue Jahre kommen vor dem 1.1. per Folgekorrektur.

| Ampel | Grundlage | Grenze 2025 / 2026 / 2027 | Rechtsgrundlage | Prüfpunkt |
| --- | --- | --- | --- | --- |
| `wgb` | Einnahmen einschließlich USt im Bereich WGB | 45.000 / 50.000 / 50.000 € | § 64 Abs. 3 AO | R6 |
| `sport_events` | Einnahmen der Kategorien „sportliche Veranstaltung“ in allen Bereichen; aus, wenn die Vorlage nicht `SPORT` ist und das Jahr keine solche Position hat | 45.000 / 50.000 / 50.000 € | § 67a Abs. 1 S. 1 AO | R15 |
| `small_business_prior` | Einnahmen der Kategorien „steuerbarer Umsatz“ im Vorjahr; grau, wenn das Vorjahr nicht im Modul ist | 25.000 € | § 19 Abs. 1 UStG | R10 |
| `small_business_current` | dieselben Einnahmen im laufenden Jahr: Gelb schon über 25.000 € („ab Folgejahr kein Kleinunternehmer“), Rot über 100.000 € | 25.000 / 100.000 € | § 19 Abs. 1 UStG | R10 |
| `timely_use` | alle Einnahmen der Überschussrechnung | 45.000 / 100.000 / 100.000 € | § 55 Abs. 1 Nr. 5 S. 4 AO | R7 |

Die beiden Kleinunternehmer-Ampeln sind aus, wenn in den Einstellungen `small_business` nein ist. Eine Ampel, die nicht greift, ist aus, bevor sie mangels Grenzen grau wird. **[Annahme]** Die Werte für 2027 gelten als unverändert, der Einnahmenbegriff von `timely_use` als alle Einnahmen brutto, und die Vorlagen markieren steuerbaren Umsatz und sportliche Veranstaltungen richtig (Speisen, Getränke und Werbung sind keine sportliche Veranstaltung).

**Kassenbericht.** Für die Mitgliederversammlung erzeugt das Modul eine Seite zum Drucken (`GET /api/years/{year}/report`, Deutsch): Bestände je Konto, Einnahmen und Ausgaben je Bereich und Kategorie, Überschuss, eine Spalte des Vorjahres, wenn es im Modul ist, und den Kettenkopf. Sie trägt sichtbar **„Entwurf“**, auch für ein abgeschlossenes Jahr, bis das Jahr einen Prüfvermerk hat (Abschnitt 13); danach steht statt „Entwurf“ der Satz „Geprüft von der Kassenprüfung am {Tag}; Ergebnis: …“ (R13-h). Sie enthält keine Einzelbuchungen, Buchungstexte, Belegnummern oder Personen, und immer die Sätze „Diese Übersicht ersetzt keine Steuererklärung und keine Steuerberatung.“, den Hinweis zur Umsatzsteuer (das Modul rechnet keine; Durchschnittssatz nach § 23a UStG bis zur Grenze des Jahres, Prüfpunkt R11) und den Hinweis zu Anschaffungen (R12). **[Verein]** Der Kassenwart legt den Bericht erst nach der Kassenprüfung der Mitgliederversammlung vor.

**Jahresübersicht zum Drucken.** Für die Vorstandssitzung gibt es die Übersicht auch als Seite zum Drucken (`GET /api/years/{year}/overview.html`, Deutsch): Einnahmen, Ausgaben und Überschuss je Bereich und je Kostenstelle, Umbuchungen, die Ampeln mit ihrem Zustand als Wort (lesbar auch schwarz-weiß), Grundlage, Grenze, Anteil, Rechtsgrundlage und Hinweis, dazu Kettenkopf und dieselben festen Hinweise wie im Kassenbericht. Sie heißt **„Arbeitsstand“**, ist kein Kassenbericht und hat keinen Prüfvermerk; Kategorien, Vorjahr und Einzelbuchungen stehen nicht darauf.

**CSV.** `GET /api/years/{year}/overview.csv` liefert dieselben Summen für eine Tabellenkalkulation (UTF-8 mit BOM, Semikolon, Dezimalkomma), je Konto zusätzlich Anfangs- und Endbestand (fehlt der Anfangsbestand, steht dort 0,00). Zellen, die wie eine Formel beginnen, bekommen ein vorangestelltes `'`.

## 11. Barkassen zählen, Tageslosung

Seit F3a zählt der Kassenwart jede Barkasse im Modul, mit Stückelung. Eine Barkasse hat einen von zwei Modi (Prüfpunkt R1-c):

- **Einzelaufzeichnung (`LEDGER`):** Jede Bewegung wird einzeln gebucht. Die Zählung prüft den Bestand.
- **Offene Ladenkasse (`OPEN_TILL`), z. B. die Theke:** Ausgaben, Einlagen und Entnahmen werden einzeln mit Belegnummer gebucht, die Einnahmen aus dem Verkauf nicht. **[Annahme]** Beim Verkauf an viele unbekannte Personen ist eine Einzelaufzeichnung nicht zumutbar; die Tageslosung wird summarisch und rückwärts aus dem gezählten Bestand ermittelt (AEAO zu § 146 AO, Prüfpunkt R3-a). **Einzelne Verkäufe werden im Modul nie erfasst.** **[Annahme]** Das Modul ist deshalb kein elektronisches Aufzeichnungssystem nach § 146a AO und KassenSichV: keine TSE, keine Belegausgabepflicht, keine Mitteilung nach § 146a Abs. 4 AO. Die Kassen-Nachschau (§ 146b AO) gilt trotzdem (R3-b).

**Wann zählen.** **[Annahme]** Die Theke wird an jedem Tag mit Betrieb zum Geschäftsschluss gezählt, an Tagen ohne Betrieb nicht (§ 146 Abs. 1 S. 2 AO, R3-d). **[Verein]** Eine Barkasse mit Einzelaufzeichnung zählt der Kassenwart mindestens monatlich und zum 31.12. Das Modul erzwingt keine tägliche Zählung und erinnert noch nicht daran (kommt mit F3a-ii).

**Ablauf.**

1. Der Kassenwart öffnet die Zählung für Kasse und Tag. Das Modul zeigt den **Soll-Bestand** am Ende dieses Tages laut Kassenbuch: Anfangsbestand des Jahres plus alle Buchungen bis einschließlich des Tages, getrennt nach Einnahmen, Tageslosungen, Ausgaben und Umbuchungen hinein und hinaus. Ein Storno mindert die Seite seines Originals. Losungen und Stornos, die am selben Tag schon gebucht sind, stecken darin.
2. Er zählt die Kasse nach Stückelung (500 € bis 1 Cent, je 0 bis 1.000.000 Stück). Das Modul rechnet den **Ist-Bestand** und die **Differenz** Ist − Soll.
3. Er speichert. Die Zählung nennt den Soll, den sie gesehen hat; hat sich das Kassenbuch inzwischen geändert, lehnt das Modul ab (`409 count_changed`) und die Zählung wird neu geöffnet. Zwei gleichzeitige Zählungen derselben Kasse ergeben so nur eine Buchung.
4. **Offene Ladenkasse:** Ist die Differenz positiv, bucht das Modul sie als eine Einnahme **Tageslosung** (`TAKINGS`, Text „Tageslosung TT.MM.JJJJ“) mit nächster Belegnummer, auf Bereich und Kategorie, die der Kassenwart wählt (Pflicht, E8; die Kategorie hat die Richtung Einnahme oder beide). Ist sie 0, wird nur gezählt. Ist sie negativ, wird nichts gespeichert (`409 takings_negative`): Dann fehlt eine Ausgabe oder Entnahme im Kassenbuch, oder es wurde falsch gezählt (R3-f).
5. **Einzelaufzeichnung:** Eine Differenz braucht eine **Begründung** (1–140 Zeichen) und wird als Einnahme (Überschuss) bzw. Ausgabe (Fehlbetrag) „Kassendifferenz Zählung TT.MM.JJJJ“ gebucht, auf einen Bereich, den der Mensch wählt (Vorschlag der Vorlage: Kategorie „Kassendifferenz“, Bereich IDEELL; **[Annahme]** bei der Theke wäre es WGB, dort gibt es aber keine Differenz). Bis zum Vier-Augen-Prinzip (F4d) wirkt eine Differenz sofort. **[Verein]** Die Begründung nennt keine Namen von Personen.
6. Die Buchung der Zählung geht den Weg jeder Buchung: Belegnummer, Hash-Kette, Nachbuchung (`late`), Barkasse nie negativ; Quelle `COUNT`. **[Annahme]** Die Buchungstexte sind fest deutsch, weil sie Aufzeichnung des Vereins sind und keine Texte der Oberfläche.

**Regeln.** Gezählt werden nur aktive Barkassen (`409 not_cash`, `409 account_inactive`). Der Tag liegt nicht in der Zukunft, in einem offenen Geschäftsjahr (`409 year_closed`) und nicht vor der letzten Zählung der Kasse (`409 count_order`); mehrere Zählungen am selben Tag sind erlaubt. Die Restore-Sperre (Abschnitt 9) gilt auch für Zählungen. Sobald eine Kasse im Jahr gezählt ist, ist ihr Anfangsbestand gesperrt (`opening_locked`).

**Gezählte Tage sind abgeschlossen (offene Ladenkasse, R3-g).** Nach einer Zählung am Tag D lehnt das Modul jede Buchung, jedes Buchen aus einem Entwurf und jedes Storno auf dieser Kasse mit einem Tag vor D ab (`409 day_counted`), auch als Hälfte einer Umbuchung. Der Tag D selbst bleibt offen. **Korrektur einer falschen Losung:** die Tageslosung am selben Tag stornieren und neu zählen; die neue Zählung sieht Losung und Storno und bucht die richtige Losung.

**Kassenbericht Tag.** Zu jeder Zählung gibt es einen Ausdruck (`GET /api/accounts/{id}/counts/{count}/report`, Deutsch, Recht `finanzen.lesen`). Bei der offenen Ladenkasse ist es der **Kassenbericht Tag** im retrograden Schema (R3-c):

| | |
| --- | --- |
| | gezählter Kassenbestand bei Geschäftsschluss |
| + | Ausgaben des Tages, einzeln mit Belegnummer und Text |
| + | Entnahmen (Umbuchungen aus der Kasse, z. B. Bareinzahlung auf das Girokonto) |
| − | Einlagen (Umbuchungen in die Kasse, z. B. Wechselgeld) |
| − | sonstige Einnahmen des Tages |
| − | am Tag schon gebuchte Tageslosung (nach Storno) |
| − | Anfangsbestand des Tages (Endbestand des Vortags laut Kassenbuch) |
| = | Tageslosung |

Gerechnet wird mit den Buchungen, die beim Speichern der Zählung vorlagen; was später am selben Tag gebucht wird, ändert den Bericht nicht. Bei der Einzelaufzeichnung ist es das **Zählprotokoll** mit Soll, Ist, Differenz, Begründung und Differenzbuchung. Beide enthalten die Stückelung, Kennung und Hash der Zählung, den festen Satz „Kein Kassensystem. Keine Einzelverkäufe erfassen.“ und eine Zeile „gezählt von / Datum“, die von Hand ausgefüllt wird; das Modul druckt keine Namen und keine Kennung eines Kontos. **[Verein]** Der Kassenwart druckt den Bericht, unterschreibt ihn und legt ihn mit den Barbelegen des Tages ab. **[Annahme]** Ein so erzeugter und unterschriebener Bericht genügt als Kassenbericht (R3-c); das Zählprotokoll mit Stückelung ist nicht Pflicht, wird aber gespeichert (R3-e).

**Unveränderbarkeit und Aufbewahrung.** Eine Zählung wird nie geändert oder gelöscht (Trigger `cash_counts_immutable`, `cash_counts_retained`, `cash_counts_year_closed`); nur die Kennung des zählenden Kontos dürfte geleert werden, das Modul tut es aber auch bei einer Löschung des Kontos nicht, weil sie Teil der Aufzeichnung ist. Jede Zählung trägt einen SHA-256-Hash über ihre Felder. Aufbewahrt wird wie Buchungen bis 31.12. des Geschäftsjahres + 10 Jahre (E4, R3-e); der Fristlauf löscht Zählungen vor den Buchungen ihres Jahres. Das Prüfprotokoll hält jede Zählung fest (`COUNT_SAVED` mit `TAKINGS`, `DIFFERENCE` oder `NO_ENTRY`, ohne Beträge).

## 12. Jahresabschluss

Seit F4a schließt eine Person mit `finanzen.abschliessen` ein Geschäftsjahr ab (Prüfpunkte R4-j bis R4-r). `GET /api/years/{year}/closing` (`finanzen.lesen`) zeigt die Prüfliste, die Vorschau, den Hash der Prüfliste (`checklist_sha256`) und die bisherigen Abschlüsse; `POST /api/years/{year}/close` schließt ab. Teilkassen (`finanzen.teilkasse`) haben auf beide keinen Zugriff.

**Prüfliste.** Abgeschlossen wird nur, wenn jeder Punkt erfüllt ist; eine Übersteuerung gibt es nicht. Die Schlüssel stehen in `internal/store/closing.go` und sind zugleich Schlüssel der Oberfläche:

| Schlüssel | erfüllt, wenn |
| --- | --- |
| `year_ended` | heute (Europe/Berlin) nach dem 31.12. des Jahres liegt |
| `previous_closed` | das Vorjahr abgeschlossen ist oder im Modul nicht geführt wird |
| `restore_confirmed` | keine Wiederherstellung auf ihre Bestätigung wartet (Abschnitt 9) |
| `chain_complete` | die Hash-Kette vollständig ist; Lücken in den Belegnummern nur nach einer Wiederherstellung |
| `counts_intact` | jede Zählung ihren Hash und ihre Zeile im Prüfprotokoll hat (Abschnitt 5) |
| `cash_counted` | jede Barkasse mit Endbestand ≠ 0 am 31.12. gezählt wurde und die letzte Zählung des Tages den Endbestand laut Buch ergibt; eine leere Barkasse braucht keine Zählung |
| `no_drafts` | kein offener Entwurf einen Buchungstag im Jahr hat (`payload.booked_on`) oder bis 31.12. gespeichert wurde |
| `carry_possible` | kein Anfangsbestand des Folgejahres im Konflikt steht (unten) |

Zu jedem Punkt nennt die Antwort die betroffenen Konten oder Kennungen (Zählungen, Entwürfe). **[Annahme]** Ein bis 31.12. gespeicherter Entwurf gehört zum Jahr, auch ohne oder mit späterem Buchungstag. Dazu kommt die Liste `bank`: jedes Girokonto mit Endbestand ≠ 0 oder Buchungen im Jahr mit seinem Endbestand laut Buch. **[Verein]** Der Kassenwart vergleicht jeden Betrag mit dem Kontoauszug vom 31.12. und bestätigt ihn beim Abschluss; weicht er ab, ist zuerst die Buchung zu klären.

**Vorschau.** Die Antwort zeigt, was der Abschluss sperrt (`locks`: Buchen, Storno, Zählen, Entwürfe, Anfangsbestände), was er je Konto in das Folgejahr überträgt (`carry`: bisheriger Anfangsbestand mit Quelle, übertragener Betrag, Konflikt), ob er das Folgejahr anlegt (`next_year_created`) und welchen Kettenkopf, welche Anzahlen und welchen Hash der Zählungen er festhält.

**Oberfläche.** Seit F4c-i führt die Seite „Jahresabschluss“ (`/closing?year=…`, erreichbar aus der Übersicht und der Liste der Geschäftsjahre) durch Prüfliste mit Abhilfe, Vorschau, Bankbestände und Bestätigung; sie zeigt für ein abgeschlossenes Jahr den Abschlussnachweis zum Drucken und die Anträge auf Wiederöffnen. Ohne `year` zeigt sie das älteste offene Jahr, das schon vorbei ist, sonst das jüngste offene. Bei `chain_complete` oder `counts_intact` sagt sie, dass Buchen weitergeht, und nennt die Angaben (Jahr, Prüfpunkt, Zeitpunkt), die an die Administration gehen; bei `carry_possible`, dass das Jahr bis zur Übertragskorrektur (F4a-iii) offen bleibt. Die Oberfläche blendet nur aus, entscheiden tut das Modul. `GET /api/accounts?year=` nennt mit `opening_carried`, ob ein Anfangsbestand aus dem Abschluss übernommen ist.

**Abschluss.** `POST` verlangt `confirm: true`, den `checklist_sha256` der gezeigten Prüfliste und für jedes Konto der Liste `bank` den Betrag des Kontoauszugs. Hat sich seit der Anzeige etwas geändert (etwa eine neue Buchung), lehnt das Modul mit `409 checklist_changed` ab; die Prüfliste muss neu geladen werden. Weitere Ablehnungen: `400 unconfirmed`, `409 checklist_failed` (mit den Schlüsseln), `409 bank_mismatch` (mit den Konten), `409 year_closed`, `409 restore_unconfirmed`. In einer Transaktion setzt der Abschluss das Jahr auf `CLOSED`, schreibt den **Abschlussdatensatz** (`year_closings`: Kettenkopf, Anzahl der Buchungen und Zählungen, Hash über alle Zählungen, Endbestände je Konto mit den bestätigten Kontoauszügen, Hash der Prüfliste), legt das Folgejahr an, wenn es fehlt (`YEAR_OPENED`), übernimmt die Anfangsbestände und schreibt `YEAR_CLOSED` ins Prüfprotokoll, ohne Beträge. Bis zum Vier-Augen-Prinzip (F4d) schließt eine Person allein ab.

**Übernahme der Bestände.** Für jedes Konto des Abschlusses wird der Anfangsbestand des Folgejahres der Endbestand laut Buch, auch wenn er 0 ist, Quelle `CARRIED`, Prüfprotokoll `OPENING_SET` mit `CARRIED`. Zum Abschluss gehören alle Konten, die bis zum 31.12. (Europe/Berlin) angelegt wurden, und Konten mit Anfangsbestand oder Buchungen im Jahr; ein deaktiviertes Konto nur mit Anfangsbestand oder Buchungen im Jahr. Ein erst nach dem 31.12. angelegtes Konto ohne Buchungen im Jahr gehört nicht dazu, sein Anfangsbestand bleibt frei. Ebenso gehört ein **deaktiviertes Konto ohne Anfangsbestand und ohne Buchungen im Jahr** nicht zum Abschluss; sein Anfangsbestand im Folgejahr bleibt frei. Genau diese Konten stehen mit ihrem Endbestand im Abschlussdatensatz. So kann nach dem Abschluss bei keinem Konto des Abschlusses Geld ohne Buchung im Folgejahr auftauchen, auch nicht bei einer leeren Barkasse. Ein deaktiviertes Konto mit Bestand 0 wird dadurch Jahr für Jahr mit 0 weitergetragen, bis der Fristlauf das Jahr löscht; die Sperre ist wichtiger als die eine Zeile je Jahr. Er überschreibt einen von Hand gesetzten Wert, auch wenn im Folgejahr schon gebucht wurde; Kassenbuch, Zählvorschau und Jahresübersicht des Folgejahres rechnen danach mit ihm. Ein übernommener Anfangsbestand ist von Hand nicht mehr änderbar (`409 opening_carried`). Ein fehlender Anfangsbestand gilt beim Vergleich als 0. **Konflikt:** Weicht der bisherige Wert ab und wurde das Konto im Folgejahr schon gezählt oder würde die Barkasse mit dem neuen Wert an einem Tag des Folgejahres negativ, bleibt der Abschluss gesperrt. Einen Ausweg im Modul gibt es noch nicht. **[Verein]** Den Anfangsbestand des Folgejahres erst nach der Zählung am 31.12. setzen.

**Sperre.** Im abgeschlossenen Jahr gehen kein Buchen, kein Storno, keine Zählung, kein Entwurf mit Buchungstag im Jahr und keine Änderung der Anfangsbestände (`409 year_closed`); die Datenbank sperrt Buchungen, Zählungen und Anfangsbestände zusätzlich mit Triggern, und ein abgeschlossenes Jahr bleibt abgeschlossen, bis zwei Konten es wiederöffnen (unten; Trigger `fiscal_years_state`). Korrekturen gehen als neue Buchung im offenen Jahr mit dem Text „Korrektur zu <Belegnummer>“.

**Wiederöffnen.** Fällt vor der Kassenprüfung ein Fehler im abgeschlossenen Jahr auf, kann es seit F4a-ii wiedergeöffnet werden (Prüfpunkte R4-q bis R4-v, E15). Dafür braucht es immer zwei Konten, auch wenn das Vier-Augen-Prinzip (F4d) ausgeschaltet ist:

1. **Antrag.** `POST /api/years/{year}/reopenings` (`finanzen.abschliessen`) mit `confirm: true`, `reason` (Grund, 1–140 Zeichen) und `closing_id` (der letzte Abschluss, den die Person gesehen hat). Antwort `201` mit dem Antrag im Zustand `PENDING` und `expires_at` = Antrag + **7 Tage**. Ablehnungen: `400 invalid` (Grund leer oder zu lang), `400 unconfirmed`, `409 year_open` (Jahr nicht abgeschlossen), `409 audited` (Prüfvermerk vorhanden), `409 next_year_closed` (das Folgejahr ist abgeschlossen; zuerst dieses wiederöffnen, R4-s), `409 reopening_pending` (es gibt schon einen offenen Antrag, höchstens einer je Jahr), `409 closing_changed` (`closing_id` ist nicht der letzte Abschluss), `409 restore_unconfirmed`. Prüfprotokoll `REOPEN_REQUEST` mit `REQUESTED`.
2. **Bestätigung.** `POST /api/reopenings/{id}/confirm` (`finanzen.abschliessen` oder `finanzen.bestaetigen`) mit `confirm: true` durch ein **anderes Konto** als das beantragende (`403 same_person`, auch mit beiden Rechten; zusätzlich ein CHECK in der Datenbank). In einer Transaktion wird der Antrag `CONFIRMED`, ein offener Prüfentwurf des Jahres `DISCARDED` (seine Unterschriften bleiben, `AUDIT_DRAFT` mit `DISCARDED`) und danach das Jahr `OPEN` (`YEAR_REOPENED` mit `OPEN`). Ablehnungen: `409 expired`, `409 reopening_closed` (Antrag schon entschieden), `409 audited` (Prüfvermerk seit dem Antrag), `409 next_year_closed`, `409 closing_changed`, `409 restore_unconfirmed`, `404`.
3. **Zurückziehen oder Ablehnen.** `POST /api/reopenings/{id}/cancel` (Rechte wie bei der Bestätigung, `confirm: true`): Ruft die beantragende Person auf, wird der Antrag `WITHDRAWN`, sonst `DECLINED`; das Jahr bleibt abgeschlossen. Prüfprotokoll `REOPEN_REQUEST` mit `WITHDRAWN` bzw. `DECLINED`.
4. **Verfall.** Nach 7 Tagen ohne Entscheidung wird der Antrag `EXPIRED` (`REOPEN_REQUEST` mit `EXPIRED`, ohne Konto) – beim nächsten Antrag, bei der nächsten Entscheidung, beim Abruf von `GET /api/years/{year}/closing` oder im täglichen Lauf. Danach ist ein neuer Antrag möglich.

`GET /api/years/{year}/closing` zeigt dazu `reopenings` (Kennung, Zustand, Grund, Zeitpunkte von Antrag, Ablauf und Entscheidung, `mine` für die eigenen Anträge; nie die Kennung eines Kontos) und `reopen_blocked`: `null`, wenn ein Antrag möglich ist, sonst `year_open`, `audited`, `next_year_closed` oder `pending`. Die Regel steht an einer Stelle (`store.reopenBlock`). Teilkassen haben auf keine dieser Routen Zugriff. Der Grund steht nie im Prüfprotokoll oder in Logs.

**Was beim Wiederöffnen bleibt [Annahme, R4-s bis R4-v].** Nur das jüngste abgeschlossene Jahr lässt sich wiederöffnen. Der alte Abschlussdatensatz bleibt unverändert; der Wiederabschluss über `POST …/close` legt einen neuen an, und der letzte gilt. „Der letzte“ richtet sich nach der laufenden Nummer der Abschlüsse eines Jahres (`closing_no`, in der Reihenfolge des Anlegens, von der Datenbank erzwungen), nicht nach der Uhrzeit: Eine zurückgestellte Uhr (etwa ein Gerät ohne Echtzeituhr vor der Zeitsynchronisation) macht keinen älteren Abschluss wieder zum letzten. Die übernommenen Anfangsbestände des Folgejahres (`CARRIED`) bleiben während der Öffnung stehen und von Hand gesperrt (`409 opening_carried`). Im wiedergeöffneten Jahr gehen Buchen, Storno, Zählen und Entwürfe wieder. Der Wiederabschluss überträgt die Bestände neu, `OPENING_SET` mit `CARRIED` nur bei geändertem Wert; weicht ein Wert ab und ist die Kasse im Folgejahr schon gezählt oder würde negativ, sperrt die Prüfliste wie beim ersten Abschluss (`409 checklist_failed`, `carry_possible`). Einen Ausweg dafür schlägt R4-w als eigenen Job F4a-iii vor. Nach dem Prüfvermerk geht nichts mehr: Go (`409 audited`) und der Trigger lehnen ab; ein Fehler wird dann im offenen Jahr korrigiert. **[Verein]** Den Grund sachlich fassen, ohne Namen von Personen.

**Aufbewahrung der Anträge.** Bestätigte Anträge gelten als Teil des Abschlusses und werden bis 31.12. des Jahres + 10 Jahre aufbewahrt; abgelehnte, zurückgezogene und verfallene 1 Jahr nach der Entscheidung. Ein Antrag ändert nur einmal seinen Zustand, Grund, Jahr und Abschluss nie (Trigger `year_reopenings_immutable`).

**Aufbewahrung und Grenze.** Der Abschlussdatensatz ist unveränderlich (Trigger `year_closings_immutable`, nur die Kennung des Kontos dürfte geleert werden, das Modul tut es aber auch bei einer Löschung des Kontos nicht) und wird bis 31.12. des Jahres + 10 Jahre aufbewahrt; der Fristlauf löscht ihn mit den Buchungen seines Jahres. Er hält Kettenkopf und Zählungen in der Datei fest; gegen Schreibzugriff auf die Datei hilft weiterhin nur der Monatsanker (Abschnitt 5, R4-i).

## 13. Kassenprüfung

Seit F4b halten die gewählten Kassenprüfer ihre Prüfung im Modul fest (Prüfpunkt R13, [Datenschutz](datenschutz/finanzen.md#prüfpunkt-r13)). Die Prüfung selbst – Belege ansehen, mit dem Kassenbuch vergleichen, Kasse zählen – bleibt Sache der Prüfer; das Modul sammelt, wo sie genauer hinschauen sollten, und hält den Vermerk unveränderlich fest. **[Verein]** Wer prüft, wie viele prüfen, wie weit die Prüfung reicht und wie berichtet wird, regelt die Satzung.

**Prüfseite.** `GET /api/years/{year}/audit` (`finanzen.pruefen`) zeigt die Tatsachen des Jahres mit festen Schlüsseln (die Oberfläche übersetzt sie, F4c), ohne Kennungen von Konten des Kerns (`sub`), auch für ein offenes Jahr:

| Schlüssel | Inhalt |
| --- | --- |
| `closing` | letzter Abschluss (Zeitpunkt, Kettenkopf, Zahl der Buchungen und Zählungen) und `head_matches`: Der Kettenkopf heute ist der des Abschlusses |
| `chain` | Kettenprüfung wie `GET …/chain` (Abschnitt 5) mit Lücken in den Belegnummern (`after_restore`: nach einer Wiederherstellung erklärt) und dem Zustand der Zählungen |
| `reversals` | Stornos: Belegnummer, Konto, Tag, Betrag, stornierte Belegnummer, Grund |
| `differences` | Zählungen einer Barkasse mit Einzelaufzeichnung mit Differenz ≠ 0: Konto, Tag, Differenz, Begründung, Belegnummer der Differenzbuchung, Zeuge (das Modul erfasst Zeugen erst mit F3a-ii, bis dahin immer `false`; die Prüfseite zeigt das Feld bis dahin nicht). Bei der offenen Ladenkasse ist die Differenz die Tageslosung und erscheint hier nicht |
| `late` | Nachbuchungen: Belegnummer, Konto, Buchungstag, Erfassungstag, Tage dazwischen |
| `reopenings` | Abschlüsse nach dem ersten: Zahl und Zeitpunkte; `requests`: jeder bestätigte Antrag auf Wiederöffnen mit Zeitpunkt, Grund und Zeitpunkt der Bestätigung, ohne Konto (fehlt, solange es keinen gibt) |
| `changes` | Zeilen des Prüfprotokolls vom 1.1. (Europe/Berlin) bis vor den letzten Abschluss (Ende: der späteste Zeitpunkt aller Abschlüsse des Jahres, damit bei zurückgestellter Uhr nichts aus der Zeit der Wiederöffnung fehlt) mit `ACCOUNT_CHANGED`, `SCOPE_CHANGED`, `OPENING_SET`, `RESTORE_ACK`, `SETTINGS_CHANGED`: Zeitpunkt, Aktion, Objekt, Art, ohne `sub` |
| `imports` | Buchungen mit Quelle `IMPORT` je Konto: Zahl und Summe |

Jede Liste hat höchstens 1000 Einträge, `count` nennt alle, `truncated` sagt, dass welche fehlen. `facts_sha256` ist der SHA-256 der Tatsachen; er bleibt bei gleichem Stand gleich. Dazu kommen der offene Entwurf mit seinen Unterschriften (`draft`), der Vermerk (`audit`) und `me`: `conflict` (die Sitzung darf nicht prüfen, unten), `held_rights` und `signed`.

**Wer prüfen darf.** Jedes Konto mit `finanzen.pruefen`, außer es hat im Jahr die Bücher geführt (`409 auditor_is_bookkeeper`): eine Buchung des Jahres erstellt (jede Quelle, auch Import und Storno), eine Kasse des Jahres gezählt, das Jahr abgeschlossen, oder vom 1.1. bis vor den letzten Abschluss eine Zeile `ENTRY_*`, `COUNT_SAVED`, `ACCOUNT_CHANGED`, `OPENING_SET`, `SCOPE_CHANGED`, `RESTORE_ACK` oder `YEAR_CLOSED` im Prüfprotokoll. Wer einen Anfangsbestand des Jahres von Hand gesetzt hat, ist unabhängig vom Zeitpunkt ausgeschlossen, also auch vor dem 1.1. (das nächste Jahr lässt sich schon im Dezember eröffnen): über `opening_balances` (`source` `MANUAL`) und, nach `/vos/erase`, über `OPENING_SET` dieses Jahres im Prüfprotokoll. Ein übernommener Anfangsbestand (`CARRIED`) ist der Abschluss des Vorjahres und schließt niemanden aus. Das Eröffnen des Jahres (`YEAR_OPENED`) schließt nicht aus: Es legt nur das Jahr an und bestimmt keinen Betrag. Die Regel steht an einer Stelle (`store.AuditorConflict`). Ein Zeuge einer Zählung darf prüfen. Ein Konto, das `finanzen.buchen`, `finanzen.abschliessen`, `finanzen.bestaetigen` oder `finanzen.einrichten` nur besitzt, ohne es genutzt zu haben, darf prüfen; die Unterschrift hält diese Rechte fest, und der Bericht nennt sie. Ob jemand im Vorstand ist, erkennt das Modul nicht. Löscht der Kern ein Konto (`/vos/erase`), leert das Modul `created_by_sub` und `set_by_sub` an Konten und Anfangsbeständen; dessen Änderungen erkennt die Regel dann nur noch über das Prüfprotokoll (10 Jahre). **[Verein]** Wählbarkeit und Unvereinbarkeit regelt die Satzung.

**Entwurf.** `POST /api/years/{year}/audit/drafts` (`finanzen.pruefen`) mit `confirm: true`, dem gezeigten `facts_sha256`, `audited_on` (Prüfungstag: nicht vor dem Tag des letzten Abschlusses, nicht in der Zukunft), `result` (`CLEAN` oder `FINDINGS`), `findings` (Pflicht bei `FINDINGS`, 1–2000 Zeichen, Zeilenumbrüche erlaubt; bei `CLEAN` leer), `discharge` (`YES`, `NO`, `NONE`) und `auditors_expected` (1–3). Nur auf einem abgeschlossenen Jahr (`409 year_open`), ohne Vermerk (`409 audited`), ohne offenen Entwurf (`409 draft_open`), ohne offene Wiederherstellung (`409 restore_unconfirmed`) und mit unverändertem Stand (`409 facts_changed`). Der Entwurf speichert die Tatsachen als Snapshot mit Hash und zieht die **Stichprobe** **[Annahme]**: zufällig mit `crypto/rand`, ohne Zurücklegen aus allen Buchungen des Jahres, 5 % aufgerundet, mindestens 5, höchstens 25, nie mehr als es gibt (`store.SampleSize`), gespeichert als Konto und Nummer. **[Verein]** Die Prüfer sehen sich die Belege der Stichprobe an. Eigene Nummern der Prüfer kommen später. Prüfprotokoll: `AUDIT_DRAFT` mit `CREATED`.

**Unterschreiben.** `POST /api/audit-drafts/{id}/sign` (`finanzen.pruefen`) mit `confirm: true` und `display_name` (1–80 Zeichen, vom Prüfer selbst eingegeben **[Annahme]**: die Sitzung kennt keinen Anzeigenamen). Das Modul rechnet die Tatsachen neu; weichen sie vom Snapshot ab, lehnt es ab (`409 facts_changed`). Weitere Ablehnungen: `409 already_signed`, `409 draft_closed` (verworfen oder fertig), `409 auditor_is_bookkeeper`, `409 restore_unconfirmed`. Mit der `auditors_expected`-ten Unterschrift entsteht in derselben Transaktion der **Prüfvermerk** (`audits`: Jahr, Prüfungstag, Prüfer mit Name, Zeitpunkt und Rechten, Ergebnis, Feststellungen, Entlastung, Hash des Snapshots, Kettenkopf und Kennung des Abschlusses), und der Entwurf wird `SIGNED`. Prüfprotokoll: `AUDIT_SIGNED` mit `SIGNED` je Unterschrift und `COMPLETED` für den Vermerk, ohne Namen und Texte. **[Annahme]** Die Bestätigung im eigenen Konto ersetzt keine handschriftliche Unterschrift, wenn die Satzung eine verlangt; der Druck hat deshalb Unterschriftszeilen.

**Verwerfen.** `POST /api/audit-drafts/{id}/discard` (`finanzen.pruefen`, `confirm: true`) setzt einen offenen Entwurf auf `DISCARDED`; seine Unterschriften bleiben erhalten, danach ist ein neuer Entwurf möglich. Nach dem Vermerk gehen weder Verwerfen noch neue Entwürfe (`409 audited`). Wer nicht prüfen darf, darf auch nicht verwerfen (`409 auditor_is_bookkeeper`), sonst könnte der Geprüfte jeden Entwurf der Prüfer verwerfen. Prüfprotokoll: `AUDIT_DRAFT` mit `DISCARDED`.

**Druck.** `GET /api/audit-drafts/{id}/report` (`finanzen.pruefen`) druckt einen Entwurf mit „Entwurf“, `GET /api/years/{year}/audit/report` (`finanzen.lesen`) den **Prüfbericht** des Vermerks (`404` ohne). Er nennt Jahr, Prüfungstag, Abschluss, Kettenkopf, die Zahlen je Abschnitt der Prüfseite (auch „Wiederabschlüsse“ und „Wiederöffnungen“), die Stichprobe, das Ergebnis mit den Feststellungen, die Empfehlung zur Entlastung, jeden Prüfer mit Zeitpunkt der Bestätigung und seinen weiteren Rechten im Modul und je Prüfer eine Zeile „Ort, Datum / Unterschrift“ – keine `sub`, keine Buchungstexte, keine Gründe. Der Wortlaut (R13-g) steht als Konstanten in `internal/printout/audit.go`. **[Verein]** Die Prüfer unterschreiben den Druck, wenn die Satzung es verlangt, und legen ihn der Mitgliederversammlung vor. Der **Kassenbericht** (Abschnitt 10) trägt mit Vermerk statt „Entwurf“ den Satz „Geprüft von der Kassenprüfung am {Tag}; Ergebnis: ohne Beanstandungen.“ bzw. „… mit Feststellungen (siehe Prüfbericht).“; ohne Vermerk bleibt „Entwurf“, auch nach dem Abschluss.

**Bindung und Aufbewahrung.** Der Vermerk bezieht sich auf den letzten Abschluss und dessen Kettenkopf, ist unveränderlich und sperrt das Wiederöffnen des Jahres (Abschnitt 12, `409 audited`, zusätzlich Trigger). Bestätigt jemand ein Wiederöffnen, solange ein Entwurf offen ist, wird dieser verworfen; seine Unterschriften bleiben, Unterschreiben gibt danach `409 draft_closed`. Ein Fehler im geprüften Jahr wird im offenen Jahr korrigiert. Entwürfe ändern nur ihren Zustand (weg von `OPEN`) und dürfen ihr `created_by_sub` verlieren, Unterschriften und Vermerk nie (Trigger `audit_drafts_immutable`, `audit_signatures_immutable`, `audits_immutable`); höchstens ein offener Entwurf und ein Vermerk je Jahr. Aufbewahrt wird bis 31.12. des Jahres + 10 Jahre; der Fristlauf löscht Vermerk, Unterschriften und Entwürfe mit dem Jahr, vor dem Abschluss. Teilkassen (`finanzen.teilkasse`) haben keinen Zugang.

**Oberfläche.** Seit F4c-ii führt die Seite „Kassenprüfung“ (`/audit?year=…`, nur mit `finanzen.pruefen`, erreichbar aus der Übersicht und aus dem Jahresabschluss eines abgeschlossenen Jahres) durch die Prüfung: Sie zeigt die Tatsachen der Prüfseite in aufklappbaren Abschnitten mit Zahl, Warnungen (`head_matches = false`, Kettenbruch, Lücken ohne Wiederherstellung) als Text, und für ein abgeschlossenes Jahr das Formular für den Prüfentwurf, den offenen Entwurf mit Stichprobe und Unterschriften oder den Prüfvermerk. Anlegen, Unterschreiben und Verwerfen fragen vorher mit den Folgen nach; den Namen der Unterschrift gibt der Prüfer jedes Mal selbst ein, er wird nicht im Browser gespeichert. Wer nicht prüfen darf (`me.conflict`), sieht den Grund, kann lesen und drucken, aber nicht anlegen, unterschreiben oder verwerfen. Weicht `facts_sha256` vom Snapshot des Entwurfs ab, ist Unterschreiben gesperrt, und die Seite rät zum Verwerfen und Neuanlegen. Die Oberfläche blendet nur aus, entscheiden tut das Modul.

## Änderungsverzeichnis

| Datum | Version | Job | Änderung |
| --- | --- | --- | --- |
| 2026-11-25 | 2026.11.3 | F1b-i | Grundfassung: Buchen mit Belegnummer, Storno, Hash-Kette, Aufbewahrung, Belege |
| 2026-11-25 | 2026.11.4 | F1b-ii | Zeitgerechtigkeit durchgesetzt (Entwürfe mit Frist, Nachbuchung, Barkasse nie negativ, Sperre des Anfangsbestands); Positionen nur mit der Buchung; Monatsanker; Restore-Sperre mit Nummern-Untergrenzen und Lücke nach Wiederherstellung; täglicher Fristlauf |
| 2026-11-26 | 2026.11.5 | F1d | Jahresübersicht mit Einnahmen-Überschuss-Rechnung je Bereich, Kategorie und Kostenstelle, Bestände je Konto, Ampeln zu steuerlichen Grenzen, Kassenbericht als Entwurf und CSV (Abschnitt 10) |
| 2026-11-26 | 2026.11.7 | F1d-ii | Jahresübersicht zum Drucken mit Kostenstellen und Ampeln; CSV mit Anfangs- und Endbestand je Konto (Abschnitt 10) |
| 2026-11-26 | 2026.11.12 | F3a | Barkassen zählen mit Stückelung, Tageslosung der offenen Ladenkasse, Kassendifferenz mit Begründung, gezählte Tage gesperrt, Kassenbericht Tag und Zählprotokoll (Abschnitt 11) |
| 2026-11-26 | 2026.11.13 | F3b | Teilkassen: Recht `finanzen.teilkasse`, Zuordnung Konto ↔ Rolle des Kerns, Buchen, Storno, Entwürfe und Zählen nur auf eigenen Konten, keine Jahresauswertungen |
| 2026-11-26 | 2026.11.15 | F4a | Jahresabschluss mit Prüfliste, Vorschau, Bankbestätigung, Abschlussdatensatz und Sperre; Übernahme der Endbestände als `CARRIED`; Zählungen in der Kettenprüfung (Abschnitte 5 und 12) |
| 2026-11-26 | 2026.11.16 | F3c-i | Oberfläche „Kasse zählen“: Stückelung mit laufender Summe, Tageslosung der offenen Ladenkasse, Kassendifferenz mit Begründung, Druck von Kassenbericht Tag und Zählprotokoll; keine Änderung an Daten oder Schnittstelle |
| 2026-11-26 | 2026.11.18 | F4b | Kassenprüfung: Prüfseite, Stichprobe, Entwurf mit Einzelunterschriften, unveränderlicher Prüfvermerk, Prüfbericht, Hinweis im Kassenbericht (Abschnitt 13) |
| 2026-11-26 | 2026.11.19 | F3c-ii | Oberfläche für Teilkassen: Abteilungskassierer führen ihre Kassen am Handy (Kassenbuch, Buchen, Storno, Zählen), Kassenwart ordnet Konten auf der Kontenseite Rollen zu; neue Route `GET /api/roles` (nur Kennung und Name); keine Änderung an Daten oder Buchungsregeln |
| 2026-11-26 | 2026.11.21 | F4a-ii | Wiederöffnen eines abgeschlossenen Jahres mit Antrag, Grund und Bestätigung durch ein zweites Konto, Verfall nach 7 Tagen, Sperre ab Prüfvermerk, Wiederabschluss mit neuer Übertragung; bestätigte Anträge auf der Prüfseite und im Prüfbericht (Abschnitte 12 und 13) |
| 2026-11-26 | 2026.11.23 | F4c-i | Oberfläche Jahresabschluss und Wiederöffnen, Abschlussnachweis zum Drucken; Lesefeld `opening_carried` an `GET /api/accounts`; ausdrücklich: ein deaktiviertes Konto ohne Anfangsbestand und Buchungen gehört nicht zum Abschluss (Abschnitt 12); keine Änderung an Daten oder Regeln |
| 2026-11-26 | 2026.11.24 | F4c-ii | Oberfläche Kassenprüfung: Prüfseite mit Abschnitten, Prüfentwurf mit Stichprobe, Unterschreiben, Verwerfen, Prüfvermerk und Druck von Entwurf und Prüfbericht; Hinweis bei Befangenheit (Abschnitt 13); keine Änderung an Daten, Routen oder Regeln |
