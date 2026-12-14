# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff: `POST /api/prenotices/list` mit `RightCollect`, `GET /api/audit-report` und `/csv` mit `RightRead` über die vorhandene Routentabelle (`api/server.go`), also auf dem Server mit Session und Origin-Prüfung für POST. Ein Verein je Moduldatenbank und keine Objekt-IDs in den neuen Routen, daher kein IDOR-Pfad. Rollentests sind vorhanden.
- Eingaben: `format`/`lang` als Whitelist, leeres `collection_date` → 400, Datum über das vorhandene `collectionDate`; `since` streng per `time.Parse(RFC3339Nano)` geprüft, mehrfach angegebene Query-Parameter → 400 (`single`); Body auf 64 KiB begrenzt (vorhandenes `decode`). SQL nur mit Platzhaltern, auch in `AuditReportSince` und `writePrenotice`.
- Ausgabe: Druckseite über `html/template` (Kontoinhaber escaped), dieselbe CSP mit Style-Hash wie beim Formular, `no-store`, `no-referrer`. Die CSV hat `default-src 'none'`, `no-store` und `attachment`, und der Dateiname geht über `mime.FormatMediaType` aus serverseitig erzeugtem Datum und Sprachkatalog, also keine Header-Injection. Formelschutz `= + - @ Tab CR` (auch nach führenden Leerzeichen) für alle Textfelder; ungeschützt bleiben nur serverseitig erzeugte Datums- und Zeitwerte sowie Beträge.
- Geheimnisse/IBAN: Die Liste öffnet keine IBAN, sondern nur `iban_head` und die letzten vier Zeichen über `maskIBAN`, und der Test sucht die volle IBAN. `IBAN_SHOWN` ist deshalb zu Recht nicht nötig. Der Datenschlüssel wird nicht berührt.
- DSGVO: Logs der neuen Routen nur mit `rows` (keine Namen oder Referenzen). Kassenprüfung ohne IBAN und ohne Kontoinhaber-Namen, nur Pseudonym `sub`, Mandats-ID/-Referenz und Detailcode, aus dem 2-Jahres-`audit`. `prenotices` bleibt ohne Namen und IBAN, mit `ON DELETE CASCADE` an der Frist des Mandats. Das Ersetzen am selben Tag ist im Verarbeitungsverzeichnis (`records.go`, `docs/datenschutz/beitraege.md`) beschrieben. Export und Erase laufen unverändert über die vorhandenen Wege. Kein KI-Aufruf.
- Transaktion: Liste und `prenotices`-Zeilen in einer Transaktion, Renderfehler → Rollback (getestet). Warnungen in der Vorschau sind nur lesend und ändern weder `CreateCollection` noch `file_sha256`.
- Modulgrenzen: nur Moduldatenbank und modulinternes `sepa`, kein Kern-Paket, kein Docker- oder Host-Zugriff.
- Lieferkette: keine neue Abhängigkeit (nur Standardbibliothek).
- Fehlermeldungen: über das vorhandene `s.fail` (Codes ohne Interna).
- Tests: `go test ./modules/beitraege/...` grün.

Urteil: OK
