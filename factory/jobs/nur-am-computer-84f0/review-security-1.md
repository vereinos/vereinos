# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- **Auth:** `desktopView` (core/internal/auth/desktop_view.go:76) holt die Sitzung über `h.current` → `currentSetup` mit `regularOnly`. Eine Gast-Sitzung zählt dort nicht und bekommt 401 `unauthenticated`. Eine Sitzung mit fehlendem zweitem Faktor bekommt 403 `second_factor_required`. Ohne Sitzung kommt 401. Die Abweichung von Akzeptanzkriterium 4 (401 statt 403 für Gäste) ist begründet und sicherheitlich richtig: Die Route steht nicht auf `GuestRoutes`, das Fail-closed-Prinzip bleibt erhalten, und der Fall ist im Test „guest“ abgedeckt.
- **Autorisierung/IDOR:** Der Endpunkt gewährt keine Rechte und nimmt keine fremde ID entgegen. Actor und Target sind immer `sess.AccountID`. Eine Rollenprüfung ist unnötig, weil der Eintrag nur das eigene Konto betrifft. Die eigentlichen Aktionen prüfen ihre Rechte weiterhin auf dem Server. Der Kern schaut nicht auf das Gerät, deshalb lässt sich mit `sessionStorage` (vom Client änderbar) nichts gewinnen. So ist es gewollt: Bedien-Leitplanke, keine Sicherheitsgrenze, dokumentiert in `docs/nur-am-computer.md` und in der Hilfe.
- **CSRF:** Es gelten die vorhandenen Prüfungen in `ServeHTTP` (http.go): Same-Origin-Prüfung für unsichere Methoden (403 `forbidden_origin`) und Pflicht auf `application/json` (415), also mit Preflight und ohne CORS-Header.
- **Eingaben:** `decode` begrenzt auf 16 KiB, lehnt unbekannte Felder ab (Test „unknown field“ mit `width`) und gibt die Fehlermeldung des Decoders nicht weiter. `area` wird exakt gegen die feste Liste `DesktopViewAreas` geprüft, deshalb landen keine freien Texte im Prüfprotokoll. Die Listen in Go und TS sind per Test gleich gehalten (`TestDesktopViewAreasMatchUI`).
- **Rate-Limit:** 30 Einträge je Konto und Stunde. Gleitendes Fenster im Speicher unter Mutex. Die Map hat höchstens 1000 Konten. Ist sie voll, werden abgelaufene Konten entfernt, sonst gibt es fail-closed 429 (getestet). Der 31. Aufruf bekommt 429 mit `Retry-After` und erzeugt keinen Eintrag (getestet). Zusätzlich gilt das vorhandene Limit je Adresse und global für alle POSTs der Auth-API. Ein neuer DoS-Hebel entsteht nicht, weil anonyme POSTs (z. B. `login/begin`) das globale Budget schon heute verbrauchen können.
- **Audit/DSGVO:** Der Eintrag `auth.desktop_view` enthält nur die Konto-ID (Actor = Target) und `{"area": …}`. Er enthält kein Gerät, keinen User-Agent, keine Maße und keine IP. Das ist per Test geprüft (`len(en.Details) == 1`). Die Löschfrist folgt dem Prüfprotokoll. Der Eintrag ist in `docs/datenschutz/anmeldung.md` nachgetragen. Keine neue Tabelle, keine Migration, keine neue Datenart, die `/vos/export` oder `/vos/erase` betreffen würde. `sessionStorage` enthält nur die eigene Konto-ID, gilt nur für den Tab und wird beim Abmelden geleert (auch wenn das Abmelden fehlschlägt).
- **Logs:** Nur bei einem Fehler von `Append` wird über `h.internal` geloggt, und zwar nur Methode, Pfad und Fehler, ohne personenbezogene Daten.
- **Fehlermeldungen/Header:** Antworten mit festen Codes (`invalid_body`, `unauthenticated`, `too_many`, `internal`) ohne Interna. `Cache-Control: no-store` kommt aus `ServeHTTP`.
- **Oberfläche:** Der Hinweis und der Dialog nutzen kein `dangerouslySetInnerHTML`. Alle Texte kommen über i18n. Der Dialog wird per Portal in `body` gerendert, und `stopPropagation` verhindert, dass er das Wizard-Formular des Transports auslöst.
- **Lieferkette:** Keine neuen Abhängigkeiten, weder in Go noch in npm (`lucide-react` ist schon vorhanden).
- **Modulgrenzen/Härtung:** Keine Änderung an Modul-API, Supervisor, Containern oder Security-Headern.
- **Tests:** `./scripts/go-run go test ./core/internal/auth/` ist grün.

Urteil: OK
