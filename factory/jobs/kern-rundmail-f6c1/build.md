## Runde 1
Status: FERTIG
Commits: d99e2538 Club mail to a department or group with objection link (K5-ii-a) · 37b42a58 broadcast: golden files with LF line ends, as checked out
Geändert:
- `core/internal/store/migrations/0047_mail_broadcast.sql` – Tabellen `mail_objections`, `mail_broadcasts` (CHECK: Inhalt leer, sobald nicht mehr queued/sending; `finished_at` genau bei Ende), `mail_broadcast_recipients` (nur IDs, FK mit CASCADE auf Lauf und Mitglied); die drei Scopable-Trigger aus 0046 neu mit `core.mail.broadcast`, Meldungen unverändert.
- `core/internal/access/access.go` – Recht `MailBroadcast` in `CoreRights` und `AdminRights`; `access/scope.go` genau eine Zeile (`scopable`), der Kommentar dort nennt weiter 0046 (bewusst nicht angefasst wegen 4-ii).
- `core/internal/mail/send.go` – `Message.Unsubscribe` (nur https, keine Leer-/Steuerzeichen/`<>`), Kopfzeilen `List-Unsubscribe` + `List-Unsubscribe-Post`; `mail.Format` als Export von `buildMessage` für Golden-Tests anderer Pakete. Bestehende Golden-Dateien unverändert.
- `core/internal/broadcast/` (neu, nur Standardbibliothek + Kernpakete) – Service (Targets, Preview, Create mit Grenzen, List, Cancel, Purge, Object/ObjectionOf), Worker (`Run`/`Step`, Takt 3 s, Prüfung von Widerspruch und Adresse direkt vor jeder Mail, „erst aus der Warteschlange nehmen und als failed zählen, nach Annahme sent“ gegen Doppelversand, Abbruch bei not_configured/password_missing/auth_failed/5 in Folge), Token (HKDF-Label `vereinos mail unsubscribe v1`, HMAC konstant verglichen), HTTP-Handler inkl. Abmelde-Endpunkte mit Rate-Limit 10/min je Adresse, Tests zu allen AC.
- `core/cmd/vos-core/broadcast_wiring.go`, `main.go`, `dataexport_wiring.go` – Service, Mounts `/api/v1/mail/broadcasts` und `/api/v1/mail/unsubscribe`, Worker im `wg`, täglicher Aufräumjob, Auskunftsteil `core/mail_objection.json`; Wiring-Test mit echter Bereichsrolle.
- `core/internal/records/records.go` – Eintrag `mail_broadcast`; `core/internal/i18n/locales/{de,en}.json` – Fuß der Mail, Name des Auskunftsteils.
- Tests angepasst: `access_test`, `roles/catalog_test`, `roles/http_test` (Rechtezahl), `store/scopedroles_test` (Liste jetzt gegen 0047 + neuer Test der Migration 0047), `records_wiring_test` (`mail_broadcast` in `/api/v1/privacy/records`).
- Oberfläche: `lib/broadcast.ts`, `pages/admin-broadcast.tsx` (Assistent mit „Später“/„Jetzt nicht“, drei Schritte, Vorschau mit Fuß, Bestätigung, Läufe mit Zählern und Abbrechen, Hinweis ohne Postfach mit Link nur bei `core.club.write`), `pages/unsubscribe.tsx` (`/abmelden`, ohne Anmeldung, sendet erst nach Klick), Route/Kachel, `ADMIN_RIGHTS`, `CORE_RIGHTS`, Texte de/en; vitest `admin-broadcast.test.tsx`, `unsubscribe.test.tsx`; Zahlen in `role-edit.test.tsx`/`admin-area.test.tsx` nachgezogen.
- Browserprüfung: `web/e2e/flows/core/rundmail.spec.ts`, `abmelden.spec.ts`, Zeilen in `docs/browserpruefung.md`.
- Doku: `docs/e-mail.md` (Abschnitt Rundmail, Prüfprotokoll, „Später“), neu `docs/datenschutz/rundmail.md`, `docs/datenschutz/auskunft.md`, `docs/rollen.md`, `docs/konzept-vereinsstruktur.md`, Hilfe neu `docs/hilfe/{de,en}/rundmail.md` (+ Verweis aus `e-mail.md`, `hilfe_test.go`, `lib/help.ts`).
Prüfungen: `./scripts/check` – grün (alle Teile, `# skipped 0`). `./scripts/browsercheck --core --flow core/rundmail` – Exit 0, 4/4 grün (Hinweis „axe ungeprüft“ color-contrast im Bestätigungsdialog, kein Befund); `./scripts/browsercheck --core --flow core/abmelden` – Exit 0, 4/4 grün.
Review-Punkte: – (Runde 1)
Abweichungen / Annahmen:
- **Sichtbarkeit für Bereichsrollen:** Die Kachel/Route nutzt `ADMIN_RIGHTS`/`RequireRight` mit `core.mail.broadcast`, also nur vereinsweit. `/me/rights` meldet Rechte mit Geltungsbereich erst mit Teil 4-ii (`scoped`, `hasRightSomewhere`); `roles.ts`/`/me/rights` sind Dateien von 4-ii und blieben unberührt. Nach dem Merge von 4-ii muss Kachel, Route und Verwaltungs-Zugang für `core.mail.broadcast` auf `hasRightSomewhere` umgestellt werden (Folgepunkt). Die API selbst arbeitet bereits mit Bereich (Wiring-Test mit Abteilungsleitung).
- `lib/roles.ts` bekam trotzdem eine Zeile (`CORE_RIGHTS` um `core.mail.broadcast`, Pflicht für Namen im Rollen-Editor) – möglicher kleiner Merge-Konflikt mit 4-ii.
- `GET …/targets` liefert zusätzlich `mailbox` (`ready`/`not_configured`/`password_missing`), weil die Seite den Hinweis „ohne Postfach“ sonst nur mit `core.club.write` zeigen könnte.
- `recipients` am Lauf = Zahl der erwarteten Empfänger beim Anlegen (wie Vorschau); die Warteschlange enthält alle Kandidaten (auch ohne Adresse/mit Widerspruch), weil erst beim Versand geprüft wird. Beim Abbruch zählt der Rest der Warteschlange als `failed`, die Summe der Zähler kann daher `recipients` übersteigen.
- Ohne erwartete Empfänger: `409 no_recipients` (in der Spec nicht genannt). „5 Läufe je Konto und Tag“ = rollierende 24 Stunden; „wartend“ = Status `queued`.
- Nach einem Neustart wartet die erste Mail einen vollen Takt (Zeit der letzten Mail unbekannt).
- `List-Unsubscribe` nur bei `https`-public_url (RFC 8058); der Link im Text immer.
- Assistent-Zustand nur im `localStorage` (Flag ohne Personendaten): „Später“ blendet für diesen Besuch aus, „Jetzt nicht“ dauerhaft in diesem Browser, „Regeln anzeigen“ holt ihn zurück; keine Erinnerung auf dem Schreibtisch.
- Hilfe als eigene Seite `rundmail` statt Abschnitt in `e-mail.md` (Längengrenze 60 Zeilen der Hilfeseiten).
- Widerspruch mit Quelle `admin` gibt es nur im Service (`Object`), keine API (Spec „Später“).
Hinweise für Reviewer:
- Doppelversand-Schutz in `worker.go` (`take` vor `Send`, `failed`→`sent` nach Annahme, `context.WithoutCancel` für die Zählung).
- Kein Orakel: `Unsubscribe` gibt bei ungültigem/fremdem/unbekanntem Token `nil`; nur DB-Fehler bei gültigem Token ergeben `500`. Pfad mit Token wird nie geloggt (eigenes `fail` ohne Pfad).
- Bereichsprüfung fail-closed in `candidates` (`sc.Has` bzw. `sc.All` für Gruppen, sonst `ErrNotFound`).
- Golden-Dateien der Rundmail sind mit LF gespeichert (`.gitattributes eol=lf`); der Test prüft CRLF separat.

## Runde 2
Status: FERTIG
Commits: 2f6c4bc3 Merge branch 'main' into factory/kern-rundmail-f6c1 (K3-ii, V1-1, V3a) · f7315886 Limit valid unsubscribe tokens per member, name the reached limit · 4ccda1e5 Merge branch 'main' into factory/kern-rundmail-f6c1 (Teil 4-ii, V3b) · 8d276fcf Open club mail for department leaders with the right in a scope
Geändert:
- Merge 1: Konflikt nur in `core/cmd/vos-core/main.go` (Struct-Literal `core`): `moduleDataKey` aus main und `broadcast` aus dem Job beide behalten.
- Merge 2 (4-ii): Konflikt nur in `docs/rollen.md` (Abschnitt Geltungsbereich): Text von main („Umstellung kommt mit Teil 4-iii“) übernommen, ergänzt um `core.mail.broadcast` seit 0047. Keine Konflikte in scope.go/access.go/roles.ts/Locales/help.
- `core/internal/broadcast/http.go` – Abmeldung prüft zuerst das HMAC; ungültige Tokens 10/min je Adresse (Limiter voll → abgelehnt), gültige 10/min je Mitglied, nie je Adresse; `Service.Unsubscribe` entfällt (Handler ruft `memberOf` + `Object`). 429 `rate_limited` mit `fields.limit`.
- `core/internal/broadcast/ratelimit.go` – `newLimiter(…, openFull)`: bei vollem Limiter wird ein neuer Schlüssel ungezählt durchgelassen (für Mitglieder gültiger Tokens) statt abgelehnt.
- `core/internal/broadcast/worker.go` – `check` (Widerspruch, Adresse) vor `pace`; übersprungene Empfänger warten nicht; nach tatsächlichem Warten wird erneut geprüft.
- `core/internal/broadcast/broadcast.go` – `RateLimitError{Limit}` (`recipients`/`per_day`/`queued`), `errors.Is(…, ErrRateLimited)` bleibt wahr.
- Tests: `TestUnsubscribe` (Adresse vs. Mitglied, ein Prüfeintrag trotz Wiederholungen), `TestUnsubscribeValidNotLimitedPerAddress` (20 Mitglieder von einer Adresse, voller Adress- und Mitgliedslimiter), `TestLimiterFull`, `TestPaceSkipsAndRechecks` (Wartezeit nur für Mails; Widerspruch während des Wartens zählt), `TestLimits` prüft die Grenze, `TestCreateRateLimitedNamesLimit`.
- Oberfläche: Assistent fünfter Punkt `broadcast.wizard.mandatory` (Pflichtmitteilungen nach Satzung nicht über die Rundmail); Vorschau `broadcast.preview.objectedNote` bei `objected > 0`; `broadcast.error.limit.*` nennt nur die greifende Grenze; `unsubscribe.done*` „antworte auf eine Rundmail oder sprich jemanden aus dem Vorstand an“ (From ist das Vereinspostfach). de/en; vitest ergänzt.
- 4-ii: `access.ScopedAdminRights` und `SCOPED_ADMIN_RIGHTS` (admin.ts) um `core.mail.broadcast` (Gleichheit prüft `access_test`); Kachel `somewhere: true`, Route `RequireRight … somewhere`; Topbar-Test „club mail for a department“; vitest „opens for a department leader with the right only for a department“ (schlägt ohne `somewhere` fehl).
- Doku: Hilfe `rundmail` de/en (Abschnitt Abmelden: Pflichtmitteilungen, Wieder-Anmelden; Abbruch-Zähler erklärt), `docs/e-mail.md` (Limiter, `fields.limit`, Assistent/Vorschau, Bereichsrollen), `docs/rollen.md` (ScopedAdminRights, Rundmail im Bereich).
Prüfungen: `./scripts/check` – grün (`# skipped 0`, `# fail 0`). `./scripts/browsercheck --core --flow core/rundmail` – Exit 0 (Hinweis axe ungeprüft 1, wie Runde 1); `core/abmelden` – Exit 0; `core/abteilungsleitung` – Exit 0 (Hinweis axe ungeprüft 1).
Review-Punkte:
- UX 1 (mittel, Pflichtmitteilungen in Assistent und Hilfe) – behoben.
- UX 2 (mittel, Vorschau: anders erreichen) – behoben.
- UX 3 (niedrig, Abmeldeseite konkreter) – behoben.
- UX 4 (niedrig, „Später“) – nur Kenntnisnahme, keine Änderung.
- UX 5 (niedrig, Zähler bei Abbruch) – in der Hilfe erklärt (Abschnitt Schreiben).
- UX 6 (niedrig, rate_limited) – behoben über `fields.limit`.
- UX 7 / UI 3 (Kachel für Bereichsrollen) – behoben mit 4-ii.
- Security 1 (niedrig, Ratenbegrenzung) – behoben wie vorgeschlagen.
- Code 1 (niedrig, pace) – behoben; Code 2 – kein Handlungsbedarf laut Review.
- UI 1 (gemeinsames Select-Bauteil) – nicht übernommen: betrifft mehrere bestehende Seiten, kein reiner Text-/Doku-Punkt; Folgepunkt.
- UI 2 (Kontrast Bestätigungsdialog) – nicht geändert: Standard-Tokens, axe meldet nur „ungeprüft“.
Hinweise für Reviewer:
- Ein gültiges Token über 10/min je Mitglied bekommt `429`; der erste Aufruf je Mitglied geht immer durch (auch bei vollem Limiter). Ungültige Tokens antworten weiter `204` (kein Orakel), nur ihre Menge je Adresse ist begrenzt.
- Nach einem Neustart wartet die erste Mail weiter einen vollen Takt (`lastSend` = Start).
- Bereichsrollen mit nur `core.mail.broadcast` öffnen jetzt die Verwaltung; die Navigation dort zeigt nur „Übersicht“, die Rundmail ist eine Kachel der Übersicht.
