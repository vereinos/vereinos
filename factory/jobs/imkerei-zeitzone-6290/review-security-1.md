# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Zugriff Bestandsbuch: `medicineRecordOf` (internal/api/medicinerecord.go) ruft `MedicineRecords` weiter mit dem `actor` aus `s.reader(r, sess)` auf. Die Filter `i.owner_sub = :sub` (Zugänge) und `accessCTE` (Behandlungen) in internal/store/holds.go sind unverändert. Neu sind nur die Grenzen `from`/`to`, und zwar ohne Lücke und ohne Überlappung: 1.1. 00:00 in loc bis `AddDate(1,0,0)` minus 1 ms, inklusive. Einträge anderer Jahre oder Personen kommen also nicht hinzu. Kriterium 4 testet beide Jahre gegenseitig: Der Eintrag steht in 2027 und fehlt in 2026.
- Eingabe `{year}`: Die Prüfung ist unverändert streng (genau vier Ziffern, 2000 bis zum laufenden Jahr). Nur die Obergrenze kommt jetzt aus `Now().In(loc)`. Ein künftiges Jahr bleibt `400`.
- Rechte, Endpunkte, Routen: unverändert. `Location()` ist nur ein Getter im Store-Interface und kein neuer Handler.
- Zonen-Konfiguration: `VOS_TIMEZONE` geht wie bisher durch `loadZone` (cmd/imkerei/main.go). Ungültige IANA-Namen und `Local` brechen den Start ab, es gibt keinen stillen Rückfall. `store.Open` setzt bei nil `DefaultZone`, also gibt `Location()` nie nil zurück. In ui/medicinerecord.go fängt `rec.loc()` nil mit UTC ab. Kein Panic-Pfad.
- Logs: Der Diff fügt keine Log-Zeilen hinzu. Fehlermeldungen von `loadZone` enthalten nur den Zonennamen (Konfiguration, kein Personenbezug).
- DSGVO: keine neuen Datenarten, keine Migration, `vos.go` (Export/Erase/Records) unverändert. Löschfrist und Sperre rechneten schon vorher in loc.
- Modulgrenze: Der Diff ändert nur `modules/imkerei`, `web/imkerei` und die README. Kein Kern-Paket, kein Docker- oder Host-Zugriff.
- Lieferkette: keine neuen Abhängigkeiten (go.mod, package.json und Lockfiles unverändert).
- Ausgabe: CSV-Zellen gehen weiter durch `csvText` (Formel-Injection). Der Druck nutzt weiter das escapende Template. Das Datumsformat ändert sich nur in der Zone.
- Tests: `go test ./modules/imkerei/...` ist grün.
Urteil: OK
