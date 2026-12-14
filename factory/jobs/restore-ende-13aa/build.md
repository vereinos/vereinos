## Runde 1
Status: FERTIG
Commits: 015308554 Keep the sign-in note after a restore, result at the top
Geändert:
- `web/app/src/components/backup-restore-section.tsx` – `goTo`-Effekt entfernt, bei `signIn` Zeichen setzen; Hinweis auf der Seite nach Escape (Fokus auf „Zur Anmeldung“); Karte per Portal in den Slot oben, beim ersten Anzeigen `scrollIntoView` (ohne `smooth` bei reduzierter Bewegung) und Fokus auf die Kartenüberschrift; „Fortschritt ansehen“ folgt der Sitzung bis zum Ergebnis (`watchId`), ein Lauf mit Ergebnis gilt nicht mehr als „läuft“.
- `web/app/src/components/backup-restore-dialog.tsx` – neue `SignInNote` (beide Sätze in `role="status"`, erster in `text-title-medium`, Hauptknopf „Zur Anmeldung“, kein „Später“), Fokus auf den Knopf nach dem Fokus des Dialogs auf die Überschrift.
- `web/app/src/components/backup-restore-result.tsx` – `highlight` (`outline-2 outline-primary`/`outline-error`), `headingRef` (`tabIndex=-1`), bei `restored` Liste `data-restore-check` mit drei Punkten und Link auf `MEMBERS_PATH`.
- `web/app/src/pages/admin-backup.tsx` – Slot `data-restore-result-slot` direkt unter der Kopfzeile (vor Hinweis und Banner, `empty:hidden`), „Verstanden“ fokussiert `h1#backup-title`.
- `web/app/src/components/auth-gate.tsx` – angemeldet auf `/anmelden`, ohne `weiter`, Zeichen gesetzt → `Navigate replace` auf `BACKUP_PATH`; Zeichen wird im Effekt nach dieser Weiterleitung gelöscht (StrictMode-sicher, nicht im Render).
- `web/app/src/lib/backup-restore.ts` – `markReturnToBackup`/`returnToBackupPending`/`clearReturnToBackup` (`sessionStorage` `vos.backupRestore.return = "1"`).
- `web/app/src/pages/admin-home.tsx` – `useRestoreResult` (nur mit beiden Rechten, ein GET, still bei Fehler), Zeile `data-restore-pending` in `secondary-container` bzw. `error-container`, keine bei `refused`.
- `web/app/src/locales/{de,en}.json` – `progress.signIn` ersetzt, `progress.signInNext`, `outcome.restored.check.{title,access,missing,documents}`, `outcome.restored.toPeople`, `admin.home.restoreDone/restoreFailed`.
- `docs/hilfe/{de,en}/backup-wiederherstellen.md` – Schritt 6, Absatz unter „Was sich ändert“ (Karte, Zeile bis „Verstanden“), „oben auf der Seite Backup“.
- Tests: `pages/admin-backup-restore.test.tsx` (401 ohne `goTo`, Ansicht `signIn` mit Fokus, nur das Zeichen im Speicher, kein weiteres Abfragen, Escape → Hinweis auf der Seite; Karte oben vor dem Banner, Umrandung, Fokus, Prüfpunkte, `ack` → Fokus auf `h1`; Handy; Inline-Snapshot der Texte von `refused`/`rolled_back`/`rollback_failed`; Rückweg → Karte oben in Fehlerfarbe; Folgen nach Neuladen), neu `components/auth-gate.test.tsx`, neu `pages/admin-home-restore.test.tsx` (drei Zustände, Bestätigt, 403/404/500, Rechte).
- `web/e2e/flows/core/backup-wiederherstellen-ende.spec.ts` + Zeile in `docs/browserpruefung.md` (auch die zwei Stellen, die bisher nur `core/anmelden` als selbst anmeldenden Ablauf ohne Trace nannten).

Prüfungen: `./scripts/check` – grün. `./scripts/browsercheck --core --flow core/backup-wiederherstellen-ende` – grün (4/4, Exit 0, Lauf `.cache/browsercheck/20261214T085303Z`); `./scripts/browsercheck --core --flow core/backup-wiederherstellen` – grün (4/4, Exit 0, `.cache/browsercheck/20261214T085549Z`). Der Runner erlaubt nur einen `--flow` je Lauf, daher zwei Einzelläufe nacheinander.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Abweichung von der Spec, bewusst: „Fortschritt ansehen“ setzt jetzt `watchId` auf die laufende Sitzung. Ohne das zeigte der Dialog nach Neuladen der Seite nie die Ergebnis-Ansicht (sie hängt an `watchId`), und der zweite Fall des Browserchecks wäre ohne echte Passkey-Bestätigung nicht nachstellbar. Dazu zählt eine Sitzung, deren Ergebnis da ist, nicht mehr als „läuft“ (vorher blieb nach Schließen des Ergebnisdialogs der Kasten „läuft“ stehen).
- Der Ablauf hat `test.setTimeout(300_000)`: zwei Anmeldungen je Darstellung, jede wartet auf die Sperre `passkey-admin` der anderen; mit 120 s liefen zwei Projekte ins Zeitlimit.
- Der Abmelde-POST im Ablauf braucht einen JSON-Körper (`{}`), sonst 415.
- Commit-Trailer: `Co-Authored-By: Claude Opus 5.5` gemäß Attributionsvorgabe der Sitzung (der Auftrag nannte Sonnet 5.5; das Modell dieses Laufs ist Opus 5.5).
