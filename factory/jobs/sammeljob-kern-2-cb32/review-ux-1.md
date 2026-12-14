# UX-Review Runde 1

Geprüfter Teil: Teil 4 – vos-supervisor-CLI-Texte (`core/cmd/vos/supervisor.go`, `supervisor_actions.go`, `docs/cli.md`).

Die Änderung betrifft CLI-Ausgaben für Menschen (Fehlermeldungen, stderr-Hinweis, Doku). Geprüft gegen die Kriterien aus `spec.md`.

## Befunde

Keine Befunde. Im Einzelnen geprüft:

- **Fehlertext „is not a module ID“:** An allen vier Stellen (`status`, `backup list`, generische Aktionen wie `start`/`stop`, `backup create`) konsistent ersetzt. Der neue Wortlaut ist grammatisch korrekt Englisch (vorher „is no module ID“ war kein idiomatisches Englisch) und sagt klar, was falsch ist – die ID wird zusätzlich in Anführungszeichen (`%q`) gezeigt, sodass auch bei Tippfehlern mit Leerzeichen o. Ä. sichtbar bleibt, was genau geprüft wurde.
- **Leere Modulliste bei `list`:** Der neue Hinweis „vos-supervisor: no modules installed.“ erscheint nur im nicht-JSON-Pfad (`else`-Zweig), genau nach der Kopfzeile, auf stderr. Das passt zum bestehenden Muster von `backup list` und stört das `--json`-Skripting nicht (maschinenlesbare Ausgabe bleibt sauber). Exit-Code bleibt 0, wie spezifiziert – eine leere Modulliste ist kein Fehlerzustand, nur ein Hinweis für Menschen am Terminal.
- **Reihenfolge der stderr-Hinweise:** Bei leerer Liste und zugleich `supervisor: unavailable`/`off` erscheinen beide Hinweise (zuerst „no modules installed.“, danach der Supervisor-Hinweis). Beide Sätze sind für sich verständlich und eigenständig lesbar, keine Verwechslungsgefahr für Vorstände, die das Terminal selten nutzen.
- **`docs/cli.md`:** Die Tabellenzeilen zu `list` und `status <id>` wurden inhaltlich angeglichen; `status` verweist jetzt korrekt auf denselben Supervisor-Hinweis wie `list` (vorher dort nicht erwähnt), und bei `list` steht der neue Hinweis zur leeren Liste mit dem Zusatz „nicht mit `--json`“. Die Doku verwendet dieselben Begriffe wie die CLI-Texte selbst (`supervisor: off|unavailable`, „no modules installed.“), keine Diskrepanz zwischen Code und Doku.
- **Keine i18n-Lücke:** CLI-Texte dieses Tools sind wie im gesamten `vos`/`vos-supervisor`-Werkzeug durchgängig Englisch und nicht über das Oberflächen-i18n-System geführt – das ist bestehende Konvention für dieses CLI-Werkzeug, keine Abweichung durch diese Änderung.
- **Zustände abgedeckt:** leer (neuer Hinweis), Supervisor aus/unerreichbar (bestehender Hinweis, jetzt auch bei `status` dokumentiert), ungültige ID (klarere Fehlermeldung an allen vier Stellen). Kein KI-Bezug, keine Rechteprüfung in diesem Teil.

Urteil: OK
