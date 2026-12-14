# Build backup-restore-b-7cb3

## Runde 1 (Etappe b – Oberfläche)
Status: FERTIG (Etappe b)
Commits: 44d96772a Restore a core backup from the browser: web assistant

Geändert:
- `web/app/src/lib/backup-restore.ts` (neu): Typen und strenge Prüfung der GET-Antwort (`toRestoreStatus`; unbekannte Sitzungszustände zählen als `failed`, unbekannte Ergebnisse als `rollback_failed`), API-Aufrufe (`getRestoreStatus`, `cancelRestore`, `prepareRestore`, `applyRestore`), Upload per `XMLHttpRequest` (nur so gibt es Upload-Fortschritt; roher Body, `Content-Type: application/octet-stream`, Länge setzt der Browser, kein Zeitlimit im Browser, der Kern bricht nach 5 min ohne Fortschritt ab), Listen aller Fehler- und Ergebniscodes mit Textschlüsseln, Schrittzuordnung der `vos-upgrade`-Phasen, Protokoll-Download, „Verstanden“ (nur die ID des Restores in `localStorage`, Karte sonst höchstens 7 Tage), Identität aus Datei lesen (≤ 7 KiB, nur im Browser), Größenformat.
- `web/app/src/components/backup-restore-dialog.tsx` (neu): Assistent mit Einführung (Folgen, Unterschied zu „Daten importieren“ mit Link), Quelle (Backups auf dem Server, neueste zuerst, Datum lokal, Größe, Prüfsumme; oder Datei hochladen mit Fortschrittsbalken und „Abbrechen“; Größenprüfung gegen `upload_max` vorab), Identität (Textfeld `autocomplete="off"`, `spellcheck=false`, oder Datei; einfache Plausibilitätsprüfung vor dem Senden; nach dem Senden sofort aus dem Zustand gelöscht), Prüfung mit Fortschritt in Bytes, Vorschau „Was passiert“ (Datum und Alter, Versionen mit Datenstand, Verein, Zahlen, Warnung „Alles seit … wird ersetzt“, Vorher-Backup ok/off, Rückweg, eigener Zugang, fremde Installation, Vereinsnamen-Feld, gesperrter Knopf ohne `can_sign_in`, Hinweis bei `available: false`), Auftrag immer mit frischer Passkey-Bestätigung (`confirm()` vor dem Aufruf, `withReauth` als Rückfall), Fortschritt mit fünf Schritten (Vorher-Backup – entfällt ohne Schlüssel –, Anhalten, Daten ersetzen, Starten, Prüfen) wie `transport-core-update.tsx`, Ergebniskarte (`RestoreResultCard`) mit Grund, Schritt, erneut eingereihten Löschungen, Protokoll zum Aufklappen und Herunterladen. „Später“ schließt und lässt die Sitzung auf dem Server (bis 60 min), „Jetzt nicht“ ruft `DELETE`. Rückwege: falsche Identität bei Server-Backup → zurück zur Identität, sonst zur Quelle mit Text; `not_taken` → zurück zur Vorschau mit Text; abgelaufene Sitzung → `not_found` und Neubeginn.
- `web/app/src/components/backup-restore-section.tsx` (neu): Abschnitt „Wiederherstellen“ mit `Description` (Kurz-zuerst), Start-Knopf, Karte „Wiederherstellung vorbereitet“ (Fortsetzen/Verwerfen), Karte „Wiederherstellung läuft“ (Fortschritt ansehen), Ergebniskarte. Hook `useRestoreStatus`: fragt alle 2 s, solange etwas läuft; antwortet der Kern nicht (Netz/5xx), fragt die Seite `/vos/health`, bis er wieder da ist, und meldet nach 10 min „antwortet nicht“ mit `journalctl`-Befehl; ein 401 während einer laufenden Wiederherstellung heißt „Kern mit dem Backup zurück, Sitzungen gelöscht“ → `goTo('/anmelden')`. 404/403 blenden den Abschnitt aus (älterer Kern).
- `web/app/src/pages/admin-backup.tsx`: Abschnitt nur bei `core.modules.manage` **und** `core.accounts.manage`; auf dem Handy die Kurzzeile „Nur am Computer“ (`useDesktopOnly('backup')`, wie die anderen riskanten Teile der Seite), außer der Hinweis oben steht schon da.
- `web/app/src/locales/de.json`, `en.json`: `backup.restore.*` (Vokabular Zugang, Funktion, Administration, Identität; kein „Vorstand“, „Konto“, „Rolle“, „Admin“; englisch „account“/„role“ wie im Rest).
- Tests: `web/app/src/lib/backup-restore.test.ts` (jeder Code, jedes Ergebnis, jeder Schritt hat de- und en-Text; Zuordnungen; Antwortprüfung; „Verstanden“ und 7 Tage; Größen), `web/app/src/pages/admin-backup-restore.test.tsx` (20 Fälle, siehe Tabelle).

Prüfungen: `./scripts/check` – grün (gofmt, vet, Go-Tests, Fuzz, i18ncheck, shellcheck, web typecheck, vitest app 130 Dateien / 3082 Tests). Ein Lauf davor scheiterte an `admin-group-bind.test.tsx` (2 Fälle, zeitabhängig: eine zusätzliche Gruppenvorschau unter Last); die Datei ist von diesem Job unberührt, einzeln 3/3 grün, der nächste Gesamtlauf grün. Browsercheck nicht ausgeführt: Ich habe keinen neuen Ablauf angelegt; der E2E-Ablauf ist Etappe c.

### Ergebnistabelle (Akzeptanzkriterium 7 und Bedienung)

| Kriterium | Test | Ergebnis |
| --- | --- | --- |
| Schrittfolge Einführung → Quelle → Identität → Prüfung → Vorschau → Passkey → Fortschritt | `checks a backup of the server, …` | grün |
| Identität nur im Zustand: nach dem Senden weder im DOM noch in local/sessionStorage; Feld `autocomplete="off"` | dto. | grün |
| Vorschau mit Datum/Alter, Versionen, Zahlen, Warnung „Alles seit …“, Vorher-Backup, eigener Zugang | dto., `says so when the server lacks vos-upgrade …` | grün |
| Frische Passkey-Bestätigung vor dem Auftrag, Bestätigungstext mit Datum | `checks a backup …`, Vereinsnamen-Test | grün |
| Fortschritt mit Schritten, „Vorher-Backup entfällt“ ohne Schlüssel | `checks a backup …`, `shows a restore under way …`, `… lacks vos-upgrade …` | grün |
| Warten auf `/vos/health`, dann Weiterleitung zur Anmeldung | `checks a backup …` | grün |
| „Später“ behält die Sitzung (Karte „vorbereitet – fortsetzen“), „Jetzt nicht“ verwirft (DELETE) | `"Later" keeps the checked session …` | grün |
| Fehlercodes mit Texten (`no_identity_match`, `corrupt`, `not_core`, `schema_too_new`, `other_installation`, `too_large`, `not_taken`) und Rückweg | 5 Fälle `a check that ends with …`, `refuses a file larger …`, `… lacks vos-upgrade …`; alle Codes mit de/en-Text in `backup-restore.test.ts` | grün |
| Vereinsnamen-Pflicht (leer, falsch → 422, richtig → `club_name` im Body) | `a backup of another installation …` | grün |
| Gesperrter Knopf ohne `can_sign_in` | `locks the restore when nobody …` | grün |
| Handy → „Nur am Computer“ | `on a phone says it waits for a computer` | grün |
| Upload mit Fortschritt, dann Identität, `{source: "upload"}` | `uploads a file with its progress …` | grün |
| Ergebniskarte mit Grund, Schritt, Löschungen, Protokoll, Download, „Verstanden“; gescheiterter Rückweg mit Schritt | `shows the result …`, `names a failed rollback …` | grün |
| Rechte: Abschnitt nur mit beiden Rechten, älterer Kern ohne API → kein Abschnitt, kein Fehler | `needs both …`, `stays away …` | grün |
| Vokabeltests, i18ncheck | `vocabulary.test.ts`, `scripts/i18ncheck` | grün |

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Kein Kern-Code geändert.** `modules/**` und `factory/backlog.md` unberührt.
- **Hilfe-Link:** Die Seite `backup-wiederherstellen` gibt es erst in Etappe c (`HELP_PAGES` wird per Go-Test gegen `docs/hilfe` geprüft). Bis dahin verlinken Assistent und Ergebniskarte `helpHref('backup')`; Etappe c stellt auf die neue Seite um.
- **Kurzhilfe/Hint-Wrapper** gibt es auf main nicht; nur `Description` für den Einleitungstext des Abschnitts. Warnungen und Folgen stehen immer ganz.
- **401 als Zeichen für „fertig“:** Nach `restored` sind alle Sitzungen gelöscht. Nach `rolled_back` gilt die alte Datenbank mit den alten Sitzungen weiter – dann bleibt die Seite angemeldet und zeigt die Ergebniskarte im Assistenten. Ein `restored` sieht die Person deshalb meist erst nach der neuen Anmeldung als Karte auf der Backup-Seite (wenn sie zurückkehrt).
- **`not_taken`:** Erkannt nur, nachdem die Seite den Zustand `requested`/`running` dieser Sitzung gesehen hat (sonst würde ein veralteter `not_taken`-Code eines früheren Versuchs den neuen Auftrag sofort beenden).
- **„Verstanden“** speichert nur die Restore-ID im `localStorage` dieses Browsers (keine Personendaten); andere Personen mit Administration sehen die Karte weiter, höchstens 7 Tage nach `finished_at`.
- Die Identität wird im Browser nur auf „sieht aus wie `AGE-SECRET-KEY-`“ geprüft; die echte Prüfung macht der Kern. Bei einem Fehler des Servers muss sie erneut eingefügt werden (bewusst: keine Kopie im Zustand länger als nötig).
- Für den E2E-Ablauf (Etappe c) gibt es stabile `data-restore-*`-Attribute: `data-restore-start`, `data-restore-view`, `data-restore-backup`, `data-restore-identity`, `data-restore-check`, `data-restore-preview`, `data-restore-apply`, `data-restore-problem`, `data-restore-progress`, `data-restore-not-now`.

Status: FERTIG (Etappe b)

## Runde 2 (Etappe b)
Status: FERTIG (Etappe b)
Commits: 2e5863fa3 Merge branch 'main' into factory/backup-restore-b-7cb3; 31d3bb9af Address review of the restore assistant (round 2)

Geändert:
- `git merge main` (Kurzhilfe `Tooltip`/`Hint` ist jetzt auf main): Der Merge lief ohne Konflikte.
- `web/app/src/components/backup-restore-dialog.tsx`: Die Prüfungs- und `not_taken`-Effekte hängen am Statusobjekt statt an einem Schlüssel aus Zeichenketten. Beim Unmount wird der Upload abgebrochen. Auf dem Handy zeigen die ändernden Schritte nur einen Hinweis. Weitere Punkte:
  - „Später“/Escape beim Upload: Hinweis und Fokus auf „Abbrechen“.
  - Die Fehlerregion ist immer im DOM (`role="alert"`, leer `sr-only`). Zu `schema_too_new` und `other_installation` gibt es einen Hilfe-Link.
  - Ein unsichtbarer Status „Wird gesendet …“.
  - Identität: Was sie ist, wo man sie findet, was bei Verlust passiert, mit Hilfe-Link.
  - Quelle: „neuestes“ und Alter statt „Prüfsumme“.
  - Vorschau: Version in Alltagssprache, die Zahlen eingeklappt. Eigener Warnkasten „Backup von einem anderen Server“. Passkeys und Löschungen stehen jetzt hier statt in der Einführung, die Zahlen über `Intl.ListFormat`.
  - Gesperrter Knopf „Wiederherstellen“ mit `BlockedHint` und `aria-describedby` auf den Grund.
- `web/app/src/components/backup-restore-result.tsx` (neu, aus dem Dialog ausgelagert): `Bar`, `RestoreProgress`, `RestoreResultCard`.
  - `Bar`: Byte-Text nicht mehr live. `aria-valuetext` am `<progress>`, die Live-Region ändert sich nur in 10-%-Schritten. Die Spur ist jetzt `outline-variant` mit Rand.
  - `RestoreProgress`: Der Statustext nennt „Schritt n von 5: …“. Bei „lost“ steht statt des Serverbefehls ein Hinweis, der Person Bescheid zu sagen, die den Server betreut, mit Hilfe-Link.
  - `RestoreResultCard`: Bei `rollback_failed` zuerst die nächsten Schritte (Protokoll herunterladen, weitergeben, voriger Stand liegt 7 Tage gesichert), „Protokoll herunterladen“ ist dann Hauptknopf. Das Protokoll hat `print:max-h-none`.
- `web/app/src/components/backup-restore-section.tsx`: eigener Satz „Die Wiederherstellung geht nur am Computer.“ (auch dann, wenn oben schon der Seitenhinweis steht); `Hint` an „Backup wiederherstellen“ und „Verwerfen“ (Regel 2); `retry` über das laufende Intervall (`pollNow`-Ref) statt mit einem eigenen, nie abgebrochenen `AbortController`.
- `web/app/src/pages/admin-backup.tsx`: Wer Module verwalten darf, aber keine Zugänge, liest einen Satz, warum es keine Wiederherstellung gibt.
- `web/app/src/components/hint.tsx`: Namen `backup.restore`, `backup.discardRestore`.
- `web/app/src/lib/backup-restore.ts`: `versionVerdict`.
- Locales de/en: In den Texten heißt es jetzt „VereinOS“ statt „Kern“ und „zum vorigen Stand zurück“ statt „Rückweg“. Neue Texte für Identität, Version, andere Installation, lost, rollback_failed, Handy und Rechte, dazu `hint.backup.*`.
- Tests: `admin-backup-restore.test.tsx` mit 30 Fällen (10 neu: doppelte Ablehnung, Unmount beim Upload, Abbrechen/Später beim Upload, Schritt in der Statuszeile und „lost“ ohne Befehl, `rolled_back` im Assistenten, `rollback_failed` mit nächsten Schritten, Version/andere Installation, Identität erklärt, `schema_too_new` mit Hilfe-Link, Satz bei nur einem Recht).

Prüfungen: `./scripts/check` – grün (Go, Fuzz, i18ncheck, shellcheck, web typecheck; vitest app 3345 Tests, darunter `hint.test.ts`, `no-title-tooltip.test.ts`, `vocabulary.test.ts`). Browsercheck nicht ausgeführt (E2E ist Etappe c).

Review-Punkte:
- UX 1 (hoch, „Nur am Computer“ fehlt): behoben.
  - Warum der Reviewer den Hinweis nicht fand: In Runde 1 kam er nur über `desktop.line` aus `useDesktopOnly('backup')`. Dessen Text heißt allgemein „Ändern geht hier nur am Computer.“, ein eigener Restore-Text fehlte. Stand aber oben der Seitenhinweis (Schlüssel fehlt), war die Zeile `null`.
  - Jetzt steht immer der eigene Satz `backup.restore.desktopOnly` im Abschnitt, auf Wunsch mit der Ausnahme. Zusätzlich sperrt der Assistent selbst die ändernden Schritte, wenn das Gerät während des Ablaufs zum Handy wird.
  - Test: `on a phone says it waits for a computer`.
- UX 2 (hoch, `sudo journalctl`): behoben. Kein Befehl mehr in der Oberfläche, stattdessen Text und Hilfe-Link. Test prüft, dass weder `sudo` noch `journalctl` im Dialog stehen.
- UX 3–7 (mittel): behoben, wie oben beschrieben.
  - `schema_too_new` und `other_installation` verlinken die Hilfe: `kern-update` bzw. `backup`; Etappe c setzt dort die neue Seite ein.
  - `rollback_failed`: Die nächsten Schritte stehen vorn, der Download ist Hauptknopf.
- UX 8–10 (niedrig): behoben (youMissing, Passkeys in der Vorschau, Einführung auf 4 Punkte, „Prüfsumme“ ersetzt).
- UX 11 (niedrig): behoben, Satz für „nur ein Recht“.
- UI 1, 2 (mittel): behoben. Tests: Statuszeile mit Schritt; `data-restore-bar-status`.
- UI 3–8 (niedrig): behoben.
- Code 1 (mittel): behoben. Test `shows the same refusal of an uploaded backup twice in a row`; mit dem alten Schlüssel-Effekt bleibt die zweite Meldung aus.
- Code 2 (mittel): behoben. Test `ends the upload when the page goes away`.
- Code 3 (niedrig): Tests für `rolled_back` im Assistenten und für „Abbrechen“ (DELETE) ergänzt.
- Code 4 (niedrig): behoben.
- Code 5 (niedrig): behoben (Fortschritt und Ergebnis ausgelagert).
- Code 6 (niedrig): erledigt durch den Merge, `./scripts/check` danach.

Hinweise für Reviewer:
- Die Hilfe-Links zeigen weiter auf `backup` (`#schluessel`) bzw. `kern-update`. Die Seite `backup-wiederherstellen` gibt es erst in Etappe c, die Links müssen dort umgestellt werden.
- `BlockedHint` am gesperrten „Wiederherstellen“ zeigt denselben Text wie der sichtbare Grund (Regel 3). Der Bestätigungsknopf im Dialog bekommt keine eigene Kurzhilfe (Regel 2), wohl aber der Startknopf auf der Seite.

Status: FERTIG (Etappe b)
