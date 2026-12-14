# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- **Zugriff GET /api/charge-history:** Die Route ist als `{"GET /api/charge-history", RightRead, s.chargeHistory}` in `server.go` eingetragen und läuft durch denselben Sitzungs- und Rechte-Wrapper wie die übrigen Routen. Die Rollen-Tabelle (`historyRoleCases` in `roleCases`) prüft 401 ohne Sitzung und 403 ohne `.lesen`. Ein IDOR über Vereinsgrenzen gibt es nicht, weil jeder Verein eine eigene Moduldatenbank hat. Alle Mitglieder des Vereins mit `.lesen` sehen, ist so gewollt, wie bei `open-items` und `charges`.
- **Datenumfang:** `HistoryCharge` und `HistoryPayment` sind eigene Typen ohne `created_by_sub` und `retain_until`. Der Test sucht in der rohen Antwort nach `created_by_sub`, `retain_until` und `sub-kasse`. Die Notiz der Zahlung war schon über `GET /api/charges/{id}` lesbar, sie ist also keine neue Datenart.
- **`held` (Abweichung von der Spec):** Es ist nur ein Boolean zum Pseudonym der Anfrage. Für Leser ist schon heute sichtbar, dass ein Pseudonym gesperrt ist: Sollliste und Kopf zeigen dann „gelöschtes Mitglied“. Neuer Personenbezug entsteht dadurch nicht.
- **Eingaben:** Die drei Parameter laufen über das vorhandene `chargeFilter` (`ValidMember`, `validPeriod`, `ValidCoreID`, mehrfach angegebener Parameter ergibt 400), dazu kommt die Pflichtprüfung. Die SQL-Abfragen sind durchgehend parametrisiert, die Unterabfrage auf `payments` ebenso. Ein unbekannter Schlüssel ergibt 404 über `ErrNotFound` und `s.fail`, ohne interne Details. Die Tabellentests decken 400 und 404 ab.
- **Schreibaktionen:** Die Oberfläche nutzt nur die vorhandenen B1b-Endpunkte. Cancel, Correct, Payments, Offsets und Refunds sind serverseitig alle `RightManage`. Nichts davon wurde geändert, Origin-Prüfung, 64 KiB und DB-Trigger gelten weiter. Die IDs gehen mit `encodeURIComponent` in den Pfad.
- **Pseudonym in /item?member=:**
  - Die Hülle setzt bei jeder Antwort `Referrer-Policy: same-origin`, ein webui-Test prüft das auch für `/item?member=…`. Der Ingress (`core/internal/ingress/proxy.go:701`) setzt seinen Standard `no-referrer` nur, wenn der Header fehlt. `same-origin` gibt die Adresse also nur innerhalb des Modul-Ursprungs weiter.
  - Der Hilfe-Link zum Kern (anderer Ursprung) trägt zusätzlich `rel="noopener noreferrer"`.
  - Ins Log kommt nur das Routenmuster. Das gilt für `logged` im Modul, und der Ingress loggt nur Modul-ID und Status. `TestChargeHistoryLogs` prüft, dass weder Pseudonyme noch Beträge, Zeiträume, Notizen oder Sub im Log stehen.
  - Im Browser-Verlauf steht nur das Pseudonym, kein Name. Namen kommen live aus dem Register und werden nicht gespeichert. Das ist vertretbar.
- **Service Worker:** `public/sw.js` lässt alles unter `/api` durch und cacht es nicht. `sw.test.ts` prüft das für `/api/charge-history`. Bei einer Navigation auf `/item` wird nur die Hülle gecacht, Daten nicht.
- **Frontend:** kein `dangerouslySetInnerHTML`, kein `innerHTML`, keine `console`-Ausgaben, kein `localStorage`. Die Abfrageparameter werden mit `URLSearchParams` gebaut.
- **`/api/me` `today`:** liefert nur das Datum, keine Personendaten.
- **Modulgrenzen und Lieferkette:** Geändert wurde nur in `modules/beitraege` und `web/beitraege`. Es gibt keine Kern-Migration und keine neuen Abhängigkeiten (go.mod, package.json und Lockfile unverändert).
- **Tests:** `go test ./modules/beitraege/...` ist grün.

Urteil: OK
