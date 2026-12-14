# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 1 (Reihenfolge `transport.apply` in der Doku) ist behoben. In docs/datenschutz/pruefprotokoll.md:57 steht jetzt „geschrieben, bevor Rollen angewandt werden und bevor der Supervisor einen Auftrag bekommt: ohne Eintrag weder Rollen-Schritte noch Auftrag“. Das passt zu `release`: Dort kommen erst die Abfrage `Jobs()` ohne Änderung, dann der Eintrag, dann die Rollen, dann `StartJob`.
- Befund 2 aus Runde 1 (U+2028/U+2029) ist behoben. In web/app/src/lib/transport.ts:279 lautet der Ausdruck jetzt `CONTROL = /[\p{Cc}\p{Cf}\p{Zl}\p{Zp}]/gu`. Ein Test in transport.test.ts prüft `A B C` gegen `A\\u2028B\\u2029C`. Damit zeigen Oberfläche und CLI (`stand.Quote`/`json.Marshal`) dieselbe maskierte Form.
- CLI `stand_apply.go`: `roles()` zählt nur Schritte im Plan des Kerns, und `releasedLine` gibt einen festen Text aus. Keine Daten aus der Stand-Datei landen in der Ausgabe. Zugriff und Ablauf sind unverändert.
- CLI `stand.go`, `cmdRoles`: Der Hinweis hat einen neuen Wortlaut, nennt aber weiter keinen Befehl, der Rollen am Browser vorbei anwendet. Der Golden-Test und der Test mit Steuerzeichen im Rollennamen (`‮`, `\u001b`, `\n`) bleiben unverändert maskiert.
- CLI `supervisor_actions.go`, `invalid_stand`: Nur fester Text, keine Interna und keine Rollennamen.
- Oberfläche: `introKey` wählt nur einen von drei festen i18n-Schlüsseln. `rolesApplied` kommt aus der Antwort des Kerns und steuert nur den Hinweistext. Rechte und Freigabe hängen nicht davon ab. Die neuen Texte in de/en enthalten keine Platzhalter und keine personenbezogenen Daten.
- Keine neuen Abhängigkeiten, keine Änderungen an Endpunkten, Prüfspur-Details, Logs oder Container-Konfiguration.

Urteil: OK
