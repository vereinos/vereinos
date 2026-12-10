# Verzeichnis von Verarbeitungstätigkeiten (Art. 30 DSGVO)

- **Verantwortlicher:** ________________________________
- **Anschrift:** ________________________________
- **Vertretung (Vorstand nach § 26 BGB):** ________________________________
- **Kontakt:** ________________________________
- **Datenschutzbeauftragter:** Kein Datenschutzbeauftragter benannt
- **Stand:** 2026-11-04 09:30 UTC

Einige Angaben zum Verantwortlichen fehlen noch. Ergänzt sie in VereinOS unter Verwaltung → Verarbeitungsverzeichnis oder tragt sie von Hand in die leeren Zeilen oben ein.

## Kern

Keine Verarbeitungen gemeldet.

## Technische und organisatorische Maßnahmen (Art. 32 DSGVO)

- Verschlüsselte Übertragung: Verbindungen zum Kern laufen über HTTPS (TLS), mit eigenem, automatisch erneuertem Zertifikat oder hinter einem Proxy des Vereins. Module erreicht der Kern nur intern, mit einem signierten Aufruf je Anfrage.
- Anmeldung: mit Passkey und Benutzerverifikation, ohne Passwort, oder über einen externen Anbieter, den der Verein freischaltet. Eine Authenticator-App dient als zweiter Faktor; heikle Änderungen verlangen eine frische Bestätigung mit Passkey oder Code.
- Funktionen und Rechte: Jede Verwaltungsfunktion verlangt ein eigenes Recht, das der Kern bei jeder Anfrage prüft. Module erhalten nur die Rechte aus ihrem Manifest und je Modul verschiedene pseudonyme Kennungen.
- Prüfprotokoll: Verwaltungsaktionen stehen mit Zeit, Auslöser und Ziel in einem verketteten, gegen Änderung gesicherten Protokoll, ohne Namen und Inhalte.
- Verschlüsselte Backups: Kern und Module werden nachts gesichert und mit age verschlüsselt; der geheime Schlüssel liegt nie auf dem Server. Alte Backups löscht der Kern nach der Frist.
- Container-Härtung: Module laufen rootless, mit schreibgeschütztem Dateisystem, ohne Capabilities, mit Speicher- und CPU-Grenzen und ohne Internet, sofern sie es nicht offen anfragen. Jedes Modul hat eine eigene Datenbank.
- Löschfristen: Der Kern löscht nach den Fristen dieses Verzeichnisses selbst und gibt endgültige Löschungen an alle Module weiter, bis sie bestätigt sind.
- Mehr dazu, auch was der Verein selbst ergänzen sollte, steht in der Hilfe unter /hilfe/verarbeitungsverzeichnis.
