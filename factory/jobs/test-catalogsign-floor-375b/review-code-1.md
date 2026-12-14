# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (im WT; Tag v2026.11.14 und Docker vorhanden, Subtest „floor tag“ lief also mit)

Keine spec.md im Job; geprüft gegen den Auftrag in build.md: check wieder grün, „floor tag“ ohne fest verdrahtete Modulliste, doppelt gepinnte Module in scripts/catalog-sign ablehnen.

- Skript: Die Prüfung `case $pinned in "$id "* | *"\n$id "*)` steht vor allen anderen Pin-Prüfungen und erkennt nur genaue IDs, weil nach der ID ein Leerzeichen kommen muss (`spenden` stößt also nicht mit `spenden-x` zusammen). Die ID ist in Anführungszeichen gesetzt und kann durch `entry_re` sowieso nur `[a-z0-9-]` enthalten. Das Programm bricht mit Exit 1 ab, bevor etwas geschrieben wird. Der Kommentar zu den Exit-Codes ist angepasst.
- Test: Der neue Tabellenfall „pinned twice“ deckt die Ablehnung ab. „floor tag“ prüft jetzt das Verhalten statt einer festen Liste: spenden wird ausgelassen, jede Auslassung hat den Grund „needs a core newer than <floor>“, die Zusammenfassung nennt die Auslassungen in derselben Reihenfolge, jeder Pin ist genau einmal entweder signiert oder ausgelassen, und Einträge plus Auslassungen ergeben die Zahl der Pins. Das ist eine vollständige Aufteilung und hängt nicht an der Modulliste eines Releases.
- Rückfallweg (leere Pins, dann gelten die Pins des Tags): v2026.11.14 pinnt spenden nicht. Damit kann der Fall nicht eintreten, dass ein vorhandener spenden-Pin mit dem aktuellen Manifest kollidiert.

## Befunde
1. [niedrig] scripts/catalog-sign:55 – Die neu umbrochene Kommentarzeile „a file changed during the run, 2 wrong usage, …“ ist deutlich länger als die anderen Zeilen des Blocks. → Block neu umbrechen.
2. [niedrig] core/internal/supervisor/catalogsign_test.go:828 – Die Mehrfachzählung über `strings.Count(" "+strings.Join(leftOut, " ")+" ", " "+id+" ")` ist schwer zu lesen. → Eine `map[string]int` beim Einlesen der Auslassungen wäre klarer; am Verhalten ändert das nichts.

Urteil: OK
