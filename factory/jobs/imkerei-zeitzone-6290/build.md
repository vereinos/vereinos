## Runde 1
Status: FERTIG
Commits: 939d6ff imkerei: count days and record years in the club time zone
Geändert:
- `modules/imkerei/internal/store/store.go`: neuer Getter `Location()`; Doc von `Options.Location` nennt jetzt auch die Tagesgrenzen.
- `modules/imkerei/internal/store/inspections.go`: `startOfDay(t, loc)` über `t.In(loc).Date()`, Folgetag per `AddDate(0,0,1)`; `markOverdue` und `DueToday` rechnen in `s.loc`, „UTC“ aus den Doc-Kommentaren gestrichen.
- `modules/imkerei/internal/store/round.go`: `round(..., now, loc)`, so liegen today/tomorrow (open/done/last) in der Vereinszone.
- `modules/imkerei/internal/store/batches_test.go`: Aufruf von `round` mit `s.loc` (Signatur geändert).
- `modules/imkerei/internal/store/zone_test.go` (neu): Akzeptanzkriterien 1–3 (Berlin gegen UTC als Gegenprobe, Sommerzeitwechsel 2026-10-25/2027-03-28 mit den Grenzen aus der Spec, Runde um 00:30 lokal).
- `modules/imkerei/internal/api/server.go`: Interface `Store` hat `Location()`.
- `modules/imkerei/internal/api/medicinerecord.go`: `recordYear` nimmt das Jahr aus `Now().In(loc)`; `from` = 1.1. 00:00 in loc, `to` = `from.AddDate(1,0,0)` − 1 ms; gibt `Location` an die Ausgabe weiter; Doc-Kommentare angepasst.
- `modules/imkerei/internal/ui/medicinerecord.go`: Feld `MedicineRecord.Location` (nil = UTC); Eintragsdatum, Ende der Wartezeit und „Erstellt am“ in Druck und CSV in dieser Zone, Ablaufdatum bleibt UTC.
- `modules/imkerei/internal/ui/medicinerecord_test.go`: neuer Tabellentest Berlin/nil für Druck und CSV inkl. Ablaufdatum.
- `modules/imkerei/internal/api/medicinerecord_test.go`: neuer Test Silvesternacht (Kriterium 4: `2027/csv` und `2027/print` 200, Eintrag `2027-01-01` bzw. `01.01.2027`, fehlt in 2026); `TestMedicineRecordYear` auf Berliner Jahresgrenzen umgestellt (die alten UTC-Grenzfälle lagen in Berlin im Folgejahr); `failingStore.Location()` hier ergänzt statt in `vos_test.go` (um Konflikte mit sdk-vertrag-49da zu vermeiden).
- `modules/imkerei/internal/api/round_test.go`, `testdata/round.json`: die Durchsicht „gestern“ lag mit 23:30Z in Berlin schon heute (00:30); jetzt 22:30Z = 23:30 lokal am Vortag.
- `web/imkerei/src/pages/medicine-records.tsx`: `getFullYear()` statt `getUTCFullYear()`, Doc-Kommentar.
- `web/imkerei/src/medicine-records.test.tsx`: Tabellentest `recordYears` und Seitentest Silvesternacht wählen jetzt 2027 vor (Kriterium 5, TZ im Test ist Europe/Berlin).
- `web/imkerei/src/types/index.ts`: Kommentare zu `openInspectionId`/`doneInspectionId` „day in the club time zone“.
- `modules/imkerei/README.md`: Jahr-Auswahl, Runde (Z. 59 und Stand-Modus), Tagesgrenze-Absatz neu (Mitternachts-Lücke ersetzt), `VOS_TIMEZONE`, `due-today`, Status, Bestandsbuch Zeitraum/Jahr/Formate/CSV.
Prüfungen: ./scripts/check – grün (zweimal, zuletzt nach dem Commit). ./scripts/browsercheck (alle Abläufe, 4 Projekte) – Exit 0, 80/80 grün; nur Hinweise (axe ungeprüft 68, Ziele < 48 px mobil 52), Bericht in WT/.cache/browsercheck/zeitzone.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Keine Migration, `vos.go` unverändert, kein Kern-Paket berührt. `grep UTC README.md` trifft nur noch Stellen ohne Tagesgrenze (Ablaufdatum, ISO-Ausgabe, Fortschritt der Sammel-Durchsicht, Sperre).
- Das Ende der Wartezeit (`withdrawalUntil` = Datum + n·24 h) wird jetzt in loc formatiert, da es aus dem Eintragszeitpunkt folgt; über einen Zeitumstellungstag hinweg bleibt das +24h-Rechnen wie bisher (nicht im Umfang).
- `failingStore.Location()` ruft `touched()`, wie alle anderen Methoden der Attrappe.
- Die Testumgebung `newEnv` nutzt die Standardzone Europe/Berlin; deshalb mussten zwei bestehende Tests an Grenzen nachjustiert werden (siehe oben), golden `round.json` nur in diesem einen Datum geändert.

## Runde 2
Status: FERTIG
Commits: 3144b3c imkerei: note the club time zone and UTC expiry on the record
Geändert:
- `modules/imkerei/internal/store/round.go` – Doc-Kommentar von `Store.Round` sauber umbrochen, durchgehend Englisch.
- `modules/imkerei/internal/ui/medicinerecord.go` – neue Texte `ZoneNote`/`ExpiryNote` (de + en) im Katalog, Feld `Zone` (Name der Vereinszone, ohne Zone „UTC“) und ein Satz in der Fußzeile des Ausdrucks.
- `modules/imkerei/internal/ui/medicinerecord_test.go` – `TestMedicineRecordLocation` prüft den Fußzeilensatz für Europe/Berlin und für fehlende Zone (UTC).
- `modules/imkerei/internal/api/testdata/medicine-record-print-{de,en}.html` – Golden-Dateien um den neuen Satz ergänzt.
Prüfungen: ./scripts/check – grün; ./scripts/browsercheck --flow imkerei/bestandsbuch – grün (4/4, Exit 0)
Review-Punkte:
- Doc-Kommentar round.go:109-112 – behoben.
- Hinweis Ablaufdatum Kalenderdatum (UTC) vs. Vereinszone – im Ausdruck behoben (Fußzeile: „Datumsangaben gelten in der Zeitzone des Vereins (Europe/Berlin). Das Ablaufdatum der Charge ist ein Kalenderdatum (UTC) und wird nicht umgerechnet.“ / en entsprechend). In der CSV bewusst nicht übernommen: eine zusätzliche Hinweiszeile oder ein geänderter Spaltenkopf würde den Import in Tabellenprogramme bzw. bestehende Auswertungen ändern; der Auftrag schloss weitere Verhaltensänderungen aus. Die CSV nutzt ISO-Daten, das Ablaufdatum steht dort ebenfalls unverändert als Kalenderdatum.
Hinweise für Reviewer: Sonst keine Verhaltensänderung; Protokolle unter `WT/.cache/check-r2.log` und `WT/.cache/browsercheck-r2.log`.
