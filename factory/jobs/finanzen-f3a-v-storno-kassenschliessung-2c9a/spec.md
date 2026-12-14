# Finanzen F3a-v: Storno auf einer geschlossenen Kasse sperren

## Ziel
Heute lässt sich die Rückbuchung einer geschlossenen Kasse stornieren. Das Storno bucht den Bestand in die inaktive Kasse zurück. Dort sieht ihn niemand mehr, denn Kassenbuch und Zählen zeigen nur aktive Kassen, und erst die Prüfliste des Jahresabschlusses bleibt daran hängen. Danach gilt eine Regel: **Auf eine geschlossene (inaktive) Barkasse wird nichts gebucht, auch kein Storno.** Wer stornieren muss, aktiviert die Kasse zuerst wieder (Entscheidung des Maintainers vom 2026-12-02: sperren wie die Übertragskorrektur).

## Umfang
Befund am Code (Stand 2026.11.71):
- Alle Stornowege laufen über `checkReverse` in `store/entries.go`: direkt (`ReverseEntry`), als Antrag unter Vier-Augen (`RequestReverse`, `approvals.go`) und beim Bestätigen (`reverse` in `approvals.go`). Das geführte Storno aus dem Eingangskorb ruft `POST /api/entries/{id}/reverse`, einen Sammelweg gibt es nicht. `checkReverse` prüft das Konto nicht auf „aktiv“ („the account may be inactive by now“).
- Andere Wege sind schon gesperrt: Buchung, Umbuchung (beide Hälften), Import, Eingangskorb und Buchen aus einem Entwurf laufen über `checkBooking` → `checkAccount` (`409 account_inactive`), die Zählung über `counts.go` (`account_inactive`).
- Inaktive Barkassen mit einem Bestand ungleich 0 gibt es schon. Sie entstehen durch ein Storno der Rückbuchung oder ein anderes Storno nach dem Schließen, und durch „Deaktivieren“ unter Konten, das den Bestand nicht prüft. Die Prüfliste nennt sie unter `cash_counted`, aber der Link „{Kasse} zählen“ führt in eine Sackgasse, denn eine inaktive Kasse lässt sich nicht zählen.
- „Kasse wieder öffnen“ heißt **Wieder aktivieren** (Einrichten → Konten, `PATCH /api/accounts/{id}`, unter Vier-Augen `ACCOUNT_CHANGE`/`ACTIVE`). `OPEN_CASH_BOX` legt dagegen immer eine neue Kasse an.

Gebaut wird:
1. **Store:** `ErrCashBoxClosed` in `checkReverse`. Ist eine der stornierten Buchungen (bei einer Umbuchung jede Hälfte) auf einem Konto `kind = 'CASH'` mit `active = 0`, wird abgelehnt. Die Prüfung kommt nach „Storno einer Stornobuchung“, „Übertragskorrektur“ und „schon storniert“ und vor den Jahres- und Tagesprüfungen. Damit gilt sie für alle drei Wege. Beim Bestätigen bleibt die Freigabe offen, wie bei jedem anderen Fehler des Stornos.
2. **API:** `409 cash_box_closed` (`server.go`, neben `carry_correction`). Der Code heißt bewusst nicht `cash_box_closing`: Er gilt für jede inaktive Barkasse, nicht nur für Rückbuchungen.
3. **Migration `0030_entries_no_reverse_closed_cash.sql`:** Trigger `entries_no_reverse_closed_cash` `BEFORE INSERT ON entries WHEN NEW.reverses_id IS NOT NULL AND EXISTS (… accounts … kind = 'CASH' AND active = 0)` mit `RAISE(ABORT, …)`. Er ist die zweite Linie hinter dem Go-Code, wie `entries_no_reverse_carry`. Er prüft nur neue Zeilen, also bricht die Migration an Bestandsdaten nicht ab. Liste in `store_test.go` ergänzen.
4. **Oberfläche Kassenbuch (`entry-list.tsx`, `ledger.tsx`):** Liegt die Buchung oder die andere Hälfte (`pair_account_id`) auf einer inaktiven Barkasse aus `accounts`, steht statt des Knopfs „Stornieren“ ein Hinweis, nach demselben Muster wie `reversePairForeign`. Er sagt: „Stornieren geht nicht: Die Kasse „{Name}“ ist geschlossen.“ Dann folgt der nächste Schritt: „Wer „Kasse einrichten“ hat, aktiviert sie unter Konten wieder. Danach stornieren und die Kasse neu zählen und schließen.“ Dazu kommen ein Link „Zu den Konten“ (`/accounts`) und ein HelpLink auf `finanzen-festkasse#storno`. Ist die Hälfte außerhalb der Teilkasse, bleibt der bisherige Hinweis.
5. **Fehlertexte (`lib/errors.ts`, de + en):** `cash_box_closed` sagt mit „du“, was zu tun ist: „Die Kasse ist geschlossen. Auf ihr wird nichts mehr gebucht, auch kein Storno. Lass sie unter Konten wieder aktivieren (Recht „Kasse einrichten“) und storniere danach.“ `cash_box_closed_approval` sagt: „Das Storno ließ sich nicht buchen: Die Kasse ist inzwischen geschlossen. Die Freigabe bleibt offen – lehne sie ab, oder lass die Kasse zuerst wieder aktivieren.“
6. **Prüfliste Jahresabschluss (`closing.tsx`):** Bei `cash_counted` zeigt eine inaktive Kasse statt „{Kasse} zählen“ den Text „{Kasse} ist geschlossen, hat aber laut Buch noch Bestand: wieder aktivieren, am 31.12. zählen, schließen“ mit einem Link zu `/accounts`. Das ist der sichtbare Hinweis für Bestandsdaten. Nichts wird still korrigiert.
7. **Doku:** In `docs/finanzen-verfahren.md` wird in R3-j „Ein Storno der Rückbuchung bleibt erlaubt“ ersetzt. Die Sperre wird bei Storno (Abschnitt 3) und in der Liste der Antragsprüfungen (Abschnitt 16) genannt. Die Hilfe `finanzen-festkasse` (de + en) bekommt den Abschnitt `#storno` „Nach dem Schließen stornieren“ mit drei Schritten: wieder aktivieren, stornieren, zählen und schließen. Die Seite bleibt bei höchstens 60 Zeilen.
8. Modulversion `2026.11.74`. Keine neuen Rechte, keine neuen Felder in der API.

## Nicht im Umfang
- Deaktivieren unter Konten mit einem Bestand ungleich 0 bleibt erlaubt, denn das ist keine Buchung. Die Prüfliste macht den Bestand sichtbar (Punkt 6).
- Die Übertragskorrektur des Jahresabschlusses bucht weiter auch auf eine inaktive Kasse. Sie gleicht nur den Vortrag an den gezählten Endbestand an. Der Trigger erfasst nur Stornos.
- Stornos auf inaktiven Bank- oder anderen Nicht-Bar-Konten.
- Der Chip „Kasse geschlossen“ im Kassenbuch entfällt: Geschlossene Kassen stehen nicht in den Chips, und der Hinweis am Knopf ersetzt ihn.

## Akzeptanzkriterien
1. **Store, tabellengetrieben:** Ein Storno wird mit `ErrCashBoxClosed` abgelehnt, und es entstehen weder eine Buchung, eine Belegnummer noch eine Zeile im Prüfprotokoll. Das gilt für die TRANSFER_OUT-Hälfte der Rückbuchung, für die TRANSFER_IN-Hälfte auf dem Zielkonto, für eine Ausgabe und eine Einnahme der Kasse vor dem Schließen und für eine von Hand deaktivierte Barkasse. Nach dem Wieder-Aktivieren geht dasselbe Storno durch.
2. **Vier-Augen:** `RequestReverse` auf eine geschlossene Kasse ergibt `ErrCashBoxClosed`, und es entsteht keine Freigabe. Bei einer offenen Freigabe, deren Kasse danach geschlossen wird, ergibt das Bestätigen `ErrCashBoxClosed`, und die Freigabe bleibt `PENDING`.
3. **Trigger:** Ein direkter `INSERT` einer Stornobuchung auf eine inaktive Barkasse scheitert (Store-Test über SQL). Eine gewöhnliche Buchung auf eine aktive Kasse und ein Storno auf einem inaktiven Girokonto bleiben unberührt.
4. **Migration:** Eine Datenbank im Stand 0029 enthält schon ein Storno der Rückbuchung, also eine inaktive Kasse mit Bestand. Die Migration auf 0030 läuft durch, die Zeilen bleiben unverändert, und die Hash-Kette bleibt intakt.
5. **Rückbuchung ins offene Vorjahr, danach Jahresabschluss (Store-Test):** Heute liegt im Jahr Y+1, Y ist offen. Die Kasse wird am 2.12.Y gezählt und geschlossen. Das Storno der Rückbuchung ergibt `ErrCashBoxClosed`. Der Abschluss von Y geht durch, `cash_counted` ist in Ordnung, und die Kasse wird mit 0 vorgetragen. Mit dem Bestand aus Kriterium 4 nennt `cash_counted` die inaktive Kasse.
6. **API:** `POST /api/entries/{id}/reverse` antwortet `409 {"error":"cash_box_closed"}`, ohne und mit Vier-Augen.
7. **Oberfläche (vitest, de + en):** Im Kassenbuch des Zielkontos zeigt die Rückbuchung den Hinweis mit Kassennamen, dem Link zu den Konten und dem HelpLink, aber keinen Knopf „Stornieren“. Die Fehlertexte beider Kontexte erscheinen. Die Prüfliste zeigt für eine inaktive Kasse den Text und den Link aus Punkt 6. `./scripts/browsercheck` ist grün bei 360 px, hell und dunkel.
8. **E2E (`flows/finanzen/festkasse.spec.ts` erweitern):** Nach dem Schließen zeigt das Kassenbuch des Zielkontos den Hinweis statt des Knopfs. Ein Aufruf über `pageFetch` ergibt die gewollte 409, erwartet mit `vos.expectAnswer`. Kein `route.fetch`, keine höheren Zeitlimits. Braucht ein Ablauf Vier-Augen, gilt die Sperrreihenfolge `finanzen-vorjahr-y1`, dann `FOUR_EYES`.

## Sicherheit & Datenschutz
Es gibt keine neuen Rechte, Daten oder Löschfristen. Die Sperre schließt den Weg, auf dem eine Person allein (ohne Vier-Augen) Bargeld in eine nicht mehr sichtbare Kasse verschiebt. Wieder aktivieren steht unter Vier-Augen schon unter `ACCOUNT_CHANGE`. Hinweis und Fehler nennen nur den Kassennamen, keine Personen. Der Trigger sichert gegen Fehler im Go-Code ab.

## Bedienung
Kein Assistent. Alle Texte laufen über i18n (de + en) und duzen. Der Hinweis erscheint vor dem Klick, nennt den Grund und den nächsten Schritt mit Link und sagt, wer das darf. Es gibt keine Fachbegriffe wie „inaktiv“ oder „Storno-Sperre“, die Kasse heißt „geschlossen“. Farben nur über Material-3-Tokens. Der Hinweis bricht bei 360 px um, ohne waagrecht zu scrollen.

## Vorbild
Die Sperre `carry_correction` (F4a-iii) mit `entries_no_reverse_carry` als zweiter Linie und dem Fehlertext für den Kontext `approval`.
