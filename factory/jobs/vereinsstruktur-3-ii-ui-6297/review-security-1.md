# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Reichweite nur vom Server: `reachToConfirm` (`web/app/src/lib/roles.ts`) liest `reach` nur aus einer `ApiError` mit 409 und `confirmation_required` und akzeptiert nur nicht-negative ganze Zahlen. `useReachConfirm` sendet bei „Freigeben“ genau dieses `n`, bei erneutem 409 das neue `n`. „Abbrechen“ lehnt mit `ReachCancelled` ab und sendet nichts. `bindGroup` ohne Bestätigung schickt keinen Body. Die Liste `isSensitiveRight` im Client dient nur der Anzeige, entscheiden tut der Kern. Nach einem neuen 409 bekommt „Abbrechen“ den Fokus, Enter bestätigt also keine ungelesene Zahl.
- Re-Auth: Binden und Lösen (`role-groups.tsx`) laufen über `withReauth(() => withReach(...))`, Rechte speichern über `run` → `withReauth` → `withReach`. Verlangt der Kern nach der Bestätigung eine frische Anmeldung, startet der Ablauf neu ohne `confirm_reach`, und der Kern fragt wieder. Durchgesetzt wird beides auf dem Server: `roles/http.go` verlangt `RolesWrite` für alle Schreibzugriffe.
- Nur am Computer: `groups` steht in `auth.DesktopViewAreas` und in `DESKTOP_ONLY_AREAS` in derselben Reihenfolge. `TestDesktopView` mit dem Fall `groups` (204 und Eintrag im Prüfprotokoll) und `TestDesktopViewAreasMatchUI` sind grün. Auf `admin-group.tsx` sperrt `locked` Regel-Editor, Mitglied aufnehmen und entfernen sowie Löschen. Umbenennen bleibt frei. `admin-groups.tsx` lädt am Handy vor dem Löschen `getGroup` und zeigt bei `roleIds` den Hinweis. Wie in der Spec vorgesehen ist das nur eine Bedien-Leitplanke.
- Art. 9 und Sichtbarkeit: Gruppennamen erscheinen in Herkunft, Entziehen-Hinweis, Bindungsliste und Auswahl nur, wenn `listGroups` mit `core.groups.read` geladen wurde. Sonst steht dort „über eine Gruppe“ bzw. nur die Anzahl, auch Gruppen-IDs landen dann nicht im DOM (`data-origin="groups"`). Rollennamen auf der Gruppenseite gibt es nur mit `core.roles.read`, sonst nur die Anzahl. Die Herkunft auf der Mitgliedsseite hängt an `core.roles.read`, auf der Kontenseite an der Rollenansicht, die `listRoles` braucht. Der Server prüft `RolesRead` auf `GET /roles?principal=` und `/roles/{id}/groups` und setzt `Cache-Control: no-store`.
- Keine Daten in URL, Storage oder Konsole: Der Diff enthält kein `localStorage`, `sessionStorage`, `console.*` und keine neuen Suchparameter. Die Herkunft lebt nur im React-Zustand (`origins`-Map in `useRoleAssignments`). Pfadsegmente und `principal` werden mit `encodeURIComponent` kodiert. Es gibt kein `innerHTML`, Texte laufen über React und i18n.
- Antworten werden validiert: `roleGroups`, `getGroup` (`role_ids`) und `rolesWithOrigins` (`origins`) lehnen kaputte Antworten mit `invalid_response` ab.
- Fehlertexte: `admin_not_allowed`, `forbidden`, `not_found` und `too_many` haben eigene Texte und verraten keine Interna. Abbrüche erzeugen keine Fehlermeldung.
- Transport: `confirmation_required` steht nur als Text und Hilfe-Link drin, Rechte werden darüber nicht ausgeweitet.
- Kernänderung: nur ein Eintrag in der Liste, keine neue Datenart, keine Migration, Modulgrenzen bleiben unberührt.
- Lieferkette: keine neuen Abhängigkeiten.
- Tests: `go test ./core/internal/auth -run DesktopView` ist grün. Die Vitest-Dateien `role-edit-groups`, `admin-group-roles`, `role-origins` und `lib/roles` sind grün (123 Tests).

Urteil: OK
