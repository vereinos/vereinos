# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Identität: nur im React-Zustand des Assistenten; kein `localStorage`/`sessionStorage`/URL/`console` im Diff (grep). Nach `prepareRestore` im `finally` geleert (auch bei Fehler), ebenso bei „Später“, „Jetzt nicht“ (`reset`), „Zurück“ (`toSource`) und Schließen per Escape (`onClose = later`). Feld mit `autoComplete="off"`, `autoCorrect="off"`, `spellCheck={false}`; Datei-Eingabe wird nach dem Lesen geleert, Größe vor dem Lesen begrenzt (7 KiB). Fehlertexte nur über `restoreCodeKey` (feste Schlüssel, unbekannte Codes → `other`), kein Echo der Eingabe. Test prüft DOM und Storage nach dem Senden.
- Frische Bestätigung: Client ruft `confirm()` immer vor `applyRestore`; maßgeblich ist der Server (`core/internal/backuprestore/http.go`: `!p.Fresh` → `403 reauth_required`, Terminal → `403 not_in_terminal`), also nicht über die Oberfläche umgehbar.
- Upload: `XMLHttpRequest` gleicher Ursprung, Cookie-Sitzung; CSRF über die Origin-/`Sec-Fetch-Site`-Prüfung des Kerns (`auth.sameOrigin`), gilt auch für `application/octet-stream`. Größe vorab gegen `upload_max`, Durchsetzung auf dem Server; Abbruch per `AbortController` plus `DELETE`. Dateiname wird nicht gesendet (roher Body).
- `localStorage` nur `vos.backupRestore.seen` = Restore-ID, keine Personendaten.
- Protokoll-Download: Blob `text/plain`, Dateiname auf `[0-9a-f]` bereinigt, Anzeige als React-Text (kein HTML); Inhalt liefert der Kern (Etappe a, ohne Personendaten laut Spec).
- Antwortprüfung `toRestoreStatus` streng, unbekannte Zustände/Ergebnisse fallen auf sichere Werte (`failed`, `rollback_failed`).
- Rechte: Abschnitt nur mit `core.modules.manage` und `core.accounts.manage`; Server prüft unabhängig (403 → Abschnitt ausgeblendet). Handy: `useDesktopOnly('backup')` blockiert Start/Fortsetzen.
- 401 während laufender Wiederherstellung → Weiterleitung zur Anmeldung, keine Daten weiter angezeigt.
- Keine neuen Abhängigkeiten; Tests `backup-restore.test.ts` und `admin-backup-restore.test.tsx` grün (25/25).

Urteil: OK
