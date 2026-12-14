# Code-Review Runde 2
Prüfungen: ./scripts/check – grün ("all checks passed")

## Befunde
Alle Punkte aus Runde 1 sind behoben oder begründet abgelehnt.

- Code 1 (home.tsx): `noticeTarget` führt auf `?funktion=admin&status=all`. Die Liste unterstützt beide Parameter (`ROLE_PARAM`, `status`). `ADMIN_ROLE = 'admin'` passt zur Funktions-ID. Nur wenn alle Hinweise `member_erased` sind, geht der Link auf die ungefilterte Liste. Damit ist die Spec-Abweichung sachlich richtig. Sie ist im Build-Bericht dokumentiert und hat Tests.
- Code 2: `i18n.language` ist aus den Abhängigkeiten des Lade-Effekts entfernt. Rohe Abteilungen liegen im Zustand, der Baum entsteht im `useMemo`. Ein Sprachwechsel lädt nicht mehr neu.
- Code 3: `departmentById` ist eine Map.
- Code 4: Umbenennung in `People*` (`PeopleNotice`, `usePeopleScope`, `usePeopleWriteScope`) ist an allen Aufrufstellen nachgezogen (typecheck und check grün).
- UI 1, 2, 3, 5: Live-Region ist immer vorhanden. Das Häkchen im Statusfilter erscheint auch unter 600 px. `wrap-anywhere` steht an der zweiten Zeile. Filter starten offen, wenn die URL schon Filter setzt.
- Security 2: `accounts.tsx` zeigt eine namenlose Zahl offener Einladungen. Ein Fehler beim Laden der Einladungen blendet nur diese Zeile aus (`() => null`), die Seite bleibt. Mit `core.members.read` gibt es einen Link auf `?zugang=eingeladen`, sonst einen Hinweis. Die Abfrage läuft einmal je Seitenladen, ohne Schleife.
- UX/Doku: Texte und Hilfe sind angepasst, und die Vokabular- und Hilfe-Tests sind grün.

Nur niedrige Anmerkungen, kein Blocker:
1. [niedrig] web/app/src/pages/people.tsx (FILTER_PARAMS) – `status` zählt als Filter, obwohl `status=active` der Standard ist. Der Bereich startet dann auf dem Handy offen, obwohl nichts Besonderes gefiltert wird. → Optional nur bei Werten ungleich dem Standard öffnen.
2. [niedrig] web/app/src/pages/home.tsx:`noticeTarget` – Bei gemischten Hinweisen (`member_left` und `member_erased`) führt der Link auf den Administrationsfilter. Das ist sinnvoll, weil die Funktionsliste dann die Person zeigt.

Urteil: OK
