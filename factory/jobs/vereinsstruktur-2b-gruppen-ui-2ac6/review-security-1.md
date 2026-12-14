# Security-Review Runde 1
## Befunde
1. [niedrig] web/app/src/pages/admin-groups.tsx:229-237, admin-group.tsx:295-296, groups-wizard.tsx:175-176 – Der Gruppenname (kann auf Art. 9 hinweisen) wird per Router-State in `history.state` übergeben, für die Meldung und für den Start des Assistenten. Er steht nicht in der URL und nicht im `localStorage`, aber der Browser kann `history.state` für die Sitzungswiederherstellung auf die Platte schreiben. Abgemildert ist das, weil die Seiten den State nach dem Lesen mit `replace: true, state: null` löschen. → Optional: nur `id`/`notice` übergeben und den Namen auf der Zielseite aus der API lesen. Diese Runde blockiert es nicht.

## Ohne Befund geprüft
- `POST /api/v1/groups/preview`: `ServeHTTP` prüft `groups.read` und danach für Nicht-GET `groups.write`, bevor die Route läuft. Erst dann liest `decode` den Body: `Content-Type: application/json` ist Pflicht (CSRF), höchstens `maxBody` (16 KiB), unbekannte Felder werden abgelehnt, Decoder-Meldungen gehen nicht an den Client. Der API-Test belegt mit einem Body-Stolperdraht, dass ohne Recht nichts gelesen wird.
- Vorschau: Die Regel wird mit `checkRuleShape` (höchstens 20 Zeilen, ID-Format, Dubletten) und `checkRule` auf `*sql.DB` geprüft. Ausgewertet wird mit `membersOf` wie bei `MembersOf`. Es gibt kein INSERT, keine Transaktion und keinen Audit-Eintrag; der Test prüft groups, group_rules und audit_log. Die Antwort enthält nur `{count}`. Der Aufwand ist durch 20 Zeilen, die Größe des Abteilungsbaums und die Body-Grenze beschränkt. Alle SQL-Abfragen sind parametrisiert.
- `GET /api/v1/members?group=`: `members.read` prüft `ServeHTTP` (`rightFor`). `groups.read` wird zusätzlich vor der Auswertung geprüft (403 über `denied`). `invalid`, `unknown` und `conflict` laufen in `handler.list` und noch einmal in `groupCond` als `ValidationError`, nicht als 500. Die ID-Menge geht als JSON-Parameter in `json_each(?)` ein, ohne String-Verkettung, also keine Injection. `members` importiert `groups` nicht (`go list -deps`: 0 Treffer). `clubexport` setzt `Group` nicht, damit gibt es dort keinen Umweg am Recht vorbei.
- Mitgliedersuche (`member-picker.tsx`): lädt über `GET /api/v1/members` (`listAllMembers`, höchstens 10 000). Der Kern verlangt dafür `members.read`, ohne das Recht kommt 403 und die Suche zeigt nur einen Fehler. Es gibt nichts Neues zu sehen, die Mitgliederliste zeigt dieselben Felder schon heute. Zu `members.read` kommt hier kein weiteres Recht hinzu.
- Filter in der Mitgliederliste: `?group=` wird nur mit `groups.read` ausgewertet, die URL enthält nur die UUID. Pfadsegmente werden im Client mit `encodeURIComponent` und Query-Parameter mit `URLSearchParams` gebaut.
- `localStorage`: Es gibt nur den Schlüssel `vos.groupsWizard` mit den Werten `later` und `dismissed`. Beim Lesen werden nur diese Werte angenommen, Speicherfehler werden abgefangen. Es stehen keine Personendaten darin.
- Ausgaben: keine `console.*`-Aufrufe, kein `dangerouslySetInnerHTML` im neuen Code. Der Dokumenttitel der Detailseite ist „Gruppe“, nicht der Name.
- Logs: Neue Log-Zeilen gibt es nur über das bestehende `fail` (Methode, ID, Fehler). Namen werden nicht geloggt.
- Fehler: Antworten nennen nur Codes und Feldcodes, keine Interna. `Cache-Control: no-store` gilt auch für die Vorschau.
- Modulgrenzen: Es gibt keine neuen Modulpfade, Module sehen keine Gruppen.
- Lieferkette: keine Änderungen an `go.mod`/`go.sum` oder `package.json`/Lockfile.
- DSGVO: keine neue Datenart und keine neue Löschfrist. `docs/datenschutz/gruppen.md` ergänzt Vorschau, Filterrecht und localStorage.
- Tests: `go test ./core/internal/groups/ ./core/internal/members/ ./core/cmd/vos-core/` grün.
Urteil: OK
