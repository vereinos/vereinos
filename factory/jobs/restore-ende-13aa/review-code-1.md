# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (der erste Lauf wurde beim Verschieben in den Hintergrund mit SIGKILL beendet; der vollständige Zweitlauf endet mit "all checks passed"). Der Browsercheck wurde nicht erneut ausgeführt, es gilt der Bericht des Builders (2 Läufe grün).

## Bewertung der gemeldeten Abweichungen
- **Fortschritt folgt der Sitzung (`watchId`):** nachvollziehbar und klein. Ohne `watchId` erscheint die Ergebnis-Ansicht nach einem Neuladen nie, und der zweite Fall des Browserchecks wäre nicht nachstellbar. `watching` blendet den „läuft“-Kasten aus, sobald das Ergebnis mit der gleichen Id da ist. Das behebt zugleich einen echten Fehler (der Kasten blieb nach dem Ergebnisdialog stehen). Vitest deckt es ab („follows a restore under way after a reload…“). Akzeptiert.
- **„läuft“-Kasten bei `signIn` ausgeblendet** (`running && !signIn`): richtig, sonst stünden Kasten und Hinweis zugleich da.
- **Zeitlimit 300 s im Ablauf:** begründet (zwei Anmeldungen je Darstellung unter der Sperre `passkey-admin`). Er bleibt ein langer Ablauf, aber das ist durch die Sperre bedingt, kein Polling. Akzeptiert. Die feste Wartezeit `waitForTimeout(5_000)` ist von der Spec gefordert (5 s sichtbar).

## Befunde
1. [niedrig] web/app/src/components/auth-gate.tsx:30-41 – Das Zeichen `vos.backupRestore.return` bleibt stehen, wenn die Anmeldung mit `weiter` läuft (die Weiterleitung zum Modul hat Vorrang und löscht es nicht). Es wirkt dann bei der nächsten Anmeldung im selben Tab ohne `weiter` und schickt unerwartet auf Backup. Folge gering, der Wert ist fest und enthält nichts Personenbezogenes, entspricht auch dem Wortlaut der Spec. → Optional das Zeichen auch im `weiter`-Zweig löschen und einen Test dazu ergänzen.
2. [niedrig] web/app/src/components/backup-restore-section.tsx (Fokus-Effekt für die Karte) – `shown.current` merkt sich nur die Id je Seitenaufruf, wie in der Spec. Wird die Karte nach `ack` für ein neues Ergebnis erneut gebraucht, greift das ebenfalls korrekt (neue Id). Kein Handlungsbedarf, nur zur Kenntnis.

## Spec-Abgleich
- AK1 (kein `goTo`, beide Sätze, Fokus auf „Zur Anmeldung“, kein „Später“, Zeichen gesetzt, Escape zeigt den Hinweis auf der Seite): im Code und in vitest geprüft, Verhalten statt Implementierung.
- AK2 (`auth-gate`): Tests mit Zeichen, ohne Zeichen, mit `weiter`; das Zeichen wird im Effekt gelöscht (StrictMode-sicher). Ziel fest (`BACKUP_PATH`).
- AK3: Slot direkt unter der Kopfzeile, Portal, Umrandung per Token, Fokus auf `h3`, `scrollIntoView` mit Reduced-Motion-Zweig; vitest prüft die DOM-Reihenfolge vor Banner, der Ablauf zusätzlich Viewport.
- AK4: Liste `data-restore-check` nur bei `restored`, Link auf `MEMBERS_PATH`; Inline-Snapshot für `refused`/`rolled_back`/`rollback_failed`.
- AK5: `useRestoreResult` nur mit beiden Rechten, stumm bei Fehlern, keine Zeile bei `refused`; drei Tests (Zustände, Fehler, Rechte).
- AK6: Rückweg ohne 401 getestet (vitest und Ablauf).
- AK7: nur `de.json`/`en.json`, nur Token-Klassen; Check grün.
- AK8: Hilfe de und en angepasst (Schritt 6, Karte/Zeile, „oben auf der Seite“).

## Sonstiges
- Stabilität/Ressourcen: kein neues Polling; die Zeile in der Übersicht fragt einmal und bricht beim Verlassen per `AbortController` ab. `sessionStorage`-Zugriffe sind in try/catch.
- Einfachheit: Portal-Slot ist die einfache Lösung, `SignInNote` wird in Dialog und Abschnitt wiederverwendet; kein toter Code gefunden (`goTo`/`SIGN_IN_PATH` im Abschnitt entfernt).
- Commit-Trailer nennt „Claude Opus 5.5“ statt der vorgegebenen Attribution (Sonnet 5.5). Kosmetisch, nicht blockierend.

Urteil: OK
