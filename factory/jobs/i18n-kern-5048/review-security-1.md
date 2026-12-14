# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- `/api/v1/me/language` (`core/internal/auth/language.go`): Ohne gültige Sitzung kommt 401. Eingeschränkte Sitzungen (fehlender zweiter Faktor) lehnt `Identify` ab. Die Konto-ID kommt nur aus der Sitzung, es gibt keinen ID-Parameter, also keine IDOR-Lücke. PUT prüft `sameOrigin` doppelt (im Handler mit 403 und in `findSession` für unsichere Methoden) und verlangt `Content-Type: application/json`. Eine fremde Seite kann daher weder per Formular noch per `fetch` ohne Preflight schreiben. Es gibt keine CORS-Header, und die Antwort trägt `Cache-Control: no-store`. Der Pfad wird exakt geprüft, auch wenn das Präfix `/…/` eingehängt ist.
- Eingabe: Der Körper ist über `LimitReader` auf 1 KiB + 1 begrenzt. `DisallowUnknownFields` ist gesetzt, es darf genau ein JSON-Wert kommen (`Token()` muss `io.EOF` liefern). `""` und Zahlen ergeben 400. Die Allowlist `i18n.Valid` vergleicht exakt (Groß-/Kleinschreibung zählt). SQL läuft nur parametrisiert. Fehlermeldungen enthalten keine Interna. Im 500-Log stehen nur Methode und Fehler, nie der Wert.
- Migration 0033: Der CHECK enthält genau die 25 Codes, NULL ist erlaubt. Getestet sind INSERT und UPDATE mit `xx`, `DE`, `""`, `zh-hans` und `de-DE`. Ein Test hält `i18n.Codes`, `languages.ts`, `i18ncheck`, den CHECK und das `enum` in `topbar.v1.json` synchron. Die betroffenen Go-Pakete (auth, i18n, topbar, store, vos-core) laufen grün.
- `/api/v1/topbar`: Neu ist nur `account.language`, mit `omitempty`. Der Wert ist durch den CHECK abgesichert. Die CORS-Allowlist der Leiste bleibt unverändert. Dass Module die Sprache lesen können, steht in `sdk/topbar.md`. Die Gefahr ist gering, denn die Sprache verrät kaum etwas und ist auch über `Accept-Language` sichtbar.
- Ereignis `vos-topbar-language`:
  - Ein Modul oder eine fremde Seite kann die Kontosprache nicht setzen. PUT funktioniert nur vom eigenen Ursprung, ein Modul-Ursprung bekommt 403.
  - Ein Skript auf derselben Seite kann das Ereignis zwar selbst auslösen. Es hat dort aber ohnehin volle Kontrolle, und das Ereignis gelangt nicht über Dokument- oder Ursprungsgrenzen.
  - Jeder Empfänger (`onTopbarLanguage` in `web/ui`, Chat, Imkerei, `settings-context` in `web/app`) prüft mit `isOffered` gegen `OFFERED`. Erst danach fließt ein Wert in `loadLanguage`, in `<html lang>` oder in `vereinos.settings`.
  - `parseTopbar` übernimmt nur Codes, die `isLanguage` kennt.
- Die Übernahme im Kern-Client schreibt nur lokal und löst kein PUT aus, also gibt es keine Schreibschleife.
- Datenschutz:
  - Zweck und Löschfrist stehen in `docs/datenschutz/anmeldung.md`. Die Spalte verschwindet mit der Kontozeile, getestet in `TestDataExportAccountLanguage`.
  - Das Verarbeitungsverzeichnis (`records.go`, de/en) nennt die gewählte Sprache.
  - Die Auskunft enthält das Feld `language`, es fehlt bei NULL.
  - Es gibt keinen Eintrag im Prüfprotokoll und keine Logzeile mit dem Wert.
  - Es gibt keine Admin-API für fremde Konten.
- Lieferkette: keine neuen Abhängigkeiten in Go oder npm.
- Härtung: Die Security-Header setzt der Kern unverändert über `securityHeaders`. Es gibt keine neuen Container und keine Änderungen an Modulgrenzen. Module bekommen die Sprache nur über die Leiste, nicht über OIDC oder eine neue Schnittstelle.

Urteil: OK
