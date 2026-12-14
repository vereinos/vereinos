# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff: alle fünf Endpunkte über `authorized()` mit `access.Authorizer` und `core.members.read` auf dem Server (`http.go:661`); `/members` und `/members/check` verlangen zusätzlich `p.Fresh` (403 `reauth_required`), genau wie `dataexport` `member(true, …)`. Tabellengetriebene Tests für 401/403/reauth (`http_test.go:40f`). Assistenten-Stand nur unter der eigenen `p.ID`, kein ID-Parameter, also kein IDOR. Schreibtisch-Quelle prüft das Recht vor dem Lesen des Stands (`desk.go:586`).
- CSRF: PUT/DELETE laufen durch die zentrale Origin/Sec-Fetch-Site-Prüfung in `auth.Identify`; PUT verlangt zusätzlich `application/json`. Der Download ist GET, das Sitzungs-Cookie ist `SameSite=Strict`, eine fremde Seite kann also keinen Export auslösen.
- Prüfprotokoll: `export.members` wird nach `members.Count` und vor `WriteHeader` geschrieben. Schlägt das fehl, gibt es 500 und keine Daten. Details enthalten nur `format`, `columns` (feste Schlüssel), `status` und `count`, keine Namen und keine Mitglieds-IDs. `check` schreibt nichts.
- CSV-Formel-Injektion: `defuse` setzt `'` vor `= + - @ \t \r` (`write.go:1135`); das Quoting erledigt `encoding/csv`. Der Test deckt `=HYPERLINK(…)`, `-1+1`, `;`, `"` und Zeilenumbruch ab. Steuerzeichen in Namen lehnt `members.checkName` ohnehin ab. Die Kopfzeile besteht nur aus festen Schlüsseln.
- vCard: Escaping von `\` `,` `;` und Zeilenumbrüchen nach RFC 6350 3.4 in FN und N. Zeilen werden bei 75 Oktetten gefaltet, ohne ein UTF-8-Zeichen zu teilen; Zeilenende CRLF. `UID` erscheint nur, wenn `id` gewählt ist, und die ID ist eine serverseitig erzeugte UUID.
- JSON: Werte gehen über `json.Marshal`, Schlüssel nur aus der geprüften Spaltenliste. Nicht gewählte Spalten kommen in keinem Format vor.
- Eingaben: `ParseRequest` liest die rohe Query, lehnt Wiederholungen, unbekannte, leere und doppelte Werte ab und schickt die Werte nie zurück (nur Feldcodes). Ungültiges gibt 400, nie 500. Die Spaltenliste ist durch `len(Columns)` begrenzt. SQL läuft nur mit Platzhaltern (`statusFilter`, Wizard-Abfragen).
- Antwort-Härtung: `Cache-Control: no-store` auf allen Antworten, `nosniff`, `Content-Security-Policy: sandbox; default-src 'none'` und ein fester `Content-Disposition`-Dateiname (nur Datum und Endung), also keine Header-Injektion. Fehlertexte sind feste Codes ohne Interna.
- Abbruch: `panic(http.ErrAbortHandler)` bricht die Verbindung ab, statt eine scheinbar vollständige Datei zu liefern. Der Server hat keine eigene Recover-Middleware, die das als 500 umdeuten würde.
- Logs: Ein abgebrochener Download loggt nur Format, Stufe und `canceled`, ohne Fehlertext. Das ist richtig, weil `scanMember`-Fehler die Mitglieds-ID enthalten. Im Standardpfad von `fail` landen nur Fehler von Count, Audit oder Wizard-SQL, keine mit Namen oder IDs. Der Log-Puffer-Test ist vorhanden.
- Speicher und Zeit: seitenweise mit `MaxLimit` (500) und `bufio`, nie die ganze Liste im Speicher. Der Kern hat `WriteTimeout` 30 s.
- Assistenten-Stand: `MaxBytesReader` 2 KB, `DisallowUnknownFields`, kein nachgeschobenes JSON, strenge Prüfung jedes Felds (Step 0..2, bekannte Spalten ohne Doppelte, Status, Format, Trennzeichen). Ein gespeicherter Stand wird beim Lesen erneut geprüft. Der Decoder-Fehlertext wird nicht weitergegeben.
- Migration 0032: `STRICT`, `account_id` als PK mit `REFERENCES accounts ON DELETE CASCADE` (`foreign_keys(1)` ist im Store an), `CHECK` auf Länge ≤ 2048 und das RFC-3339-Muster, Index auf `updated_at`. Die Purge (beim Start, dann periodisch) und das Löschen beim Lesen arbeiten mit einem lexikografisch korrekten UTC-Vergleich. Kontolöschung ist getestet (`http_test.go:398`).
- DSGVO: Der Eintrag `export_wizard` in `records.Core` hat Zweck, Datenarten, Rechtsgrundlage, 90 Tage Frist und keine Empfänger. Die Auskunft nimmt den Stand in `core/desk.json` auf (Zuordnung in `dataexport/records.go`). `docs/datenschutz/export.md`, `auskunft.md`, `pruefprotokoll.md` und `verzeichnis.md` sind passend ergänzt. Datensparsamkeit: Vorauswahl Vorname, Nachname, Status, Filter aktiv, `id` nicht vorausgewählt, vCard nur mit Namen. Kein KI-Aufruf.
- Modulgrenzen: nur Kerndaten, kein Modulaufruf, keine neue Oberfläche für Module.
- Lieferkette: keine neue Abhängigkeit (Go nur Standardbibliothek, Web ohne neue Pakete).
- Tests `go test ./core/internal/clubexport/ ./core/internal/members/` grün.

Urteil: OK
