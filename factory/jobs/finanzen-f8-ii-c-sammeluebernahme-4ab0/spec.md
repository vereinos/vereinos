# Finanzen F8-ii-c: Eingangskorb – vollständige Vorschläge auf einmal buchen

## Ziel
Wer jeden Monat 40 Beitragseinzüge im Eingangskorb hat, öffnet heute jeden Vorschlag einzeln und bucht ihn unverändert. Danach bucht die Person mit einem Klick bis zu 50 vollständige Vorschläge auf einmal. Vor dem Buchen sieht sie, was gebucht wird und was nicht dabei ist und warum. Es wird entweder alles gebucht oder nichts, und jede Buchung entsteht genau so wie bei der Einzelübernahme.

## Umfang
- **Ein Weg für Vorschau und Buchen** (`store/inboxbulk.go`): Aus `BookInbox` wird der Teil innerhalb der Transaktion als `bookInboxTx(ctx, tx, it, in, sub)` herausgezogen. Die Einzelübernahme ruft ihn unverändert auf, ihr Verhalten bleibt gleich. `BulkBookInbox(ctx, sub, setSHA256, preview)` läuft in einer Immediate-Transaktion (`checkRestore` zuerst):
  1. Gelesen werden die `NEW`-Zeilen angeschlossener Quellen, sortiert nach (`date`, `n`), höchstens 1000. Zu jeder wird `InboxProposal` gebildet (dieselbe Funktion wie `GET /api/inbox/{n}`; dafür wird der Teil in der Transaktion herausgezogen). Ausgeschlossen wird mit dem ersten zutreffenden Grund in dieser Reihenfolge: `conflict` (offener Konflikt), `reverse` (Storno der Quelle oder `proposal.reverse` gesetzt, also eine andere Revision gebucht oder verknüpft), `closed_year`, `year_not_open`, `future`, `no_account`, `no_category` (keine Kategorie oder kein Bereich), `line_key` (`line_key_entry` gesetzt), `duplicate` (`duplicates` nicht leer).
  2. Die übrigen werden der Reihe nach mit `bookInboxTx` gebucht, jede in einem eigenen `SAVEPOINT`, mit genau dem Vorschlag: Konto, Tag und Text des Eintrags, eine Position mit Bereich, Kategorie und dem ganzen Betrag, ohne Kostenstelle, `ConfirmDuplicate=false`. Lehnt die Buchung einen Vorschlag ab, wird sein Savepoint zurückgerollt. Der Vorschlag gilt dann als ausgeschlossen mit `refused` und dem Fehlercode der Einzelübernahme (zum Beispiel `cash_negative`, `day_counted`, `possible_duplicate`). Nach 50 Buchungen hört die Schleife auf. Alle weiteren buchbaren Vorschläge zählen als `more`.
  3. Der Prüfwert `set_sha256` ist der SHA-256 über die gebuchten Vorschläge in ihrer Reihenfolge, je Vorschlag `n`, `payload_sha256`, Konto, Tag, Bereich, Kategorie und Betrag. Buchungs-IDs und Belegnummern gehen nicht ein.
  4. Bei `preview` wird immer zurückgerollt, es bleibt also nichts gebucht, keine Belegnummer verbraucht und kein Protokoll geschrieben. Ohne `preview` wird nur übernommen, wenn der Prüfwert dem mitgesandten gleicht. Sonst wird alles zurückgerollt und es gibt `ErrBulkChanged`. Ohne buchbare Vorschläge liefert die Vorschau `count` 0 mit `excluded`, die Bestätigung `ErrBulkEmpty`.
- **API:** `POST /api/inbox/bulk` mit `{preview: true}` oder `{set_sha256}`. Nötig sind `finanzen.lesen` und `finanzen.buchen`, Teilkassen bekommen `partialDeny`.
  - Antwort `200` (Vorschau) bzw. `201` (gebucht): `set_sha256`, `count`, Summen Einnahmen/Ausgaben, je Quelle Anzahl und Summen und die Liste `items` (`n`, Quelle, Tag, Richtung, Betrag, Text, Konto, Kategorie, Bereich; nach dem Buchen zusätzlich `entry_id` und `doc_no`).
  - Dazu `excluded`: je Grund die Anzahl und höchstens 100 Zeilen (`n`, Quelle, Tag, Richtung, Betrag, Grund, bei `refused` `code`). Außerdem `more` und `unchecked` (`NEW`-Zeilen über 1000 hinaus).
  - Fehler: `409 bulk_changed`, `409 bulk_empty`, `409 restore_unconfirmed`, `400` bei fehlendem oder falsch geformtem Prüfwert.
- **Protokoll:** Je Buchung genau das, was die Einzelübernahme schreibt (`ENTRY_BOOKED`/`LEDGER`, `INBOX_DECIDED`/`BOOKED`). Es gibt keinen Sammeleintrag und keine neue Detail-Art.
- **Oberfläche:**
  - Neue Seite `pages/inbox-bulk.tsx` unter `/inbox/sammel`, Route in `app.tsx`, Aufruf in `lib/inbox`.
  - In `inbox.tsx` gibt es über der Liste einen Knopf „Vollständige Vorschläge buchen“ (tonal, nicht rot), nur mit Lesen+Buchen und nur wenn etwas offen ist.
  - `inbox-error.tsx` bekommt die Codes `bulk_changed` und `bulk_empty`. Texte stehen unter `inbox.bulk.*` in de und en.
- **Hilfe:** Neue Seite `docs/hilfe/{de,en}/finanzen-eingangskorb-sammel.md` mit höchstens 60 Zeilen. In `finanzen-eingangskorb.md` kommt ein Verweis von einer Zeile dazu (die Seite hat danach höchstens 60 Zeilen).
- **Doku:** In `docs/finanzen-verfahren.md` Abschnitt 17 kommt ein Absatz „Vollständige Vorschläge buchen (F8-ii-c)“ dazu, außerdem eine Zeile in der Routentabelle, „Später“ wird angepasst und die Versionstabelle ergänzt. Die Version in `module.json` ist **2026.11.68**. Es gibt keine Migration, weil weder neue Daten noch eine neue Regel in der Datenbank nötig sind.

## Nicht im Umfang
- Mehrere Vorschläge auf einmal verknüpfen oder ignorieren.
- Ein Sammel-Storno: Rückgängig gemacht wird jede Buchung einzeln über das Storno im Kassenbuch.
- Vorschläge vor dem Sammelbuchen ändern oder einzeln abwählen. Wer etwas ändern will, bucht den Vorschlag einzeln.
- Filter nach Quelle oder Jahr. Neues Recht, Vier-Augen, Kern/SDK.

## Akzeptanzkriterien
1. Store-Tabellentest der Auswahl: Je Ausschlussgrund aus Schritt 1 gibt es eine Zeile, die mit genau diesem Grund ausgeschlossen wird. Ein vollständiger Vorschlag wird gebucht. Bei 55 vollständigen Vorschlägen werden 50 gebucht, die ältesten zuerst, und `more` ist 5.
2. Gleichheit mit der Einzelübernahme (Test): Für denselben Bestand ergeben `BulkBookInbox` und 50 einzelne `BookInbox`-Aufrufe mit den Werten des Vorschlags dieselben Buchungen (Konto, Tag, Text, Positionen, `ledger_ref`, `line_key`, `source`, Frist), dieselben Zeilenzustände und je Buchung dieselben Protokollzeilen. Die Hash-Kette ist danach gültig.
3. Vorschau ändert nichts (Test): Nach `preview` sind Datenbank, Belegnummernfolge und Protokoll byte-gleich. Ein Vorschlag, dessen Buchung abgelehnt würde (Kasse ins Minus, gezählter Tag), steht unter `refused` mit dem Code. Die anderen sind trotzdem dabei.
4. Alles oder nichts (Test): Hat sich zwischen Vorschau und Bestätigung etwas geändert, kommt `ErrBulkChanged` und es ist nichts gebucht, keine Nummer verbraucht und kein Protokoll geschrieben. Geprüft wird das jeweils nach einer Einzelbuchung, einer neuen Buchung mit gleichem Betrag (neue Doppelbuchung), einem neuen abgeholten Vorschlag, einem abgeschlossenen Jahr und einem neuen Konflikt. Von zwei gleichzeitigen Bestätigungen gewinnt eine, die andere bekommt `bulk_changed`. Bei unbestätigter Wiederherstellung kommt `restore_unconfirmed`.
5. API: Die Route verlangt Lesen+Buchen. Teilkasse, nur Lesen und nur Buchen bekommen 403. Es gibt die Codes und Felder aus „Umfang“, und im Log stehen keine Beträge oder Texte.
6. Oberfläche (vitest):
   - Der Knopf erscheint nur mit Lesen+Buchen und nur bei offenen Vorschlägen.
   - Die Vorschau zeigt Anzahl, Summen und die Aufteilung je Quelle, die Liste der Vorschläge und je Grund, was nicht dabei ist.
   - Die Rückfrage steht im Bild mit Hinweis und Knöpfen.
   - Nach dem Buchen zeigt eine Meldung, was gebucht wurde und wo man es sieht, und sagt, dass es nur ein Storno je Buchung gibt.
   - Bei `bulk_changed` wird die Vorschau neu geladen und erklärt.
   - Alle Schlüssel gibt es in de und en.
7. Browserprüfung (`./scripts/browsercheck`, Sperre `finanzen-inbox`, `pageFetch`, kein `route.fetch`, Zeitlimits unverändert):
   - Ablauf: Vorschau, dann „Jetzt buchen“, danach stehen die Vorschläge unter „Gebucht“.
   - Wird ein Vorschlag nach der Vorschau einzeln über `pageFetch` gebucht, liefert die Bestätigung `409` (`vos.expectAnswer`) mit Hinweis, und die neue Vorschau ist kleiner.
   - Geprüft wird bei 360 px und Desktop, hell und dunkel, mit axe ohne Befund.
8. Doku, Hilfe (je Seite höchstens 60 Zeilen) und Version wie im Umfang, `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- **Rechte:** Lesen+Buchen wie bei der Einzelübernahme, Teilkassen nichts. Es gibt kein neues Recht.
- **Vier-Augen:** Der Code verlangt für das Buchen eines Vorschlags keine Freigabe. Vier-Augen gilt für Storno, Jahresabschluss, Festkassen und Einstellungen. Die Sammelübernahme verlangt deshalb auch keine Freigabe. Sie umgeht keine Sperre, weil jede Buchung durch `bookInboxTx` → `book` läuft. Damit gelten Restore-Sperre, offenes Jahr, aktives Konto, gezählter Tag (Festkasse/Kasse), Kassenstand und `reverse_first` wie bei einer einzelnen Buchung.
- **Keine neue Macht:** Gebucht wird nur, was dieselbe Person auch einzeln ohne Änderung buchen könnte. Doppelbuchungs-Kandidaten werden nie bestätigt, sondern ausgeschlossen.
- **Daten:** Es werden keine neuen Daten gespeichert. Die Vorschau zeigt nur, was `GET /api/inbox/{n}` derselben Sitzung zeigt. Fristen bleiben wie bei der Einzelübernahme, Export, Erase und Records bleiben unverändert.
- **Last:** Gelesen werden höchstens 1000 Zeilen und 50 Buchungen je Aufruf, in einer Transaktion ohne Aufruf beim Kern oder bei der Quelle.

## Bedienung
- **Vorschau:** Überschrift „Vollständige Vorschläge buchen“. Hinweis: „Gebucht werden nur Vorschläge mit Konto, Kategorie und Bereich, ohne möglichen Doppelbeleg und ohne Konflikt, genau so, wie sie vorgeschlagen sind.“ Danach folgen Anzahl, „Einnahmen … €“ und „Ausgaben … €“, je Quelle eine Zeile und eine aufklappbare Liste.
- **„Nicht dabei“:** je Grund ein Satz mit Anzahl und Link zur gefilterten Liste. Bei `more` steht: „Weitere {{count}} folgen beim nächsten Mal.“
- **Rückfrage im Bild:** „{{count}} Vorschläge jetzt buchen?“ mit dem Satz „Zurücknehmen geht nur einzeln über Storno im Kassenbuch.“ und den Knöpfen „Jetzt buchen“ und „Abbrechen“. Das ist kein Assistent, deshalb gibt es kein „Später“ oder „Jetzt nicht“.
- **Erfolg:** „{{count}} Vorschläge gebucht (Belege {{first}}–{{last}}). Du findest sie im Kassenbuch und hier unter „Gebucht“.“ Dazu kommen beide Links und der Hinweis zum Storno je Buchung, mit Vier-Augen je Storno eine Freigabe.
- **Gestaltung:** Material-3-Tokens, bei 360 px ohne Querscrollen, Texte ohne Jargon.

## Vorbild
- „Stichtag ändern“ (F8-ii-b): Vorschau und Ausführung laufen über dieselbe Funktion, die Vorschau ändert nichts.
- hitobito: Sammelaktionen nur über eine serverseitig bestimmte Auswahl mit Bestätigung.

## Berührung mit F8-ii-d (Quelle trennen)
Gemeinsam genutzt werden eine Zeile in `api/server.go`, der Knopf in `pages/inbox.tsx`, Codes in `inbox-error.tsx`, `inbox.bulk.*` in den Locales, Abschnitt 17 der Doku, die Versionstabelle, `module.json` und eine Zeile in `finanzen-eingangskorb.md`. Die Sammelübernahme nimmt nur Zeilen angeschlossener Quellen (Join auf `ledger_sources`), getrennte Quellen fallen also von selbst heraus.

## Später
- Finanzen F8-ii-c-ii: Sammelübernahme auf eine Quelle oder ein Jahr beschränken und einzelne Vorschläge abwählen (≤ 8 AK).
- Finanzen F8-ii-c-iii: Sammeleintrag im Prüfprotokoll, damit die Kassenprüfung erkennt, welche Buchungen zusammen entstanden sind (≤ 8 AK).
