# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (web übersprungen, pnpm fehlt lokal)

Geprüft: Diff main...HEAD gegen spec.md und build.md; Schnittstelle gegen die Spec von F1b-ii (`finanzen-f1b-ii-entwuerfe-1df1/spec.md`).

## Schnittstelle für F1b-ii/F1c
`NewLine`, `NewEntry`, `Source`, `EntryError{Index, Err}` mit `Unwrap`, `BookEntries`, `ReverseEntry`, `nextNumber`, `checkBooking`, `ChainStart`, `chainTail`, `VerifyChain` und die sechs `Err*` stimmen mit der Spec überein (Namen, Parameter, Rückgaben). `BookEntries` ist alles oder nichts in einer Transaktion, Index im Fehler stimmt, Stapel ≤ 5000. F1b-ii kann dagegen bauen: `Entry` ist erweiterbar, `chainRecord` ist fest, `nextNumber` ist die einzige Stelle für die Untergrenzen, `checkBooking` bekommt `q` und `today`.

## Bewertung der Entscheidungen aus build.md
- **Storno-Prüfreihenfolge** (is_reversal, already_reversed, year_closed des Originals, Jahr von `booked_on`, Datumsregeln): vertretbar und deckt AK 3 und 6 ab. Eine Folge: `booked_on` in einem anderen, nicht eröffneten oder abgeschlossenen Jahr gibt `422 year_not_open` bzw. `409 year_closed`, obwohl die Spec-Regel „im Jahr des Originals, sonst 400“ lautet. Die Spec ist hier selbst widersprüchlich (AK 3 gegen Umfang), die Wahl ist nachvollziehbar und getestet.
- **Storno auf inaktive Konten**: richtig. Eine Korrektur darf nicht an einer Deaktivierung scheitern, und die Spec verlangt kopieren ohne Prüfung des Aktiv-Stands. Ein Test mit deaktivierter Kategorie ist vorhanden.
- **Kettenprüfung**: `broken_at` ist die erste Stelle, an der die Kette bricht (Sequenzlücke gibt die fehlende Stelle, Hash- oder `prev_hash`-Abweichung die Zeile). Nummernlücken stehen in `gaps` und ändern `state` nicht. Das passt zu F1b-ii (`after_restore`). Das Löschen der letzten Buchung bleibt unerkannt; die Verfahrensdoku nennt das als Grenze.
- **Listen-Endpunkt**: `{entries, more}`, Vorgabe 100, Obergrenze 500, Blättern über `after=<number>`, doppelte Parameter werden abgelehnt. Gut. Ein unbekanntes Konto ergibt eine leere Liste, das ist akzeptabel.
- **README-Satz Anfangsbestand**: Die Streichung ist ehrlich, weil die Spec keine Sperre verlangt. Es bleibt aber ein offenes Thema (siehe Befund 3).

## Befunde
1. [niedrig] store/chain.go (`VerifyChain`) – Die Prüfung läuft in `inTx`, also einer Immediate-Transaktion (Schreibsperre). Während sie das ganze Jahr liest, warten alle Buchungen. Außerdem lädt `queryEntries` das ganze Jahr in den Speicher und liest die Positionen je Buchung einzeln (N+1). Für Vereinsgrößen unkritisch → später eine lesende Transaktion bzw. eine einzelne Abfrage der Positionen je Jahr, ggf. in F1b-ii zusammen mit den Untergrenzen.
2. [niedrig] store/entries.go (`queryEntries`/`Entries`) – `readLines` je Eintrag, bis zu 500 Abfragen je Seite (N+1). Die Abfragen laufen im selben Prozess, die Seitengröße ist begrenzt → akzeptabel; bei Bedarf eine Abfrage mit `IN (…)` je Seite.
3. [niedrig] modules/finanzen/README.md – Der Satz „Ab F1b-i ist der Anfangsbestand gesperrt, sobald das Jahr Buchungen hat“ ist entfallen. Das ist richtig, aber ohne Eintrag geht der Gedanke verloren: `SetOpening` ändert nach Buchungen den Kassenbestand rückwirkend (und F1b-ii prüft „Kasse nie negativ“ gegen den Anfangsbestand) → Folge-Punkt im Backlog (Sperre oder Storno-ähnliche Korrektur des Anfangsbestands) anlegen.
4. [niedrig] store/entries.go (`ReverseEntry`) – Spec-Widerspruch (siehe oben): `checkYear(day.Year())` läuft vor dem Test „gleiches Jahr wie das Original“. Das Ergebnis ist ein anderer Fehlercode als in der Datumsregel der Spec. → im Spec-Nachtrag oder in der Verfahrensdoku festhalten; kein Codeänderungsbedarf.

Keine Befunde mit Schwere hoch oder mittel. Korrektheit: Trigger, CHECKs, doc_no-Suffix, Race-sichere Nummernvergabe (Immediate-Transaktion), Hash-Reihenfolge der Felder und Testvektor stimmen mit der Spec überein. Tests decken AK 1–11 ab (Tabellentest, Race-Test, Chain-Manipulation, Stapel, Rechte, Audit/Logs, Export/Erase); Doku und Manifest (2026.11.3) vorhanden. Konventionen (Englisch im Code, Deutsch in docs, `%w`, keine neuen Abhängigkeiten) eingehalten.

Urteil: OK
