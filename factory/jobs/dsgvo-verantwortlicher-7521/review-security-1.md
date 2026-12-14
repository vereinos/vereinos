# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Zugriff: `controller_http.go` prüft `core.privacy.manage` (`Manage`) für GET und PUT vor dem Lesen des Bodys; 401/403 getrennt, 500 ohne Interna. Mount `/api/v1/privacy/controller` (+ `/`) eigenständig, kein Überlappen mit `/api/v1/privacy/records`; nicht über die öffentliche Club-API erreichbar. Eine Zeile (`id = 1`) je Installation, daher kein IDOR.
- CSRF: PUT verlangt `Content-Type: application/json` (kein einfacher Cross-Site-Request ohne Preflight möglich).
- Modulgrenzen: Daten nur im Kern (`privacy_controller`), nicht im Back-Handler für Module, nicht in `/vos/records`-Aufrufen an Module; Modul-Vertrag unverändert.
- Eingaben: 16-KiB-Grenze per `MaxBytesReader` (413), `DisallowUnknownFields`, genau ein JSON-Objekt; Trimmen, UTF-8, Steuer-/Format-/Trennzeichen abgelehnt (nur `\n` in mehrzeiligen Feldern), Längen in Zeichen nach CRLF-Normalisierung; zusätzlich CHECKs in Migration 0030 (Länge, `dpo_appointed` NULL/0/1, `dpo_contact` nur bei 1). SQL nur mit Platzhaltern.
- Fehlerantworten: 400 enthält nur Feld-Codes, keine Werte; Decoder-Meldungen (können Eingabe zitieren) werden nicht weitergegeben.
- Ausgabe-Injection: Markdown maskiert jede Zeile (`escape` + `escapeBlockStart` gegen Listen-, Zitat-, Linien-, Setext-, Fence-Anfänge), harte Umbrüche statt roher Zeilen; Oberfläche rendert Werte als React-Text (kein `dangerouslySetInnerHTML`, keine `href` aus Nutzerwerten), Antwort wird typgeprüft geparst.
- Geheimnisse/Logs: keine Schlüssel; Logs nur mit Methode und Fehler, ohne Werte (SQLite-CHECK-Fehler enthalten keine Werte); Prüfprotokoll `privacy.controller_update` nur mit Feldnamen, in derselben Transaktion, bei unveränderten Werten kein Eintrag.
- DSGVO: Zweck, Rechtsgrundlage, Löschung (Überschreiben, Backups) und Empfänger im Kern-Eintrag `controller` in `records.go`; Ausnahme von Auskunft/Löschung begründet (keine Verknüpfung mit Mitglied/Konto); `dpo_contact` wird bei NULL/0 geleert (Datensparsamkeit); `Cache-Control: no-store` auf beiden Endpunkten. Keine KI-Aufrufe.
- Lieferkette: keine neuen Go- oder npm-Abhängigkeiten (nur Standardbibliothek `regexp`, `mime`).
- Härtung: Security-Header über `server.NewHandler` unverändert wirksam; keine Container-Änderungen.
Urteil: OK
