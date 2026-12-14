# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff: Die neue Prüfung `checkGroup` (core/internal/supervisor/terminal.go) läuft vor `docker run`. Bei Abweichung scheitert sie geschlossen (503, kein Container, `<tid>/` wird über den bestehenden `defer`/`discard` entfernt). Scheitert die Gruppenabfrage, gibt es 500, ebenfalls ohne `docker run`. Es gibt keinen neuen Endpunkt, und der Supervisor-Socket bleibt nur für die Gruppe `vereinos` erreichbar.
- Rechte der Ordner: `ingress/` und `terminal/` sind `2750 vereinos-supervisor:vereinos`. Fremde lokale Benutzer kommen weiter nicht hinein. `<id>/` und `<tid>/` erben nur die Gruppe. Das setgid-Bit auf `<id>/`/`<tid>/` geht beim folgenden `chmod` auf `01733` verloren (der Supervisor ist nicht in `vereinos`). `terminalReadyMode` (`01731`) bleibt unverändert. vos-core bekommt jetzt über die Gruppe genau die Rechte, die docs/terminal.md vorsieht.
- `ensureIngressDir`: `chmod` nur bei `Perm() != 0750`. Vorher prüft `checkIngressDir` weiterhin Symlink, Besitzer sowie Schreibrecht der Gruppe und Zugriff für „andere“. Ein Ordner mit `0750` ohne setgid wird nicht mehr „repariert“, das fängt `checkGroup` ab. Für Module (ingress) gibt es diesen Schutz nicht. Dort führt die falsche Gruppe nur zu einem Funktionsfehler (vos-core erreicht den Ordner nicht), Rechte werden dadurch nicht erweitert.
- `RestrictSUIDSGID=`: Der Supervisor setzt kein setgid selbst. Das macht nur systemd-tmpfiles als root.
- tmpfiles `d` unter dem Ordner `/run/vereinos-supervisor`, der vereinos-supervisor gehört: Ein `d`-Eintrag folgt dort keinem Symlink, sondern bricht ab. Ein Supervisor, der das ausnutzen wollte, hätte über Docker ohnehin mehr Rechte.
- Härtung, Fehlermeldungen: Pfade und GIDs stehen nur im Supervisor-Log. Der HTTP-Body enthält nur `terminal_unavailable`/`internal` (`writeStatusError`).
- Eingaben: `tid` kommt aus `crypto/rand` (hex), daher entsteht kein neuer Pfad aus Benutzereingaben.
- Geheimnisse, DSGVO: keine Schlüssel, keine personenbezogenen Daten, Log nur mit Pfaden und GIDs.
- Lieferkette: keine neue Abhängigkeit (`slices` aus der Standardbibliothek).
- Tests: `TestIngressDirKeepsSetgid`, `TestTerminalGroup`, `TestCoreUnitPaths` und die übrigen Terminal- und Ingress-Tests sind lokal grün. Kriterium 2 weicht ab (Naht statt Test nur als root, mit Begründung). Die Abweichung ist sicherheitlich unkritisch, weil der Fehlerfall über die Naht vollständig abgedeckt ist (kein `docker run`, kein Rest).
Urteil: OK
