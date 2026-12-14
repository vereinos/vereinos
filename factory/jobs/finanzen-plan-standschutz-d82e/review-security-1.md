# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Zugriff: `PUT /api/budgets/{id}/lines` bleibt bei `RightClose` (`finanzen.abschliessen`, server.go:344). Sitzung und Recht werden im Router vor `decode` und vor dem Handler geprüft (server.go:436–443). Ein Konto ohne Recht bekommt also immer `403 forbidden` und erfährt weder 400, 404 noch 409. Für Berechtigte verrät die Reihenfolge 400 → 404 → `budget_adopted` → `budget_changed` → 422 nichts, was `GET /api/budgets/{id}` mit demselben Recht nicht ohnehin zeigt. Keine neuen Rechte, keine IDOR-Änderung, ein Verein je Moduldatenbank.
- Eingaben: `lines_sha256` ist `*string`. Fehlt der Wert oder ist er `null`, folgt `ErrInvalid` vor jedem Datenbankzugriff (budgets.go:89). Ein Wert vom falschen Typ scheitert schon an `decode` (400). Das Feld wird nur per `!=` mit dem gespeicherten Hash verglichen und landet nicht in SQL, Pfad oder Log. Die Größe begrenzen weiter `MaxBytesReader`/`MaxBody` und `DisallowUnknownFields`. Ein konstantzeitiger Vergleich ist unnötig, weil der Hash kein Geheimnis ist (GET liefert ihn).
- Atomarität/Wettlauf: Der Vergleich `seen != d.LinesSHA256` steht im bestehenden `inTx` direkt nach `draftBudget`, vor `categoryDirections`, DELETE/INSERT und dem Prüfprotokoll (store/budgets.go:436). `_txlock=immediate` (store.go:160) nimmt die Schreibsperre schon bei BEGIN, deshalb kann kein zweiter Schreiber zwischen Prüfung und Schreiben kommen. Bei einem Fehler wird zurückgerollt (store.go:235–237), es bleibt also keine Spur in Daten oder Prüfprotokoll. `TestSetBudgetLinesRace` lief mit `-count=20` lokal grün, die Store- und API-Tests ebenfalls.
- Der Vorrang von 409 vor 422 ist getestet (falscher Hash + unbekannte Kategorie → 409, keine Änderung).
- E2E-Ausnahme `vos.expectAnswer(`/api/budgets/${other.id}/lines`, 409)`: `isExpected` vergleicht genau Pfad und Status (check.ts:190–193). Die HTTP-Prüfung meldet ohnehin nur Antworten ab 500, die Ausnahme unterdrückt also nur die eine Chromium-Konsolenzeile „Failed to load resource … status of 409“ für diesen Pfad. Andere Pfade, andere Status, pageerror, CSP und sonstige Konsolenfehler bleiben Befunde. Die Ausnahme gilt nur in diesem Ablauf (Instanz je Test). Den Erfolg des zweiten Speicherns prüft der Ablauf selbst. Die Prüfung ist dadurch nicht allgemein aufgeweicht.
- Das verlängerte Zeitlimit des E2E-Ablaufs (480 s) betrifft nur den Testlauf und hat keine Sicherheitswirkung.
- Oberfläche: Hash und Basisliste kommen aus derselben `b`. Der Text kommt nur über i18n (de/en), keine Rohdaten in der Fehlermeldung.
- Fake-Server: Es ist nur Testcode, er ist nicht ausgeliefert.
- DSGVO: Der Hash umfasst nur Kategorie, Bereich, Richtung und Betrag. Er wird nicht geloggt und steht nicht im Prüfprotokoll. Es gibt keine neue Datenart, keine Änderung an Löschfristen, `/vos/export` und `/vos/erase`.
- Modulgrenzen, Lieferkette, Härtung: unberührt. Es gibt keine neue Abhängigkeit, keinen Container und keinen Header.
Urteil: OK
