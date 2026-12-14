## Runde 1
Status: FERTIG
Commits:
- 9448e408 finanzen: open and close a fest cash box, remind to count
- 4e889902 finanzen: UI to open and close a fest cash box, docs
- b93143a1 finanzen: stop the reminder run when the core does not answer

Geändert:
- `modules/finanzen/internal/store/migrations/0012_count_reminders.sql` – neue Tabelle `count_reminders` (Konto, Anlass LEDGER|TILL|YEAR_END, Tag, sent_at; STRICT, WITHOUT ROWID, ohne Personenbezug).
- `modules/finanzen/internal/store/festkasse.go` – `OpenFestkasse` (Konto + Umbuchung über `s.book` in einer Transaktion), `CloseCashBox` (Prüfung letzte Zählung/after_seq/Bestand, Rückbuchung, Deaktivierung, `ACCOUNT_CHANGED/DEACTIVATED`), `DueCountReminders`, `MarkCountReminder`, `PurgeCountReminders`; Fehler `ErrNotCounted`, `ErrCountStale`.
- `modules/finanzen/internal/store/accounts.go` – `CreateAccount` in `createAccount(tx)` zerlegt, damit Öffnen eine Transaktion bleibt.
- `modules/finanzen/internal/api/server.go` – Routenfeld `allRights` (alle Rechte zusammen, fail-closed bei leerem Eintrag), zwei Routen mit `allRights: einrichten+buchen` und `partialDeny`, Fehlercodes `not_counted`/`count_stale`, Store-Interface.
- `modules/finanzen/internal/api/festkasse.go` – Handler `POST /api/festkassen`, `POST /api/accounts/{id}/close`.
- `modules/finanzen/internal/api/records.go`, `docs/datenschutz/finanzen.md` – Record `count_reminders` (keine Personen, 1 Jahr); R3-h/i/j als entschieden (2026-11-27); R3-d-Satz angepasst.
- `modules/finanzen/internal/daily/daily.go` – Erinnerungslauf `finanzen.count` mit Empfängern notify_role + Teilkassen-Rollen, Merken erst nach 202 aller Rollen, Abbruch bei Netzfehler; Fristlauf für `count_reminders`.
- `modules/finanzen/internal/fakecore/fakecore.go` – Antwortstatus je Rolle für Tests.
- `modules/finanzen/module.json` – `finanzen.count`, Version 2026.11.28; `README.md` – API, Täglicher Lauf, Stand.
- Tests: `store/festkasse_test.go`, `api/festkasse_test.go`, `daily/remind_test.go`, Anpassungen `daily_test.go` (Anker-Tests filtern nach Art), `store_test.go` (22 Tabellen).
- `web/finanzen/src/components/festkasse-dialog.tsx`, `close-box-dialog.tsx`, `pages/accounts.tsx`, `pages/count.tsx` – Dialoge; `lib/festkasse.ts` (+Test) Vorschlag Kürzel/Zielkonto, Formularprüfung; `lib/rights.ts` (+Test) `cashBox`; `lib/errors.ts` neue Codes und Kontext `close`; `lib/api.ts`, `types.ts`; Locales de/en; `test/fake-server.ts`; `festkasse.test.tsx`.
- `web/e2e/flows/finanzen/festkasse.spec.ts`, `docs/browserpruefung.md` – Browserablauf je Slot `F<slot>`.
- `docs/hilfe/{de,en}/finanzen-zaehlen.md` (Abschnitte Festkasse, Erinnerung), `finanzen-einrichten.md` (Verweis), `docs/finanzen-verfahren.md` (Abschnitt 11, Änderungsverzeichnis).

Prüfungen:
- `./scripts/check` – grün (`# skipped 0`, „all checks passed“).
- `./scripts/browsercheck --module finanzen` – grün (Exit 0), 60/60, neuer Ablauf `finanzen/festkasse` in allen vier Projekten grün, beim ersten Lauf (keine Wiederholung nötig).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Schlüssel weicht von der Spec ab:** `finanzen-count-<konto>-<ledger|till|year_end>-<tag>-<rolle>`. Der Kern entdoppelt nur nach `(source, key)` (`core/internal/notify/notify.go`, `notification_keys`). Mit einem Schlüssel für alle Rollen käme die Erinnerung nur bei der ersten Rolle an. Rollen-IDs sind keine Personendaten. Mit dem Rollen-Suffix ist eine Wiederholung nach Teilerfolg idempotent: Der Kern verwirft die Rollen, die er schon angenommen hat. Höchstlänge 104 von 128 Zeichen.
- **Rechte in der Routentabelle statt im Handler:** Die Tabelle konnte „beide Rechte“ nicht ausdrücken. Dafür gibt es jetzt `allRights` in `route.allows`. Die Prüfung läuft dadurch vor dem Body-Parsing und ist durch Tabellentests je Route abgedeckt (`TestFestkasseRights`). Getestet sind einrichten allein, buchen allein, alle anderen Rechte, Teilkasse auf eigener Festkasse und Teilkasse+lesen.
- **Frische Bestätigung:** Keine Einrichten-Aktion im Modul verlangt eine (kein `auth_time`/reauth im Modul). Öffnen und Schließen halten es deshalb gleich: keine Bestätigung, aber Einträge im Prüfprotokoll (`ACCOUNT_CHANGED CREATED/DEACTIVATED`, `ENTRY_BOOKED`).
- **Schließen-Prüfung:** Die Zählung und ihre eigene TAKINGS-/Differenzbuchung (`entry_id`) zählen nicht als „spätere Buchung“. `count_stale` kommt bei jeder anderen Buchung der Kasse mit `chain_seq > after_seq` im Jahr der Zählung, bei `booked_on > day` (jedes Jahr) und wenn der Bestand nicht `counted_cents` ist. Bei Bestand 0 entfällt die Buchung, das Zielkonto muss trotzdem existieren und aktiv sein.
- **Erinnerung LEDGER:** Der Text nennt die Tage ab Basis bis zum Fälligkeitstag (31·k). Damit bleibt der Inhalt bei einer Wiederholung mit gleichem Schlüssel gleich. TILL: erster Buchungstag nach der letzten Zählung, der vor heute liegt. YEAR_END: entfällt, wenn am 31.12. schon gezählt ist. Nach dem Fristlauf (1 Jahr) kann eine TILL-Erinnerung für einen seit über einem Jahr ungezählten Tag einmal neu kommen. Das ist gewollt, denn der Tag ist dann immer noch ungezählt.
- **Kern-Ausfall:** Bei einem Netzfehler bricht der Lauf ab. Er wartet dann nicht für jede Erinnerung auf das Zeitlimit und merkt sich nichts. Der Lauf läuft wie bisher in `go daily.Loop` nach dem Start des Servers und blockiert den Start nicht.
- **Oberfläche:** Die Meldungen liegen im Zustand der Seite (`accounts.tsx`, `Counted`) und überleben das Neuzeichnen. Beide Dialoge senden mit async/await genau einmal (`sending`-Ref). „Kasse schließen“ steht nur auf der Seite nach dem Speichern einer Zählung, mit beiden Rechten (`permissions.cashBox`). Das Zielkonto schlägt die Seite aus der ersten Seite des Kassenbuchs der Kasse vor (`pair_account_id` des letzten `TRANSFER_IN`).
- **Browserablauf:** Je Slot eigene Kasse `F<slot>`, Wechselgeld aus `K1`, Rückbuchung nach `K1`. Kein anderer Ablauf prüft den Bestand von `K1` oder die Zahl der Konten, Kai bekommt die Kasse nicht zugeordnet.

### Wortlaute für den Mensch-Prüfpunkt (de, wörtlich)

**Dialog „Festkasse öffnen“** (Einrichten → Konten, Knopf „Festkasse öffnen“):
- Titel: „Festkasse öffnen“
- Einleitung: „Legt eine Barkasse als offene Ladenkasse an und bucht das Wechselgeld in einem Schritt um. Nach dem Fest zählst du die Kasse und schließt sie.“
- Hilfelink: „Was ist eine Festkasse?“
- Name – Hinweis: „Wofür die Kasse ist, z. B. „Sommerfest 2026“. Kassennamen ohne Namen von Personen.“
- Kürzel – Hinweis: „Vorschlag; steht vor jeder Belegnummer der Kasse, z. B. F1-2026-0001.“
- Bereich – Hinweis: „Vorschlag für die Buchungen der Kasse. Der Verkauf von Speisen und Getränken auf einem Fest ist meist wirtschaftlicher Geschäftsbetrieb.“
- Wechselgeld aus – Hinweis: „Aus dieser Kasse oder von diesem Konto kommt das Wechselgeld.“ (leere Option „Bitte wählen“)
- Wechselgeld – Hinweis: „Leer oder 0: Die Kasse wird ohne Wechselgeld angelegt.“
- Tag – Hinweis: „Tag der Umbuchung, nicht in der Zukunft.“
- Knöpfe: „Abbrechen“, „Öffnen“
- Feldfehler: „Bitte wählen, woher das Wechselgeld kommt.“, „Bitte einen Tag bis heute wählen.“ (dazu die vorhandenen Texte für Name, Kürzel und Betrag)
- Meldung danach: „Festkasse {{code}} geöffnet, {{amount}} Wechselgeld umgebucht (Beleg {{docNo}}).“ bzw. ohne Betrag „Festkasse {{code}} geöffnet.“
- Hinweis danach: „Wer führt die Festkasse?“ mit Knopf „Teilkasse zuordnen“

**Bestätigung „Kasse schließen“** (nach dem Speichern einer Zählung):
- Abschnitt: Überschrift „Kasse schließen“, Text „Ist die Kasse fertig, etwa nach dem Fest? Nach dieser Zählung kannst du sie schließen.“, Knopf „Kasse schließen“
- Dialogtitel: „Kasse {{code}} schließen“
- Folgen: „Das bucht {{amount}} auf {{target}} zurück und deaktiviert die Kasse. Danach wird auf ihr nicht mehr gebucht oder gezählt; wieder aktivieren geht unter Einrichten → Konten.“
- Folgen bei Bestand 0: „Die Kasse ist leer, es wird nichts gebucht. Sie wird deaktiviert; danach wird auf ihr nicht mehr gebucht oder gezählt. Wieder aktivieren geht unter Einrichten → Konten.“
- Auswahl: „Zurück auf“; ohne Ziel: „Es gibt kein anderes aktives Konto, auf das der Bestand zurückgehen kann.“
- Hilfelink: „Wie schließe ich eine Kasse?“
- Knöpfe: „Abbrechen“, „Schließen“
- Meldung danach: „Kasse {{code}} geschlossen: {{amount}} auf {{target}} zurückgebucht, die Kasse ist deaktiviert.“ bzw. „Kasse {{code}} geschlossen und deaktiviert.“

**Benachrichtigungen** (`finanzen.count`, Titel bei allen drei: „Barkasse zählen: <Kürzel> <Name>“):
- LEDGER: „Die Kasse wurde seit {n} Tagen nicht gezählt. Bitte zählen und die Zählung in der Vereinskasse speichern.“
- TILL: „Am TT.MM.JJJJ wurde in der Kasse gebucht, aber nicht gezählt. Bitte die Zählung für diesen Tag nachholen.“
- Jahresende: „Bis 31.12. zählen: Der Jahresabschluss braucht für jede Kasse mit Bestand eine Zählung am 31.12.JJJJ.“

**Benachrichtigungsart** (Update-Zustimmung der Administration und Einstellungen der Person): Name „Barkasse zählen“ / en „Count cash box“. Eine Beschreibung je Art kennt `provides.notifications` nicht (nur `kind` und `name`). Die Administration sieht beim Update also nur den Namen.

**Fehlertexte (neu)**:
- `not_counted`: „Schließen geht nur nach einer Zählung am selben Tag: Die letzte Zählung der Kasse muss am Schließtag liegen. Bitte zuerst zählen.“
- `count_stale`: „Nach der Zählung wurde auf der Kasse noch gebucht. Bitte die Kasse noch einmal zählen und dann schließen.“
- `invalid` im Schließen-Dialog: „Bitte ein anderes aktives Konto wählen, auf das der Bestand zurückgeht.“
- Weiter genutzt, mit vorhandenen Texten: `cash_negative`, `code_exists`, `account_inactive`, `year_closed`, `year_not_open`, `restore_unconfirmed`, `day_counted`, `not_cash`, `unknown_account`.

**Buchungstexte (Aufzeichnung, nur deutsch):** „Wechselgeld <Name>“ und „Kassenbestand bei Schließung <Name>“.

## Runde 2
Status: FERTIG
Commits: 67445a3e finanzen: close a cash box from its cash book, clearer texts and help

Geändert:
- `web/finanzen/src/components/close-box.tsx` (neu) – `CloseBoxSection` (Abschnitt „Kasse schließen“: Knopf mit Dialog, wenn eine passende Zählung da ist, sonst Satz + Link „Zur Zählung“; offline Knopf gesperrt mit `aria-describedby` auf eigene Erklärung), `useCloseCount` (letzte Zählung aus Vorschau `last_counted_on` + Zählliste; passt, wenn sie die neueste ist und der Bestand heute noch `counted_cents` ist), `LedgerCloseBox` fürs Kassenbuch.
- `web/finanzen/src/pages/ledger.tsx` – Abschnitt unten im Kassenbuch einer Barkasse (mit beiden Rechten, nur wenn es ein anderes aktives Konto gibt); nach dem Schließen wechselt das Kassenbuch auf das Zielkonto, die Meldung bekommt den Fokus.
- `web/finanzen/src/pages/count.tsx` – nutzt `CloseBoxSection`; nach dem Schließen Meldung mit Fokus und Link „Zum Kassenbuch“ (Zielkonto). Dabei gefunden und behoben: Nach dem Schließen fiel die Seite „Gezählt“ auf die erste aktive Kasse zurück (Überschrift zeigte „B1 · Barkasse“ statt der geschlossenen Kasse); jetzt nimmt sie das Konto der Zählung aus der Kontenliste (auch inaktiv).
- `web/finanzen/src/components/message.tsx` – optional `focus` (Live-Region mit `tabIndex=-1` nimmt den Fokus) und `children` (z. B. Link zum nächsten Schritt); bisherige Aufrufe unverändert.
- `web/finanzen/src/components/close-box-dialog.tsx` – Text nennt Tag und „gezählten Bestand“, Satz „Unterschied schon gebucht (Beleg …)“, wenn die Zählung gebucht hat; bei `not_counted`/`count_stale` Link „Zur Zählung“ (nur aus dem Kassenbuch); `onDone` liefert das Zielkonto; Hilfelink `finanzen-festkasse#schliessen`.
- `web/finanzen/src/components/festkasse-dialog.tsx` – Bereich unter „Weitere Angaben (Bereich: …)“ als Auswahlknöpfe (`Choice`), bricht bei 360 px um; Hilfelink `finanzen-festkasse#schritte`.
- `web/finanzen/src/pages/accounts.tsx` – Hinweis zu den Rechten für Personen ohne `cashBox`.
- `web/finanzen/src/locales/{de,en}.json` – neue/geänderte Texte (Liste unten).
- `web/finanzen/src/festkasse.test.tsx` – Fokus und Link nach dem Schließen, Kasse bleibt in der Überschrift; Kassenbuch: Schließen einen Tag nach der Zählung (Body `day` = Zähltag), Hinweis ohne Zählung, Hinweis nach Bestandsänderung, Link bei `count_stale`, unsichtbar ohne Einrichten; Rechtehinweis; Bereich als Auswahlknopf.
- `web/e2e/flows/finanzen/festkasse.spec.ts`, `docs/browserpruefung.md` – Hinweis „erst zählen“ im Kassenbuch vor der Zählung, „Weitere Angaben“ aufklappen, neue Hilfeanker, Text mit Tag, Fokus auf der Meldung, Link „Zum Kassenbuch“, Überschrift bleibt bei der geschlossenen Kasse.
- `docs/hilfe/{de,en}/finanzen-festkasse.md` (neu, 30 Zeilen) – Schritte 1–4, Schließen, Nächstes Fest, Wer darf was; `finanzen-zaehlen.md` – Abschnitt Festkasse nur noch Verweis, Erinnerung um Mehrfachrollen und Deaktivieren ergänzt; `finanzen-einrichten.md` – Link auf die neue Seite; `docs/hilfe/hilfe_test.go` – Pflichtabschnitte und Seitenliste.
- `modules/finanzen/internal/daily/daily.go`, `remind_test.go` – Texte TILL und Jahresende; `TestCountReminderMidnight` (26.12. 22:30 UTC keine, 23:30 UTC = 27.12. Berlin eine Jahresend-Erinnerung).
- `modules/finanzen/internal/api/server_test.go` – drei `allRights`-Zeilen in `TestRouteAllows`.

Prüfungen:
- `./scripts/check` – grün (`# skipped 0`, „all checks passed“), auf dem committeten Stand.
- `./scripts/browsercheck --module finanzen` – grün (Exit 0), 60/60. Ein Zwischenlauf war rot (4×, nur `finanzen/festkasse`): mein Ablauf suchte den Bereich-Auswahlknopf im zugeklappten „Weitere Angaben“. Ablauf korrigiert (aufklappen), danach zwei Läufe grün, der letzte auf dem committeten Stand beim ersten Versuch; keine Zeitüberschreitung.

Review-Punkte:
- UI 1 (mittel, Fokus nach Schließen): behoben – Meldung (`role=status`, `tabIndex=-1`) bekommt den Fokus, darin Link „Zum Kassenbuch“; im Kassenbuch ebenso Fokus auf die Meldung, Seite zeigt das Zielkonto.
- UX 1 (mittel, Auffindbarkeit): behoben – Abschnitt „Kasse schließen“ unten im Kassenbuch jeder aktiven Barkasse (beide Rechte), mit Knopf nur bei passender Zählung, sonst Satz + „Zur Zählung“. Keine Server-Änderung: Vorschau (`last_counted_on`, `book_cents`) und Zählliste reichen. Fehlertexte ohne „Schließtag“, mit Link zur Zählung.
  - **Abweichung vom vorgeschlagenen Wortlaut, begründet:** „Zum Schließen muss die Kasse heute gezählt sein“ stimmt am Server nicht. `CloseCashBox` verlangt, dass die letzte Zählung am Tag `day` liegt, danach nichts gebucht wurde und `day` nicht in der Zukunft liegt; die Oberfläche schickt den Tag der Zählung. Man kann also auch am nächsten Tag schließen, die Rückbuchung trägt das Datum der Zählung. Die Fachregel (Zählung am Schließtag = Buchungstag der Rückbuchung) bleibt unverändert. Deshalb: „Zum Schließen muss die Kasse gezählt sein …“ und im Dialog „… am {{day}} …“.
  - Grenze der Vorschau: Die Oberfläche erkennt eine spätere Buchung nur, wenn sie den Bestand ändert (oder eine neuere Zählung existiert). Bucht jemand nach der Zählung z. B. +10/−10, bietet sie den Knopf an, der Server antwortet `count_stale`, der Dialog zeigt den Text und „Zur Zählung“.
- UX 1c / 5 (Differenz): behoben – Server bucht `p.BookCents` und verlangt `BookCents == counted_cents`; die Zählung hat ihre Differenz/Tageslosung vorher gebucht. Text: „Das bucht den gezählten Bestand von … am … zurück“, plus „Den Unterschied zum Kassenbuch hat die Zählung schon gebucht (Beleg …)“, wenn die Zählung einen Beleg hat.
- UX 2 (mittel, Hilfe): behoben – eigene Seite `finanzen-festkasse` (de/en) mit nummerierten Schritten, Abschnitt „Nächstes Fest“ (neue Festkasse je Fest, Belege/Zählungen bleiben, wieder aktivieren als Möglichkeit); 60-Zeilen-Grenze in `finanzen-zaehlen` hätte nicht gereicht.
- UI 2 / UX 3 (niedrig, nur ein Recht): behoben – Hinweis unter Einrichten → Konten, Abschnitt „Wer darf was“ in der Hilfe. Im Kassenbuch bewusst kein Hinweis für Personen nur mit Buchen (wäre auf jeder Kasse Rauschen).
- UI 3 (niedrig, offline): behoben – eigener Satz, per `aria-describedby` am gesperrten Knopf.
- UI 4 / UX 4 (niedrig, Bereich 360 px, Fachbegriffe): behoben – Bereich unter „Weitere Angaben“ als Auswahlknöpfe (Text bricht um), Einleitung erklärt „offene Ladenkasse“; „wirtschaftlicher Geschäftsbetrieb“ erklärt die Hilfe („steuerlich wie ein Geschäft“, Link auf `finanzen#bereich`).
- UI 5 (niedrig, Einleitung): teilweise – durch das Einklappen des Bereichs steht weniger vor den Feldern; Einleitung bleibt zwei Sätze (erklärt jetzt den Begriff).
- UX 6 (niedrig, Benachrichtigungstexte): behoben – TILL „… in der Vereinskasse nachholen“, Jahresende nach Vorschlag; Hilfe sagt, wo man abschaltet (eigene Einstellungen von VereinOS) und dass Mehrfachrollen doppelt bekommen können.
- UX 7 (niedrig, Beschreibung der Benachrichtigungsart): nicht erledigt, siehe unten.
- UX 8: keine Änderung nötig.
- Security 1 (niedrig): behoben – drei Zeilen in `TestRouteAllows`.
- Code 1 (niedrig, LEDGER-Erinnerung bei Bestand 0): Hilfe ergänzt („nicht mehr gebrauchte Kasse deaktivieren, dann keine Erinnerung“); Regeländerung R3-h nicht gemacht (Mensch entscheidet).
- Code 2 (niedrig, Mehrfachrollen/7-Tage-Entdopplung): Satz in der Hilfe; Verhalten unverändert.
- Code 3 (niedrig, Zeitzone): behoben – `TestCountReminderMidnight`.
- Code 4 (niedrig, `inTx` für Lesen): nur zur Kenntnis, unverändert.

Nicht erledigt (niedrig):
- UX 7: `provides.notifications` kennt keine Beschreibung je Art; die Administration sieht beim Update nur „Barkasse zählen“. Braucht eine Erweiterung des Modul-Vertrags (Kern/sdk) → Folgeaufgabe.
- Code 1: Ausnahme „Bestand 0 und keine Buchung seit der letzten Zählung“ für LEDGER wäre eine Änderung von R3-h → Mensch.
- UX 3 (Teil): Verweis auf „Festkasse öffnen“ auch im Buchen-/Zählen-Bereich nicht gebaut; die Hilfe „Kasse zählen“ verweist auf die neue Seite.

Hinweise für Reviewer:
- Der Abschnitt „Kasse schließen“ steht unten im Kassenbuch **jeder** aktiven Barkasse mit Zählmodus, auch der Haupt-Barkasse (Spec: Schließen geht für jede aktive Barkasse). Ohne passende Zählung ist es nur ein Satz mit Link, kein Knopf. Er braucht zwei zusätzliche GETs (Vorschau heute, Zählliste des Zähljahres), nur mit beiden Rechten.
- `Message` hat zwei optionale Props; nur die beiden Schließen-Stellen nutzen `focus`. Der Fokus geht auf die Live-Region selbst (`outline-none`, wie die Seitenüberschriften).
- Fehlerfall bei Bestand 0 und vorhandenem Zählbeleg: der Satz „Unterschied schon gebucht“ erscheint auch dann (stimmt ebenfalls).
- Fachregeln R3-h/i/j und `store`/`api` unverändert (nur Texte in `daily.go` und Tests).

### Wortlaute für den Mensch-Prüfpunkt (de, Stand Runde 2, wörtlich)

**Dialog „Festkasse öffnen“** (Einrichten → Konten, Knopf „Festkasse öffnen“):
- Titel: „Festkasse öffnen“
- Einleitung: „Legt eine Kasse an, in der am Ende nur gezählt wird (offene Ladenkasse), und bucht das Wechselgeld gleich um. Nach dem Fest zählst du die Kasse und schließt sie.“
- Hilfelink: „Was ist eine Festkasse?“ (→ Hilfe „Festkasse“, Abschnitt „In vier Schritten“)
- Name – Hinweis: „Wofür die Kasse ist, z. B. „Sommerfest 2026“. Kassennamen ohne Namen von Personen.“
- Kürzel – Hinweis: „Vorschlag; steht vor jeder Belegnummer der Kasse, z. B. F1-2026-0001.“
- Aufklappbereich: „Weitere Angaben (Bereich: {{Bereichsname}})“, darin Auswahlknöpfe „Bereich“ (ideeller Bereich / Vermögensverwaltung / Zweckbetrieb / wirtschaftlicher Geschäftsbetrieb) mit Hinweis „Vorschlag für die Buchungen der Kasse. Der Verkauf von Speisen und Getränken auf einem Fest ist meist wirtschaftlicher Geschäftsbetrieb.“
- Wechselgeld aus – Hinweis: „Aus dieser Kasse oder von diesem Konto kommt das Wechselgeld.“ (leere Option „Bitte wählen“)
- Wechselgeld – Hinweis: „Leer oder 0: Die Kasse wird ohne Wechselgeld angelegt.“
- Tag – Hinweis: „Tag der Umbuchung, nicht in der Zukunft.“
- Knöpfe: „Abbrechen“, „Öffnen“
- Feldfehler: „Bitte wählen, woher das Wechselgeld kommt.“, „Bitte einen Tag bis heute wählen.“ (dazu die vorhandenen Texte für Name, Kürzel und Betrag)
- Meldung danach: „Festkasse {{code}} geöffnet, {{amount}} Wechselgeld umgebucht (Beleg {{docNo}}).“ bzw. ohne Betrag „Festkasse {{code}} geöffnet.“
- Hinweis danach: „Wer führt die Festkasse?“ mit Knopf „Teilkasse zuordnen“
- Rechtehinweis (Einrichten → Konten, nur ohne beide Rechte): „Festkassen öffnen und schließen darf, wer die Rechte Einrichten und Buchen hat.“

**Abschnitt „Kasse schließen“** (Überschrift „Kasse schließen“):
- Nach dem Speichern einer Zählung: „Ist die Kasse fertig, etwa nach dem Fest? Nach dieser Zählung kannst du sie schließen.“, Knopf „Kasse schließen“
- Im Kassenbuch mit passender Zählung: „Ist die Kasse fertig, etwa nach dem Fest? Sie ist am {{TT.MM.JJJJ}} gezählt, seitdem wurde auf ihr nichts gebucht. Du kannst sie jetzt schließen.“, Knopf „Kasse schließen“
- Im Kassenbuch ohne passende Zählung: „Ist die Kasse fertig, etwa nach dem Fest? Zum Schließen muss sie gezählt sein, und nach der Zählung darf auf ihr nichts mehr gebucht werden. Zähle sie zuerst und schließe sie danach.“, Link „Zur Zählung“
- Offline unter dem gesperrten Knopf: „Ohne Verbindung lässt sich die Kasse nicht schließen.“

**Bestätigung „Kasse schließen“**:
- Dialogtitel: „Kasse {{code}} schließen“
- Folgen: „Das bucht den gezählten Bestand von {{amount}} am {{TT.MM.JJJJ}} auf {{target}} zurück und deaktiviert die Kasse. Danach wird auf ihr nicht mehr gebucht oder gezählt; wieder aktivieren geht unter Einrichten → Konten.“
- Folgen bei Bestand 0: „Die Kasse ist leer, es wird nichts gebucht. Sie wird deaktiviert; danach wird auf ihr nicht mehr gebucht oder gezählt. Wieder aktivieren geht unter Einrichten → Konten.“
- Wenn die Zählung gebucht hat: „Den Unterschied zum Kassenbuch hat die Zählung schon gebucht (Beleg {{docNo}}).“
- Auswahl: „Zurück auf“; ohne Ziel: „Es gibt kein anderes aktives Konto, auf das der Bestand zurückgehen kann.“
- Hilfelink: „Wie schließe ich eine Kasse?“ (→ Hilfe „Festkasse“, Abschnitt „Schließen“)
- Knöpfe: „Abbrechen“, „Schließen“; bei `not_counted`/`count_stale` aus dem Kassenbuch zusätzlich Link „Zur Zählung“
- Meldung danach (hat den Fokus): „Kasse {{code}} geschlossen: {{amount}} auf {{target}} zurückgebucht, die Kasse ist deaktiviert.“ bzw. „Kasse {{code}} geschlossen und deaktiviert.“; auf der Zählseite darin Link „Zum Kassenbuch“

**Benachrichtigungen** (`finanzen.count`, Titel bei allen drei: „Barkasse zählen: <Kürzel> <Name>“):
- LEDGER: „Die Kasse wurde seit {n} Tagen nicht gezählt. Bitte zählen und die Zählung in der Vereinskasse speichern.“
- TILL: „Am TT.MM.JJJJ wurde in der Kasse gebucht, aber nicht gezählt. Bitte die Zählung für diesen Tag in der Vereinskasse nachholen.“
- Jahresende: „Bitte bis 31.12. zählen: Für den Jahresabschluss muss jede Kasse mit Bestand am 31.12.JJJJ gezählt sein.“

**Benachrichtigungsart**: Name „Barkasse zählen“ / en „Count cash box“ (ohne Beschreibung, siehe „Nicht erledigt“).

**Fehlertexte**:
- `not_counted`: „Zum Schließen muss die Kasse gezählt sein. Zähle sie zuerst und schließe sie danach.“
- `count_stale`: „Nach der letzten Zählung wurde auf der Kasse noch gebucht. Zähle sie noch einmal und schließe sie danach.“
- `invalid` im Schließen-Dialog: „Bitte ein anderes aktives Konto wählen, auf das der Bestand zurückgeht.“
- Weiter genutzt, mit vorhandenen Texten: `cash_negative`, `code_exists`, `account_inactive`, `year_closed`, `year_not_open`, `restore_unconfirmed`, `day_counted`, `not_cash`, `unknown_account`.

**Buchungstexte (Aufzeichnung, nur deutsch, unverändert):** „Wechselgeld <Name>“ und „Kassenbestand bei Schließung <Name>“.

**Hilfe** (neue Seite „Festkasse“, `/hilfe/finanzen-festkasse`): Abschnitte „In vier Schritten“ (1 Öffnen, 2 Fest, 3 Zählen, 4 Schließen), „Schließen“, „Nächstes Fest“, „Wer darf was“; Wortlaut in `docs/hilfe/de/finanzen-festkasse.md`.

## Runde 3
Status: FERTIG
Commits:
- 23c631f8 finanzen: close a cash box on a later day than its count
- bd9db1d9 finanzen: document the closing mark of late entries in the audit
- 21e3b302 docs: clearer sentence on when to count again before closing (nur ein Hilfesatz; `go test ./docs/hilfe` grün, `./scripts/check` lief auf bd9db1d9)

Geändert:
- `modules/finanzen/internal/store/festkasse.go` – `CloseCashBox`: neue Ablehnungen `ErrCountNewYear` (Kasse hat in einem späteren Jahr einen Anfangsbestand) und `*TargetCountedError{Day}` (Ziel nach dem Zähltag gezählt), beide vor jeder Buchung in derselben Transaktion; Doku-Kommentar zu R3-j.
- `modules/finanzen/internal/store/audits.go` – `AuditLate.Closing` (`closing,omitempty`, ändert `facts_sha256` von Jahren ohne solche Buchung nicht): Hälfte einer Umbuchung, deren `TRANSFER_OUT` von einer jetzt inaktiven Barkasse mit dem festen Text „Kassenbestand bei Schließung <Name>“ und Quelle MANUAL stammt.
- `modules/finanzen/internal/api/server.go` – `409 count_new_year`, `409 target_counted` mit `day`.
- Tests: `store/festkasse_test.go` (`TestCloseCashBoxLater`, `TestAuditLateNotClosing`, `TestCloseCashBoxTargetCounted`, `TestCloseCashBoxNewYear`, `TestCloseCashBoxYearClosed`, alle tabellengetrieben bzw. mit Vorher/Nachher-Vergleich), `api/festkasse_test.go` (beide neuen Codes).
- `modules/finanzen/README.md` – Regeln und Codes des Schließens, `closing` in `late` der Prüfseite.
- `docs/finanzen-verfahren.md` – „Präzisierung R3-j: Schließen an einem späteren Tag (entschieden am 2026-11-27)“ in Abschnitt 11, Änderungsverzeichnis; `docs/datenschutz/finanzen.md` – R3-j um die Präzisierung ergänzt.
- `docs/hilfe/{de,en}/finanzen-festkasse.md` – Schritt 1 kürzer, Schritt 4 nennt „Kasse nicht mehr gebraucht?“, „Schließen geht nur, wenn die letzte Zählung noch gilt“, neuer Absatz „späterer Tag / Datum der Zählung / Nachbuchung / wann heute neu zählen“ (je 32 Zeilen).
- `web/finanzen/src/components/close-box.tsx` – `CloseState` (`ready`/`count`/`year_closed`), `useCloseState` (Jahr des Zähltags abgeschlossen → kein Knopf, Satz + „Zur Zählung“; fehlt das Geschäftsjahr von heute, Vorschau zum 31.12. des Vorjahres), Abschnitt neutral „Kasse nicht mehr gebraucht?“, im Kassenbuch als `details`/`summary` mit Pfeil wie die Prüfseite (zugeklappt).
- `web/finanzen/src/components/close-box-dialog.tsx` – heutiges Datum aus `/api/me`: „(Tag der Zählung)“ in Text und Meldung, wenn der Zähltag vor heute liegt; Satz zur Nachbuchung, wenn mehr als 1 Tag dazwischen liegt; `RecountAction` (Link „Zur Zählung“ im Kassenbuch, Knopf „Heute neu zählen“ auf der Zählseite) bei allen Codes, deren Ausweg eine Zählung ist.
- `web/finanzen/src/lib/festkasse.ts` (+Test) – `closeIsLate`, `RECOUNT_CODES`; `lib/errors.ts` – neue Codes, `year_closed` mit Kontext `close`; `types.ts`, `pages/audit.tsx` – Vermerk „Rückbuchung beim Schließen“ in „Nachbuchungen“.
- `web/finanzen/src/pages/count.tsx` – Meldung nach dem Schließen oben unter der Überschrift (sofort im Bild), „Heute neu zählen“ setzt den Tag auf heute und öffnet die Zählung neu.
- `web/finanzen/src/components/message.tsx` – sichtbarer Fokusring (`focus:outline-3 … outline-ring`) an der fokussierten Meldung.
- `web/finanzen/src/components/choice.tsx`, `festkasse-dialog.tsx` – `hideLegend`: Legende „Bereich“ nur noch für Screenreader (Überschrift darüber sagt es schon).
- Locales de/en; `festkasse.test.tsx` (zugeklappt, späterer Tag, Nachbuchung, Jahr abgeschlossen, neues Jahr fehlt, drei neue Fehlertexte mit Link, „Heute neu zählen“ auf der Zählseite, Vermerk auf der Prüfseite); `web/e2e/flows/finanzen/festkasse.spec.ts` und `docs/browserpruefung.md` – Abschnitt im Kassenbuch erst aufklappen.

Prüfungen:
- `./scripts/check` – grün („all checks passed“, `# skipped 0`), vor dem ersten Commit und noch einmal auf dem Endstand.
- `./scripts/browsercheck --module finanzen` – grün (Exit 0), 60/60, Lauf 20261127T105814Z, beim ersten Versuch.

### Regeln je Fall (zum Absegnen)
- **A1 Späterer Tag:** Schließen geht an jedem Tag nach der Zählung, solange danach nichts auf der Kasse gebucht wurde; beide Hälften der Rückbuchung tragen den Zähltag, Belegnummer, Kette, `created_at` und Prüfprotokoll den Schreibzeitpunkt (getestet: gleicher Tag, +1, +2, +2 auf Barkasse, +12; Kette vollständig).
- **A2 `late`:** Die Rückbuchung ist eine Nachbuchung nach der unveränderten Regel (Barkasse > 1 Tag, Girokonto > 10 Tage); kein Sonderweg. Begründung: Sie wird tatsächlich nachträglich mit früherem Datum erfasst, das soll die Kassenprüfung sehen. Dialog, Hilfe und Verfahrensdoku sagen es; die Prüfseite vermerkt in „Nachbuchungen“, dass es die Rückbuchung einer geschlossenen Kasse ist (Feld `closing`, nur aus vorhandenen Daten abgeleitet).
- **A3 Ziel später gezählt:** Ist das Ziel eine Barkasse (beide Zählarten) mit einer Zählung *nach* dem Zähltag, lehnt der Server mit `409 target_counted` und dem Tag dieser Zählung ab, nichts gebucht, Zustand gleich (Test vorher/nachher). Eine Zählung des Ziels *am* Zähltag selbst hindert nicht (wie R3-g: der gezählte Tag selbst bleibt offen); sonst ginge das übliche „beide Kassen am Festabend zählen, dann schließen“ nicht. Ausweg (getestet): Kasse heute neu zählen, heute schließen.
- **A4 Vorjahr:** Jahr der Zählung abgeschlossen → `409 year_closed`, Dialogtext „heute neu zählen“; die Oberfläche zeigt dann gar keinen Knopf, sondern den Satz mit „Zur Zählung“. Getestet: nach echtem Jahresabschluss heute zählen (übertragener Bestand) und schließen geht, Rückbuchung im neuen Jahr. Jahr offen → Rückbuchung ins alte Jahr nur, wenn die Kasse in keinem späteren Jahr einen Anfangsbestand hat (auch 0, übernommen oder von Hand; sonst `409 count_new_year`) und keine Buchung nach dem Zähltag (sonst wie bisher `count_stale`). Damit kann ein Anfangsbestand im neuen Jahr die Prüfung nicht umgehen. Getestet: neues Jahr nicht eröffnet, eröffnet ohne Kasse (beide gehen), Anfangsbestand von Hand, Anfangsbestand 0, Buchung im neuen Jahr (alle abgelehnt, Zustand gleich, Ausweg „heute zählen“ geht).
- **A5 Unverändert gewahrt:** Barkasse nie negativ und gezählte Tage über `s.book` wie jede Buchung; Restore-Sperre zuerst; Prüfungen, Rückbuchung und Deaktivierung in einer Transaktion (ein Fehler in der Buchung, z. B. inaktives Ziel, deaktiviert nichts – vorhandener Test).

Review-Punkte:
- Code 1 (mittel): behoben, siehe A1–A5; Servertests für alle genannten Fälle.
- Code 2–5 (niedrig): keine Änderung nötig; Jahreshinweis aus Code 2 umgesetzt (B6).
- UX 1 (mittel): behoben – im Kassenbuch zugeklappt unter „Kasse nicht mehr gebraucht?“, neutraler Satz nach Vorschlag, kein „etwa nach dem Fest“, kein „Du kannst sie jetzt schließen“. Auf der Zählseite sichtbar, gleiche Überschrift, Satz „Diese Zählung genügt dafür. Das geht auch später im Kassenbuch.“
- UX 2 (niedrig): behoben – „(Tag der Zählung)“ in Dialog und Meldung, Hilfe-Satz zum späteren Tag; `year_closed` im Schließen-Dialog mit eigenem Text („heute neu zählen“) statt Verweis an den Verein, weil der Weg mit Zählen funktioniert (getestet).
- UX 3, UX 5 (niedrig): behoben (Hilfe).
- UX 4 (niedrig): behoben – Legende „Bereich“ nur für Screenreader; der Aufklappbereich ist zugeklappt (der Screenshot nimmt ihn aufgeklappt auf, weil der Ablauf ihn öffnet).
- UX 6 (niedrig): behoben – Meldung steht auf der Zählseite oben unter der Überschrift und bekommt den Fokus (scrollt dorthin), mit sichtbarem Fokusring.

Hinweise für Reviewer:
- Die Oberfläche erkennt `target_counted` und `count_new_year` nicht vorab (dafür bräuchte sie Zählungen und Anfangsbestände aller Ziele/Jahre); der Server ist die Grenze, der Dialog zeigt Text und „Zur Zählung“ bzw. „Heute neu zählen“.
- „Zur Zählung“ öffnet die Zählseite mit dem zuletzt in dieser Sitzung gewählten Tag (vorhandenes Verhalten), sonst heute.
- `AuditLate.closing` erkennt die Rückbuchung am festen Text der Aufzeichnung und an der jetzt inaktiven Quellkasse. Wird die Kasse wieder aktiviert, entfällt der Vermerk; eine von Hand gebuchte Umbuchung mit genau diesem Text von einer später deaktivierten Kasse würde ihn auch bekommen (Test: aktive Kasse → kein Vermerk). Eine eigene Spalte wäre genauer, bräuchte aber eine Migration.

Offen für den Maintainer (keine Fehler, Entscheidungen):
- A3: Zählung des Ziels am Zähltag selbst bleibt erlaubt (siehe oben). Soll auch das abgelehnt werden, ist es eine Zeile (`>=`), dann geht aber „beide Kassen am selben Abend zählen, danach schließen“ nicht mehr.
- A4: Anfangsbestand 0 im neuen Jahr lehnt ebenfalls ab (sichere Variante „nichts existiert“).

### Wortlaute (de, Stand Runde 3, vollständig)

**Dialog „Festkasse öffnen“** (Einrichten → Konten, Knopf „Festkasse öffnen“):
- Titel: „Festkasse öffnen“
- Einleitung: „Legt eine Kasse an, in der am Ende nur gezählt wird (offene Ladenkasse), und bucht das Wechselgeld gleich um. Nach dem Fest zählst du die Kasse und schließt sie.“
- Hilfelink: „Was ist eine Festkasse?“ (→ Hilfe „Festkasse“, Abschnitt „In vier Schritten“)
- Name – Hinweis: „Wofür die Kasse ist, z. B. „Sommerfest 2026“. Kassennamen ohne Namen von Personen.“
- Kürzel – Hinweis: „Vorschlag; steht vor jeder Belegnummer der Kasse, z. B. F1-2026-0001.“
- Aufklappbereich: „Weitere Angaben (Bereich: {{Bereichsname}})“, darin Auswahlknöpfe (ideeller Bereich / Vermögensverwaltung / Zweckbetrieb / wirtschaftlicher Geschäftsbetrieb; Legende „Bereich“ nur für Screenreader) mit Hinweis „Vorschlag für die Buchungen der Kasse. Der Verkauf von Speisen und Getränken auf einem Fest ist meist wirtschaftlicher Geschäftsbetrieb.“
- Wechselgeld aus – Hinweis: „Aus dieser Kasse oder von diesem Konto kommt das Wechselgeld.“ (leere Option „Bitte wählen“)
- Wechselgeld – Hinweis: „Leer oder 0: Die Kasse wird ohne Wechselgeld angelegt.“
- Tag – Hinweis: „Tag der Umbuchung, nicht in der Zukunft.“
- Knöpfe: „Abbrechen“, „Öffnen“
- Feldfehler: „Bitte wählen, woher das Wechselgeld kommt.“, „Bitte einen Tag bis heute wählen.“ (dazu die vorhandenen Texte für Name, Kürzel und Betrag)
- Meldung danach: „Festkasse {{code}} geöffnet, {{amount}} Wechselgeld umgebucht (Beleg {{docNo}}).“ bzw. ohne Betrag „Festkasse {{code}} geöffnet.“
- Hinweis danach: „Wer führt die Festkasse?“ mit Knopf „Teilkasse zuordnen“
- Rechtehinweis (Einrichten → Konten, ohne beide Rechte): „Festkassen öffnen und schließen darf, wer die Rechte Einrichten und Buchen hat.“

**Abschnitt „Kasse nicht mehr gebraucht?“** (im Kassenbuch zugeklappt mit Pfeil, auf der Zählseite offen; Überschrift jeweils „Kasse nicht mehr gebraucht?“):
- Immer zuerst: „Eine Kasse, die nicht mehr gebraucht wird, kannst du schließen. Dazu muss sie gezählt sein, und danach darf nichts mehr auf ihr gebucht werden.“
- Zählseite nach dem Speichern: „Diese Zählung genügt dafür. Das geht auch später im Kassenbuch.“, Knopf „Kasse schließen“
- Kassenbuch mit passender Zählung: „Sie ist zuletzt am {{TT.MM.JJJJ}} gezählt, seitdem wurde auf ihr nichts gebucht.“, Knopf „Kasse schließen“
- Kassenbuch ohne passende Zählung: „Diese Kasse ist noch nicht gezählt, oder seit der letzten Zählung wurde auf ihr gebucht. Zähle sie zuerst und schließe sie danach.“, Link „Zur Zählung“
- Kassenbuch, Zählung in abgeschlossenem Jahr: „Sie ist zuletzt am {{TT.MM.JJJJ}} gezählt, in einem inzwischen abgeschlossenen Jahr. Zähle sie heute noch einmal und schließe sie danach.“, Link „Zur Zählung“
- Offline unter dem gesperrten Knopf: „Ohne Verbindung lässt sich die Kasse nicht schließen.“

**Bestätigung „Kasse schließen“**:
- Dialogtitel: „Kasse {{code}} schließen“
- Folgen (Zähltag = heute): „Das bucht den gezählten Bestand von {{amount}} am {{TT.MM.JJJJ}} auf {{target}} zurück und deaktiviert die Kasse. Danach wird auf ihr nicht mehr gebucht oder gezählt; wieder aktivieren geht unter Einrichten → Konten.“
- Folgen (Zähltag vor heute): „Das bucht den gezählten Bestand von {{amount}} am {{TT.MM.JJJJ}} (Tag der Zählung) auf {{target}} zurück und deaktiviert die Kasse. Danach wird auf ihr nicht mehr gebucht oder gezählt; wieder aktivieren geht unter Einrichten → Konten.“
- Mehr als 1 Tag nach der Zählung, Bestand > 0: „Weil die Rückbuchung erst heute erfasst wird, steht sie im Kassenbuch als Nachbuchung.“
- Folgen bei Bestand 0: „Die Kasse ist leer, es wird nichts gebucht. Sie wird deaktiviert; danach wird auf ihr nicht mehr gebucht oder gezählt. Wieder aktivieren geht unter Einrichten → Konten.“
- Wenn die Zählung gebucht hat: „Den Unterschied zum Kassenbuch hat die Zählung schon gebucht (Beleg {{docNo}}).“
- Auswahl: „Zurück auf“; ohne Ziel: „Es gibt kein anderes aktives Konto, auf das der Bestand zurückgehen kann.“
- Hilfelink: „Wie schließe ich eine Kasse?“ (→ Hilfe „Festkasse“, Abschnitt „Schließen“)
- Knöpfe: „Abbrechen“, „Schließen“; bei `not_counted`, `count_stale`, `target_counted`, `count_new_year`, `year_closed` zusätzlich im Kassenbuch Link „Zur Zählung“, auf der Zählseite Knopf „Heute neu zählen“
- Meldung danach (Fokus mit sichtbarem Rahmen; auf der Zählseite oben): „Kasse {{code}} geschlossen: {{amount}} auf {{target}} zurückgebucht, die Kasse ist deaktiviert.“ bzw. bei Zähltag vor heute „Kasse {{code}} geschlossen: {{amount}} am {{TT.MM.JJJJ}} (Tag der Zählung) auf {{target}} zurückgebucht, die Kasse ist deaktiviert.“ bzw. „Kasse {{code}} geschlossen und deaktiviert.“; auf der Zählseite darin Link „Zum Kassenbuch“

**Kassenprüfung, Abschnitt „Nachbuchungen“**: bei einer Hälfte der Rückbuchung „Das ist die Rückbuchung beim Schließen einer Kasse, gebucht auf den Tag ihrer Zählung.“

**Benachrichtigungen** (`finanzen.count`, Titel bei allen drei: „Barkasse zählen: <Kürzel> <Name>“, unverändert):
- LEDGER: „Die Kasse wurde seit {n} Tagen nicht gezählt. Bitte zählen und die Zählung in der Vereinskasse speichern.“
- TILL: „Am TT.MM.JJJJ wurde in der Kasse gebucht, aber nicht gezählt. Bitte die Zählung für diesen Tag in der Vereinskasse nachholen.“
- Jahresende: „Bitte bis 31.12. zählen: Für den Jahresabschluss muss jede Kasse mit Bestand am 31.12.JJJJ gezählt sein.“
- Benachrichtigungsart: „Barkasse zählen“ / en „Count cash box“.

**Fehlertexte**:
- `not_counted`: „Zum Schließen muss die Kasse gezählt sein. Zähle sie zuerst und schließe sie danach.“
- `count_stale`: „Nach der letzten Zählung wurde auf der Kasse noch gebucht. Zähle sie noch einmal und schließe sie danach.“
- `target_counted` (neu): „Die Zielkasse ist schon am {{TT.MM.JJJJ}} gezählt, also nach dieser Zählung. Wähle ein anderes Ziel oder zähle diese Kasse heute noch einmal und schließe sie dann.“
- `count_new_year` (neu): „Die Kasse hat im neuen Jahr schon einen Anfangsbestand. Eine Rückbuchung in das Jahr der Zählung passt nicht mehr dazu. Zähle die Kasse heute noch einmal und schließe sie dann.“
- `year_closed` im Schließen-Dialog (neu): „Das Jahr der Zählung ist abgeschlossen, darin wird nichts mehr gebucht. Zähle die Kasse heute noch einmal und schließe sie dann.“
- `invalid` im Schließen-Dialog: „Bitte ein anderes aktives Konto wählen, auf das der Bestand zurückgeht.“
- Weiter genutzt, mit vorhandenen Texten: `cash_negative`, `code_exists`, `account_inactive`, `year_closed` (außerhalb des Schließens), `year_not_open`, `restore_unconfirmed`, `day_counted`, `not_cash`, `unknown_account`.

**Buchungstexte (Aufzeichnung, nur deutsch, unverändert):** „Wechselgeld <Name>“ und „Kassenbestand bei Schließung <Name>“.

**Hilfe** (`/hilfe/finanzen-festkasse`, Abschnitte „In vier Schritten“, „Schließen“, „Nächstes Fest“, „Wer darf was“); geänderte Sätze:
- Schritt 1: „**Öffnen:** **Einrichten** → **Konten** → **Festkasse öffnen**. Gib Name, Kürzel und Wechselgeld an (Herkunft, Betrag, Tag). Danach legst du über **Teilkasse zuordnen** fest, wer die Festkasse führt.“
- Schritt 4: „**Schließen:** Direkt nach dem Speichern der Zählung oder später unten im **Kassenbuch** der Festkasse unter **Kasse nicht mehr gebraucht?** tippst du **Kasse schließen**. Wie das geht, steht im nächsten Abschnitt.“
- Schließen: „Schließen geht nur, wenn die letzte Zählung der Kasse noch gilt: Nach ihr darf auf der Kasse nichts mehr gebucht worden sein. Ist die Kasse noch nicht gezählt oder wurde danach gebucht, steht statt des Knopfs ein Hinweis mit **Zur Zählung**: zähle die Kasse noch einmal und schließe sie danach. Ohne Verbindung lässt sich nicht schließen.“
- Neu: „Du kannst die Kasse auch an einem späteren Tag schließen, etwa am Montag nach dem Fest, solange nach der Zählung nichts gebucht wurde. Die Rückbuchung trägt dann das Datum der Zählung. Weil sie später erfasst wird, steht sie im Kassenbuch als **Nachbuchung**. Ist das Jahr der Zählung schon abgeschlossen, wurde die Zielkasse nach deiner Zählung gezählt oder hat die Kasse im neuen Jahr schon einen Anfangsbestand, zählst du die Kasse heute noch einmal und schließt sie dann.“
- Übrige Absätze unverändert (siehe `docs/hilfe/de/finanzen-festkasse.md`).
