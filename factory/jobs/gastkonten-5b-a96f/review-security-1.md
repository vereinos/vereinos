# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Zugriff Startseite: `helper-home.tsx` liest nur `GET /api/apiaries`, `/api/inspections/status/overdue?apiaryId=all`, `/api/inspections?apiaryId=all…`, `/api/hives?includeInactive=true`, alle schon über `helperPrefixes`/`helperRoutes` offen (Allowlist in `modules/imkerei/internal/api/server.go:546-562` unverändert). „all“ wird serverseitig über `accessCTE` mit `SharesOnly` (`owned = 0`) auf freigegebene Stände beschränkt (`store/access.go`), eigene oder fremde Stände erscheinen nicht. Neue Fälle in `TestHelpRight` decken die drei Leserouten ab.
- Rollen: EDITOR/VIEWER entscheidet die UI nur für die Anzeige (`editHives(role)`), Schreibzugriffe prüft weiter `requireRole` am Server. VIEWER-Karten bekommen keine Fälligkeiten und keine Links zum Erfassen.
- Futtersorten: Ohne `apiaryId` gibt der Server für Helfer weiter 403 (`helperRoutes` mit `true`). Der Fake-Server bildet das jetzt nach, AK 6 prüft, dass kein Aufruf ohne `apiaryId` geht.
- Geteiltes Handy Tom/Gina: Hinweis auf wartende Einträge nutzt `useOwnEntries` (nur bei `own`), Offline-Karten kommen aus den kontogebundenen Snapshots (`offlineApiaries`). `guest-offline.test.tsx` belegt: Gina sieht weder Toms Eintrag noch Toms Snapshots, mit ihrer Sitzung wird nichts gesendet, Fristen 14 Tage für Einträge und 7 Tage für Snapshots unverändert. Vitest lokal grün (21/21).
- Name der Halterin: wird nur online angezeigt (`network && ownerName`), offline steht er nicht in `HomeApiary`, es wird nichts Neues gespeichert.
- Rollenvorschlag `imkerei-helfer`: nur `imkerei.helfen`, ohne `right_requires`, ein Vorschlag ohne automatische Zuweisung (Zustimmungsdialog). `guest_rights` unverändert, also keine neue Gast-Zustimmung nötig. `imkerei.helfen` öffnet nur die Allowlist mit `SharesOnly`, ein Mitglied mit dieser Rolle sieht also nur, was ihm ausdrücklich freigegeben wurde. `TestManifestHelperRoleHint` und `catalog_test.go` prüfen das.
- `vos-testcore`: Das Cookie `vos_testcore_person` wertet nur `cookiePerson` im Testkern aus. Die Werte stehen auf einer festen Liste (`tom`/`gina`), alles andere ergibt Anna und keinen Fehler, und es fließt kein Cookie-Wert in Token, Header oder Logs. `vos_rights` für Gäste sind genau `provides.guest_rights`. `core/internal` wurde nicht geändert, nur ein Test in `catalog_test.go`. Dass `vos-testcore` nicht ins Release kommt, sichert `packaging/packaging_test.go:622ff`. Go-Tests für `vos-testcore`, imkerei/api und packaging sind grün.
- Eingaben/Injection: keine neuen Server-Endpunkte. Pfade in Links nutzen Server-IDs innerhalb des React-Routers, es gibt kein `dangerouslySetInnerHTML`.
- Geheimnisse/Logs: keine Schlüssel, keine personenbezogenen Daten in Logs. Die Testpersonen sind erfunden.
- DSGVO: keine neue Datenart, `/vos/records`, `/vos/export` und `/vos/erase` unverändert.
- Lieferkette: keine neuen Abhängigkeiten (`lucide-react` und UI-Komponenten gibt es schon).
- Härtung: keine Änderungen an Headern, CSP oder Containern.
Urteil: OK
