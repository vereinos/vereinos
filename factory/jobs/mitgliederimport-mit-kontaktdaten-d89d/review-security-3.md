# Security-Review Runde 3
Geprüft: `git diff aa9ef8bea..HEAD` auf `92ff821e6`, nur das Geänderte. Go-Tests für `clubimport` und `cmd/vos` neu ausgeführt (ohne Cache), grün. Speicher in einer Wegwerfkopie außerhalb des Worktrees mit erfundenen Daten gemessen. Oberflächentests, Browser-Abläufe und `./scripts/check` nicht selbst ausgeführt.

## Befunde
Keine.

## Ohne Befund geprüft
- **Mittlerer Befund aus Runde 2 (Speicherbedarf):** behoben. `warnNames` bildet je Name einmal eine SHA-256-Prüfsumme über die sortierten Eintrittsdaten; je Zeile geht nur diese in den Digest. Der Aufwand wächst nicht mehr mit Zeilen × Namensgleichen.
- **Messung:** Vorschau mit 5000 Zeilen, alle „Erika Muster“ mit je anderem Datum. Zugewiesener Speicher je Vorschau bei 5000 Namensgleichen im Register 39 MiB (verschiedene Namen: 37 MiB), bei 10 000 59 MiB (57 MiB). Der ganze Testprozess blieb bei höchstens 44 MiB; in Runde 2 waren es rund 1 und 3 GiB. Dauer unter 0,1 s.
- **Andere Stellen derselben Art:** 5000 Zeilen mit gleichem Namen und gleichem Datum (doppelte Zeilen) sowie 5000 schon vorhandene Personen liegen gleichauf (36 bis 58 MiB). Die übrigen Digest-Teile sind je Zeile fest begrenzt. In Vorschau und Import keine weitere Stelle gefunden, die Zeilen × Register aufbaut.
- **Schutz unverändert:** Kommt nach der Vorschau eine Person gleichen Namens dazu, ergibt der Import weiter `409`, auch jenseits der 100 gelisteten (Tests). Der neue Test begrenzt den Speicher im Vergleich zu verschiedenen Namen.
- **Neue Liste `contact_rows`:** höchstens 100 Einträge über dieselbe Funktion wie die anderen Listen, dazu `contact_rows_truncated`. Je Eintrag nur Zeilennummer und Name, der Name auf 200 Zeichen gekürzt; keine Kontaktdaten.
- **Weg der Namen:** nur in der Antwort der Vorschau (`no-store`) und im Speicher der Browser-Seite, auch auf der Ergebnisseite. Keine Logzeile und kein Eintrag im Prüfprotokoll verwendet die Liste; der Assistenten-Stand speichert nur die Auswahl. `vos` dekodiert nur die Zeilennummer und gibt keinen Namen aus.
- **Zugriff:** Rechteprüfung der Endpunkte nicht geändert, kein neuer Endpunkt.
- **Einschalten im Digest:** Die angekündigten Angaben (`enabling`) stehen jetzt im Digest. Schaltet jemand eine Angabe nach der Vorschau aus, schaltet der Import sie nicht unbemerkt wieder ein, sondern antwortet mit `409` (Test).
- **Oberfläche:** Namen als Text über React, kein rohes HTML, kein Browser-Speicher.
- **DSGVO:** `docs/datenschutz/import.md` nennt Zeilen und Namen mit Zweck, Grenze und „nicht gespeichert“.
- **Lieferkette, Module, Geheimnisse:** keine neue Abhängigkeit, kein neuer Modulzugriff, keine Schlüssel im Diff.

Urteil: OK
