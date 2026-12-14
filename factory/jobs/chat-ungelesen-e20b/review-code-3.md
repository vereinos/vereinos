# Code-Review Runde 3
Prüfungen: ./scripts/check – grün (gofmt, vet, go test ./..., Modul-Manifeste, shellcheck, web typecheck + vitest, `web/chat` 146 Tests, +1 gegenüber Runde 2). Kein Go-Code geändert, daher kein neuer `-race`-Lauf nötig.

## Befunde

Keine. Der Befund „mittel“ aus Runde 2 (`muteFailed`/`announce` bleiben beim Gesprächswechsel stehen) ist mit Commit fd9e1e9 behoben:

- `web/chat/src/components/conversation-view.tsx:56-61` – im bestehenden `useEffect(() => { … }, [id])`, der beim Wechsel der `id` bereits `atBottom`/`seen` zurücksetzt, wird jetzt zusätzlich `setMuteFailed(null)` und `setAnnounce(null)` aufgerufen. Das ist genau der in Runde 2 vorgeschlagene, minimale Fix – keine neue Abstraktion, kein `key={id}`-Remount (der laut Hinweis für Reviewer Scroll-Refs und Composer-Entwurf unnötig verwerfen würde).
- Test: `web/chat/src/mute.test.tsx` „a failure does not come back after switching to another conversation and back“ – Fehler in Gespräch 1 erzeugen, zu Gespräch 2 wechseln (Alarm verschwindet), zurück zu Gespräch 1 wechseln → kein `[data-mute-error]`, leere Liveregion. Ich habe das selbst nachvollzogen: mit den zwei `useEffect`-Zeilen aus dem Commit entfernt (nur im Arbeitsverzeichnis, danach zurückgesetzt) schlägt genau dieser Test fehl (`expected <p role="alert"> to be null`), alle anderen 145 Tests bleiben grün. Der Test deckt Verhalten ab (sichtbarer Alarm + Liveregion-Text), nicht Implementierung, und nutzt echte Navigation über die Listen-Links im Standardlayout – also genau den Fall ohne Neu-Mount, der die Regression zeigt.
- Nichts Neues bricht: `./scripts/check` ist mit dem Fix grün, die Testanzahl stieg nur um den einen neuen Test; keine anderen Dateien in diesem Commit außer der präzisierenden Doku-Formulierung in `docs/datenschutz/chat.md` (sachlich korrekt, „je Mitglied höchstens … alle 10 Minuten“ statt „je Gespräch und 10 Minuten“ – entspricht der Semantik von `notified_at` je Mitgliedschaft, kein Sicherheits- oder Testbefund hierzu offen).

Urteil: OK
