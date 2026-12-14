# Finanzen F3a-ii: Festkasse öffnen und schließen, Erinnerung an die Zählung

## Ziel
Für ein Vereinsfest braucht der Kassenwart heute vier Schritte mit zwei Rechten: Konto anlegen, Wechselgeld umbuchen, zählen, zurückbuchen und deaktivieren. Zählungen vergisst man leicht. Das merkt man erst an der roten Prüfliste beim Jahresabschluss (`cash_counted`). Danach öffnet und schließt der Kassenwart eine Festkasse in je einem Schritt, und die Kasse erinnert die zuständigen Rollen an fällige Zählungen.

**Schnitt (begründet):** Die drei Themen passen nicht in 12 AK. Festkasse und Erinnerung braucht eine Vereinskasse im Alltag bei jedem Fest und jeden Monat. Der Zeuge ist laut Konzept optional (Abschnitt 5, Ablauf 6). Er braucht vorher eine Entscheidung, wie die zweite Person erkannt wird, und berührt F4d. Deshalb kommt er in einen eigenen Job F3a-iii (siehe „Später“).

## Umfang
- **Kein neuer Kontotyp.** Eine Festkasse ist ein `CASH`-Konto mit dem Modus `OPEN_TILL`, also Tagesabschluss wie bei der Theke (Konzept Ablauf 6). Es braucht keine Kennzeichnung und keine Spalte. „Schließen“ geht für jede aktive Barkasse, auch für die Kasse einer aufgelösten Abteilung.
- **Öffnen** `POST /api/festkassen` mit `{code, name, default_area?, from_account_id, amount_cents, booked_on}` (Vorgabe für `default_area`: WGB). In einer Transaktion: `CreateAccount` (CASH/OPEN_TILL, ohne Anfangsbestand: ein fehlender Bestand gilt als 0) und die Umbuchung `from → neu` über den vorhandenen Umbuchungsweg. Dabei gelten alle Regeln wie bisher: `cash_negative` der Quelle, `year_closed`, `restore_unconfirmed`, `account_inactive`, `day_counted`, `late`, Belegnummern und Kette. Ins Prüfprotokoll kommen `ACCOUNT_CHANGED` (angelegt) und `ENTRY_BOOKED`. Antwort: Konto und Belegnummern. Mit `amount_cents = 0` entsteht nur das Konto.
- **Schließen** `POST /api/accounts/{id}/close` mit `{to_account_id, day}`. Bedingung: Die letzte Zählung der Kasse liegt am Tag `day`, und der Buchbestand am Ende von `day` ist gleich ihrem `counted_cents`. Nach der Zählung kam keine Buchung mehr (Vergleich über `after_seq`/Kette), und es gibt keine Buchung nach `day` (sonst `409 not_counted` bzw. `409 count_stale`). In einer Transaktion: Umbuchung des ganzen Bestands am Tag `day` auf `to_account_id` (entfällt bei Bestand 0), dann das Konto deaktivieren (`ACCOUNT_CHANGED` mit `DEACTIVATED`). Weitere Fehler: `400 invalid` (Zielkonto gleich Quelle, unbekannt), `409 account_inactive`, `409 not_cash`, `409 year_closed`, `409 restore_unconfirmed`. Wieder aktivieren geht wie bisher unter Einrichten.
- **Rechte:** Beide Routen verlangen `finanzen.einrichten` **und** `finanzen.buchen`. Das Konto anzulegen und zu deaktivieren ist Einrichten, die Umbuchung ist Buchen. Prüfung im Handler, Fehler `403`. In der Routentabelle `partialDeny`: Eine Teilkasse zählt ihre Festkasse, Öffnen und Schließen macht der Kassenwart. Die Umbuchung braucht ohnehin beide Konten.
- **Erinnerung** im täglichen Lauf (`daily`), neue Art `finanzen.count` („Barkasse zählen“ / „Count cash box“). Es gibt drei Anlässe, je aktive Barkasse:
  - `LEDGER`: 31 Tage nach der letzten Zählung, danach alle weiteren 31 Tage. Ohne Zählung gilt der erste Buchungstag oder der Jahresbeginn bei Anfangsbestand ≠ 0. Eine leere Kasse ohne Buchungen bekommt keine Erinnerung.
  - `OPEN_TILL`: Es gibt Buchungen an einem Tag D nach der letzten Zählung, und D liegt vor heute. Es kommt eine Erinnerung je erstem ungezähltem Tag D.
  - Jahresende: ab dem 27.12. einmal je Jahr für jede Barkasse mit Bestand ≠ 0, Text „bis 31.12. zählen“.

  Empfänger sind die Rolle `settings.notify_role` und jede Rolle der Teilkassen-Zuordnung des Kontos (`sub_cash_roles`), jeweils `to: {role}`. Der Titel nennt Kontocode und Kontonamen, der Text die Anzahl der Tage bzw. das Datum D. Beträge und Personen stehen nicht darin. Der Schlüssel ist `finanzen-count-<account-id>-<anlass>-<datum>`. Erst wenn alle Rollen mit `202` angenommen haben, merkt sich das Modul die Erinnerung; sonst versucht es der nächste Lauf wieder. Ohne Sender gibt es keine Erinnerung. Abschalten kann jedes Konto die Art in den Kern-Einstellungen; einen Schalter im Modul gibt es nicht.
- **Migration `0012_count_reminders.sql`:** `count_reminders(account_id, occasion LEDGER|TILL|YEAR_END, due_on, sent_at, PK(account_id, occasion, due_on))`, STRICT, ohne Personenbezug. Der Fristlauf löscht Zeilen nach 1 Jahr.
- **Manifest:** `provides.notifications` bekommt `finanzen.count` (eine Änderung an `provides`, also eine Zustimmung beim Update). Version `2026.11.27 → 2026.11.28`. `/vos/records` nennt `count_reminders` (Zweck Kassenführung, Frist 1 Jahr, keine Personendaten).
- **Oberfläche** (`web/finanzen`): Unter Einrichten → Konten gibt es den Dialog „Festkasse öffnen“ mit Name, Kürzel (Vorschlag `F<n>`), Bereich, Wechselgeld aus Kasse/Konto, Betrag und Tag. Danach ein Hinweis mit Link: „Wer führt die Festkasse? Teilkasse zuordnen“, der den vorhandenen Dialog öffnet. Nach dem Speichern einer Zählung zeigt die Seite „Kasse zählen“ den Knopf „Kasse schließen“ (nur mit beiden Rechten). Er öffnet einen Dialog mit Zielkonto (Vorgabe: Quelle der letzten Umbuchung hinein, sonst die erste aktive Barkasse) und nennt die Folgen: „bucht x € zurück und deaktiviert die Kasse“. Alle Texte de/en, Fehlercodes mit eigener Meldung.
- **Doku:** Hilfe `docs/hilfe/{de,en}/finanzen-zaehlen.md` bekommt die Abschnitte „Festkasse“ und „Erinnerung“, `finanzen-einrichten` einen Verweis. `docs/finanzen-verfahren.md` Abschnitt 11: Festkasse, Erinnerung (Satz „erinnert noch nicht“ ersetzen), Änderungstabelle.

## Nicht im Umfang
Zeuge der Zählung (F3a-iii), Vier-Augen (F4d), Kern-Migration, `url` in der Benachrichtigung (wie beim Monatsanker), Zuordnung einer Teilkasse beim Öffnen in derselben Anfrage, Erinnerung an einzelne Personen (`subject`), ein Schalter für Erinnerungen im Modul, eine eigene Kennzeichnung „Festkasse“ in Berichten.

## Akzeptanzkriterien
1. `POST /api/festkassen` legt Konto (CASH/OPEN_TILL, aktiv) und Umbuchung atomar an. Fehlt der Quelle Geld (`cash_negative`), ist das Jahr geschlossen, das Kürzel doppelt oder die Quelle inaktiv, entsteht weder Konto noch Buchung (Tabellentest, Kontoliste unverändert).
2. Das Wechselgeld steht als `TRANSFER_OUT`/`TRANSFER_IN` mit je eigener Belegnummer in der Kette. `GET /api/years/{y}/chain` meldet danach `complete`, die Zählvorschau der Festkasse nennt das Wechselgeld unter „Umbuchungen hinein“.
3. `POST /api/accounts/{id}/close` nach einer Zählung am Tag D bucht den gezählten Bestand auf das Zielkonto und deaktiviert die Kasse. Der Bestand ist danach 0, eine neue Buchung oder Zählung gibt `409 account_inactive`.
4. Schließen ohne Zählung am Tag D, mit einer Buchung nach der letzten Zählung oder nach D gibt `409 not_counted` bzw. `409 count_stale`. Mit Zielkonto gleich Quelle gibt es `400 invalid`. In allen Fällen bleibt alles unverändert.
5. Routentabelle und Rechte: Beide Routen geben ohne `finanzen.einrichten` oder ohne `finanzen.buchen` `403` und mit `finanzen.teilkasse` allein ebenfalls `403`, auch wenn die Festkasse der Teilkasse zugeordnet ist (Tabellentest je Route).
6. Jahresende: Eine offene Festkasse mit Bestand ≠ 0 ohne Zählung am 31.12. lässt `cash_counted` in der Prüfliste rot. Eine geschlossene (Bestand 0, deaktiviert, mit Buchungen im Jahr) geht in den Abschluss und wird mit 0 vorgetragen. Test über den echten Abschluss.
7. Erinnerung `LEDGER`: Eine Kasse mit letzter Zählung vor 31 Tagen erzeugt genau eine Benachrichtigung `finanzen.count` an `notify_role`. Ein zweiter Lauf am selben Tag und an den Folgetagen erzeugt keine weitere, erst wieder 31 Tage später (Test mit Fake-Uhr und Fake-Notifier).
8. Erinnerung `OPEN_TILL`: Eine Buchung an Tag D ohne spätere Zählung erzeugt am Folgetag eine Benachrichtigung, eine Zählung am Tag D verhindert sie. Eine leere Kasse ohne Buchungen und eine inaktive Kasse erzeugen keine.
9. Jahresende: Ab dem 27.12. kommt genau eine Erinnerung je Barkasse mit Bestand ≠ 0 und Jahr.
10. Empfänger und Inhalt: Eine Kasse mit zwei Teilkassen-Rollen geht an drei Rollen. Bei einer Antwort ≠ `202` schreibt das Modul keine Zeile in `count_reminders`, und der nächste Lauf sendet erneut mit demselben Schlüssel. Ohne Sender gibt es nichts. Titel, Text, Schlüssel und Logzeilen enthalten keine `sub`, Namen von Personen oder Beträge (Test prüft die gesendeten Felder).
11. Manifest mit `finanzen.count` und Version `2026.11.28` besteht `vos module validate`. `/vos/records` nennt `count_reminders`. Der Fristlauf löscht Zeilen, die älter als 1 Jahr sind. `./scripts/check` ist grün.
12. Oberfläche: Die Dialoge „Festkasse öffnen“ (Einrichten → Konten) und „Kasse schließen“ (nach der Zählung) funktionieren mit Fehlermeldungen je Code und sind bei fehlendem Recht unsichtbar. Alle Texte sind de/en über i18n, vitest für Vorschlag Kürzel/Zielkonto. `./scripts/browsercheck` ist ohne Befund (360 px, hell/dunkel, axe), die Hilfe de/en ist ergänzt.

## Sicherheit & Datenschutz
- Neue Daten: `count_reminders` (Konto-ID, Anlass, Tag) ohne Personenbezug, Frist 1 Jahr. Konto und Buchungen folgen den bestehenden Fristen (31.12. + 10 Jahre). `/vos/export` und `/vos/erase` bleiben unverändert.
- In der Benachrichtigung stehen Kontocode und Kontoname, keine Beträge, keine Personen. Der Kern bewahrt sie 90 Tage auf. Die Hilfe sagt: „Kassennamen ohne Namen von Personen“. Eine Rolle bekommt nur Hinweise auf Konten, für die sie Notify-Rolle oder Teilkasse ist.
- Neue Routen sind fail-closed (`partialDeny`). Öffnen und Schließen sind Kontoänderungen und kommen später unter F4d. Bis dahin gilt: frische Bestätigung wie bei den anderen Einrichten-Aktionen, falls sie dort verlangt wird, und ein Eintrag im Prüfprotokoll.
- Logs enthalten nur Anzahlen und Status.

## Bedienung
Kein Assistent, sondern zwei Dialoge mit „Abbrechen“. Der Schließen-Dialog bestätigt die Folgen ausdrücklich. Handy zuerst, Material-3-Tokens aus `web/ui`.

## Vorbild
Der Monatsanker in `finanzen/internal/daily` (Sende-Status, Wiederholung mit gleichem Schlüssel) und die Bescheid-Erinnerung in `spenden/internal/daily` (Rolle aus den Einstellungen) – übernommen: Zustand im Modul, Schlüssel ohne Personenbezug. Die Kassenpraxis vieler Vereine: Festkasse mit Wechselgeld vom Hauptkassierer, Rückgabe nach Abschlusszählung.

**Mensch-Prüfpunkte (Vorschlag, vor Merge bestätigen):**
- **R3-h** Rhythmus: `LEDGER` alle 31 Tage und ab 27.12., `OPEN_TILL` am Tag nach einem ungezählten Buchungstag. Hinweis: Tage mit Thekenbetrieb ganz ohne Buchung erkennt das Modul nicht.
- **R3-i** Empfänger: Notify-Rolle plus Teilkassen-Rollen der Kasse.
- **R3-j** Öffnen/Schließen nur mit Einrichten + Buchen. Die Teilkasse zählt nur. Schließen setzt eine Zählung am Schließtag voraus und bucht den gezählten Bestand vollständig zurück.

## Später
- **F3a-iii Zeuge der Zählung** (Vorschlag R3-k, Mensch-Prüfpunkt): optional, ohne Betragsgrenze, weil das Konzept keine nennt. Die zweite Person bestätigt in ihrer eigenen Sitzung („Ich habe die Zählung … gesehen“). Gespeichert wird `witness_sub`, ohne Mitgliederverzeichnis und ohne neues Recht `core.members.read`. Frist wie Zählungen, `/vos/export` listet sie, `/vos/erase` behält sie (`retained`). Die Prüfseite zeigt `witness`, `differences` und das Feld. Das ersetzt keine Freigabe nach F4d.
- Teilkasse beim Öffnen gleich zuordnen, Kennzeichnung „Festkasse“ in Berichten, Erinnerungs-Link (`url`) auf die Zählseite, Kachel „Kasse zählen“ auf dem Schreibtisch.
