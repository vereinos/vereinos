# Finanzen F8-ii-e: Eingangskorb – Verknüpfung lösen

## Ziel
Wer einen Vorschlag im Eingangskorb versehentlich mit der falschen Buchung verknüpft hat, kann das heute nicht korrigieren. Der Vorschlag gilt als erledigt, obwohl die Zahlung vielleicht nie gebucht wurde (UX-Review F8-iii-b Befund 1, Security-Review Befund 2). Danach lässt sich eine Verknüpfung lösen, solange nichts darauf aufbaut. Der Vorschlag steht dann wieder unter „Offen“, die Buchung im Kassenbuch bleibt unverändert, und das Prüfprotokoll hält das Lösen fest.

## Umfang
- **Wann lösen geht** (alles in einer Transaktion, `_txlock=immediate`): Die Zeile ist `MATCHED`, und `checkRestore` ist erfüllt. Abgelehnt wird in diesen Fällen, in dieser Reihenfolge geprüft:
  `newer_rev`: Die Quelle hat eine höhere Revision derselben Kennung geliefert.
  `reversed`: Die Quelle hat eine Zeile mit `reverses` auf diese Kennung geliefert, gleich in welchem Zustand.
  `closed_year`: Das Jahr des Eintrags (`date`) oder das Jahr der verknüpften Buchung ist abgeschlossen.
  Eine verknüpfte Storno-Zeile der Quelle (Schritt 2 im geführten Ablauf) darf gelöst werden. Danach ist sie wieder ein offener Storno-Vorschlag, und Regel 5 bleibt erfüllt, weil die stornierte Revision `BOOKED`/`MATCHED` bleibt. Ein offener Konflikt hindert das Lösen nicht. Er bleibt offen, und `conflict_*` bleibt unverändert.
- **Store** (`store/inboxunlink.go` oder neben `inboxcutoff.go`):
  `unlinkWhy(ctx, q, it)` liefert `UnlinkOK`, `newer_rev`, `reversed` oder `closed_year`.
  `UnlinkInbox(ctx, n, sub)` setzt die Zeile auf `state='NEW'`. Dabei werden `reason`, `entry_id`, `decided_at` und `decided_by_sub` auf `NULL` gesetzt, und `retain_until` wird `RecordRetainUntil(Jahr von date)`. Das Prüfprotokoll erhält `INBOX_DECIDED` mit Detail `UNLINKED` (neu in der erlaubten Liste in `audit.go`). Das Objekt ist `source/id/rev`, ohne Buchung, Betrag und Text.
  Fehler: `ErrNotFound`, `ErrRestoreUnconfirmed`, `*UnlinkError{Err: ErrNotMatched}` und `*UnlinkError{Err: ErrNotUnlinkable, Why}`.
  `InboxProposal` erhält das Feld `unlink *string`: `nil`, wenn die Zeile nicht `MATCHED` ist, sonst `"ok"` oder den Grund.
- **Migration `0026_ledger_inbox_unlink.sql`:** Den Trigger `ledger_inbox_decided` (0020) neu anlegen. Bisherige Regel: Eine `BOOKED`- oder `MATCHED`-Zeile bleibt fest, nur `decided_by_sub` darf geleert werden. Ausnahme jetzt: genau der Übergang `MATCHED` → `NEW`, bei dem `entry_id`, `decided_at`, `decided_by_sub` und `reason` `NULL` sind, es keine höhere Revision gibt und keine Zeile mit `reverses = OLD.id` derselben Quelle. `BOOKED` bleibt ohne Ausnahme fest. Der Trigger `ledger_sources_fixed` (0024) bleibt unverändert.
- **API:** `POST /api/inbox/{n}/unlink`. Der Body wird nicht gelesen (wie bei `reopen`). Nötig sind `finanzen.lesen` und `finanzen.buchen`, Teilkassen bekommen `partialDeny`. Antworten:
  - `200` mit `InboxDecision`
  - `404`
  - `409 not_matched`
  - `409 not_unlinkable` mit `why`
  - `409 restore_unconfirmed` (wie bisher)
- **Stichtag:** Ist danach keine Zeile der Quelle mehr `BOOKED` oder `MATCHED`, lässt sich der Stichtag wieder ändern. Das folgt schon aus Trigger 0024 und `ChangeCutoff`. Nach einem Storno bleibt er dagegen fest. Begründung: Beim Storno stehen im Kassenbuch eine Buchung und ihr Storno mit `ledger_ref` der Quelle, die Historie hat also den Stichtag benutzt. Nach dem Lösen ist dagegen nichts der Quelle im Kassenbuch, und der Zustand ist derselbe wie vor dem Verknüpfen.
- **Oberfläche** (`components/inbox-entry.tsx`, `api`, `locales/de.json` und `en.json`): Auf der Seite eines verknüpften Vorschlags gibt es den Abschnitt „Verknüpfung lösen“, nur für Lesen+Buchen. Er enthält einen Knopf und eine Rückfrage. Ist Lösen nicht möglich, steht dort statt des Knopfs der Grund (`inbox.unlink.why.*`). Nach Erfolg zeigt die Seite den Vorschlag offen, mit der Meldung „Der Vorschlag steht wieder unter „Offen“.“ Die Fehler `not_matched` und `not_unlinkable` stehen in `inbox-error.tsx` und laden die Seite neu.
- **Texte ersetzen:** `inbox.link.final` lautet jetzt: „… gilt als erledigt durch Beleg {{docNo}}. War das ein Irrtum, kannst du die Verknüpfung auf der Seite des Vorschlags wieder lösen.“ Angepasst werden auch `inbox.link.cutoff`, `inbox.cutoff.fixed`, die beiden Stichtag-Texte im Assistenten (de.json ~2137/2145) und `reopen.beforeCutoffFixed`. Neue Aussage zum Stichtag: „Solange ein Vorschlag dieser Quelle gebucht oder verknüpft ist, steht der Stichtag fest, nach einem Storno weiterhin.“
- **Hilfe** (`docs/hilfe/{de,en}/finanzen-eingangskorb-verknuepfen.md`): Die Zeilen 9 und 11 werden ersetzt, und ein neuer Abschnitt „Verknüpfung lösen“ kommt dazu. Er sagt, wann Lösen geht und warum nicht, was mit der Buchung und dem Stichtag passiert und wie man bei einem abgeschlossenen Jahr vorgeht: Jahr wieder öffnen. Den Abschnitt „Stichtag“ in `finanzen-eingangskorb.md` angleichen. Jede Seite bleibt bei höchstens 60 Zeilen.
- **Doku:** `docs/finanzen-verfahren.md` Abschnitt 17 bekommt bei „Verknüpfen“ den Satz zum Lösen, die API-Tabelle, Prüfprotokoll `UNLINKED`, „Stichtag ändern“ und einen Eintrag in der Versionstabelle. Dazu kommt `docs/datenschutz/finanzen.md` (`ledger_inbox_decided_by`: beim Lösen sofort geleert). `module.json` erhält die Version **2026.11.65**.

## Nicht im Umfang
- Buchen zurücknehmen. Dafür bleibt das Storno im Kassenbuch der Weg.
- Lösen mehrerer Vorschläge auf einmal.
- Eine Liste „verknüpft statt gebucht“ für die Kassenprüfung.
- Änderungen an Abstimmung (F8-iv), Abschlussprüfung (F8-v) und Vier-Augen.
- Ein neues Recht.

## Akzeptanzkriterien
1. Store-Tabellentest: Eine `MATCHED`-Zeile wird `NEW`. Danach sind `entry_id`, `decided_at`, `decided_by_sub` und `reason` leer, `retain_until` ist 31.12. Jahr+10, und es gibt genau eine Protokollzeile `INBOX_DECIDED`/`UNLINKED` ohne Betrag, Text oder Buchungskennung. Die Buchung ist byte-gleich und lässt sich danach mit dieser oder einer anderen Zeile neu verknüpfen.
2. Store-Tabellentest der Ablehnungen: Es kommt jeweils die erwartete Antwort, und die Zeile bleibt unverändert.
   - höhere Revision: `newer_rev`
   - Storno der Quelle, auch ein `SUPERSEDED`: `reversed`
   - Jahr des Eintrags abgeschlossen: `closed_year`
   - Jahr der Buchung abgeschlossen: `closed_year`
   - Zeile `BOOKED`, `NEW`, `IGNORED` oder `SUPERSEDED`: `ErrNotMatched`
   - zweites Lösen: `ErrNotMatched`
   - Wiederherstellung unbestätigt: `ErrRestoreUnconfirmed`
3. Verknüpftes Storno der Quelle lösen: Die Zeile ist wieder ein offener Storno-Vorschlag mit `reverse` auf dieselbe Buchung, und `InboxCandidates` liefert wieder genau das gebuchte Storno.
4. Trigger-Test (SQL direkt): `BOOKED` → `NEW` wird abgelehnt. Ebenso abgelehnt werden `MATCHED` → `NEW` mit gesetztem `entry_id`, mit `decided_by_sub` oder bei vorhandener höherer Revision oder Storno-Zeile, außerdem `MATCHED` → `IGNORED`. Der erlaubte Übergang geht durch.
5. Stichtag: Nach dem Lösen der einzigen Verknüpfung einer Quelle ist `cutoff_fixed` false, und `ChangeCutoff` stuft die gelöste Zeile wie eine frisch abgeholte ein (Fall in `TestCutoffLikeFresh`). Eine Quelle mit einer stornierten `BOOKED`-Zeile bleibt fest.
6. Wettläufe (Tests): Lösen und dann neue Revision derselben Kennung abholen ergibt die gelöste Zeile `SUPERSEDED`/`new_rev`. Erst abholen, dann lösen ergibt `newer_rev`. Lösen und dann Abschlussprüfung: `inbox_clear` nennt die Zeile. Erst abschließen, dann lösen: `closed_year`.
7. API: Die Routentabelle verlangt Lesen+Buchen. Teilkasse, nur Lesen und nur Buchen bekommen 403, und es gibt die Fehlercodes aus „Umfang“. `GET /api/inbox/{n}` liefert `unlink` (`null`, `"ok"` oder einen Grund). Im Log stehen keine Inhalte der Zeile.
8. Oberfläche (vitest): Der Abschnitt erscheint nur bei `MATCHED` mit Lesen+Buchen. Die Rückfrage nennt den Beleg und sagt, dass die Buchung bleibt und der Vorschlag wieder unter „Offen“ steht. Jeder Grund hat einen eigenen Text. Kein Text enthält mehr „lässt sich nicht zurücknehmen … Verknüpfung bleibt“, und alle neuen Schlüssel gibt es in de und en.
9. Browserprüfung (`./scripts/browsercheck`, Sperre `finanzen-inbox`, ohne `route.fetch`): verknüpfen, dann lösen, danach steht die Zeile unter „Offen“. Bei einer Zeile mit neuerer Revision im Testkern erscheint der Grund statt des Knopfs. Geprüft wird bei 360 px und Desktop, hell und dunkel, mit axe ohne Befund.
10. Doku und Hilfe sind wie im Umfang angepasst, jede Hilfeseite hat höchstens 60 Zeilen, `./scripts/check` ist grün, und die Version ist 2026.11.65.

## Sicherheit & Datenschutz
- **Rechte:** Lesen+Buchen wie beim Verknüpfen, Teilkassen nichts. Es gibt kein neues Recht.
- **Kein Vier-Augen.** Lösen bucht nichts und ändert keine Buchung, es stellt nur den offenen Vorschlag wieder her. Das ist weniger als das Verknüpfen selbst, das ebenfalls ohne Freigabe geht. Eine Kontrolle umgeht es nicht: Ein Storno bleibt Storno, gebuchte Zeilen bleiben fest, und im abgeschlossenen Jahr ist Lösen gesperrt. Dass der Stichtag wieder änderbar wird, gibt keine neue Macht. Dieselbe Person konnte ihn vor der ersten Entscheidung ebenso ändern, und jede Änderung steht als `CUTOFF` im Protokoll.
- `decided_by_sub` wird sofort geleert. Wer gelöst hat, steht nur im Prüfprotokoll, wie bei `reopen`. Export, Erase und Records bleiben unverändert, die Datenschutzdoku wird ergänzt.
- **Frist:** Lösen geht, solange die Zeile besteht und die Bedingungen gelten, praktisch also bis zum Abschluss des Jahres. Danach gilt die Frist von `NEW` (31.12. + 10 Jahre).
- Die Modulgrenze bleibt unberührt, es gibt keinen Aufruf beim Kern oder bei der Quelle.

## Bedienung
- Der Abschnitt hat die Überschrift „Verknüpfung lösen“. Hinweis: „Dieser Vorschlag ist mit Beleg {{docNo}} verknüpft. War das ein Irrtum, löse die Verknüpfung.“ Knopf: „Verknüpfung lösen“. Daneben steht der Link „Hilfe zum Lösen“ als Text, nicht nur als Symbol.
- Rückfrage „Verknüpfung lösen?“: „Der Vorschlag steht danach wieder unter „Offen“. Die Buchung Beleg {{docNo}} im Kassenbuch bleibt unverändert. Du kannst den Vorschlag dann buchen, mit einer anderen Buchung verknüpfen oder ignorieren.“ Knöpfe: „Lösen“ und „Abbrechen“. Das ist kein Assistent, deshalb gibt es kein „Später“ oder „Jetzt nicht“.
- Gründe:
  - `newer_rev`: „Lösen geht nicht mehr: Die Quelle hat inzwischen eine neuere Fassung dieses Eintrags geliefert.“
  - `reversed`: „… Die Quelle hat diesen Eintrag storniert. Folge den Schritten zum Storno.“
  - `closed_year`: „… Das Geschäftsjahr ist abgeschlossen. Dafür muss es erst wieder geöffnet werden.“ mit Link zur Hilfe.
- Die Texte kommen ohne „Stand“ und „System“ aus und stehen über i18n in de und en. Sie verwenden nur Material-3-Tokens und brechen bei 360 px um.

## Vorbild
Übernommen wird „Ignorieren zurücknehmen“ aus F8-ii-b (`ReopenInbox`, `reopenWhy`, `proposalReopen`, `reopenFail`, Abschnitt in `inbox-entry.tsx`): dieselbe Form für Feld, Fehler, Protokoll und Leeren von `decided_by_sub`.

## Entscheidungen (nachträglich prüfen)
1. Lösen macht den Stichtag wieder änderbar, wenn keine Buchung oder Verknüpfung der Quelle bleibt. Ein Storno macht ihn nicht wieder änderbar. Begründung steht im Umfang. Die Alternative wäre eine neue Spalte „je entschieden“, die eine Migration bräuchte und keinen Nutzen hat.
2. Ein abgeschlossenes Jahr sperrt das Lösen, und zwar das Jahr des Eintrags oder das Jahr der Buchung. Der Grund: Abschluss und Abstimmung haben diesen Zustand festgehalten.
3. Ein verknüpftes Storno der Quelle und eine Zeile mit offenem Konflikt dürfen gelöst werden.
4. Die Buchungskennung steht nicht im Protokoll, wie schon bei `MATCHED`.
5. Der Endpunkt heißt `unlink`, und der Body wird nicht gelesen.

## Später
- Kassenprüfung: eine Liste „verknüpft statt gebucht“ mit dem Abstand in Tagen (Security-Review F8-iii-b), eventuell zusammen mit gelösten Verknüpfungen.
