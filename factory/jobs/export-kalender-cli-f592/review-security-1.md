# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff `/calendar` und `/calendar/check`: `fresh()` → `allowed()` nutzt bei leeren `Kind.Rights` `access.Identifier` (`auth.Service.Identify`). Das lehnt fehlende Sitzungen ab (401), ebenso eingeschränkte Sitzungen (`factors.restricted()`) und deaktivierte Konten (`a.disabled_at IS NULL` im Sitzungs-JOIN). Danach wird `Fresh` verlangt (`reauth_required`). Die Rechteprüfung der übrigen Arten bleibt unverändert (Schleife über `Authorize`). Tests: `TestCalendarAccess`, `TestCalendarAudience`.
- Inhalt (`calendar/club.go`): `clubWhere` lässt nur `audience = 'all'` zu und nur `source` aus `visibleSources` (dieselbe Logik wie die Seite `/kalender`, Rechte aus `provides.rights`). Zusätzlich verlangt sie `EXISTS … disabled_at IS NULL` als zweite Sperre. Rollen- und persönliche Termine (auch eigene) fehlen. Die Konto-ID kommt aus dem Principal (`req.Account = p.ID`) und nicht aus der Anfrage, also keine IDOR-Lücke. SQL ist vollständig parametrisiert, die Quellen werden als JSON-Array über `json_each` übergeben.
- ICS-Injection: `SUMMARY`, `DESCRIPTION` und `LOCATION` laufen über `escapeText` (`\`, `;`, `,`, CR, LF, CRLF → `\n`). `URL` wird nicht maskiert, ist aber beim Anlegen durch `validURL`/`desk.ValidURL` auf http(s) und den eigenen Ursprung begrenzt; `Location` lehnt `unicode.IsControl` ab. Faltung bei 75 Oktetten ohne UTF-8-Bruch. UID = zufällige Termin-ID, keine Konto- oder Personendaten. Golden-Test zeigt: Der Abo-Feed ist byte-gleich geblieben.
- CSV/XLSX: `defuse` gilt für alle Zellen (auch `title`, `description`, `url`). Tab als neues Trennzeichen ist unkritisch, weil führendes `\t` schon entschärft wird.
- `/kinds`: verlangt eine Anmeldung, aber keine frische. Es liefert nur statische Metadaten (Spalten, Formate) der Arten, die `allowed()` erlaubt. Bei `ErrForbidden` wird die Art übersprungen, andere Fehler gehen über `fail`. Es gibt keine Daten und keine Zahlen preis. Test `TestKinds`.
- Parameter: `lang` nur bei `Kind.Lang`; `lang=` bei anderen Arten und `lang=fr` ergeben 400. `format=ics` nur bei `calendar`. ICS-Pflichtspalten werden geprüft. Die Spaltenliste ist begrenzt (Schubfachprinzip vor der Suche). `status` bei `calendar` ergibt 400.
- Prüfprotokoll: genau ein Eintrag `export.calendar` vor dem ersten Byte mit `format`, `columns`, `count`. Kein `status`, keine Titel, Orte oder IDs. Der Fehler-Log nennt nur Art, Format und Stufe. Test `TestCalendarAudit` mit Log-Puffer. Die Doku in `docs/datenschutz/pruefprotokoll.md` ist angepasst.
- Härtung der Antwort: `nosniff`, `sandbox`-CSP, fester Dateiname `calendar-YYYY-MM-DD.ics` (kein Header-Injection-Pfad), `no-store` über den bestehenden Handler. Eine abgebrochene Ausgabe löst `ErrAbortHandler` aus.
- CLI-Datei: `os.OpenFile(..., O_WRONLY|O_CREATE|O_EXCL, 0o600)`. O_EXCL folgt keinem Symlink und schließt den Wettlauf zwischen `Lstat` und Öffnen. `open()` läuft erst nach der Antwort 200, also bleibt bei 403 oder `reauth_required` keine Datei zurück. Bei Fehler oder Ctrl+C (`signal.NotifyContext`) wird nur eine selbst angelegte Datei gelöscht (`file != nil`). Fehlermeldungen enthalten keine Dateiinhalte. Tests: `TestExportOut` (Modus 0600, vorhandene Datei), `TestExportRemovesPartialFile`.
- CLI-Terminal: `xlsx` ohne `--out` auf ein Zeichengerät wird mit Exit 2 verweigert (`TestExportXLSXNotToTerminal`).
- CLI-Netz: Der Stream nutzt eine Kopie des Clients mit `CheckRedirect = ErrUseLastResponse`. Das Bearer-Token geht nur an die Basis-URL. Für den Kopf gilt `ResponseHeaderTimeout` 30 s, für den Körper insgesamt 1 h. Fehlerkörper werden bis `maxResponse` gelesen.
- Frische Bestätigung in der CLI über das bestehende `withReauth` (TOTP), getestet mit `TestExportReauth`.
- Modulgrenzen: `clubexport` liest den Kalender nur über das Interface `CalendarSource`, Module erhalten keinen neuen Zugriff. Keine neuen Abhängigkeiten.
- DSGVO: Es wird nichts auf dem Server gespeichert. Der Assistenten-Stand enthält weiterhin nur Schlüssel. Der `records`-Eintrag `export_wizard` ist ergänzt, der Datenschutzhinweis steht in `docs/datenschutz/export.md`.
- Tests `go test ./core/internal/clubexport/ ./core/internal/calendar/ ./core/cmd/vos/` grün.

Urteil: OK
