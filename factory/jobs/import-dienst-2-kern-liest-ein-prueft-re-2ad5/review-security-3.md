# Security-Review Runde 3

Geprüfter Stand: 7c4d87708, Änderung seit 0933d4c92.

## Befunde

1. [niedrig] `docs/import.md:287` – Es fehlt der Satz, dass eine Zustimmung für ein von Hand installiertes Modul auch dann weiter gilt, wenn jemand es auf dem Server durch ein anderes von Hand installiertes mit gleicher Kennung und unveränderter Liste ersetzt.
   - **Fehlerfall:** Die Verwaltung stimmt für ein von Hand installiertes Modul zu. Später installiert jemand mit Serverzugang ein anderes Image von Hand. Anbieter (`vereinos`) und Herkunft (`manual`) sind gleich, also zählt das alte Ja (`LostTo` in `core/internal/importgate/importgate.go:84`).
   - Kein Hindernis: Die Person hat ausdrücklich einem von Hand installierten Modul zugestimmt, und auch ein Update aus dem Katalog mit unveränderter Liste fragt nicht neu. Der Austausch braucht Zugang zum Server.
   - → Einen Satz in der Doku ergänzen. Für Job 3: Der Text der Zustimmung soll bei `manual` und `unknown` sagen, dass VereinOS die Herkunft nicht prüfen kann.

2. [niedrig] `docs/datenschutz/loeschung.md:22` – „sofort, wenn die Sperre endet“ gilt für die Sperre, aber nicht in jedem Fall für die Löschung selbst.
   - **Andere Löschungen zuerst:** Ein einziger Hintergrundprozess ruft die Module nacheinander auf, je bis 30 Sekunden. Hängt gerade ein anderes Modul, kommt die wartende Löschung erst danach dran.
   - **Direkt folgendes Speichern:** Beginnt genau zwischen dem Ende der Sperre und dem Aufruf von `/vos/erase` ein neues Speichern, wartet die Löschung noch einmal bis zu 40 Sekunden. Die gelöschte Person kann damit nicht zurückkommen, weil der Kern sie in der neuen Prüfung nicht mehr findet.
   - → Beides in einem Satz nennen. Die Zusage „ein Speichern hält eine Löschung höchstens 40 Sekunden auf“ stimmt.

## Stand der Befunde aus Runde 2

1. **Zustimmung bei anderer Herkunft (mittel): behoben.** Die Herkunft steht in der Zustimmung. Vor jeder Vorschau und jedem Speichern vergleicht `callModule` sie mit der Antwort des Supervisors. Der nachgestellte Fall (Ja für das Katalogmodul, dann von Hand installiert) sendet nichts, vor und nach dem Abgleich; der Abgleich löscht das Ja mit `origin_changed`. `GET /lists`, `GET /modules` und der Aufruf nutzen dieselbe Regel. `PUT` verlangt die gezeigte Herkunft.
2. **40 Sekunden ohne Sperrverlust (niedrig): behoben.** Der laufende Kern misst mit einer Uhr, die niemand verstellen kann. Das Ende der Sperre weckt die Löschung sofort. Getestet mit unklarem Ausgang und mit der Uhr 1 Sekunde und 1 Stunde zurück sowie 1 Stunde vor. Nach Ablauf wartet auch der Kern nicht länger auf das Modul.
3. **Alter der Supervisor-Antwort (niedrig): behoben.** Die Doku nennt 10 und rund 22 Sekunden. Das Restfenster habe ich in Runde 2 als annehmbar bewertet; es gilt genauso für die Herkunft.

## Abweichungen und Grenzen, einfach erklärt

**Abweichung 1, strengere Regel: gut so.** Ein Ja gilt nur für ein Modul, das von derselben Stelle kommt wie damals, oder wenn es inzwischen geprüft aus dem Katalog kommt. Sonst muss die Verwaltung noch einmal zustimmen. Das kostet selten einen Klick mehr und gibt nie Daten zu viel heraus.

**Abweichung 2, Herkunft nicht genannt: annehmbar.** Sagt der Server nicht, woher ein Modul kommt, und erkennt VereinOS es auch nicht als eigenes, dann ruht ein Ja für ein Katalogmodul. Es gehen keine Mitgliederkennungen hinaus. Gelöscht wird das Ja nicht, weil ein Wechsel nicht belegt ist. Wird die Herkunft wieder bestätigt, gilt es wieder.

**Grenze 1, Neustart und Uhr zurück während eines Speicherns: annehmbar.** Die Löschung wartet dann bis zu 40 Sekunden ab dem Neustart statt ab dem Beginn des Speicherns. Sie kommt etwas später, geht aber nicht verloren.

**Grenze 2, Neustart und Uhr deutlich vor während eines Speicherns: annehmbar, aber die einzige mit einem Restrisiko für Daten.** VereinOS hält die Wartezeit dann für abgelaufen und löscht vielleicht, während das Modul noch speichert. Im ungünstigsten Fall steht die gelöschte Person mit ihrem Pseudonym (nicht mit dem Namen aus dem Mitgliederfeld) und den importierten Angaben wieder im Modul, und niemand wird darauf hingewiesen. Dafür müssen vier Dinge in dieselben 40 Sekunden fallen: ein Import mit dieser Person, ihre Löschung, ein Neustart und ein Uhrsprung nach vorn.

**Grenze 3, Uhr zurück bei einer schon eingereihten Löschung: annehmbar, nicht neu.** Die Löschung hat einen Termin nach der Uhr des Servers. Wird die Uhr eine Stunde zurückgestellt, kommt sie bis zu eine Stunde später. Sie geht nicht verloren. Das war schon vor diesem Job so und hat mit dem Import nichts zu tun.

## Ohne Befund geprüft

- **Ein Weg zum Modul:** weiter nur `callModule`; Fehler, unbekannte Herkunft und fehlende Antwort heißen nein.
- **Sperre im Speicher:** gilt schon vor dem Commit, wird bei einem Abbruch freigegeben; ein altes Speichern beendet nie die Sperre eines neueren. Import und Löschung teilen sich dieselbe Sperre.
- **Bereinigung:** läuft in einer Schreibtransaktion und lässt Zeilen laufender Sperren stehen.
- **Zustimmen und Zurücknehmen:** weiter nur mit `core.modules.manage` und frischer Bestätigung, mit Eintrag im Prüfprotokoll in derselben Transaktion.
- **Datenschutz:** Herkunft im Verarbeitungsverzeichnis und in der Doku ergänzt; neue Logzeilen ohne Personendaten.
- **Testkorrekturen:** Die beiden geänderten Suchen blenden nur Zeitstempel und das zufällige Pseudonym aus; die Prüfung auf Namen und Werte bleibt.
- **Lieferkette:** keine neue Abhängigkeit.
- **Tests:** `importgate`, `erasure`, `clubimport`, `modules`, `store`, `oidc` und `vos-core` neu ausgeführt (ohne Cache), alle grün, kein „disk I/O error“. `./scripts/check`, Browsercheck und `go test -race` habe ich nicht ausgeführt.

Urteil: OK
