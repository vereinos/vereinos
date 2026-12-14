# Finanzen F3a: Kassenzählung, Tageslosung der Theke und Kassenbericht Tag (Backend)

## Ziel
Der Kassenwart führt die Theke heute als offene Ladenkasse auf Papier: Er zählt abends, rechnet die Tageslosung rückwärts aus und trägt sie ins Kassenbuch ein. Barkassen mit Einzelaufzeichnung zählt er ohne Spur im System. Danach zählt er jede Barkasse im Modul mit Stückelung. Bei der Theke (`OPEN_TILL`) bucht das Modul die Tageslosung als eine Einnahme `TAKINGS` und druckt den „Kassenbericht Tag“, bei `LEDGER` bucht es die Differenz mit Begründung. Einzelverkäufe werden nie erfasst (E13).

## Umfang
- **Migration `0006_cash_counts.sql`**: Tabelle `cash_counts` (STRICT): `id`, `account_id`, `year`, `counted_on`, `mode` (Kopie des Kontomodus), `denominations` (JSON), `counted_cents`, `book_cents`, `diff_cents`, `entry_id?` (FK `entries`), `reason?` (≤ 140), `counted_by_sub`, `created_at`, `hash` (SHA-256 der kanonischen Zeile), `retain_until` (31.12. + 10 Jahre, E4). Dazu Trigger `cash_counts_immutable` (nur `counted_by_sub` darf geleert werden, wie `number_floors`), `cash_counts_retained` und `cash_counts_year_closed`. Index `(account_id, counted_on)`. Ein Zeuge (`witness_sub`) ist nicht dabei (siehe Später).
- **Stückelung**: Schlüssel sind Cent-Werte der 15 Euro-Stückelungen `50000 … 1`, Anzahl 0–1.000.000 je Stückelung. Andere Schlüssel ergeben `400 invalid`. `counted_cents` ist die Summe (≤ `MaxEntryCents`).
- **Soll** (`book_cents`): Bestand des Kontos am Ende von `counted_on` laut Kassenbuch, also Anfangsbestand des Jahres plus alle Buchungen bis einschließlich dieses Tages. Darin stecken auch Losungen und Stornos, die am selben Tag schon gebucht sind. `diff_cents = counted_cents − book_cents`.
- **`store` (neu `counts.go`)**: `CountPreview`, `SaveCount`, `Counts`, `Count`, `CountReportData`. `SaveCount` läuft in einer Transaktion (`_txlock=immediate`) über den vorhandenen Buchungsweg (Belegnummer, Kette, `late`, `cash_negative`) mit `source = COUNT`.
  - `OPEN_TILL`: Ist `diff > 0`, entsteht eine Buchung `TAKINGS` „Tageslosung TT.MM.JJJJ“ mit den Positionen `lines` aus der Anfrage. Ihre Summe muss `diff` ergeben, die Kategorie hat die Richtung `IN` oder `BOTH`. Ist `diff = 0`, wird nur gezählt. Ist `diff < 0`, kommt `409 takings_negative` und nichts wird gespeichert.
  - `LEDGER`: Ist `diff ≠ 0`, sind `reason` (1–140 Zeichen) und eine Position Pflicht. Es entsteht eine Buchung `IN` (Überschuss) bzw. `OUT` (Fehlbetrag) „Kassendifferenz Zählung TT.MM.JJJJ“. Die Kategorie hat die passende Richtung oder `BOTH`. Die Oberfläche schlägt `cash_difference` vor, der Bereich kommt immer vom Menschen (E8).
  - **Annahme:** Buchungstexte sind fest deutsch, weil sie Aufzeichnung des Vereins sind und keine Oberflächentexte.
- **Regeln**: Das Konto ist eine aktive Barkasse (`409 not_cash` bzw. `409 account_inactive`). `counted_on` liegt nicht in der Zukunft (Europe/Berlin), in einem offenen Jahr (`409 year_closed`) und nicht vor der letzten Zählung des Kontos (`409 count_order`). Mehrere Zählungen am selben Tag sind erlaubt. Die Anfrage nennt das `book_cents`, das sie gesehen hat; weicht es ab, kommt `409 count_changed` mit dem aktuellen Soll. Restore-Sperre: `409 restore_unconfirmed`.
- **Gezählter Tag (nur `OPEN_TILL`)**: Buchen, Buchen aus Entwurf und Storno mit `booked_on` vor dem letzten Zähltag des Kontos ergeben `409 day_counted`, auch für eine Hälfte einer Umbuchung. Derselbe Tag bleibt offen. Korrektur: Losung am selben Tag stornieren und neu zählen.
- **Routen** (Tabelle `routes()` in `api/server.go`, neu `api/counts.go`):
  - `GET /api/accounts/{id}/count?day=YYYY-MM-DD` (`finanzen.buchen`) liefert die Vorschau: `{account_id, mode, day, opening_cents, in_cents, takings_cents, out_cents, transfer_in_cents, transfer_out_cents, book_cents, last_counted_on, denominations: [50000,…,1]}`.
  - `POST /api/accounts/{id}/counts` (`finanzen.buchen`) mit Body `{counted_on, denominations, book_cents, lines?, reason?}` antwortet `201` mit Count.
  - `GET /api/accounts/{id}/counts?year=` (`finanzen.lesen`) liefert die Liste, neueste zuerst.
  - `GET /api/accounts/{id}/counts/{count}` (`finanzen.lesen`) liefert einen Count. Gehört die Zählung zu einem anderen Konto, kommt `404`.
  - `GET /api/accounts/{id}/counts/{count}/report` (`finanzen.lesen`) liefert den Druck als HTML.
  - Count: `{id, account_id, counted_on, mode, denominations, counted_cents, book_cents, diff_cents, entry: {id, doc_no, kind}|null, reason, created_at, hash}`, ohne `sub`.
- **`printout/day.go`**: Kassenbericht Tag (`OPEN_TILL`) im retrograden Schema: gezählter Endbestand, + Ausgaben einzeln mit Belegnummer und Text, + Entnahmen, − Einlagen, − sonstige Einnahmen und am Tag schon gebuchte Losung, − Anfangsbestand des Tages, = Tageslosung. Dazu Stückelung, Hash und Unterschriftszeile „gezählt von / Datum“ (handschriftlich, ohne Namen aus dem Modul). Bei `LEDGER` gibt es stattdessen das Zählprotokoll mit Soll, Ist, Differenz, Begründung und Differenzbuchung. Fester Satz: „Kein Kassensystem. Keine Einzelverkäufe erfassen.“ Deutsch, `html/template`, CSP wie `report.go`.
- `audit_log` `COUNT_SAVED` (Detail `TAKINGS`, `DIFFERENCE` oder `NO_ENTRY`). Der Fristlauf löscht `cash_counts` mit dem Jahr und vor dessen Buchungen.
- `/vos/export` listet die Zählungen des Kontos (`id`, `account_id`, `counted_on`, ohne Beträge). `/vos/erase` leert `counted_by_sub` nicht; es bleibt Teil der Aufzeichnung, wie bei `entries`. `/vos/records` beschreibt `cash_counts` nicht mehr als „angekündigt“ und ohne Zeuge.
- Dokumentation: `docs/finanzen-verfahren.md` bekommt Abschnitt 11 „Barkassen zählen, Tageslosung“ und einen Eintrag im Änderungsverzeichnis. `docs/datenschutz/finanzen.md` bekommt „Prüfpunkt R3“ mit den Aussagen unten. Dazu die README und `module.json` mit Version **2026.11.12** (`provides` bleibt unverändert, also keine neue Zustimmung).

## Nicht im Umfang
Oberfläche (F3c), Teilkassen und `scopes` (F3b), Vier-Augen für Differenzen (F4d; bis dahin wirkt eine Differenz sofort), Festkasse öffnen/schließen, Erinnerungen, Zeuge, Prüfliste „31.12. gezählt“ (F4a). Ebenso jede Erfassung einzelner Verkäufe, TSE und Belegausgabe.

## Akzeptanzkriterien
1. Migration 0006 läuft auf einer Datenbank mit 0001–0005. `UPDATE` auf `cash_counts` (außer dem Leeren von `counted_by_sub`), `DELETE` vor `retain_until` und `INSERT` in ein `CLOSED`-Jahr brechen ab. Store-Test.
2. Die Vorschau rechnet tabellengetrieben richtig mit Anfangsbestand, `IN`, `OUT`, beiden Umbuchungsrichtungen, Storno, schon gebuchter Losung desselben Tages und Buchungen nach `day`, die nicht zählen. `BANK` ergibt `409 not_cash`, ein unbekanntes Konto `404`.
3. Eine Zählung auf `OPEN_TILL` mit `diff > 0` speichert in einer Transaktion eine Zählung und eine `TAKINGS`-Buchung (`source = COUNT`, Positionen = `lines`, nächste Belegnummer). Danach ist `GET /api/years/{y}/chain` `complete` und die Jahresübersicht zählt die Losung als Einnahme.
4. `OPEN_TILL`: `diff = 0` speichert eine Zählung ohne Buchung. `diff < 0` ergibt `409 takings_negative`, ohne Zählung, ohne Buchung und ohne `audit_log`.
5. `LEDGER`: Bei `diff ≠ 0` ohne `reason` oder Position kommt `400 invalid`. Ein Überschuss bucht `IN`, ein Fehlbetrag `OUT`, eine Kategorie mit falscher Richtung ergibt `400 invalid`. `diff = 0` bucht nichts.
6. Eingaben werden abgelehnt: unbekannter Stückelungs-Schlüssel, negative Anzahl, Positionssumme ≠ `diff` (`400 invalid`), Tag in der Zukunft (`400`), geschlossenes Jahr (`409 year_closed`), Tag vor der letzten Zählung (`409 count_order`), inaktives Konto, abweichendes `book_cents` (`409 count_changed` mit aktuellem Soll) und offene Restore-Sperre (`409 restore_unconfirmed`).
7. Nach einer Zählung am Tag D auf `OPEN_TILL` ergeben `POST /api/entries`, das Buchen eines Entwurfs und ein Storno mit `booked_on < D` auf diesem Konto `409 day_counted`, auch als Hälfte einer Umbuchung. Am Tag D und auf anderen Konten geht es. Ein Storno der Losung an D mit anschließender neuer Zählung an D bucht die richtige Losung.
8. Zwei gleichzeitige `POST …/counts` auf dasselbe Konto mit gleichem `book_cents` ergeben eine `201` und eine `409 count_changed` (Test mit Goroutinen).
9. Rechte als Tabellentest je Route: Lesen braucht `finanzen.lesen`, Vorschau und Zählen brauchen `finanzen.buchen` (sonst `403`). Eine fremde `{count}` unter einem anderen `{id}` ergibt `404`.
10. Der Kassenbericht Tag rechnet das retrograde Schema aus AK 2 (Golden-Test für `OPEN_TILL` und `LEDGER`). Er enthält Belegnummern der Ausgaben, Stückelung, Hash, Unterschriftszeile und den festen Satz, aber kein `sub` und keine Namen. Header: CSP `default-src 'none'`, `no-store`, `nosniff`.
11. `audit_log` hat `COUNT_SAVED` mit dem richtigen Detail. Die Logzeilen enthalten keine Beträge, Texte oder Belegnummern (Test auf den Log-Puffer). `/vos/export` listet die Zählungen des Kontos. `/vos/records` besteht `sdk/vosconform`. Der Fristlauf löscht abgelaufene Zählungen vor den Buchungen.
12. Verfahrensdokumentation Abschnitt 11, Prüfpunkt R3, README und Version 2026.11.12 sind da. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Rechte nur aus `routes()`: Zählen ist Buchen (`finanzen.buchen`, Rechtsname nennt „Kassen zählen“ schon), Lesen ist `finanzen.lesen`. Es gibt keine Gast-Rechte.
- Personenbezug: nur `counted_by_sub` (pseudonym), Rechtsgrundlage lit. c, Frist wie Buchungen (31.12. + 10 Jahre, E4; R2 fragt nach 8 Jahren). `reason` ist ein Freitext, deshalb weist die Verfahrensdokumentation darauf hin: keine Namen. Logs enthalten nur Status und Anzahlen.
- Unveränderlich per Trigger, Korrektur nur über Storno und neue Zählung. Die Restore-Sperre gilt auch für Zählungen.
- Modulgrenzen: keine neuen Kern-Berechtigungen und kein Abruf beim Kern.

## Schnittstelle für F3b/F3c
- **F3b** muss die Sichtbarkeitsprüfung `scopes` auf **alle fünf** Routen unter `/api/accounts/{id}/count…` anwenden (Konto = Pfadwert `{id}`) und sie für `finanzen.teilkasse` freigeben: Vorschau und `POST` zum Zählen, Liste, Einzelzählung und Bericht zum Lesen. `day_counted` gilt unabhängig davon. F3a wird zuerst gemergt; F3b baut auf 0006 und nimmt 0007 und 2026.11.13. Beide ändern `routes()`, das Interface `Store`, `records.go` und das Änderungsverzeichnis, das gibt beim Rebase Konflikte.
- **F3c** braucht für den Ablauf Zählen nur Vorschau → `POST`, mit `book_cents` aus der Vorschau. Fehlercodes: `takings_negative` („Ausgaben oder Entnahmen fehlen?“), `count_changed` (Vorschau neu laden), `day_counted`, `count_order`. Danach öffnet F3c den Bericht in einem neuen Tab.

## Mensch-Prüfpunkt R3 (vor dem Merge abhaken)
- **R3-a [Annahme]** Für den Thekenverkauf an viele unbekannte Personen ist eine offene Ladenkasse mit summarischer, retrograder Ermittlung der Tageslosung zulässig (AEAO zu § 146 AO, Einzelaufzeichnung aus Zumutbarkeitsgründen entbehrlich). Ausgaben, Einlagen und Entnahmen werden trotzdem einzeln mit nummeriertem Beleg gebucht.
- **R3-b [Annahme]** Das Modul ist kein elektronisches Aufzeichnungssystem nach § 146a AO/KassenSichV, weil es keine einzelnen Barverkäufe erfasst und keine Kassenfunktion hat. Buchhaltungsprogramme fallen nicht darunter. Daraus folgt: keine TSE, keine Belegausgabepflicht, keine Mitteilung nach § 146a Abs. 4 AO. Die Kassen-Nachschau (§ 146b AO) gilt auch für offene Ladenkassen.
- **R3-c** Form des Kassenberichts Tag (Schema oben) als Ausdruck, handschriftlich unterschrieben und mit den Barbelegen abgelegt. **[Annahme]** Ein softwareerzeugter, unterschriebener Bericht genügt.
- **R3-d [Annahme]** Gezählt wird an jedem Tag mit Thekenbetrieb zum Geschäftsschluss (§ 146 Abs. 1 S. 2 AO), an Tagen ohne Betrieb nicht. Das Modul erzwingt die tägliche Zählung nicht; es sperrt nur die Reihenfolge und rückdatierte Buchungen (`day_counted`). Erinnerungen kommen erst mit F3a-ii.
- **R3-e [Annahme]** Das Zählprotokoll mit Stückelung ist laut AEAO nicht Pflicht, wird aber gespeichert und 10 Jahre aufbewahrt (E4, R2).
- **R3-f** Differenzen: Bei der offenen Ladenkasse gibt es rechnerisch keine Differenz, sie geht in die Losung ein. Eine negative Losung wird nicht gebucht, sondern als Fehler gezeigt. Bei `LEDGER` wird die Differenz mit Pflicht-Begründung als Einnahme/Ausgabe „Kassendifferenz“ gebucht, mit einem vom Menschen gewählten Bereich (Vorlage IDEELL; **[Annahme]** bei der Theke wäre es WGB, ist dort aber gegenstandslos).
- **R3-g** Korrektur einer falschen Losung nur durch Storno am selben Tag und neue Zählung. Gezählte Vortage sind für Buchungen gesperrt.

## Vorbild
OpenJVerein und Papiervordrucke für den „Kassenbericht bei offener Ladenkasse“ (Steuerberater- und Finanzamt-Merkblätter, Leitfaden Kassenführung Festzelte des BayLfSt): Wir übernehmen das retrograde Schema und das Zählprotokoll mit Stückelung, aber keine Kassenfunktion.

## Später
- **F3a-ii**: Festkasse öffnen (Umbuchung Wechselgeld auf eine neue `OPEN_TILL`-Kasse) und schließen (Zählung, Rückumbuchung, Konto deaktivieren). Dazu Erinnerungen an die Benachrichtigungsrolle: `LEDGER` 31 Tage ohne Zählung und zum 31.12., `OPEN_TILL` Tage mit Buchungen ohne Zählung. Das braucht eine neue Benachrichtigungsart in `provides.notifications`, also eine Zustimmung.
- Zeuge der Zählung (`witness_sub`, braucht Kontoauswahl über den Kern), Vier-Augen für Differenzen (F4d), Prüfliste „alle Barkassen zum 31.12. gezählt“ (F4a).
