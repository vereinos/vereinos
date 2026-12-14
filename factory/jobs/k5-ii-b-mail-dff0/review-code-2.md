# Code-Review Runde 2
Prüfungen: ./scripts/check – grün
## Befunde
1. [niedrig] core/internal/mail/pacer.go:Kommentar zu `Pacer` – Der Satz nach „(HoldFor, at most MaxHold)“ ist nicht umgebrochen (eine sehr lange Zeile, „It lives in memory only; …“). → Beim nächsten Anfassen umbrechen.
2. [niedrig] core/internal/broadcast/worker.go:`Step` – Ein Abbruch durch Herunterfahren, der als endgültig zählt (`MaybeAccepted`), erhöht `failsRow` und kann bei fünf Treffern in Folge den Lauf auf `aborted` setzen. Das war schon vorher so und ist selten. → Nur beobachten.

Runde-1-Befunde geprüft:
- Hold (mittel): behoben. `HoldFor` gibt 0 bei empfängerbezogenen 4xx und sonst `min(Backoff, 5 min)`. `fail` setzt `Server` bei timeout, unreachable, 421 und 4xx vor RCPT richtig. Die Abweichung von AK 2 ist vom Orchestrator vorgegeben, in build.md und Doku benannt und mit Tests belegt.
- Herunterfahren (niedrig): behoben. `Retry(…, stopped)` wiederholt nach Abbruch nur, wenn die Antwort auf das Datenende nicht ausstand. Die Restunsicherheit steht in docs/e-mail.md.
- `Backoff(5)`: Kommentar ergänzt.
- `memberOf`: nach Begründung als Beobachtung akzeptiert.
- Neu `MaySend` (Security 1): Der Worker prüft vor jeder Mail, ob das Modul noch mit `core.mail.send` installiert ist, sonst `failed`/`module_removed`. Ein Lesefehler bricht nur den Schritt ab. Das ist einfach, hat Tests im Paket und im Wiring und keine Paketgrenzverletzung.

Urteil: OK
