# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Umfang: Der Diff ändert nur `web/`, `docs/hilfe/` und E2E. Kern, Endpunkte und Abhängigkeiten bleiben unverändert (keine neue Abhängigkeit, Lieferkette ohne Befund).
- Abteilungsleitung (`department-lead-dialog.tsx`): Ernennen nutzt `PUT /roles/abteilungsleitung/scoped/{principal}/{department}` nur mit der ID der gewählten Abteilung, Entziehen `DELETE …` nur für die eigenen Einträge dieser Abteilung. Die Rechte prüft der Kern (`roles/http.go` `assignScoped`/`unassignScoped` → `svc.AssignScoped`/`UnassignScoped` mit Akteur, rolereach). Ein 403 erzeugt nur Klartext, danach kein `onChanged`, die Anzeige bleibt. `confirm()` kommt genau einmal, die Schreibvorgänge laufen in `withReauth`. Bei Abbruch (`ReauthCancelled`) wird nichts geschrieben.
- Vorlage-Funktion: Die Funktion wird nur angelegt, wenn `template.allowed`. Sonst steht der Grund (`escalation`) da und es gibt keine Wahl. Der Kern prüft `POST /role-templates/…` erneut. `409 changed` wird toleriert, danach folgt trotzdem nur der geprüfte PUT.
- Person ohne Zugang: Die Zeile ist im `MemberPicker` nicht anklickbar (`blocked`), `appoint` bricht ohne aktiven regulären Zugang ab. Der Link auf die Personenseite ist mit `encodeURIComponent` gebaut.
- Sichtbarkeit: Die Leitungszeile erscheint nur bei `roles.read` + `accounts.read`, der Menüpunkt zusätzlich nur bei `roles.write` + `members.read`. Auf dem Handy gibt es statt Wahl und „Entziehen“ nur `desk.line`. Die Daten bleiben nur im Speicher.
- Funktion verbinden (`admin-group.tsx`): `withReauth(() => withReach(n => bindGroup(...)))`, Lösen über `withReauth(unbindGroup)`. Administration ist nicht unter den Kandidaten (`isAdminRole`), Karten ohne `mayManage` sind `disabled`. Der Kern entscheidet weiterhin (`BindGroup` mit `confirm_reach`, `ErrAdminNotAllowed`, `ErrLastAdmin` beim Lösen). Der Knopf erscheint nur bei `roles.write` + `groups.read` + `roles.read`, nicht auf dem Handy. `locked` ist unverändert.
- „Wie bei einer anderen Person“ (`person-copy.ts`, `copy-from-person.tsx`): Übernommen werden nur Karten mit `reason === null`. Nie übernommen werden Administration, Funktionen nur über Gruppen, Scope-Abweichungen, Duplikate und alles über `MAX_INVITE_ROLES`. Gruppen werden nur übernommen, wenn sie manuell und in Schritt 2 angeboten sind. Der Kern prüft beim Anlegen der Einladung erneut (`MayGrantInviteTx`, einschließlich Abteilung und Eskalation). Eine fremde Abteilungs-ID aus der Quelle kann also nichts freischalten.
- Quellperson im Entwurf: `onApply` erhält nur Rollen-/Abteilungs-/Gruppen-IDs. Konto-ID und Name der Quelle bleiben im Komponentenzustand. Der Test prüft `sessionStorage` ohne ID und Namen, gelaufen und grün.
- Rechte des Links: `copyAllowed` setzt `rolesAllowed` (`roles.write`, `accounts.invite`, nicht Handy), `roles.read` und `accounts.read` voraus. Gruppen der Quelle werden nur mit `groups.read` geladen. Der Kern verlangt die Rechte für `?principal=` und `/members/{id}/groups` selbst.
- Ausgaben: kein `dangerouslySetInnerHTML`, keine Logs oder `console` mit Namen, kein Tab-Titel mit Namen, keine neuen Speicherorte. Die URL bleibt ohne Namen.
- Tests: `person-copy.test.ts`, `admin-departments-lead.test.tsx`, `admin-group-bind.test.tsx` und `person-wizard-copy.test.tsx` liefen: 34/34 grün.

Urteil: OK
