# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Rücksprung (`auth-gate.tsx` Z. 30–41, 97–99): Das Ziel ist die Konstante `BACKUP_PATH`. Nichts davon kommt aus der URL oder dem Speicher, eine offene Weiterleitung gibt es also nicht. Die Weiterleitung greift nur, wenn man angemeldet ist, nicht `setupRequired` gilt, man auf `SIGN_IN_PATH` steht und es kein `weiter` gibt. `weiter` geht über `continuePath` weiterhin vor. Ist der zweite Faktor erzwungen (`enforced`), führt die Weiterleitung zwar auf `/verwaltung/backup`, dort greift aber wie bisher `SecondFactorRequiredPage`. Die Erzwingung lässt sich so nicht umgehen. Das Zeichen löscht ein Effekt, nicht das Rendern; das ist StrictMode-sicher.
- sessionStorage (`lib/backup-restore.ts`): Dort steht nur `vos.backupRestore.return = "1"`, ohne Identität, IDs oder Namen. Es gilt nur für diesen Tab, ein Speicherfehler wird abgefangen. Bleibt ein Zeichen liegen, führt das höchstens zur Seite Backup. Die Rechte prüft der Kern dort weiter auf dem Server (403 bedeutet: der Abschnitt bleibt still).
- Rückweg: Diff nur in der Oberfläche, `restore_staged.go`/Sitzungen unverändert. Nach `rolled_back` (ohne 401) zeigt der Dialog das Ergebnis wie bisher. Die Folge-Sitzung (`watchId`) ändert nur, was angezeigt wird, nicht wer was darf.
- Zugriff: `useRestoreResult` in `admin-home.tsx` läuft nur mit `core.modules.manage` und `core.accounts.manage`. Bei 403/404/Fehler bleibt er still. Durchgesetzt wird das weiter vom Kern über `GET /api/v1/system/backup/restore`. Es gibt keinen neuen Endpunkt und keine Änderung an der API.
- Eingaben/Injection: Es gibt keine neuen Eingaben. Ergebnisfelder gehen über React/i18n mit festen Schlüsseln aus (`outcome` aus einer festen Menge), `dangerouslySetInnerHTML` gibt es nicht. Das Portal zielt auf einen eigenen Slot.
- Geheimnisse/Logs: Keine neuen Logs, kein `console`. Der E2E-Ablauf läuft ohne Trace (Passkey über CDP), wie `core/anmelden`. Die Doku nennt ihn unter „Geheimnisse“. Die Testdaten sind erfunden.
- DSGVO: Es gibt keine neuen Daten und keine neue Löschfrist. Die Quittung bleibt in `localStorage` mit der Ergebnis-ID (wie bisher). Die Prüfpunkte sind feste Texte ohne personenbezogene Daten.
- Lieferkette: Es gibt keine neuen Abhängigkeiten (`react-dom/createPortal` war schon vorhanden).
- Härtung: Keine Inline-Styles, nur Klassen. CSP und Header sind unverändert.
Urteil: OK
