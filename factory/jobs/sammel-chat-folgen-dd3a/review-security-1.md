# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff: `/vos/erase` weiter über `subject()` (Kern-Verifier); `Invalidate` hängt nur am bereits geprüften Erase-Pfad, ein Modulnutzer kann keine Verzeichnis-Abrufe auslösen. Je Erase höchstens ein zusätzlicher Abruf beim nächsten Zugriff (`stale`), mehrere Erases ergeben einen Abruf; Drosselung `attempt`/`forced` bleibt.
- Erase/DSGVO: `Directory.Invalidate()` leert `people`/`names`/`etag`/`success` unter Mutex, auch bei Fehler nach dem Commit (Aufruf direkt nach `Hub.Forget()`). Ein schon laufender Abruf wird über `gen` verworfen, sowohl bei 200 als auch bei 304; kein Rückfluss eines gelöschten Namens. Kein typisiertes nil im Interface (`main.go` setzt `vh.Directory` nur mit Anmeldung), `Invalidate` ist zudem nil-sicher. Keine Lock-Verschachtelung mit dem Hub.
- Entwurf (`web/chat/src/lib/renew.ts`, `chat.ts`): `take()` entfernt Route und Entwurf sofort aus `sessionStorage`, bevor `/me` läuft; Übernahme nur bei `me.subject === draft.subject`, alte Form ohne `subject` und leere Kennung verworfen. Bei 401/Fehler wird nichts übernommen. Gespeichert wird nur die pseudonyme Kennung, kein Name.
- Abmelden: `sendLogout` wertet Netzfehler und Nicht-2xx als Fehlschlag, `renew.setSignedOut()` bleibt vor dem Aufruf; Retry ruft nur `POST /logout` (Origin-Prüfung im Server unverändert). Hinweistext ohne Kennung, nennt die echte TTL.
- `login.go`: `maxSessionCookieLen = 64` ersetzt nur die Literale, Prüfung vor Hash/DB bleibt in `Subject` und `logout`.
- `counter.go`: `confirmed` löscht 0-Werte und nach vollständig gesendetem vollen Lauf fremde Kennungen (`prune` unter Mutex); gescheiterter Lauf ändert nichts. Logs weiterhin ohne Kennungen/Zahlen je Konto; `stopping` unterdrückt nur Fehler beim Herunterfahren.
- `retryAfter`: Sekundenwert ab Deckel vor der Multiplikation abgefangen (kein Überlauf zu negativer Dauer), HTTP-Datum auf `[0, MaxRetryAfter]` geklemmt; ein feindlicher Kern kann den Melder nicht länger als `MaxRetryAfter` anhalten.
- Menü, Composer, Manifest: reine Oberfläche, keine neuen Daten, kein `dangerouslySetInnerHTML`, Texte über i18n; Manifest-Farben sind statisch.
- Modulgrenzen: keine Kern-Pakete, keine Änderung an `sdk/`, `web/topbar`, keine Migration, kein neuer Endpunkt.
- Lieferkette: keine neuen Abhängigkeiten (Go und pnpm unverändert).
- Härtung: Dockerfile nur Kommentar geändert; Fehlerantworten unverändert ohne Interna.
- `records.go`/`docs/datenschutz/chat.md`: Löschfrist des Verzeichnis-Caches korrekt um „bei einer Löschung sofort verworfen“ ergänzt.

Urteil: OK
