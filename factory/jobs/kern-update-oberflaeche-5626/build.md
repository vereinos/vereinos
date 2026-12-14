## Runde 1
Status: FERTIG (nur Teil ii, die Oberfläche; Teil i ist mit kern-update-rollback-f9af in main)
Commits:
- 4576ded transport: update the core from the browser and show the rollback
- f31528c transport: core section first, named log region, flow locator

Geändert:
- `core/internal/coreupdate/coreupdate.go` (+ Test): `Status.Source` = `release_url`, damit die Oberfläche die Quelle nennen kann (einziger Kern-Zusatz; Ack und Protokoll lesen gab es schon).
- `core/internal/transport/core_update.go` (+ Test): `GET /api/v1/transport/core-update` liefert zusätzlich `source`.
- `web/app/src/lib/core-update.ts` (neu): Typen/Prüfung der Antwort, `getCoreUpdate`, `requestCoreUpdate`, `ackCoreUpdate`, Zuordnung Phase/Schritt → Fortschritt, Codes → Text-Schlüssel, `CORE_RESTART_MS` (10 min), Protokoll als Datei `vos-upgrade-<id>.log` (Blob im Browser).
- `web/app/src/components/transport-core-update.tsx` (neu): Abschnitt „Kern-Update“ (von → nach, Quelle `<release_url>/v<to>/`, Ausfallzeit, Backup bzw. Warnung bei `no_backup_recipients` mit Link auf Schlüssel, Rückweg, Module danach; ohne `vos-upgrade` Hinweis auf den Weg von Hand, kein Knopf), Fortschritt (Download, Prüfung, Sicherung, Installation, Neustart, Gesundheitsprüfung; „Kern startet neu …“; Rückweg läuft; nach 10 min Fehlertext), Ergebnis (Erfolg mit „Weiter zum Transport der Module“; Karte in Fehlerfarbe mit Titel je Ergebnis, Text je Code und Schritt, erneute Löschungen mit Link auf **Verwaltung → Löschungen**, Hinweis zu Dokumenten, Protokoll in `<details>`/`<pre>`, „Protokoll herunterladen“, „Verstanden“).
- `web/app/src/pages/admin-transport.tsx`: holt den Status beim Öffnen (laufendes oder unbestätigtes Kern-Update öffnet Schritt 4), „Kern aktualisieren“ mit frischer Bestätigung (`useReauth`, eigener Detailtext), Fehler `plan_changed`/`core_update_running`/422/503, Abruf alle 2 s über den Neustart, „Weiter“ und „Verstanden“ = ack + neu planen mit derselben Datei (ohne Datei Schritt 1). Die Datei kommt beim Start in `sessionStorage`, damit sie ein Neuladen während des Updates übersteht. Kern-Abschnitt steht im Plan vor den Modul-Updates.
- `web/app/src/pages/admin-home.tsx`: Karte in Fehlerfarbe für ein unbestätigtes Kern-Update, das nicht `updated` ist (nur mit `core.transport.apply`), Link „Ansehen“ auf den Transport.
- `web/app/src/locales/{de,en}.json`: `transport.core.*`, `admin.home.coreUpdate*`, neuer Text für `refusal.core_update_required`; ungenutzte `transport.plan.coreUpdate/coreHelp` entfernt (nur de/en hatten sie).
- Tests: `admin-transport-core.test.tsx` (neu, 29 Fälle: Abschnitt, Warnung, ohne vos-upgrade, blockiert, Bestätigung mit Passkey und Detailtext, Abbruch, Fehlercodes, fremdes laufendes Update, `plan_changed`, Fortschritt über den Neustart mit Fake-Timern inkl. `Date`, Fehler erst nach 10 min und Erholung, Rückweg läuft, Öffnen mitten im Update, Rückweg-Karte mit Protokoll/Download/ack, `refused`/`rollback_failed`/unbekannter Code, ack scheitert, bestätigt → normaler Assistent, Kachel auf der Startseite in allen Fällen und ohne Recht); in `admin-transport.test.tsx` den alten Test „nur Hinweis“ entfernt.
- `web/e2e/flows/core/kern-update.spec.ts` (neu): Ablauf mit gespieltem Kern; `docs/browserpruefung.md` (Tabelle, `expectAnswer`).
- Doku: `docs/hilfe/{de,en}/transport.md` (`#kern-update` neu geschrieben, neue Seite-Abschnitt `#kern-rueckweg`; beide Seiten jetzt genau 60 Zeilen = Grenze des Tests, daher keine eigene Seite nötig), `docs/stand.md` (Plan-Beschreibung, neuer Abschnitt „Kern-Update in der Oberfläche“, `source` im GET).

Prüfungen:
- `./scripts/check` – grün (Exit 0, nichts übersprungen; vorher `pnpm install --frozen-lockfile --prefer-offline`), Protokoll `WT/.cache/check-r1.log`.
- `./scripts/browsercheck --core --flow core/kern-update` – grün, 4/4 (360 px/Desktop, hell/dunkel, CSP, Konsole, axe); Hinweise nur „Ziele < 48 px (mobil)“ (Sprunglink und Text-Links von HelpLink, wie überall). Ein erster Lauf meldete axe `aria-prohibited-attr` am `<pre>` (aria-label ohne Rolle) – behoben mit `role="region"`. Bericht `WT/.cache/browsercheck/kern-update/`.
- `./scripts/browsercheck --core --flow core/transport` – grün, 4/4; Bericht `WT/.cache/browsercheck/transport/`.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Abweichung: Ein unbestätigtes `refused` zeigt ebenfalls Karte und Startseiten-Hinweis (nicht nur Rückweg): Die Ablehnung kommt asynchron nach dem 202, wer die Seite verließ, erführe sie sonst nie. `updated` erscheint nur auf der Transport-Seite (mit „Weiter“, das bestätigt), nicht auf der Startseite.
- „Nicht erreichbar“ ist jede Antwort außer 401 (auch 502/503 eines Proxys und Netzfehler); 401 geht wie sonst zur Anmeldung. Gemessen wird die Zeit seit dem ersten Fehlschlag mit `Date.now()`; nach 10 min erscheint der Fehlertext, der Abruf läuft weiter.
- Während der Kern gestoppt ist, sieht die Seite die Phasen Sicherung/Installation praktisch nie; sie bleibt beim letzten bekannten Schritt und zeigt „Kern startet neu …“.
- Nach einem Update auf eine neue Version läuft im Tab noch das alte JS-Bündel; „Weiter“ plant im selben Tab neu (kein Neuladen). Kann bei später nachgeladenen Seiten-Chunks auffallen – ggf. Folgepunkt.
- Parallel-Job sammeljob-5-ui-00c7: HelpLink, app-shell, module-dialogs, admin-terminal und `web/e2e/src/check.ts` sind unverändert.

## Runde 2
Status: FERTIG
Commits:
- 72ec67e Merge branch 'main' into factory/kern-update-oberflaeche-5626 (Sammeljob 5: 48-px-Ziele als Befund, HelpLink `min-h-12`, Sprunglinks; ohne Konflikte)
- 50c409d core update ui: slower polling when lost, audited ack, calmer refusal

Geändert:
- `core/internal/coreupdate/coreupdate.go` (+ Test): `Ack(ctx, by, id)` setzt `acknowledged_at` und schreibt in derselben Transaktion beim ersten Mal `core_update.ack` (Konto der Person, Ziel `core_update/<id>`, Detail nur `outcome`) ins Prüfprotokoll; eine zweite Bestätigung ändert nichts und schreibt nichts. Test prüft Eintrag, Auslöser `user/acc-1` und dass doppeltes ack nur einen Eintrag ergibt.
- `core/internal/transport/core_update.go`: Interface `CoreUpdater.Ack` mit Auslöser; der Handler reicht die Person aus `authorize` durch.
- `web/app/src/pages/admin-transport.tsx`: nach `CORE_RESTART_MS` fragt die Seite nur noch alle `CORE_LOST_POLL_MS` (30 s; Intervall bleibt 2 s, Abfragen werden bis 30 s seit der letzten übersprungen, damit die Fake-Timer-Tests mit `setInterval` weiter passen); `corePollNow` fragt sofort („Erneut prüfen“).
- `web/app/src/components/transport-core-update.tsx`: Knopf „Erneut prüfen“ im Zustand `lost`; HelpLink `#kern-update` auf der Erfolgskarte; Schritt des Rückwegs im Grundtext über `transport.core.rollbackSteps.*` statt roh (unbekannter Schritt: eigener Text `code.rollbackOther`); `refused` ruhiger in `tertiary-container` mit Info-Symbol (Rückweg weiter Fehlerfarbe mit Warnsymbol); `<summary>` des Protokolls `min-h-12 py-3`, Link „Zu Löschungen“ `inline-flex min-h-12`.
- `web/app/src/pages/admin-home.tsx`: Warnsymbol auf der Fehlerkarte; bei `refused` dieselbe ruhige Farbe mit Info-Symbol.
- `web/app/src/lib/core-update.ts`: `CORE_LOST_POLL_MS`, `coreTone`, `coreRollbackStep`; Kommentar, warum `release_unavailable` in `CORE_CODES` bleibt.
- `web/app/src/locales/{de,en}.json`: `lost` erklärt vos-upgrade („das Programm auf dem Server, das den Kern aktualisiert“) und das 30-s-Abfragen, `retry`, `rollbackSteps`, `code.rollbackOther`, eigener Titel für `refused` („Kern-Update abgelehnt, nichts geändert“).
- `web/app/src/pages/admin-transport-core.test.tsx`: neuer Fake-Timer-Test (nach 10 min erst nach 30 s wieder gefragt, „Erneut prüfen“ fragt sofort und führt zurück zum Fortschritt), Erholungstest auf 30 s angepasst, Hilfelink auf Erfolgskarte, übersetzter und unbekannter Rückweg-Schritt, Farbe von `refused` auf Karte und Startseite, Symbol auf der Startseiten-Karte (jetzt 32 Fälle).
- Doku: `docs/datenschutz/pruefprotokoll.md` und `docs/stand.md` (`core_update.ack`, 30-s-Abfrage mit „Erneut prüfen“, Farben/Titel von `refused`, Hilfelink bei Erfolg); `docs/hilfe/{de,en}/transport.md` nur innerhalb bestehender Zeilen ergänzt (weiter je 60 Zeilen).

Prüfungen:
- `./scripts/check` – grün (Exit 0, nichts übersprungen), Protokoll `WT/.cache/check-r2.log`.
- `./scripts/browsercheck --core` (ganz) – grün, Exit 0, 68/68 Zellen, 84 Tests, keine Befunde (auch keine 48-px-Befunde); Hinweise nur „axe ungeprüft“. Protokoll `WT/.cache/browsercheck-r2.log`, Bericht `WT/.cache/browsercheck/20261113T130105Z/`.

Review-Punkte:
- security 1 (Dauer-Polling nach `lost`): behoben – 30 s plus „Erneut prüfen“, Test mit Fake-Timern.
- security 2 (ack ohne Prüfprotokoll): behoben – `core_update.ack` mit Konto und `outcome`, keine PII; Doku und Test.
- ux 1 (Rohschritt im Grundtext): behoben über `transport.core.rollbackSteps`.
- ux 2 (HelpLink auf Erfolgskarte): behoben.
- ux 3 (vos-upgrade einordnen): behoben im Text `lost`.
- ux 4 (`refused` zu alarmierend): behoben – `tertiary-container`, Info-Symbol, eigener Titel, auf Transport-Seite und Startseite.
- ui 1 (Warnsymbol auf der Startseiten-Karte): behoben.
- code 1 (`release_unavailable` in `CORE_CODES`): begründet beibehalten und kommentiert – der Kern setzt diesen Code selbst als Ergebnis, wenn der Paket-Download im Hintergrund scheitert (`coreupdate.CodeReleaseUnavailable` in `fetchDeb`), er kommt also im fertigen Ergebnis vor.
- code 2 (AbortSignal in `startCore`/`afterCore`/`start`): begründet nicht übernommen – React 18+ warnt nicht mehr bei `setState` nach dem Unmount (wirkungslos), und ein Abbruch der POSTs würde die Freigabe auf dem Server ohnehin nicht zurücknehmen; der Umbau aller Aktionen wäre größer als der Nutzen.
- 48 px nach dem Merge: `<summary>` und Löschungen-Link angepasst; Browserprüfung ohne Befund.

Hinweise für Reviewer:
- `refused` nutzt `tertiary-container` wie andere ruhige Hinweise (z. B. `second-factor-notice`); die Startseiten-Kachel heißt weiter „hat nicht geklappt“, der Titel sagt „nichts geändert“.
- „Erneut prüfen“ gibt keine eigene Live-Meldung, wenn der Kern weiter schweigt (der Zustand ändert sich nicht); antwortet er, wird der Schritt wie sonst angesagt.
- Der Zustand `lost` und die `refused`-Karte sind nur in vitest abgedeckt, nicht im e2e-Ablauf (der ihn 10 min warten lassen müsste).
