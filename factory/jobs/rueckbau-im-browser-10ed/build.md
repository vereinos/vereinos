## Runde 1
Status: FERTIG
Commits: baa6b2bd Keep the way back of a module update for 7 days, in the browser
Geändert:
- core/internal/supervisor/rollback.go (neu): rollback.json (Markierung, 7-Tage-Fenster), `rollbackStatus` für `GET /v1/modules`, `rollbackModule` (interrupted wie `--rollback`, completed: update.json aus rollback.json schreiben, rollback.json löschen, `rollbackUpdate`), CLI-Warnung zum Datenverlust.
- core/internal/supervisor/update.go: bei Erfolg Schnappschuss/previous behalten und rollback.json schreiben (scheitert das, wie früher sofort löschen); vor dem Backup des nächsten Updates den alten Rückbau beenden; `--rollback [--yes]` für abgeschlossene Updates; `--yes` nur noch mit `--rollback`.
- core/internal/supervisor/snapshot.go, backup.go, supervisor.go, serve.go: `removeOrphanSnapshot(..., force)` lässt einen gültigen Rückbau stehen, löscht abgelaufene samt rollback.json; `removeExpiredSnapshots` beim Start von serve; `remove` erzwingt das Löschen.
- core/internal/supervisor/jobs.go, codes.go, status.go, state.go, serve.go: Aktion `rollback` (60 min, sofortige 409-Prüfung), Codes `no_rollback`/`rollback_differs`, Feld `rollback`, Route `GET /v1/modules/{id}/previous`, rollback.json in moduleFiles.
- core/internal/supervisor/*_test.go: neue rollback_test.go (AK 1–8, u. a. tabellengetrieben Ablauf × Auslöser, SIGKILL-Abbruch, CLI ohne/mit --yes, Modul eines Dritten ohne Katalog); bestehende Tests an das neue Verhalten angepasst.
- core/internal/store/migrations/0055_module_rollback_erase_since.sql (neu): Spalte `erase_since` mit GLOB-Prüfung.
- core/internal/modules/client.go, jobs.go, handler.go, manage.go, updates.go, rollback.go (neu): `rollback` prüfen und durchreichen (ungültig → nur das Feld wird null), `POST /api/v1/modules/{id}/rollback`, `PreviousManifest`, Zeile in module_update_consents mit erase_since, Abgleich übernimmt das alte Manifest, `replayErasures` reiht Löschungen in einer Transaktion ein und leert erase_since, dann sofort ausführen.
- core/cmd/vos-core/modules_wiring.go, backup.go: `QueueReplays` (deletionsSince + erasure.QueueReplaysTx, Ziel module/<id>) und `RunReplays`; Wiring-Test modules_rollback_wiring_test.go (Erfolg/Fehlschlag, AK 10).
- web/app/src/lib/modules.ts: Typ/Parser `ModuleRollback`, Aktion `rollback`, Codes, `rollbackModule()`.
- web/app/src/components/module-rollback.tsx (neu), module-detail.tsx, module-job-bar.tsx, module-dialogs.tsx, pages/admin-modules.tsx: Abschnitt „Vorige Version“, Dialog „Zurücksetzen“/„Jetzt nicht“ mit Passkey danach, Sperre bei laufendem Auftrag, Erfolgs-/Fehlertexte (Fehler ohne Serverdetails, mit Hilfe-Link), Katalog nach Rückbau neu laden.
- web/app/src/locales/de.json, en.json: neue Texte; `locked.updating` und `jobCodes.updating` verweisen jetzt auf „Vorige Version“ statt auf die Server-Betreuung.
- web/app/src/modules-plain-words.test.ts: „Schnappschuss/snapshot“ als Fachwort gesperrt; lib/modules.test.ts und pages/admin-modules-rollback.test.tsx (neu): vitest für AK 11.
- web/e2e/flows/core/modul-rueckbau.spec.ts (neu): Browserprüfung Modulseite mit offenem Dialog.
- docs/hilfe/de|en/module.md: Abschnitt „Zurück auf die vorige Version“ {#vorige-version}; damit die Seite unter 60 Zeilen bleibt (Test), Zustandsliste und Details-Satz zusammengezogen.
- docs/supervisor.md (Update Schritt 6/10, Schnappschuss, neuer Abschnitt Rückbau, Zustandsordner), docs/supervisor-schnittstelle.md (Feld, Endpunkt, Aktion, Codes, Kern-Endpunkt, Prüfprotokoll, Abgleich), docs/backup.md, docs/datenschutz/backup.md (Zweck „Rückbau eines Updates“, Frist 7 Tage, Löschungen nachholen).
Prüfungen: ./scripts/check – grün (mit lokaler, nicht committeter Platzhalter-Migration 0054; siehe Hinweise). ./scripts/browsercheck --core --flow core/modul-rueckbau – grün (Exit 0, 4/4 Projekte, axe nur Hinweise „ungeprüft 4“); zur Sicherheit auch core/module-aktionen und core/module-update grün.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Migrationslücke:** 0054 gehört community-store-cfb5. Ohne sie verweigert der Migrations-Runner den Start („migration versions must start at 0001 without gaps“), `./scripts/check` ist auf diesem Branch allein also rot, bis 0054 auf main ist. Geprüft wurde mit einer leeren Platzhalter-0054, die nicht committet ist. Merge in Nummernfolge.
- Prüfprotokoll-Reihenfolge: Der Kern fragt vor `module.rollback_requested` einmal `GET /v1/modules`, weil die Details `kind`/`with_data` von dort kommen; 409 not_installed/no_rollback/rollback_differs entstehen dort ohne Protokollzeile (wie die Vorprüfungen beim Update). Der Auftrag beim Supervisor kommt erst nach dem Eintrag (AK 9).
- Abweichungen/Entscheidungen: rollback.json enthält zusätzlich `backup` (Vorher-Backup), damit „Restore ausstehend“ nach einem gescheiterten Rückbau die Datei nennen kann. `no_rollback` beim Auftrag ist `409` (404 nur bei `/previous`). `with_data` bei interrupted = Modul hat Datenbank, bei completed = es gibt einen Schnappschuss. Eine Anschriften-Zustimmung fragt der Rückbau nicht ab (altes Manifest ohne Zustimmung bekommt keine Anschriften). Ein Update, das abgelehnt wird oder nichts Neues findet, beendet nur einen abgelaufenen Rückbau; ein gültiger endet erst unmittelbar vor dem Backup des nächsten echten Updates.
- `remove` beendet den Rückbau immer (auch vor Ablauf), daher im Ablauftest nur der Fall „abgelaufen“ als Auslöser `remove`.
- Die Erfolgsmeldung nennt Version und „Gelöschte Mitglieder … erneut gelöscht“ nur, wenn diese Seite den Auftrag gestartet hat; nach einem Neuladen während des Laufs steht „<Modul> ist zurückgesetzt.“
- Abgleichsfehler beim Einreihen lassen die Zeile stehen (nächster Abgleich versucht es erneut); erase_since wird in derselben Transaktion geleert, so wird nichts doppelt eingereiht.

## Runde 2
Status: FERTIG
Commits: 3ccd9620 Keep a running update's row when a rollback is requested; 5fc9a716 Document busy and background replays of the rollback endpoint
Geändert:
- core/internal/modules/rollback.go: `reserveRollback` ruft neu `replaceableUpdate` – liest die Aufträge, `settleLocked(ctx, jobs)`, danach `409 busy`, wenn eine Zeile bleibt, deren `job_id` der Supervisor kennt (läuft, oder gelungen und noch nicht übernommen), oder wenn die Aufträge nicht lesbar sind; nur eine Zeile ohne bekannten Auftrag (abgebrochenes Update) wird ersetzt.
- core/internal/modules/updates.go, handler.go: `RunReplays` läuft in einer Goroutine (außerhalb von `h.updates`), nacheinander (`replaying`), mit 10 min Zeitlimit; `replays` (WaitGroup) für Tests. Einreihen + Leeren von `erase_since` bleiben in der Transaktion.
- core/internal/modules/rollback_test.go: neuer tabellengetriebener `TestRollbackPendingUpdate` (Update läuft → busy, Zeile bleibt; gelungen, aber Manifest nicht übernommen → busy; Aufträge nicht lesbar → busy; Auftrag unbekannt → ersetzt); `TestRollbackSucceeds` wartet auf die Wiederholungen und erwartet jetzt, dass die ältere (abgleichbare) Zeile zuerst übernommen wird.
- core/cmd/vos-core/modules_rollback_wiring_test.go: wartet (bis 5 s) auf das Ausführen der Wiederholungen im Hintergrund.
- core/internal/supervisor/rollback.go, update.go: Zeiten in CLI-Warnung und Erfolgsausgabe in Ortszeit (`2006-01-02 15:04 MST`, `localTime`); die Warnung sagt, dass ein CLI-Rückbau gelöschte Mitglieder/Konten nicht erneut löscht. Log bleibt RFC 3339.
- docs/supervisor.md: Rückbau – ein Update, das nach Schritt 6 scheitert, beendet den Rückweg ebenfalls; CLI-Rückbau holt Löschungen nicht nach (Administration wie nach Restore), Zeiten in Ortszeit.
- docs/supervisor-schnittstelle.md: Schritt 3 mit Abgleich und `409 busy`; Wiederholungen im Hintergrund mit Zeitlimit.
- web/app/src/components/module-rollback.tsx: „möglich bis“ mit Uhrzeit; bei `interrupted` Knopf „Zurücknehmen“/„Take back“, kein roter Kasten und kein roter Knopf, sondern „<Modul> bekommt seine Daten von vor dem Update am … zurück.“ plus Löschsatz; Hinweis `maybeRunning` im Abschnitt bei `interrupted` ohne Auftrag des Kerns.
- web/app/src/components/module-card.tsx, pages/admin-modules.tsx: Karte mit abgebrochenem Update hat Knopf „Update zurücknehmen“ (öffnet die Detailseite) und Hilfe-Link auf `#vorige-version`; bei `restore_pending` unverändert.
- web/app/src/locales/de.json, en.json: `dialog.erasures` nennt jetzt „Was seitdem darin gelöscht wurde, ist wieder da.“; neu `dialog.dataBack`, `dialog.confirmTakeBack`, `maybeRunning`.
- docs/hilfe/de|en/module.md (#vorige-version): zurückkehrende Löschungen (Beispiel Buchung/Termin), Tag und Uhrzeit der Frist, Knopf auch auf der Karte, laufendes Update auf dem Server. Seite bleibt bei 60 Zeilen.
- web/app/src/pages/admin-modules-rollback.test.tsx, web/e2e/flows/core/modul-rueckbau.spec.ts: Tests für alle obigen Texte, Karte → Detailseite, restore_pending-Karte unverändert.
Prüfungen: ./scripts/check – grün (mit lokaler, nicht committeter Platzhalter-Migration 0054, danach entfernt). ./scripts/browsercheck --core --flow core/modul-rueckbau – grün (4/4, `.cache/browsercheck/20261207T153732Z`, neuer Screenshot „Karte mit abgebrochenem Update“); --flow core/module-aktionen – grün (4/4, `.cache/browsercheck/20261207T153834Z`); nur axe-Hinweise „ungeprüft“.
Review-Punkte:
- code 1 / security 1 (mittel, reserveRollback ersetzt laufende Update-Zeile): behoben, siehe oben, mit Test.
- code 2 (Rückweg endet vor dem Vorher-Backup): dokumentiert statt verschoben – `backupBeforeUpdate` legt auch den neuen Schnappschuss an und überschreibt damit den alten; `rollback.json` danach zu löschen, würde einen Rückbau auf einen nicht mehr passenden Schnappschuss stehen lassen.
- code 3 (RunReplays unter der Sperre): behoben (Goroutine, Zeitlimit, serialisiert).
- code 4 (CLI-Update zeigt freigegebenen Knopf): Hinweistext `maybeRunning` ergänzt; Knopf bleibt frei, weil ein abgebrochenes und ein laufendes CLI-Update ohne Auftrag nicht unterscheidbar sind (der Supervisor antwortet dann `locked`).
- ui 1 / ux 3 (Knopftext bei interrupted): behoben („Zurücknehmen“).
- ui 2 (Verweis auf „Vorige Version“ für Konten ohne Recht): nicht übernommen, wie vom Review freigestellt – die gesperrten Aktionen brauchen dasselbe Recht.
- ui 3 (axe ungeprüft): kein Handlungsbedarf laut Review.
- ux 1 (mittel, zurückkehrende Löschungen): behoben in Dialog (de/en) und Hilfe.
- ux 2 (mittel, Weg von der Karte): behoben (Knopf + Hilfe-Link auf `#vorige-version`).
- ux 4 (milderer Kasten bei interrupted): behoben.
- ux 5 (Uhrzeit bei „möglich bis“): behoben.
- ux 6 (CLI-Zeiten, Hinweis in docs/supervisor.md): behoben.
Hinweise für Reviewer:
- Migrationslücke wie in Runde 1: 0054 kommt von community-store-cfb5; Merge in Nummernfolge.
- `replaceableUpdate` behandelt „Aufträge nicht lesbar“ als `busy` (lieber ablehnen als eine Zeile verlieren). Eine Zeile ohne bekannten Auftrag, deren Modul nicht auf ihrer Version läuft, wird ersetzt – das ist genau der Fall „Update abgebrochen, Kern-Zeile wartet“, den der Rückbau beenden soll.
- Die Wiederholungen laufen jetzt asynchron; die Erfolgsmeldung der Oberfläche („werden erneut gelöscht“) bleibt richtig, weil sie schon eingereiht sind.

## Merge mit main
Status: FERTIG
Commits: ff054000 Merge main (community store) into factory/rueckbau-im-browser-10ed
Konflikte (Absicht beider Seiten erhalten):
- `core/internal/modules/handler.go`: Importe `crypto/x509` (main) und `database/sql` (Rückbau) beide behalten; im `Handler` die Felder `replaying`/`replays` (Löschwiederholung nach Rückbau) und `fetcher`/`fetchMu`/`fetchCalls`/`callsMu`/`after`/`jitter` (Katalogabruf der Anbieter) nebeneinander.
- `web/app/src/locales/de.json`, `en.json`: Abschnitte `modules.rollback` und `modules.publishers` beide übernommen (keine doppelten Schlüssel, JSON geprüft).
- Automatisch zusammengeführt und geprüft: `admin-modules.tsx` (Reiter „Anbieter“ neben Rückbau-Karten), `modules_wiring.go`, `records_wiring.go`, Doku.
- Migrationslücke geschlossen: 0054 (`module_publishers`) kommt jetzt von main, 0055 (Rückbau) folgt; keine Platzhalter-Migration mehr nötig.
Prüfungen: ./scripts/check – grün (ohne Platzhalter). ./scripts/browsercheck --core --flow core/modul-rueckbau – grün 4/4 (`.cache/browsercheck/20261207T161112Z`); --flow core/modul-anbieter – grün 4/4 (`.cache/browsercheck/20261207T161157Z`); nur axe-Hinweise „ungeprüft“.
