# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (65 Oberflächentests, `# fail 0`, „all checks passed“)

## Bewertung der vier Abweichungen
1. **Storno einer TAKINGS als OUT: korrekt und notwendig.** `overview.go` (`yearSums`: Storno mit `kind = 'OUT'` mindert die Einnahmeseite, Kommentar „OUT reverses an income (IN or TAKINGS)“) und `balances()` erwarteten `OUT` schon. `cash.go/checkCash` rechnet `OUT` als Abgang. In `web/finanzen` kennt `adds()` TAKINGS als Zugang und `OUT` als Abgang; `fake-server.ts` bildet TAKINGS→OUT bereits ab. Mit `IN` wäre die Einnahme verdoppelt worden. Bestehende Daten: TAKINGS konnte vor F3a nicht entstehen (`book()` lehnt die Art außer bei `SourceCount` ab), also gibt es nichts zu migrieren. `TestDayCounted` prüft `rev[0].Kind == OUT`, Vorschau und Jahresübersicht danach.
2. **`after_seq` im Hash: richtig.** Am gezählten Tag darf weiter gebucht werden (auch eine zweite Zählung), ohne `after_seq` wäre der Bericht nicht reproduzierbar. Die Gleichung `counted + Out + TOut − TIn − In − Takings − DayOpening = diff` stimmt mit `book = DayOpening + In + Takings + TIn − Out − TOut` überein. Spalte ist per Trigger unveränderlich, per CHECK ≥ 0; die Prüfung mit 500 bei Abweichung ist sinnvoll (fail closed).
3. **`opening_locked` auch nach Zählung: passt.** `Accounts()` (Feld `opening_locked`), `SetOpening` (`ErrOpeningLocked`) und `setupOf` (Schritt 2 „Anfangsbestand fehlt“) verwenden dieselbe Bedingung „Buchungen oder Zählungen im Jahr“. Folge: Ein falscher Anfangsbestand lässt sich nach der ersten Zählung nicht mehr ändern (siehe Befund 1).
4. **Strengere Formregeln** (`OPEN_TILL` ohne `reason`; ohne Differenz keine `lines`/`reason`): konsistent, im README dokumentiert, getestet (`TestSaveCountRefused`). Für F3c bedeutsam: Die Oberfläche darf bei `diff = 0` keine Begründung mitsenden.

## Weitere Schwerpunkte
- Formel Soll/Ist/Differenz: `diff = counted − book` in beiden Modi, DB-CHECK sichert es. Vorschau und Bericht summieren über dieselbe `sideSums`-Logik (Storno auf der Originalseite, `booked_on <= day`).
- `day_counted`: In `book()` (Buchen, Entwurf, Hälften einer Umbuchung, Import) und `ReverseEntry` geprüft; Bedingung `counted_on > booked_on` mit `mode = OPEN_TILL` aus der Zählung. Derselbe Tag bleibt offen, andere Konten und `LEDGER` unberührt. `SaveCount` stößt sich nicht selbst daran (count_order verhindert frühere Tage).
- `count_order` (nur `<`, gleicher Tag erlaubt), `count_changed` mit aktuellem Soll, Restore-Sperre zuerst, Nebenläufigkeit über `inTx` (immediate) – Test mit Goroutinen vorhanden.
- Fristlauf: Zählungen vor Positionen/Buchungen gelöscht (FK), Logzeile zählt nur Anzahlen.
- Golden-Files (`day_open_till.html`, `day_ledger.html`): HTML-Escaping, Belegnummern, Stückelung, Hash, Unterschriftszeile und fester Satz geprüft; Header (CSP, `no-store`, `nosniff`) in `TestCountFlow`.
- Tests decken AK 1–12 ab (Migration, Vorschau tabellengetrieben, Losung/Differenz, Ablehnungen, `day_counted`, Parallelität, Rechte, Bericht, Audit/Log-Puffer, Export/Erase, Purge).

## Befunde
1. [niedrig] store/accounts.go (`SetOpening`) – Wegen der neuen Sperre kann ein falsch gesetzter Anfangsbestand nach der ersten Zählung nicht mehr korrigiert werden, auch wenn die Zählung nichts gebucht hat (`NO_ENTRY`). → Hinweis in der Verfahrensdokumentation/F3c-Oberfläche („Anfangsbestand vor der ersten Zählung prüfen“); kein Codeänderungsbedarf.
2. [niedrig] store/counts.go (`preview`) – Die Vorschau erlaubt einen Tag vor der letzten Zählung (nur `last_counted_on` wird gemeldet); erst `POST` ergibt `count_order`. → Vertretbar, F3c soll `last_counted_on` zur Vorabwarnung nutzen.
3. [niedrig] store/counts.go (`CountReportData`) – Der Bericht nennt bei Storno von Ausgaben negative Zeilen unter „+ Ausgabe“; verständlich, aber ein Storno der Losung am selben Tag erscheint nur indirekt in „am Tag schon gebuchte Tageslosung“. → Optional im Verfahren erläutern.

Keine Befunde „hoch“ oder „mittel“.

Urteil: OK
