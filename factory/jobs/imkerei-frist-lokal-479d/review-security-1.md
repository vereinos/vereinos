# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff: keine neuen Endpunkte, keine Änderung an Authentifizierung oder Rechteprüfung. `s.loc` wird in allen Sperr-Pfaden (`DeleteApiary`, `DeleteHive`, `UndoSplit`, `Erase`, `PurgeHolds`) durchgereicht; es gibt keinen Aufrufer von `holdEnd` mit UTC mehr (grep über `internal/store`).
- Modulgrenzen: nur Standardbibliothek (`time/tzdata`), kein Kern-Paket, kein Docker- oder Host-Zugriff. Das Modul kann `VOS_TIMEZONE` nur lesen, nicht setzen.
- Eingaben: `VOS_TIMEZONE` ist Konfiguration des Betreibers, keine Eingabe von Nutzern. `time.LoadLocation` lehnt Namen mit `..` und absolute Pfade ab, also kein Pfad-Zugriff außerhalb von zoneinfo. `Local` wird ausdrücklich abgelehnt (`main.go:63`). Ein ungültiger Wert bricht den Start vor `store.Open` ab, es gibt keinen stillen Rückfall, der die Löschfrist verschieben würde. Ein leerer Wert ergibt den Standard `Europe/Berlin`.
- Geheimnisse: keine. In Fehlermeldung und Log stehen nur der Name der Zone (Konfiguration) und keine personenbezogenen Daten.
- DSGVO/Löschfrist: Das Jahr wird über `latest.In(loc).Year()` bestimmt, das Ende ist `time.Date(Y+6,1,1,0,0,0,0,loc)`. Damit endet die Frist nie vor fünf vollen Jahren nach dem Ende des lokalen Kalenderjahres des jüngsten Eintrags. Gegenüber UTC liegt das Ende in Berlin 1–2 Stunden früher, wie vom Maintainer entschieden. `held_until` wird bei jedem Lauf von `PurgeHolds` neu berechnet und ist nicht das Löschkriterium. Alte UTC-Werte werden deshalb ohne Migration nachgezogen (`TestHoldMovesOldEnd`). Die Texte in `/vos/records` (de/en) und im README stimmen mit dem Code überein. Den Extremfall „Korrektur des jüngsten Eintrags verkürzt die Frist“ dokumentiert das README.
- Grenzfälle in den Tests geprüft: Silvester nach Ortszeit (2026-12-31T23:30Z ergibt Jahr 2027), die Grenze 22:59:59Z/23:00:00Z und der Vergleich mit `time.UTC`. `go test ./modules/imkerei/...` ist grün.
- Lieferkette (CRA): keine neue Abhängigkeit. `time/tzdata` gehört zur Standardbibliothek (BSD-Lizenz, EUPL-kompatibel) und macht das Image etwa 450 KB größer.
- Härtung: Dockerfile, Benutzer `65532`, `scratch` und `--read-only` sind unverändert. Fehlermeldungen beim Start enthalten keine Interna außer dem konfigurierten Wert.

Urteil: OK
