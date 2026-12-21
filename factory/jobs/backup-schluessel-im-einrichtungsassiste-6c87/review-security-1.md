# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Identität: Sie liegt nur im React-Zustand von `BackupSetupDialog` (`pair`). Die Datei ist bis auf den Kopieren-Knopf unverändert. Jeder Schließweg ruft `reset()` (`setPair(null)`, `copy.clear()`), nach erfolgreichem Eintragen kommt zusätzlich `setPair(null)`. `wizard-backup.tsx` hält nur `key` (`loading|missing|ok|other`) und `setup` (bool), nie die Identität. Weder in `localStorage`/`sessionStorage` noch in der Adresse noch per `console`/Log. Die Vitest-Prüfung (AK 5) und die E2E-Prüfung (`body`, `localStorage`/`sessionStorage` ohne `AGE-SECRET`) decken das ab.
- Server: Es geht nur `pair.recipient` über `installRecipient` innerhalb von `withReauth` an den Server (`useReauth(totp, backup.setup.reauthDetail)` wie in `admin-backup.tsx`). Kern-Endpunkte bleiben unverändert, die Rechte (`core.modules.manage` für keygen/recipient, Lesen mit `system.read`/`modules.manage`) prüft weiter der Server. Die Oberfläche blendet nur aus. Ein 403 beim Lesen ergibt `other` (Text ohne Knopf), eine Abmeldung läuft über `useApiError`.
- Formular im Formular: Die Dialoge stehen außerhalb des `<form>` des Assistenten. Es gibt also keinen unbeabsichtigten Submit (`PUT /club/wizard`), und das Abtippen der letzten 4 Zeichen samt Reauth bleibt erhalten.
- Zwischenablage: `useCopy` schreibt nur im `onClick` des Knopfs „Kopieren“ (`navigator.clipboard.writeText(pair.identity)`). Bei Erfolg und Fehler kommt nur eine feste i18n-Meldung in die `aria-live`-Region, nie der Wert selbst. `clear()` beim Neustart. Die Auslagerung nach `lib/clipboard.ts` und `components/copy-status.tsx` ändert am Verhalten von `domain-setup.tsx` nichts (die Fehlermeldung ist jetzt ein Parameter, derselbe Text). Dass sich die Zwischenablage nicht leeren lässt, sagen die Hilfeseiten (de/en) offen.
- „Jetzt nicht“ im Assistenten ruft `dismissReminder()` nicht auf, die Erinnerung bleibt also. Das ist kein Sicherheitsverlust.
- Verweis `BACKUP_PATH` ist eine feste interne Route, nichts kommt aus Benutzereingaben.
- Keine neuen Abhängigkeiten (`package.json`/Lockfile unverändert), keine neuen personenbezogenen Daten, keine Änderungen an Headern oder Containern.
- Doku: Der `keygen`-Weg für Versierte behält `shred -u` und den Hinweis „Identität sofort vom Server holen und dort löschen“. Neu ist nur `sudo cat` der öffentlichen Empfängerdatei, die nichts Geheimes enthält.
- Tests: `club-wizard.test.tsx` und `admin-backup.test.tsx` mit vitest grün (95/95).

Urteil: OK
