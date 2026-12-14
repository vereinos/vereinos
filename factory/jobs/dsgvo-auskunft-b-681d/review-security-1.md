# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff: `self` nimmt das Konto aus der Sitzung, `member` verlangt `Manage` (und frische Sitzung, wo verlangt) auf dem Server; die Bereiche bekommen nur die so ermittelte `Person`, eine ID von außen gibt es nicht. `OpenForExport` wird nur mit Zustell-IDs aus dem eigenen `ExportOf` aufgerufen (Wiring), nicht über HTTP.
- Nur Daten der Person: inbox filtert Zustellungen und Schritte über `member_id` (Unterabfrage auf `inbox_deliveries`), Einwilligungsereignisse über `member_id` + `delivery_id = ''`, Assistent über `account_id`; Ereignis-Details nur `way`/`reason`/`by` (Werte sind Konstanten wie `admin`/`self`, keine Konto-IDs), `prev`/`mac` fehlen. notify, push, desk, tiles, counters filtern über `account_id`; calendar nur `audience = 'account' AND account_id = ?` (Schema-CHECK schließt Rollen/alle aus), Feed nur `created_at`.
- Geheimnisse: Push liefert nur `Hostname()` des Endpunkts, kein Pfad, `p256dh`, `auth`; `push_queue` nur als Anzahl; kein Token-Hash des Kalenders; `notification_keys` fehlen.
- OpenForExport: nutzt `openVerified` (SHA-256 und Größe), setzt kein `opened_at`, schreibt kein Ereignis und kein Audit; der Wiring-Test prüft `opened_at`. In `dataexport` wird die Datei zusätzlich nur vollständig und mit exakter Größe übernommen (`LimitReader(Size+1)`), Größe gegen `maxFile` und Gesamtgrenze geprüft; beschädigte Datei → `files_incomplete`, kein Eintrag.
- ZIP-Pfade: Bereichsnamen `^[a-z]+$` (nicht `person`/`records`, eindeutig), Datei-ID muss UUID sein, Endung `^\.[a-z0-9]{1,8}$`; der Dateiname der Person erscheint nur escaped im Bericht (`html/template`, alle Funktionen liefern `string`), nie im Pfad.
- Grenze je Person: Schlüssel = Auslöser-ID + Ziel, gleitendes Fenster 3/24 h, im Speicher und von `Sweep` aufgeräumt; DELETE und abgebrochene Aufträge zählen weiter, nur `failed` und gescheiterter Start-Audit werden zurückgenommen (beides belegt keinen Platz). Prüfreihenfolge `409` → `429` → `503`, `Retry-After` aufgerundet, mind. 1 s. Die vereinsweite Grenze `MaxStorage` bleibt.
- Logs/Prüfprotokoll: Bereichsfehler nur mit `section` und Fehlertext ohne IDs/Titel; Audit-Details unverändert nur Status-Zähler; Wiring-Test prüft Log auf Titel, Dateinamen und Mitglieds-ID.
- Modulgrenzen: `dataexport` importiert keine Kernpakete, Verdrahtung nur in `cmd/vos-core`; Module erreichen die Lesefunktionen nicht.
- Oberfläche: `429`-Text über i18n, Zeit aus `retryAfter`, keine Daten aus der Antwort im DOM außer der Zeit.
- Lieferkette: keine neuen Abhängigkeiten.
- Tests der betroffenen Pakete (`dataexport`, `inbox`, `push`, `calendar`, `notify`, `desk`, `tiles`, `counters`, `cmd/vos-core`) grün.

Urteil: OK
