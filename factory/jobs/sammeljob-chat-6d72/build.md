## Runde 1
Status: FERTIG
Commits: ccd3936 chat: presence by sign of life, hand over lead, small UI fixes
Geändert:
- `modules/chat/internal/events/events.go` – `left` durch `seen map[string]time.Time` ersetzt; `Hub.Seen`, `Present` nur bei Lebenszeichen ≤ `Presence` (neuer Standard 60 s); Öffnen eines Streams setzt `seen`, Herzschläge nicht; Aufräumtimer `sweepSeen`; `Disconnect`/`Close` löschen; Paketkommentar angepasst.
- `modules/chat/internal/api/api.go` – `POST /api/v1/presence` (über `write`, `{}`, `204`, nur `Seen`), `Seen` bei `POST …/messages` und `POST …/read`; `PUT /conversations/{id}/lead` mit `conversation.updated`; Fehlercode `not_member`.
- `modules/chat/internal/api/notify.go` – Kommentar zur Anwesenheit.
- `modules/chat/internal/store/conversations.go` – `TransferLead` (Rechteprüfung und Rollentausch in einer Transaktion, ein `UPDATE … CASE`), `ErrNotMember`.
- `modules/chat/internal/store/accounts.go` – `SessionSubjects(ctx, now)` (gültige Sitzungen, sortiert, eindeutig) und `DeleteSessions(subject)`.
- `modules/chat/internal/reconcile/reconcile.go` – `leaving` prüft Gruppenmitglieder und Kennungen mit Sitzung zusammen mit denselben Schutzregeln (`due`, `MinGap`, leeres/nicht verfügbares Verzeichnis); fällige Kennung mit Sitzung: `DeleteSessions` + `hub.Disconnect`; `Result.SignedOut`, Log nur mit Zählwerten (`signed_out`).
- `modules/chat/internal/vos/records.go` – `presence` (de+en): „Zeitpunkt des letzten Lebenszeichens eines Geräts, nur im Arbeitsspeicher, höchstens 60 Sekunden“.
- `modules/chat/README.md`, `docs/datenschutz/chat.md` – Anwesenheit (≤ 60 s nach dem letzten Lebenszeichen, Aussage zu ~15–20 min entfernt), Endpunkt-Tabelle (`/presence`, `/lead`), Abgleich mit Sitzungen, Jitter, Gruppeninfo, Bekannte Grenzen.
- `web/chat/src/lib/chat.ts` – `PRESENCE_INTERVAL` 25 s: sofort und dann per `setInterval`, nur bei sichtbarem Tab und Phase `ready`; verborgen/abgemeldet/401/`dispose` stoppen; Fehler still, `401` an die Erneuerung. Backoff mit Jitter `backoff × (0,5 + 0,5 × random)`. `transferLead` (lädt bei `not_member` die Liste neu).
- `web/chat/src/lib/api.ts` – `presence()`, `transferLead()`.
- `web/chat/src/components/group-info.tsx` – Menü ⋮ je fremdem Mitglied („Aktionen für {{name}}“) mit „Leitung übergeben“ und nur in normalen Gruppen „Entfernen“; Rückfrage über `ConfirmDialog`; Erfolg über die Liveregion; „Bearbeiten“ auch in Rollengruppen; Hinzufügen/Verlassen nur in normalen Gruppen. `leads()` gilt jetzt für jede Gruppe.
- `web/chat/src/components/add-members.tsx` – Bestätigung sichtbar unter der Suche (`role="status"`, `text-primary`, immer im DOM), geleert bei der nächsten Aktion (Suche tippen, nächstes Hinzufügen).
- `web/chat/src/components/new-group.tsx`, `new-role-group.tsx` – Knopf während der Anfrage gesperrt mit „Wird angelegt …“, zusätzlich Ref-Sperre gegen Doppelabsenden.
- `web/chat/src/locales/{de,en}.json` – neue Texte (`creating`, `memberActions`, `transfer*`, `errors.groupInfo.not_member`), `errors.group.unknown_subject` nennt die bereinigte Auswahl; ungenutztes `groupInfo.removeNamed` entfernt.
- Tests: `events_test.go` (falsche Uhr: Stream offen, nach 61 s abwesend; `Seen`; `Disconnect`; `Close`; Sweep), `api/presence_test.go`, `api/lead_test.go`, `api/notify_test.go` (`TestNoticePresence` neu, zwei weitere an „Schreiben macht anwesend“ angepasst), `store/lead_test.go`, `reconcile_test.go` (`TestMissingSignedOut`, Sitzungen bleiben bei nicht verfügbarem Verzeichnis), `web/chat/src/presence.test.tsx`, `sse.test.tsx` (Jitter mit `Math.random` 0/1), `groups.test.tsx`, `roles.test.tsx`, `test/helpers.tsx` (Standardroute `/presence`, `calls()` blendet sie aus), e2e `gruppe.spec.ts` (Entfernen per Tastatur über das Menü, Leitung an Bernd übergeben, danach kein „Bearbeiten“, Verlassen als Mitglied) und `rollengruppe.spec.ts` (Leitung sieht „Bearbeiten“ und im Menü nur „Leitung übergeben“).
Prüfungen: ./scripts/check – grün (Protokoll `WT/.cache/check.log`). Zusätzlich `go test -race -count=1 ./modules/chat/...` und `-race -count=3` für events, api, reconcile in `golang:1` mit `CGO_ENABLED=1` – grün (`WT/.cache/race.log`). vitest 272/272. `./scripts/browsercheck --module chat` – grün, 20/20 (360 px/Desktop, hell/dunkel, CSP, Konsole, axe), Bericht `WT/.cache/browsercheck/chat-r1/report.md`, Protokoll `WT/.cache/browsercheck-chat-r1.log`.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Folge der Spec: Wer schreibt oder liest, ist 60 s anwesend. `TestNoticeGroup` und `TestNoticeConcurrent` wurden deshalb angepasst (schreibende Mitglieder bekommen in den 60 s keine Benachrichtigung mehr).
- `SessionSubjects` nimmt `now` als Argument (die Spec nennt es ohne), damit abgelaufene Sitzungen nicht zählen; der Abgleich nutzt `Options.Now`.
- `TransferLead` prüft zuerst `mayLead` (404 Nichtmitglied, 400 `not_a_group`, 403), dann `self`, dann `not_member`; die Reihenfolge ist in `store/lead_test.go` und `api/lead_test.go` festgehalten.
- Der Bestätigungsdialog nutzt für „Übergeben“ die Variante `destructive` des vorhandenen `ConfirmDialog` (nicht umkehrbar für die Leitung).
- browsercheck-Hinweise (keine Fehler): axe „aria-valid-attr-value (ungeprüft)“ am Menüknopf (`aria-controls` mit `useId`, gleiche Komponente wie das Gesprächsmenü) und Ziel < 48 px bei den Kontrollkästchen in `/neu/gruppe` und `/neu/rolle` (die Zeile selbst ist 48 px hoch, schon vorher so).
- Der leere Statusabsatz in „Mitglieder hinzufügen“ bleibt im DOM, damit Screenreader die Änderung hören; er kostet 8 px Abstand.

## Runde 2 (Kleinkram)
Status: FERTIG
Commits: fc5b03b chat: ignore late presence after disconnect, retry failed sign-out
Geändert:
- `modules/chat/internal/events/events.go` – `gone`-Map: `Disconnect` merkt sich die Kennung für `Presence` (60 s), `see` übergeht in der Zeit ihre Lebenszeichen; `sweepSeen` räumt beide Maps auf (gemeinsamer Timer über `schedule`), `Close` leert sie; nach `Close` merkt `Disconnect` nichts mehr.
- `modules/chat/internal/events/events_test.go` – `TestSeenAfterDisconnect` (Seen 0/30/60 s nach Disconnect → nicht anwesend, andere Kennung unberührt, nach 60 s + 1 ms wieder anwesend, nach Close nichts behalten); `TestPresenceSwept` prüft auch das Aufräumen der Sperre.
- `modules/chat/internal/vos/vos_test.go` – `TestExportAndErase`: `Seen` direkt nach `/vos/erase` macht die gelöschte Kennung nicht anwesend.
- `modules/chat/internal/reconcile/reconcile.go` – Kennung bleibt in `r.gone` (also fällig), wenn `leave` oder `signOut`/`DeleteSessions` fehlschlägt; nächster Lauf versucht es sofort erneut.
- `modules/chat/internal/reconcile/reconcile_test.go` – `TestSignOutRetried`: SQLite-Trigger lässt `DELETE FROM sessions` scheitern → dora bleibt angemeldet; Trigger weg → der nächste Lauf meldet ab (`SignedOut: 1`), ohne zweimal neu abzurufen. Neues Feld `env.db`.
- `modules/chat/internal/vos/records.go`, `modules/chat/README.md`, `docs/datenschutz/chat.md` – nennen die 60-s-Sperre (nur Kennung, nur Arbeitsspeicher).
- `web/chat/src/components/group-info.tsx` – neue Komponente `Announce`: sichtbare Bestätigung (`text-primary`) als Liveregion, leer `sr-only` (bleibt für Screenreader im DOM, nimmt aber keinen Platz/Abstand ein); Gruppeninfo zeigt „Leitung übergeben“, „Entfernen“, „Gespeichert“ jetzt sichtbar wie „Mitglieder hinzufügen“.
- `web/chat/src/components/add-members.tsx` – nutzt `Announce`.
- `web/chat/src/groups.test.tsx` – leer `sr-only`, nach Hinzufügen bzw. Übergeben sichtbar.
Prüfungen: ./scripts/check – grün (`WT/.cache/check-r2.log`). `go test -race -count=1 ./modules/chat/...` in `golang:1` mit `CGO_ENABLED=1` – grün (`WT/.cache/race-r2.log`).
Review-Punkte:
- Security 1 (Seen nach Löschung): behoben über die kurze Sperre im Hub statt `Seen` in `InOrder` – kommt ohne zusätzliche Datenbankabfrage aus und deckt auch den Abgleich (`signOut` → `Disconnect`) ab.
- Security 2 (`r.gone` bei Fehler): behoben, inkl. Fehler bei `leave`.
- UX 1 (leerer Absatz): behoben – Absatz bleibt als Liveregion im DOM (sonst kündigen Screenreader die erste Meldung oft nicht an), ist leer aber `sr-only` und kostet keinen Abstand. Beim Verlassen der Seite verschwindet er mit der Seite.
- UX 2 (sichtbare Bestätigung Gruppeninfo): übernommen, jetzt sichtbar wie in „Mitglieder hinzufügen“.
- UX 3: keine Änderung nötig (laut Review).
Hinweise für Reviewer:
- Folge der Sperre: Meldet sich eine durch den Abgleich abgemeldete oder gelöschte Kennung innerhalb von 60 s neu an, gilt sie in dieser Zeit als abwesend (bekommt also Benachrichtigungen). Das ist die sichere Richtung.
- browsercheck nicht erneut gelaufen; die Änderung betrifft nur die Klasse des Status-Absatzes.
