# Backup-Schlüssel im Einrichtungsassistenten im Browser erzeugen

## Ziel
Schritt 5 des Vereins-Einrichtungsassistenten schickt die Vereinsleitung heute mit `sudo vos-core backup keygen` ans Terminal, obwohl es den Browser-Assistenten „Backup einrichten“ schon gibt. Danach richtet Schritt 5 den Schlüssel direkt im Browser ein (anzeigen, kopieren, speichern, drucken, bestätigen, eintragen), ohne Befehl. Die Doku nennt zuerst den Browser-Weg. Muss in 2026.12.7.

## Umfang
- `web/app/src/pages/club-wizard.tsx`, Karte „Backups einrichten“: `BACKUP_KEYGEN` und `<pre>` fallen weg. Die Karte liest `getBackupReport()` und zeigt je nach Zustand:
  - `key === 'missing'` und Recht `core.modules.manage`: Knopf „Backup einrichten“ (Symbol KeyRound). Er öffnet **denselben** `BackupSetupDialog` auf der Seite (kein Seitenwechsel), mit `useReauth(totp, t('backup.setup.reauthDetail'))` wie in `admin-backup.tsx`. Am Handy gilt `useDesktopOnly('backup')` wie auf der Backup-Seite, also derselbe Hinweis und dieselbe Ausnahme.
  - `onDone` lädt den Bericht neu, `onLater` schließt nur. **`onNotNow` schließt nur und ruft nicht `dismissReminder()` auf.** Annahme: Im Einrichtungsassistenten soll die rote Karte auf der Startseite weiter erinnern.
  - `key === 'ok'`: Bestätigung „Backups sind eingerichtet“, kein Knopf.
  - Kein Recht, anderer `key`-Wert oder Fehler beim Lesen: Erklärtext und Verweis auf Verwaltung → Backup (`BACKUP_PATH`, mit `rememberLastStep`), kein Befehl.
  - Die Hilfe-Verweise bleiben. „Weiter/Fertig“, „Später“ und „Jetzt nicht“ des Assistenten bleiben unverändert. Der Schritt lässt sich ohne Schlüssel abschließen.
- `backup-setup-dialog.tsx`, Schritt `key`: neuer Knopf „Kopieren“ neben „Als Datei speichern“ und „Drucken“ (für den Passwortmanager). Die Kopier-Hilfe aus `domain-setup.tsx` wird nach `web/app/src/lib/clipboard.ts` (oder in eine Komponente) ausgelagert und hier wiederverwendet, mit Meldung über `aria-live`. Sonst bleibt der Dialog gleich. Die Pflicht-Bestätigung bleibt das Abtippen der letzten 4 Zeichen. Sie ist strenger als ein Häkchen „Ich habe den Schlüssel sicher gespeichert“ und ersetzt es. Der Satz steht als Überschrift oder Einleitung des Schritts `confirm`.
- i18n `de.json` und `en.json`: `clubWizard.security.backupText` und `backupKeep` neu, dazu neue Schlüssel `backupStart`, `backupDone`, `backupNoRight` sowie `backup.setup.key.copy`, `copied` und `copyFailed`. Andere Sprachen fallen auf en zurück, wie bisher.
- Doku: `docs/abnahme-debian-vm.md` §9 richtet den Schlüssel zuerst im Browser ein (Einrichtungsassistent Schritt 5 oder Verwaltung → Backup). `keygen` steht danach als „Weg für technisch Versierte“. `docs/installation.md` Z. 371 und 477 (Fehlertabelle) nennen zuerst den Browser. `docs/hilfe/de/backup.md` (und `en`) erwähnen, dass auch der Einrichtungsassistent den Assistenten startet. Der Abschlusstext von `install.sh` nennt den Browser-Weg schon und bleibt (prüfen). `get.sh` selbst hat keinen Abschlusstext.

**Textvorschläge** (der Maintainer prüft sie vor dem Merge):
| Schlüssel | de | en |
|---|---|---|
| backupText | VereinOS sichert jede Nacht alle Daten verschlüsselt, sobald es einen Backup-Schlüssel gibt. Du legst ihn hier einmal an, das dauert etwa zwei Minuten. | VereinOS backs up all data every night, encrypted, as soon as there is a backup key. Create it here once; it takes about two minutes. |
| backupKeep | Den geheimen Schlüssel (die Identität) siehst du nur ein einziges Mal. Bewahre ihn im Passwortmanager des Vereins und auf Papier beim Vorstand auf, nie auf dem Server. Ohne ihn lässt sich kein Backup öffnen. | You see the secret key (the identity) only once. Keep it in the club's password manager and on paper with the board, never on the server. Without it, no backup can be opened. |
| backupStart | Backup einrichten | Set up backup |
| backupDone | Backups sind eingerichtet. Der Server sichert ab der nächsten Nacht. | Backups are set up. The server backs up from next night on. |
| backupNoRight | Den Schlüssel legt jemand mit der Funktion Administration unter Verwaltung → Backup an. | Someone with the Administration function sets up the key under Administration → Backup. |
| key.copy / copied / copyFailed | Kopieren / Schlüssel kopiert. Füge ihn jetzt in den Passwortmanager ein. / Kopieren ging nicht. Markiere den Schlüssel und kopiere ihn selbst. | Copy / Key copied. Paste it into the password manager now. / Copying did not work. Select the key and copy it yourself. |

## Nicht im Umfang
- Änderungen an Kern-Endpunkten, an `keygen`/`recipient`, am root-Dienst oder an der Prüfprotokollierung.
- Der Ausweg `sudo vos-core backup keygen` im Dialog nach Zeitüberschreitung (`problem === 'timeout'`) bleibt. Er ist der einzige Rückweg, wenn der root-Dienst den Schlüssel nicht übernimmt.
- Weitere Empfänger (mehrere Schlüssel) und Kopie außer Haus im Einrichtungsassistenten.

## Akzeptanzkriterien
1. Vitest `club-wizard.test.tsx`: Im Text von Schritt 5 steht weder `vos-core` noch `sudo` (de und en). Die bisherige Prüfung „shows the command“ wird ersetzt.
2. Vitest: Bei `key: 'missing'` und mit `core.modules.manage` zeigt Schritt 5 „Backup einrichten“. Ein Klick öffnet den Dialog (`[data-backup-generate]` erreichbar), die Adresse bleibt `CLUB_WIZARD_PATH`.
3. Vitest: Bei `key: 'ok'` steht `backupDone` da, ohne Knopf. Ohne das Recht steht `backupNoRight` da, mit Verweis auf `/verwaltung/backup` (bzw. `BACKUP_PATH`), ohne Knopf.
4. Vitest: Nach „Jetzt nicht“ im Dialog innerhalb des Assistenten ist `reminderDismissed()` weiter `false`. Auf der Backup-Seite ist es nach „Jetzt nicht“ wie bisher `true`.
5. Vitest: Der ganze Ablauf im Assistenten (erzeugen, die letzten 4 Zeichen, Eintragen mit Reauth, `key` wird `ok`) endet mit `backupDone` in der Karte. Die Identität steht danach nirgends im DOM, in `localStorage` oder `sessionStorage`.
6. Vitest `backup-setup-dialog`: „Kopieren“ ruft `navigator.clipboard.writeText` genau mit der Identität auf und meldet `copied`. Ein Fehler meldet `copyFailed`.
7. Vitest: „Fertig“ in Schritt 5 ohne Schlüssel schließt den Assistenten wie bisher (`done`).
8. Browserprüfung `web/e2e/flows/core/einrichtung-backup.spec.ts` (Stil von `backup.spec.ts`, root-Antwort mit `page.route` nachgespielt): am Desktop Schritt 5, Backup einrichten, Kopieren, Speichern (Download heißt `vereinos-backup-identitaet-*.txt`), 4 Zeichen, Eintragen, dann „eingerichtet“. Am Handy (360 px) erscheint der Desktop-Hinweis. Hell und dunkel, CSP, Konsole und axe ohne Befund. `./scripts/browsercheck --core` ist grün.
9. `vocabulary.test.ts` und `i18n.test.tsx` sind grün (Funktion/Zugang/Administration, de und en vollständig).
10. Doku: `docs/abnahme-debian-vm.md` §9 und die genannten Stellen in `docs/installation.md` nennen zuerst den Browser-Weg. `keygen` steht nur noch als Weg für Versierte da. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Die Sicherheit bleibt gleich. Die Identität entsteht im Arbeitsspeicher des Kerns (`POST …/keygen`, `no-store`) und liegt nur im React-Zustand des Dialogs. Sie kommt nie in Storage, Adresse oder Log und wird nie an den Server zurückgeschickt. Nur der öffentliche Schlüssel geht mit frischer Bestätigung an `…/recipient`.
- Rechte wie auf der Backup-Seite: Einrichten nur mit `core.modules.manage`, Lesen des Berichts mit `core.system.read` oder `modules.manage`. Ein 403 beim Lesen führt zum Text ohne Knopf, nicht zu einer Fehlerseite.
- Zwischenablage: Die Identität kommt nur nach ausdrücklichem Klick dorthin. `copied` fordert dazu auf, sie sofort in den Passwortmanager einzufügen. Das Leeren der Zwischenablage kann die Seite nicht erzwingen, das sagt die Hilfe offen.
- Es gibt keine neuen personenbezogenen Daten.

## Bedienung
Der Dialog behält „Später“ (jeder Schritt, mit Rückfrage vor dem Verwerfen) und „Jetzt nicht“ (erster Schritt). Schritt 5 lässt sich mit „Weiter/Fertig“, „Später“ und „Jetzt nicht“ des Assistenten überspringen, die rote Karte auf der Startseite erinnert dann weiter. Alle Texte laufen über i18n, die Gestaltung über Material-3-Tokens. Für Vereinsleitungen steht kein Befehl im Text.

## Vorbild
Home Assistant (Onboarding und Backup-Einrichtung seit 2025.1): Der Verschlüsselungsschlüssel wird im Browser erzeugt und als „Notfall-Kit“ zum Herunterladen angeboten. Erst nach einer Bestätigung geht es weiter. Wir übernehmen „im Browser erzeugen, einmal zeigen, herunterladen, bestätigen“. Unser Abtippen der letzten 4 Zeichen bleibt, weil es strenger ist.

## Später
- Den Ausweg nach Zeitüberschreitung ohne Terminal lösen (z. B. erneut eintragen, sobald der root-Dienst läuft).
- Im Einrichtungsassistenten auf die Kopie außer Haus hinweisen.
