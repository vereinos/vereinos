## Runde 1
Status: FERTIG
Commits: c13a23271 Set up the backup key in the club wizard, in the browser
Geändert:
- `web/app/src/components/wizard-backup.tsx` (neu): Hook `useWizardBackup` mit der Karte „Backups einrichten“ (liest `getBackupReport()`, Zustände missing/ok/other) und den Dialogen `BackupSetupDialog` und Reauth, die außerhalb des Assistenten-Formulars stehen müssen.
- `web/app/src/pages/club-wizard.tsx`: `BACKUP_KEYGEN` und `<pre>` entfernt, Karte und Dialoge aus dem Hook eingebaut; die Seite gibt jetzt ein Fragment zurück (Formular + Dialoge), daher die neue Einrückung im Diff.
- `web/app/src/lib/clipboard.ts` (neu) und `web/app/src/components/copy-status.tsx` (neu): Kopier-Hilfe aus `domain-setup.tsx` ausgelagert, Fehlermeldung jetzt als Parameter; `clear()` für den Neustart des Dialogs.
- `web/app/src/components/domain-setup.tsx`: nutzt die ausgelagerte Hilfe, Verhalten gleich.
- `web/app/src/components/backup-setup-dialog.tsx`: Knopf „Kopieren“ im Schritt `key` vor „Als Datei speichern“ und „Drucken“, Meldung über `aria-live` (`CopyStatus`).
- `web/app/src/locales/de.json`, `en.json`: Texte der Spec wortgleich; dazu `clubWizard.security.backupLink` (siehe Abweichungen).
- `web/app/src/pages/club-wizard.test.tsx`: Prüfung „shows the command“ ersetzt; neuer Block „club wizard: backup key“ (AK 1–5, 7, Handy).
- `web/app/src/pages/admin-backup.test.tsx`: „Kopieren“ (Erfolg und Fehler, AK 6) und „Jetzt nicht“ auf der Backup-Seite setzt `reminderDismissed()` (AK 4).
- `web/e2e/flows/core/einrichtung-backup.spec.ts` (neu): Ablauf Schritt 5 am Desktop (Kopieren, Speichern, 4 Zeichen, Eintragen, „eingerichtet“) und Desktop-Hinweis am Handy (AK 8).
- `docs/abnahme-debian-vm.md` §9: zuerst Browser (Einrichtungsassistent Schritt 5 oder Verwaltung → Backup), `keygen` als „Weg für technisch Versierte“.
- `docs/installation.md`: Z. 371 und Fehlertabelle nennen zuerst den Browser.
- `docs/hilfe/de/backup.md`, `docs/hilfe/en/backup.md`: Einrichtungsassistent startet den Assistenten, „Kopieren“, Zwischenablage wird nicht geleert (offen gesagt), „Jetzt nicht“ im Einrichtungsassistenten blendet die Karte nicht aus.
- `docs/backup.md`: Einrichtungsassistent und „Kopieren“ im Abschnitt „Einrichten in der Verwaltung“.
Prüfungen: `./scripts/check` – grün. `./scripts/browsercheck --core` – grün (Exit 0, 220/220, 340 Tests, darin `core/einrichtung-backup` in allen vier Projekten; nur die üblichen Hinweise „axe ungeprüft“ zu color-contrast).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Formular im Formular:** Der Einrichtungsassistent ist ein `<form>`; der Schritt `confirm` des Backup-Dialogs und der Reauth-Dialog haben eigene Formulare. Deshalb liefert `useWizardBackup` Karte und Dialoge getrennt, die Dialoge stehen nach dem `</form>` (sonst liefe ein Submit über den React-Baum zum Assistenten und schlösse ihn mit `done`). Der Vitest-Ablauf prüft, dass dabei kein `PUT /api/v1/club/wizard` entsteht.
- **Zustände der Karte:** `missing` + `core.modules.manage` → Knopf (am Handy stattdessen `desktop.line`, dieselbe Ausnahme wie auf der Backup-Seite); `ok` → `backupDone`; ohne `core.system.read` und ohne `core.modules.manage` wird der Bericht gar nicht gelesen; 403/Fehler/`unreadable`/`invalid` → `backupNoRight` mit Verweis auf `BACKUP_PATH` (`rememberLastStep`). `backupKeep` steht nur, wenn eingerichtet werden kann.
- **Knopf als `outline`:** wie die beiden anderen Karten des Schritts, damit „Fertig“ der einzige gefüllte Knopf bleibt.
- **Zeitüberschreitung:** Der Ausweg `sudo vos-core backup keygen` im Dialog bleibt (Nicht im Umfang); der Test in AK 1 prüft den Text der Karte und des Schritts, nicht den Dialog nach Zeitüberschreitung.
- **E2E-Zwischenablage:** Der Ablauf spielt `navigator.clipboard.writeText` per `addInitScript` nach und prüft, dass genau die Identität übergeben wurde; der Kopf-lose Browser hat keine lesbare Zwischenablage.
- `install.sh` (Abschlusstext Z. 687 f.) nennt den Browser-Weg schon, unverändert. `get.sh` hat keinen Abschlusstext.

Abweichungen von der Spec / Vorschläge für den Maintainer:
- **Neuer Schlüssel `clubWizard.security.backupLink`** („Zum Backup“ / „Go to backup“), Beschriftung des Verweises auf Verwaltung → Backup im Zustand ohne Recht. Die Spec verlangt den Verweis, schlägt aber keinen Text vor; gewählt im Stil von „Zur Sicherheit“ / „Zu den Personen“. Bitte prüfen.
- **Satz „Ich habe den Schlüssel sicher gespeichert“ im Schritt `confirm`:** nicht als neuer Text eingefügt, weil die Spec dafür keinen Wortlaut vorgibt und „Sonst bleibt der Dialog gleich“ sagt. Die bestehende Überschrift „Aufbewahrung bestätigen“ / „Confirm you kept it“ trägt diese Aussage. Vorschlag, falls gewünscht: `backup.setup.title.confirm` = „Ich habe den Schlüssel sicher gespeichert“ / „I have kept the key safe“.
- Die Hilfeseiten (de, en) haben neue Sätze zu Kopieren und Zwischenablage (von der Spec unter „Sicherheit“ verlangt); Wortlaut bitte mitprüfen.

## Runde 2
Status: FERTIG
Commits: ea807f3dc Show the backup card text by state in the club wizard
Geändert:
- `web/app/src/components/wizard-backup.tsx`: Zustände jetzt `loading | missing | ok | noRight | failed` statt `other`; `backupText` nur noch mit Knopf (`missing` + `core.modules.manage`); `noRight` (403 oder ohne Leserecht, oder `missing` ohne `core.modules.manage`) zeigt nur `backupNoRight`; `failed` (anderer Fehler beim Lesen, Bericht mit Schlüssel `unreadable`/`invalid`) zeigt den neuen Satz `backupFailed`; beide mit „Zum Backup“. `loading` zeigt nur Titel und Hilfe-Verweis, Karte mit `aria-busy`.
- `web/app/src/components/copy-status.tsx`: nur `role="status"`, doppeltes `aria-live` entfernt.
- `web/app/src/components/backup-setup-dialog.tsx`: `type="button"` am Knopf „Kopieren“.
- `web/app/src/locales/de.json`, `en.json`: neuer Schlüssel `clubWizard.security.backupFailed`.
- `docs/hilfe/de/backup.md`, `docs/hilfe/en/backup.md`: Absatz „Einrichten“ geteilt (Zwischenablage als eigener kurzer Absatz); en „With **Enter**“ → „When you click the button **Enter** and confirm with your passkey“, ebenso „before you click **Enter**“. Weil die Hilfeseite höchstens 60 Zeilen haben darf (`docs/hilfe/hilfe_test.go`), sind zum Ausgleich die zwei Absätze unter „Identität aufbewahren“ zusammengelegt und der Satz „Der Befehl kehrt zurück …“ unter „Jetzt sichern“ vor den Befehl gezogen (Inhalt gleich).
- Tests: `club-wizard.test.tsx` (Ladezustand nur Titel + `aria-busy`, ohne Recht kein „Du legst ihn hier“, 403 → `backupNoRight`, 500 und `unreadable` → `backupFailed`), `admin-backup.test.tsx` und `domain-setup.test.tsx` (Live-Region nur `role="status"`, Kopieren-Knopf `type="button"`).
Prüfungen: `./scripts/check` – grün. `./scripts/browsercheck --core --flow core/einrichtung-backup` – grün (Exit 0, 4/4; nur der übliche Hinweis „axe ungeprüft“ color-contrast).
Review-Punkte:
- UX 1 (mittel, Text je Zustand): behoben wie oben.
- UX 2 (niedrig, eigener Satz bei Lesefehler): behoben (`backupFailed`).
- UX 3 (niedrig, Satz im Schritt `confirm`): laut Review beibehalten; die Spec-Zeile passt der Maintainer an.
- UX 4, 6, 7: OK, nichts zu tun.
- UX 5 (niedrig, Hilfe): Absatz geteilt; „Enter“ en klarer; „Secure the club“ geprüft – stimmt mit `clubWizard.security.title` en überein, unverändert.
- UI 1 (`aria-live` doppelt): behoben. UI 2 (`aria-busy`): behoben. UI 3 (`type="button"`): behoben.
- Security: OK, keine Punkte.
Neue Texte zur Billigung:
- `clubWizard.security.backupFailed` de: „Der Stand ließ sich nicht lesen. Du findest das Backup später unter Verwaltung → Backup.“ / en: „The state could not be read. You find the backup later under Administration → Backup.“
- Hilfe en: „When you click the button **Enter** and confirm with your passkey, the server takes the public key.“ und „If you close it before you click **Enter**, …“
Hinweise für Reviewer:
- Ein Bericht mit Schlüssel `unreadable` oder `invalid` gilt als `failed` (nicht als „ohne Recht“): Die Seite Backup nennt dort die Ursache („Schlüsseldatei prüfen“), die Karte verweist hin.
- Die Zusammenlegungen in der Hilfe (Aufbewahren, Jetzt sichern) dienen nur der 60-Zeilen-Grenze.
