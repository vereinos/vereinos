# Security-Review Runde 1
## Befunde
1. [niedrig] core/internal/members/import.go:168 – Ein auf Antrag gelöschtes Mitglied (Art. 17, `EraseRequest`) wird durch den erneuten Import einer alten Liste (z. B. eines früheren Excel-Exports) ohne Hinweis wieder angelegt; das Register kennt keine Spur der Löschung, die Vorschau zählt die Person als „neu“. Abgewiesen werden nur Personen, deren Löschfrist abgelaufen ist (`retention_expired`). → Nicht blockierend für Teil a: in `docs/import.md` und `docs/datenschutz/import.md` ausdrücklich darauf hinweisen, dass vor dem Import die Quelldatei um gelöschte Personen bereinigt sein muss; in einem späteren Job einen Hinweis in der Vorschau prüfen (ohne Namen zu speichern, z. B. gesalzener Hash des ImportKey mit Frist).

## Ohne Befund geprüft
- Zugriff: alle fünf Routen über `authorized` mit `core.members.write` (`roles.authorizer` prüft serverseitig); `POST /members` zusätzlich `p.Fresh`, sonst 403 `reauth_required`. Wizard-Stand nur unter `p.ID` des eigenen Kontos, kein IDOR (kein ID-Parameter).
- CSRF: Multipart-POST ohne Preflight wird über `auth.sameOrigin` (Origin bzw. Sec-Fetch-Site) für unsichere Methoden abgewehrt; Bearer-Header setzen Browser nicht selbst; `PUT /wizard` verlangt zusätzlich `application/json`.
- Upload: nur `r.MultipartReader()` + `NextPart`, kein `ParseMultipartForm`/`FormFile`, also keine Temp-Datei; `http.MaxBytesReader` (2 MiB + 64 KiB) auf dem ganzen Body, `io.LimitReader` je Part (Datei 2 MiB, sonst 8 KiB), Felder höchstens einmal, unbekannte Felder 400; MaxBytesError → 413.
- Speicher: Windows-1252-Dekodierung höchstens ×3 (6 MiB), keine Dekompression (kein Zip im Umfang), 5000 Zeilen/50 Spalten/100 Zeichen Kopf als Grenzen; Leerzeilen sind durch die Dateigröße begrenzt. Fehlerliste ≤ 100, Zellen auf 200 Zeichen gekürzt.
- Eingaben: SQL nur mit Platzhaltern; keine Pfade, Shell oder Templates; Datumsformate per Regex/Längenprüfung, Kalendertag über `members.CheckImport`; Statuswerte über feste Liste; `undefuse` entfernt nur das Export-Apostroph. Oberfläche rendert Zellen als Text (kein `dangerouslySetInnerHTML`).
- Digest/TOCTOU: Import liest und prüft die Datei neu, berechnet den Digest serverseitig über Zuordnung + getrimmte Werte (JSON-längenkodiert) und vergleicht; Duplikate gegen das Register werden innerhalb der Transaktion erneut geprüft; `_txlock=immediate` verhindert doppelte Anlage bei parallelen Importen.
- All-or-nothing: `members.Import` prüft alle Zeilen vor der Transaktion erneut, Inserts, `member.create` (`source=import`) und `import.members` in einer `store.Tx`; Rollback-Test per Trigger vorhanden und grün.
- Prüfprotokoll und Logs: nur Zahlen, Zielfeldnamen und Codes; `members.ValidationError` nennt Index/Feld, nie Werte; JSON-Decoder-Meldungen werden nicht weitergegeben; Fehlerantworten ohne Interna (500 nur `internal`).
- Löschfrist: `retention_expired` nutzt dieselbe Regel wie `PurgeExpired` (Jahr(left_on) + Frist < laufendes Jahr).
- Migration: `import_wizard` mit `ON DELETE CASCADE` auf `accounts` (foreign_keys aktiv), CHECK ≤ 2048 Byte, STRICT, Index für die Bereinigung; Purge beim Start und zyklisch, abgelaufene Stände auch beim Lesen gelöscht. Auskunft (`core/desk.json` → `import_wizard`) und Verarbeitungsverzeichnis ergänzt.
- Assistenten-Stand: nur Schritt, Trennzeichen, Zuordnung (validiert, ≤ 100 Zeichen je Überschrift, ≤ 2 KB); keine Datei, keine Namen.
- `Cache-Control: no-store` auf allen Antworten.
- Modulgrenzen: nur Kern-intern, keine Modul-, Docker- oder Supervisor-Berührung.
- Lieferkette: keine neuen Abhängigkeiten (go.mod, package.json, Lockfile unverändert).
- Tests `clubimport`, `members`, `vos-core` (Import/Wizard) lokal grün.

Urteil: OK
