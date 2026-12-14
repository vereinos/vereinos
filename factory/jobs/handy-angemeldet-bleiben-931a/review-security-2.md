# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- **Befund 1 aus Runde 1 (Rotations-Cookie nach Lösch-Cookie):** behoben. `core/internal/auth/rotation.go` `commit` verwirft jetzt das angebotene Rotations-Cookie, sobald die Antwort schon eine `Set-Cookie`-Zeile mit gleichem Namen trägt (`setsCookie`, über `http.ParseSetCookie`). Das gilt auf allen drei Wegen: `WriteHeader`, `Write`/`Flush` und Commit nach dem Handler. Beim Abmelden, beim Abmelden überall und beim Widerruf der eigenen Sitzung kommt so nur noch das Lösch-Cookie beim Browser an.
- **Seiteneffekt der Korrektur:** Die Rotation in der DB ist schon passiert, wenn das Cookie verworfen wird. In den betroffenen Handlern wird die Sitzung aber gelöscht, und Login beendet die Vorgängersitzung über `endPrevious`. Falls ein künftiger Handler ein anderes Sitzungs-Cookie setzt und die rotierte Sitzung bestehen lässt, bliebe deren altes Token nur als `prev` gültig, bis zur nächsten Nutzung oder Rotation. Daraus entsteht weder eine Aussperrung noch ein zusätzlicher Zugriff. Der Mutex schützt `commit` weiterhin, das Verhalten bei parallelen Anfragen ist unverändert.
- **Test:** `TestSignOutAfterRotationIntervalOnlyClears` deckt `POST /logout`, `POST /logout-all` und `DELETE /sessions/{eigene}` nach 24 h über die echte `RotateCookies`-Middleware ab. Er erwartet genau eine leere Sitzungs-Cookie-Zeile mit Max-Age < 0. Mit `go test -count=1 ./core/internal/auth/` ist er grün.
- **Übrige Änderungen:** `devices.tsx` bekommt `role="alertdialog"` und einen Text für den Leerzustand, der über i18n kommt und von React escaped wird. Der Merge von `main` (fb6f47a) berührt nur Doku und Backlog. Neue Abhängigkeiten oder neue Datenflüsse gibt es nicht.

Urteil: OK
