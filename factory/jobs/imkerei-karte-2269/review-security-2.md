# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 1 (niedrig, CSP-Injection über den Host in `mapConfig`) ist behoben. `modules/imkerei/cmd/imkerei/main.go:97-131`: `validHost` nimmt nur eine IP über `netip.ParseAddr` ohne Zone an oder einen DNS-Namen nach der Regex aus dem Review, geprüft in Kleinschreibung. `validPort` nimmt nur einen leeren Port oder eine Zahl von 1 bis 65535 an. Weil zusätzlich `strconv.Itoa(n) == port` gilt, fallen auch `+1` und führende Nullen heraus. Die Prüfung läuft vor dem Schema-Zweig und gilt damit für `https` und `http`. Go dekodiert den Host bereits in `url.Parse`, deshalb wird `%20` als Leerzeichen erkannt und abgelehnt. In `Origin` (`u.Scheme + "://" + strings.ToLower(u.Host)`) können deshalb nur noch `[a-z0-9.-]`, IPv6-Klammern mit Hex, `:` und `.` sowie ein numerischer Port landen. Ein `;`, `'`, `,`, `*` oder ein Leerzeichen kommt nicht mehr in `webui.CSP`.
- Tests: `TestMapConfig` (`main_test.go:224-236`) enthält Ablehnungsfälle für `;` (mit und ohne Leerzeichen), `'`, `,`, `*.example`, ein Leerzeichen, `%20`, `_`, eine IPv6-Zone, die Ports 0 und 65536, die führende Null sowie einen angenommenen Fall mit einer https-IP. Ich habe `go test -run 'TestMapConfig|TestRunRefusesMapTiles'` laufen lassen: grün.
- Nichts Neues: Commit 01f2166 ändert außer `mapConfig` und dessen Test nur `web/imkerei/src/index.css` (Spezifität der Leaflet-Übernahmen, ohne `url()`, ohne `data:` und ohne neue Quellen) sowie `web/e2e/flows/imkerei/karte.spec.ts` (nur Test, Farbprobe per CSSOM, unter der CSP erlaubt). Kern, SDK, Manifest und Abhängigkeiten sind unverändert, ebenso die Rechte und die Endpunkte. Neu sind nur die Imports `regexp` und `strconv` aus der Standardbibliothek. Die Fehlermeldung nennt den Wert des Betreibers, wie schon in Runde 1, und keine personenbezogenen Daten.

Urteil: OK
