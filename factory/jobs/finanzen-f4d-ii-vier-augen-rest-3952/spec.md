# Finanzen F4d-ii: Vier-Augen für Ausschalten und Jahresabschluss

## Ziel
Seit F4d-i und F4d-iii kann der Verein Stornos an eine zweite Person binden. Eine Person mit `finanzen.einrichten` kann die Kontrolle aber allein wieder abschalten, und ein Jahr schließt weiter eine Person allein ab. Mit diesem Job brauchen bei eingeschaltetem Schalter auch das Ausschalten selbst und der Jahresabschluss eine zweite Person. Ist der Schalter aus, ändert sich nichts.

## Umfang
- **Migration 0018** `store/migrations/0018_approvals_actions.sql`: Umbau der Tabelle `approvals` nach dem Muster von 0015 (Trigger löschen, `approvals_new`, Zeilen 1:1 kopieren, umbenennen, Indizes und Trigger wörtlich wie in 0017 neu anlegen). Nötig, weil SQLite `CHECK (action IN ('REVERSE'))` nicht ändern kann. Änderungen: `action IN ('REVERSE','FOUR_EYES_OFF','CLOSE_YEAR')`. Der Bezug von `object_id` wird je Aktion geprüft: REVERSE wie bisher (36 Zeichen, `= $.entry_id`), FOUR_EYES_OFF `object_id = 'settings'`, CLOSE_YEAR vier Ziffern `= $.year`. `payload` darf bis 16384 Byte lang sein. `settings`, Prüfprotokoll und Hash-Kette bleiben unberührt.
- **Payloads**, kanonisch wie in F4d-i (Go-Struct mit fester Feldfolge, `encoding/json`, SHA-256 der gespeicherten Bytes):
  - `FOUR_EYES_OFF`: `{"action":"FOUR_EYES_OFF"}`.
  - `CLOSE_YEAR`: `{"action","year","checklist_sha256","bank":[{"account_id","statement_cents"}],"corrections":[{"account_id","area","reason"}]}`. `bank` und `corrections` sind nach `account_id` sortiert; der Grund wird vorher gekürzt wie beim Abschluss.
- **Store** (`approvals.go`, `settings.go`, `closing.go`):
  - `PutSettings` mit `four_eyes=false` bei eingeschaltetem Schalter speichert die übrigen Felder, legt in derselben Transaktion die Freigabe `FOUR_EYES_OFF` an und lässt `four_eyes = 1`.
  - `CloseYear` wird wie `ReverseEntry` geteilt in `checkClose` (Vorprüfung) und `closeYear` (Wirkung in `tx`). Bei eingeschaltetem Schalter liefert `CloseYear` `ErrFourEyes`; der Schalter wird in der eigenen Transaktion gelesen. Danach folgt `RequestClose`.
  - `ConfirmApproval` bekommt die Zweige `FOUR_EYES_OFF` (setzt 0, `SETTINGS_CHANGED`/`FOUR_EYES_OFF`) und `CLOSE_YEAR` (`closeYear` aus der Payload). Beide wirken als anfragende Person.
- **API**:
  - `PUT /api/settings` antwortet in diesem Fall `202 {"settings","approval"}`, sonst wie bisher `200`.
  - `POST /api/years/{year}/close` antwortet mit Schalter `202 {"approval"}`.
  - Neu ist ein Helfer `mayDecide(action, session)`. `confirm`, `cancel` (Ablehnen) und das Lesen (`GET /api/approvals[/{id}]`) prüfen ihn je Aktion; die Routen öffnen dafür `anyRight` auf buchen, bestaetigen, abschliessen und einrichten. Wer eine Freigabe nicht entscheiden darf und sie nicht selbst beantragt hat, sieht sie nicht (`404`). Wer bestätigen will, ohne es zu dürfen, bekommt `403 forbidden`.
- **Oberfläche**, nur Anpassung an F4d-iii, keine neue Seite:
  - `four-eyes-card.tsx`: Bei `202` erscheint „Ausschalten beantragt – wartet auf Freigabe“ mit Link; eine offene Freigabe `FOUR_EYES_OFF` zeigt die Karte als Hinweis statt Knopf. Der Warnsatz „Ausschalten geht jederzeit“ wird ersetzt.
  - `pages/closing.tsx`: Bei `202` erscheint „Abschluss beantragt – wartet auf Freigabe“ mit Link.
  - `pages/approvals.tsx`: Die Karte unterscheidet nach `action`. Nur bei REVERSE wird die Buchung geladen. FOUR_EYES_OFF hat den Titel „Vier-Augen-Prinzip ausschalten“. CLOSE_YEAR hat den Titel „Jahresabschluss {Jahr}“ und nennt die Zahl der Kontoauszüge und Übertragskorrekturen. Eine unbekannte Aktion erscheint als „Unbekannte Freigabe“ mit Code und ohne Bestätigen-Knopf. Die Knöpfe richten sich nach dem gleichen `mayDecide` (in `lib/rights.ts`).
  - Neue Fehlertexte im Kontext `approval`: `checklist_changed`, `checklist_failed`, `bank_mismatch`, `category_missing`, `forbidden`.
  - Browserablauf `freigaben.spec.ts`: Der `finally`-Teil schaltet den Schalter über Antrag (Anna) und Bestätigung (Ole) aus.
- **Doku**: `docs/finanzen-verfahren.md` Abschnitt 16 (Aktionen, Rechte je Aktion, Notausgang) und Abschnitt Abschluss (der Satz „schließt eine Person allein ab“ wird ersetzt), Änderungsverzeichnis. Dazu `docs/datenschutz/finanzen.md` (Inhalt der Payloads) und `docs/hilfe/{de,en}/finanzen-freigaben.md`. Version finanzen **2026.11.50** in `module.json` und README.

## Nicht im Umfang
- Differenz der Kassenzählung, Kontoänderungen und Festkasse öffnen/schließen (siehe Später).
- Einschalten als Freigabe: Einschalten verschärft die Kontrolle und bleibt frei.
- Benachrichtigung „Freigabe wartet“ (F4d-v).
- Prüfseite und Prüfbericht (F4d-iv).
- Sperre von Buchungen, solange ein Abschluss auf Freigabe wartet.
- Zählung berechtigter Personen.

## Akzeptanzkriterien
1. Migration 0018 übernimmt bestehende REVERSE-Freigaben (PENDING und CONFIRMED) unverändert. Danach gelten alle Trigger und CHECKs von 0017 weiter (Store-Test). Eine FOUR_EYES_OFF-Zeile mit `object_id` ≠ `settings` und eine CLOSE_YEAR-Zeile mit `$.year` ≠ `object_id` scheitern am CHECK. `TestSchema` ist angepasst.
2. Standard aus: Mit `four_eyes = 0` antworten `PUT /api/settings` und `POST …/close` wie bisher (`200`), und in `approvals` entsteht keine Zeile. Alle bestehenden Abschluss- und Settings-Tests bleiben unverändert grün.
3. Mit Schalter an liefert `PUT /api/settings {"four_eyes":false,…}` `202` mit einer PENDING-Freigabe `FOUR_EYES_OFF`. Dabei bleibt `four_eyes` 1, die übrigen Felder sind gespeichert, und `APPROVAL`/`REQUESTED` ist geschrieben. Ein zweiter Antrag ergibt `409 approval_pending` und ändert nichts.
4. Ein anderes Konto mit `finanzen.bestaetigen` oder `finanzen.einrichten` bestätigt mit passendem `payload_sha256`. Danach ist `four_eyes` 0, und `SETTINGS_CHANGED`/`FOUR_EYES_OFF` (sub = anfragende Person) sowie `APPROVAL`/`CONFIRMED` (sub = zweite Person) sind geschrieben. Offene REVERSE-/CLOSE_YEAR-Freigaben bleiben bestehen.
5. Mit Schalter an liefert `POST /api/years/{y}/close` `202` mit `CLOSE_YEAR`. Das Jahr bleibt offen, es entsteht kein Abschlussdatensatz, und kein Folgejahr wird angelegt. Ein unzulässiger Antrag scheitert sofort mit den Fehlern des Abschlusses (`checklist_failed`, `checklist_changed`, `bank_mismatch`, `year_closed`, `restore_unconfirmed`, `invalid`).
6. Ein anderes Konto mit `finanzen.abschliessen` oder `finanzen.bestaetigen` bestätigt CLOSE_YEAR. Der Abschluss läuft dann in derselben Transaktion aus der Payload: `year_closings.closed_by_sub`, `YEAR_CLOSED` und die Übertragskorrekturen laufen auf die anfragende Person, `APPROVAL`/`CONFIRMED` auf die zweite. Die Kette prüft grün.
7. Hat sich die Lage geändert (neue Buchung, also `checklist_changed`; Jahr inzwischen geschlossen; Restore offen), antwortet die Bestätigung mit diesem Fehler. Alles wird zurückgerollt, und die Freigabe bleibt PENDING.
8. Rechte je Aktion (Tabellentest):
   - Wer nur `finanzen.buchen` hat, kann FOUR_EYES_OFF und CLOSE_YEAR weder bestätigen noch ablehnen (`403`) und sieht sie nicht (`404`).
   - Wer nur `finanzen.einrichten` hat, kann REVERSE weder sehen noch bestätigen.
   - Eine Teilkasse sieht keine der neuen Aktionen.
   - `same_person`, `payload_mismatch`, `expired` (7 Tage, Tagelauf) und `approval_closed` gelten für beide neuen Aktionen.
9. `/vos/export` enthält die neuen Freigaben. `/vos/erase` zieht eigene offene Freigaben zurück und meldet wirksame unter `retained`. `/vos/records` nennt die erweiterten Inhalte (Kontoauszugsbeträge, Korrekturgrund); die Frist bleibt 1 Jahr. Logs enthalten keine Payload (Test auf Log-Ausgabe).
10. Oberfläche (vitest mit Fake-Server):
    - Die Karte „Vier-Augen-Prinzip“ zeigt nach `202` die Wartemeldung und bei offener FOUR_EYES_OFF-Freigabe den Hinweis statt des Knopfs.
    - Die Abschlussseite zeigt nach `202` die Wartemeldung.
    - Die Seite „Freigaben“ zeigt FOUR_EYES_OFF, CLOSE_YEAR und unbekannte Aktionen mit eigenem Titel und lädt dafür keine Buchung. Knöpfe erscheinen nur, wenn `mayDecide` es erlaubt.
    - Alle neuen Texte gibt es in de und en.
11. `./scripts/browsercheck --module finanzen` endet mit Exit 0. Der Ablauf „Freigaben“ schaltet am Ende per Antrag und Bestätigung aus; `uebertrag` bleibt grün.
12. Verfahrensdoku (Abschnitt 16, Abschluss, Änderungsverzeichnis 2026.11.50), Datenschutzdoku und Hilfe de/en sind angepasst; `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Bindung an den Inhalt wie in F4d-i: Die Wirkung liest nur die gespeicherte Payload. `same_person` wird über den `sub` geprüft, in Go und per CHECK.
- Keine neuen Rechte. Wer beantragt und wer bestätigt:

  | Aktion | Beantragen | Bestätigen / Ablehnen |
  |---|---|---|
  | REVERSE | buchen | buchen oder bestaetigen (unverändert) |
  | FOUR_EYES_OFF | einrichten | bestaetigen oder einrichten |
  | CLOSE_YEAR | abschliessen | abschliessen oder bestaetigen (wie Wiederöffnen, E15) |

  Zurückziehen darf immer die anfragende Person.
- Die Lücke „allein ausschalten“ ist geschlossen. Der Schalter wird nur noch über `PutSettings`/`ConfirmApproval` auf 0 gesetzt.
- Inhalt der Payload CLOSE_YEAR: Kontoauszugsbeträge des Vereins und der Grund einer Übertragskorrektur. Der Grund kann Namen enthalten (die Doku bittet, darauf zu verzichten). Zweck ist die Vier-Augen-Kontrolle, Rechtsgrundlage lit. f, Frist 1 Jahr ab Antrag (`retention.ApprovalRetainUntil`). Der dauerhafte Nachweis liegt in `year_closings` und `audit_log`.
- Modulgrenzen: nur Tabellen des Moduls, kein neuer Kernzugriff.

## Bedienung
Kein Assistent, nur Karten und Dialoge aus F4d-iii, deshalb kein „Später“/„Jetzt nicht“. Alle Texte laufen über i18n (de + en). Der neue Warnsatz auf der Karte lautet: „Schalte es nur ein, wenn mindestens eine zweite Person das Recht ‚Buchen‘ oder ‚Bestätigen‘ hat. Zum Ausschalten muss dann eine zweite Person mit ‚Bestätigen‘ oder ‚Einrichten‘ zustimmen.“

## Vorbild
Eigenes Muster aus F4d-i: Storno als Freigabe, `checkReverse`/`reverse`, und aus F4a-ii (Wiederöffnen, E15) die Rechte für den Abschluss. Die Tabelle wird nach dem Muster von Migration 0015 umgebaut.

## Festlegungen (nach Empfehlung)
- **Schnitt: Ausschalten + Abschluss.**
  - CLOSE_YEAR passt am saubersten: ein Endpunkt, eine natürlich deterministische Eingabe, und mit `checklist_sha256` gibt es schon einen Stand-Schutz, der eine geänderte Lage erkennt (`checklist_changed`). Die Rechte sind bereits entschieden (E15).
  - Die Differenz der Zählung passt nicht: `cash_counts` ist unveränderlich, `entry_id` steckt im Zähl-Hash, und die Zählung ist eine Tatsache zum Zeitpunkt. Das braucht einen eigenen Entwurf.
  - Kontoänderungen brauchen erst eine Auswahl der Felder.
- Ausschalten bestätigt nur `bestaetigen` oder `einrichten`, nicht `buchen` allein: Die Personen, die die Kontrolle betrifft, sollen sie nicht gegenseitig abschalten.
- `PUT /api/settings` speichert die übrigen Felder sofort. Nur `four_eyes=false` wird zur Freigabe. Bei einer offenen Freigabe ergibt die ganze Anfrage `409 approval_pending`.
- Ist `four_eyes` beim Bestätigen schon 0 (nur über die Datenbank möglich), wird die Freigabe CONFIRMED, ohne zweite Protokollzeile.
- Bleibt ein Abschluss wegen `checklist_changed` hängen, bleibt die Freigabe offen. Die Oberfläche rät dann: „Antrag zurückziehen und neu stellen“.

## Entscheidungen für den Maintainer
1. **Aussperren bei nur einer berechtigten Person.** Ist niemand außer der Antragstellerin berechtigt, kann Vier-Augen nicht mehr ausgeschaltet werden.
   - (a) Keine Ausnahme im Modul. Der Notausgang ist die Kern-Administration: Sie gibt einem zweiten Konto `finanzen.bestaetigen`, und dieses bestätigt. Das ist schon heute möglich, wird im Kern protokolliert und braucht keinen Code. Der Antrag verfällt nach 7 Tagen ohne Wirkung, und Abschluss und Storno bleiben bis dahin beantragbar.
   - (b) Einspruchsfrist: Der Antrag wirkt nach 7 Tagen von selbst, wenn niemand ablehnt. Das braucht einen neuen Zustand und schwächt die Kontrolle (ein Insider wartet einfach ab).
   - (c) Ein Befehl im Modul-Container (`finanzen four-eyes off`, nur mit Zugang zum Host). Das bedeutet neue CLI und Betriebsdoku; wer Root hat, kann ohnehin alles.

   Empfehlung (a): Sie ist sicher, braucht keinen neuen Weg an der Kontrolle vorbei und ist in Hilfe und Abschnitt 16 beschrieben. **Der Bau kann mit (a) beginnen.**

## Später
- `- [ ] Finanzen F4d-vi: Vier-Augen für Kontoänderungen – Freigabe ACCOUNT_CHANGE für Deaktivieren und Kassenart (PATCH /api/accounts/{id}), Teilkassen-Zuordnung (PUT …/sub-cash) und Anfangsbestand (PUT …/opening/{year}); Payload mit Feld, Wert vorher und nachher, bei abweichendem Vorher-Wert 409 account_changed (Freigabe bleibt offen); Name, Vorgabe-Bereich und IBAN-Endziffern bleiben frei; Bestätigen mit bestaetigen oder einrichten; Migration CHECK um ACCOUNT_CHANGE – nach F4d-ii (≤ 12 AK)`
- `- [ ] Finanzen F4d-vii: Vier-Augen für die Differenz einer Kassenzählung – Zählung wird sofort gespeichert, nur die Differenzbuchung einer Kasse mit Einzelaufzeichnung wird Freigabe CASH_DIFF (count_id, Tag, Betrag, Positionen, Grund); Verknüpfung Zählung↔Buchung in eigener Tabelle, weil cash_counts.entry_id im Zähl-Hash steckt; Zeuge und Freigabe unabhängig (F4d-i Entscheidung 4a); Abschluss-Prüfliste rot bei offener Differenz-Freigabe; Tageseinnahmen einer offenen Ladenkasse bleiben frei – nach F4d-ii (≤ 12 AK)`
- `- [ ] Finanzen F4d-viii: Vier-Augen für Festkasse öffnen und schließen (Umbuchung + Kontoanlage/-deaktivierung) – nach F4d-vi (≤ 8 AK)`
