# Transport #19d-i: Rollen-Definitionen transportieren

## Ziel
Wer Rollen auf der Test-Installation pflegt, muss sie heute in der Produktion von Hand nachbauen; `vos stand plan`/`apply` zeigen Rollen nur als Hinweis. Danach legt ein freigegebener Transport fehlende eigene Rollen an und gleicht Name und Rechte vorhandener eigener Rollen an. Der Plan zeigt dabei deutlich, welche Rechte wegfallen und wie viele Konten das betrifft. Zuweisungen an Konten bleiben, wie sie sind. Die Konfiguration folgt als 19d-ii (siehe „Später“).

## Umfang
- `core/internal/stand/plan.go`: neue Schrittarten `role_create` und `role_update`. `Step` bekommt dafür `Role`, `Name`, `Add []string` und `Remove []string`. Die Rechte sind sortiert und stammen aus der geprüften Datei. `role_create`: eigene Rolle (`builtin:false`), die nur im Ziel steht. `role_update`: eigene Rolle auf beiden Seiten, Name oder Rechte verschieden. Reihenfolge: backup, core_update, module_update, module_install, role_create, role_update (je nach ID), verify. Ein Plan nur mit Rollen-Schritten bekommt **kein** `backup` (der Kern sichert vor Rollen-Schritten nicht; der Rückweg steht im Prüfprotokoll). Was nur Hinweis bleibt: Rollen nur in der Produktion (`role_only_current`, nie gelöscht), Unterschiede bei eingebauten Rollen oder beim `builtin`-Flag (`role_builtin`, kommen mit der Kern-Version). Der Hinweis `config` bleibt unverändert.
- `vos stand plan` (offline): Zeilen wie `6. role_update: kasse: name "Kasse" -> "Kassenwart"; rights -kasse.bookings.write +kasse.bookings.read`. Rollennamen stehen nur als JSON-Zeichenkette, mit Escape wie bei `diff` (Steuer- und Formatzeichen als `\uXXXX`), nie in einer Befehlszeile. Für Rollen-Schritte gibt es keinen Handbefehl, nur den Verweis auf `vos stand apply`.
- `core/internal/transport`: `planID` deckt auch Rolle, Name, Add und Remove ab. Anzuwenden ist jetzt ein Plan aus Modul-Updates und/oder Rollen-Schritten. In der Antwort von `POST /plan` trägt jeder `role_update` mit `Remove` das Feld `holders`: die Zahl der Kennungen mit dieser Rolle in der Produktion, nur die Zahl. Neue Ablehnung `unknown_right`: Ein Recht aus `Add` steht nicht im Rechte-Katalog der Produktion, etwa weil das Modul dort fehlt oder älter ist. Nächster Schritt: das Modul zuerst aktualisieren (Verwaltung → Module), dann erneut. Neue Ablehnung `too_many_roles`: mehr als 64 Rollen-Schritte.
- `apply` (Web und Terminal-Bestätigung): Der Kern rechnet und vergleicht `plan_id` wie bisher. Liegen Modul-Schritte vor, prüft er vorher, ob ein Supervisor erreichbar ist und kein Auftrag läuft. Dann wendet er alle Rollen-Schritte in **einer** Transaktion an, über eine neue Methode `roles.Service.ApplyDefinitions(ctx, by, []Change)`. Sie nutzt dieselben Prüfungen wie `CreateRole`, `RenameRole` und `SetRights`: Katalog, Eskalationsregel `mayManage` mit der freigebenden Person als Akteur, `ErrBuiltin`. Sie schreibt dieselben Prüfprotokoll-Einträge `role.*`. Erst danach startet der Supervisor-Auftrag. Scheitert der Start (`409 busy`, `503`), bleiben die Rollen angewandt; die Antwort sagt das mit `"roles_applied": true`. Ein erneuter Plan enthält dann nur noch die Modul-Schritte. Ein Plan nur mit Rollen braucht keinen Supervisor und antwortet `200 {"roles_applied": true, "verified": …}`.
- `terminal.Action`/`Step` und die Bestätigung im Browser zeigen auch die Rollen-Schritte, ebenso der Assistent `web/app/src/pages/admin-transport.tsx`. Weggefallene Rechte erscheinen als eigene Liste mit Warnfarbe aus den Tokens und dem Text „Konten mit dieser Rolle verlieren diese Rechte, wenn keine andere Rolle sie gibt (N Konten)“. Neue Texte unter `transport.*` in de und en.
- Prüfprotokoll `transport.apply` bekommt die Rollen-Schritte als `role id` (nach `split` gekürzt) und `transport.finished` das Feld `roles_applied`.
- Doku: `docs/stand.md` (Plan, Anwenden, Ablehnungen, Datenschutz; „Rollen werden nicht transportiert“ ersetzen), `docs/rollen.md` (Abschnitt Transport), `docs/hilfe/{de,en}/transport.md`. Keine Migration (0040 bleibt frei).

## Nicht im Umfang
Rollen löschen; Zuweisungen von Rollen an Konten; eingebaute Rollen ändern (auch nicht `admin`); Konfiguration (19d-ii); Kern-Update (19c); Bereiche der parallelen Jobs `i18n-hilfe-cli-oidc-21e5` und `import-ods-mitgliedsnummer-48b0`.

## Akzeptanzkriterien
1. `stand.Plan` (tabellengetriebene Tests): Eine Rolle nur im Ziel ergibt `role_create`. Anderer Name oder andere Rechte ergeben ein `role_update` mit sortiertem `Add` und `Remove`. Eine Rolle nur in der Produktion ergibt einen Hinweis und keinen Schritt. Eine abweichende eingebaute Rolle (auch `admin`) ergibt nur einen Hinweis. Ein Plan nur mit Rollen hat kein `backup`, endet aber mit `verify`.
2. `planID` ändert sich, wenn sich nur ein Recht in `Add` oder `Remove` oder nur ein Name ändert (Test).
3. `POST /api/v1/transport/plan` liefert für ein `role_update` mit `Remove` die Zahl der Inhaber in `holders`, keine Konto-IDs oder Namen (Test). Mit einem Recht außerhalb des Katalogs kommt `refusal: unknown_right`.
4. `apply` mit frischer Sitzung und nur Rollen-Schritten: Alle Rollen stehen danach wie im Ziel, die Zuweisungen sind unverändert, ein erneuter Plan ist leer, und das Prüfprotokoll enthält `transport.apply`, die Einträge `role.*` mit der Person und `transport.finished` mit `verified: true` (Test).
5. Ist eine Rollen-Änderung unzulässig (Eskalation: der Akteur hat `core.transport.apply`, ist aber nicht admin und hält ein Recht nicht; oder eine Rolle wurde zwischen Plan und Apply eingebaut oder gelöscht), dann ändert `apply` gar nichts: `403` bzw. `409 plan_changed`, alle Rollen unverändert (Test mit mehreren Schritten, der letzte scheitert).
6. Weder Plan noch Apply ändern die Rolle `admin` oder Zuweisungen; die Sicht `effective_admins` ist vorher und nachher gleich (Test).
7. Gemischter Plan (Modul-Update + Rolle): Die Rollen sind angewandt, bevor `StartJob` aufgerufen wird. Bei `busy` kommt `409` mit `roles_applied: true`, und der neue Plan hat nur noch das Modul (Test mit Fake-Supervisor).
8. `vos stand plan` gibt Rollen-Schritte aus. Ein Rollenname mit U+202E oder `\n` erscheint maskiert; keine Befehlszeile enthält einen Namen (Test). `vos stand apply` zeigt Rollen-Schritte und `holders` an.
9. Oberfläche (vitest + `./scripts/browsercheck`): Die Seite Transport zeigt Rollen-Schritte. Weggefallene Rechte mit Kontenzahl sind als Liste lesbar, auch bei 360 px und im Dunkelmodus, und ohne axe-Befund. Alle Texte kommen über i18n (de/en).
10. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Recht `core.transport.apply` mit frischer Bestätigung wie in 19b. Die Rollen-Änderungen laufen zusätzlich durch die Eskalationsregeln des Rollendienstes; über einen Transport bekommt niemand mehr Rechte, als er selbst vergeben dürfte.
- „Immer ein Admin“ (Entscheidung 2026-11-09): Eingebaute Rollen und Zuweisungen sind tabu, `effective_admins` hängt nur an `admin` und den Zuweisungen. Ein Transport kann sie also nicht verletzen. Die Trigger aus 0007/0036 bleiben die letzte Sicherung.
- Personenbezogene Daten: Plan, Stand und Prüfprotokoll enthalten nur Rollen-IDs, Rollennamen, Rechte-IDs und eine Anzahl, keine Konten. Rollennamen nie in Logs.
- Modulgrenzen: Rechte von Modulen nur über den Katalog des Kerns; kein Modul ist beteiligt.

## Bedienung
Bestehender Assistent mit „Später“ und „Jetzt nicht“. Im Schritt Plan gibt es einen Abschnitt „Rollen“: neue Rollen und geänderte Rollen, hinzukommende und wegfallende Rechte getrennt, dazu die Kontenzahl. Die Hinweise erklären, dass Rollen nur in der Produktion bleiben und eingebaute Rollen mit dem Kern kommen. Die Fortschrittsanzeige meldet „Rollen angepasst“ als eigenen Schritt.

## Vorbild
hitobito/OpenJVerein trennen Rollen-Typen (Definition) von Rollen-Zuordnungen; Terraform zeigt Entfernungen im Plan hervorgehoben (`-`). Beides übernehmen wir.

## Später
- **19d-ii Konfiguration über Positivliste:** `/etc` ist für `vos-core` schreibgeschützt (`ProtectSystem=strict`), also nur als Handschritt `config_set` mit `sudo vos-core config set <key> <wert>` und Neustart sowie der Ablehnung `config_by_hand` (wie `core_update_required`). Vorgeschlagene Positivliste: `member_retention_years` (eine kürzere Frist wird im Plan als Warnung gezeigt, weil der Löschlauf nach dem Start sofort löscht) und `inbox_quota_mb`. Alle anderen Schlüssel sind Instanz-Werte (auch `log_level`) und bleiben Hinweis.
- Rollen löschen mit eigener Bestätigung; Backup des Kerns vor Rollen-Schritten (mit 19c).
