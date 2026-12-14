# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff `/api/tasks`: alle Routen über `s.api` (Sitzung 401, Same-Origin für PATCH/POST/PUT, Recht je Methode). `GET /api/tasks` filtert über `accessCTE` (Eigentum plus Freigaben, nur bei frischem Verzeichnis), `apiaryId` wird als UUID geprüft und mit `requireRole(RoleViewer)` abgesichert (fremder Stand gibt 404).
- IDOR `taskId`: `UpdateTask` lädt die Aufgabe nur über `accessCTE` mit `t.id = :id`. Nicht erreichbar gibt 404, VIEWER gibt `ForbiddenError` (403). Die Schreibrolle wird in derselben Transaktion geprüft.
- IDOR `hiveId`/`sourceId` (POST): Rolle EDITOR am Stand der Ernte, Volk muss in `harvest_hives` der Ernte stehen, Ernte muss `COMPLETED` sein, zusätzlich `writableHive(RoleEditor)` am aktuellen Stand des Volks. Eine Antwort, die verrät, ob ein Volk zu einer Ernte gehört, bekommt nur, wer am Stand schreiben darf.
- Gast-Allowlist: nur `GET/POST /api/tasks` und `PATCH /api/tasks/{id}` in `helperRoutes`. Eine Anfrage, die nur über `imkerei.helfen` durchkommt, erreicht nur Freigaben (`SharesOnly`). `/api/tasks/settings` ist für Gäste gesperrt (403). PUT verlangt `imkerei.staende.schreiben`. Die Einstellung gilt immer für `sess.Sub` und kann kein fremdes Konto treffen.
- Eingaben: Status gegen eine feste Liste geprüft, Art bei POST nur `HarvestTaskKinds`, Quelle nur `harvest`. `dueDate` wird streng als `YYYY-MM-DD` geparst (Roundtrip-Vergleich), höchstens 365 Tage voraus. Body über `MaxBody` begrenzt. Alle SQL-Abfragen sind parametrisiert, die Migration hat CHECKs für Länge, Status, Datumsformat sowie `closed_at` und Status.
- Migration 0021 und Trigger: `tasks_follow_hive` führt `apiary_id` beim Umzug nach, sodass die Zugriffsprüfung nicht auf den alten Stand zeigt. `tasks_treatment_gone` löscht nur offene Wartezeit-Aufgaben der gelöschten Behandlung. CASCADE an `hives` und `apiaries` greift, `foreign_keys` ist an (getestet).
- Benachrichtigung: Empfänger ist nur `a.owner_sub` mit `task_settings.notify = 1`, Helfer bekommen nichts. Titel neutral, der Text nennt Anzahl und Standnamen (laut Spec zulässig, auf 200 Zeichen gekürzt). `key` besteht aus Stand-UUID und Tag, ohne `sub` und ohne Namen. Logs nennen nur Status und Anzahl. Transportfehler (mit URL) werden nicht geloggt. Das Client-Secret steht nur im Basic-Auth-Header und weder in URL, Log noch Fehlertext. Zeitlimit 5 s je Aufruf, Antwort auf 4 KiB begrenzt. Bei 401/403 bricht der Lauf ab. `notified_on` wird erst nach 2xx gesetzt.
- Modulgrenzen: Kern nur über `notification.v1`, Manifest-Recht `core.notifications.send` und `provides.notifications` mit `task.due` eingetragen. Kein Docker-, Host- oder Fremd-DB-Zugriff.
- Löschen: `PurgeTasks` vergleicht `closed_at` (UTC, feste Breite `…T…000Z`) mit `now - 90 d` im stündlichen Lösch-Ticker. Im Log stehen nur Zahlen.
- `/vos/export`: Aufgaben der eigenen Stände und eigene Einstellung. `/vos/erase`: `task_settings` wird gelöscht, Aufgaben gehen per CASCADE mit `DELETE FROM apiaries`. `/vos/records`: `tasks` (mit Kern als Empfänger von `task.due`) und `task_settings` mit Zweck und Frist beschrieben. Aufgaben enthalten keinen Verfasser und keinen Freitext. Die Einstellung „aus“ hinterlässt keine Zeile.
- Oberfläche: kein `dangerouslySetInnerHTML`, der Link zu den Kern-Einstellungen nutzt `coreOrigin(me.coreUrl)`, der Wert stammt also vom Server und nicht aus einer Nutzereingabe.
- Lieferkette: keine neuen Go- oder npm-Abhängigkeiten. `packaging/module-images.json`: imkerei-Eintrag wie in der Spec verlangt entfernt.
- `go test ./modules/imkerei/...` grün.
- 0019/0020 sind Platzhalter (laut Auftrag kein Befund).

Urteil: OK
