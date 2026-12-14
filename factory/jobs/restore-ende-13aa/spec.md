# Ende der Wiederherstellung: Anmeldehinweis bleibt, Ergebnis oben auf der Seite Backup

## Ziel
Die Administration stellt im Browser ein Backup wieder her. Der Kern startet dabei neu und beendet alle Sitzungen. Heute springt die Seite sofort zur Anmeldung, und nach der Anmeldung landet man auf der Startseite. Die Karte „Backup wiederhergestellt“ steht ganz unten auf Verwaltung → Backup, und niemand liest sie. Danach bleibt der Hinweis stehen, die Anmeldung führt zurück zur Seite Backup, das Ergebnis steht oben und sagt, was jetzt zu prüfen ist.

**Ursache (im Code nachgesehen):** `useRestoreStatus` (`web/app/src/components/backup-restore-section.tsx`) setzt bei 401 `signIn`. Der Effekt `if (signIn) goTo(SIGN_IN_PATH)` (Z. 125–127) verlässt die Seite sofort. Die Dialog-Ansicht `signIn` mit „Zur Anmeldung“ (`backup-restore-dialog.tsx` Z. 713–723) gibt es zwar, man sieht sie aber nur kurz; auch ihr Text `backup.restore.progress.signIn` sagt „du wirst … weitergeleitet“. `AuthGate` (`auth-gate.tsx`) schickt eine angemeldete Person von `/anmelden` immer auf `/`. `RestoreResultCard` steht innerhalb von `BackupRestoreSection`, also hinter Status, Teilen, Kopie außer Haus und Modulen. Der Browsercheck kann das nicht nachstellen: Der Container hat kein `vos-upgrade`, und der Ablauf `core/backup-wiederherstellen` hört beim Auftrag auf (`requested`). Deshalb gibt es den neuen Ablauf unten.

**Ein 401 heißt „wiederhergestellt“:** `restore-staged` löscht die Sitzungen nur im eingespielten Stand (`core/cmd/vos-core/restore_staged.go`, `signInTables`). Der Rückweg legt den alten Datenordner samt Sitzungen zurück. Nach `rolled_back` gilt die Sitzung also weiter, und der Dialog zeigt wie bisher die Ergebnis-Ansicht. Für den seltenen Fall, dass die Sitzung trotzdem abläuft, nennt der zweite Satz des Hinweises die Ergebniskarte, die dann „zurückgenommen“ zeigt.

## Umfang
Nur Oberfläche, Texte und Hilfe. Kein Kern, keine API, keine Migration. Der Zustand „noch nicht bestätigt“ ergibt sich schon heute aus `GET /api/v1/system/backup/restore` (`result`) zusammen mit `showResult()`/`markResultSeen()` (`localStorage` `vos.backupRestore.seen`, 7 Tage, `web/app/src/lib/backup-restore.ts`). So bleibt es.

1. **Kein Sprung mehr** (`backup-restore-section.tsx`): Den `goTo`-Effekt entfernen. Bei `signIn` bleibt der Dialog offen, die Ansicht `signIn` zeigt
   - `backup.restore.progress.signIn` (neu, in `text-title-medium`): „Fertig, das Backup ist eingespielt. Du musst dich neu anmelden.“
   - `backup.restore.progress.signInNext` (neu): „Danach siehst du auf der Seite Backup das Ergebnis und was du jetzt prüfen solltest.“
   - den Knopf „Zur Anmeldung“ (`toSignIn`, schon vorhanden) als Hauptknopf. Er bekommt beim Wechsel in diese Ansicht den Fokus, der Text steht in `role="status"`.
   - Wird der Dialog trotzdem geschlossen (Escape), zeigt der Abschnitt denselben Text mit dem Knopf (`data-restore-sign-in`).
2. **Zurück zur Seite Backup:** Beim Eintritt in `signIn` legt die Oberfläche `sessionStorage` `vos.backupRestore.return = "1"` ab (keine personenbezogenen Daten, keine Identität). In `AuthGate` gilt: Ist man angemeldet, steht auf `SIGN_IN_PATH`, gibt es kein `weiter` und ist das Zeichen gesetzt, wird es gelöscht und es geht per `Navigate replace` auf `BACKUP_PATH`. Das Ziel ist fest, eine offene Weiterleitung gibt es also nicht. Das Zeichen überlebt den zweiten Faktor und die externe Anmeldung im selben Tab. Ohne Zeichen bleibt alles wie heute (`/`).
3. **Karte oben** (`admin-backup.tsx`, `backup-restore-section.tsx`): Ist ein Ergebnis noch nicht bestätigt (jedes Ergebnis, auch `refused`, `rolled_back`, `rollback_failed`), steht `RestoreResultCard` direkt unter der Kopfzeile der Seite, vor `desktop.notice` und Banner, und nicht mehr im Abschnitt. Die Daten kommen weiter aus `useRestoreStatus`. Dafür den Hook in die Seite heben oder die Karte per Portal/Slot nach oben geben; was einfacher ist, entscheidet die Umsetzung. Hervorhebung über Tokens: `outline-2 outline-primary` (bei Fehlerfarben `outline-error`) zusätzlich zur Tönung. Beim ersten Anzeigen je Seitenaufruf: `scrollIntoView({block: 'start'})`, bei `prefers-reduced-motion` ohne `smooth`, und Fokus auf die Überschrift der Karte (`tabIndex={-1}`). Damit liest der Screenreader Titel und Text, eine zusätzliche Live-Region gibt es nicht. „Verstanden“ (`ack`) blendet die Karte aus und setzt den Fokus auf die Überschrift der Seite. Am Handy (`blocked`) steht die Karte ebenso oben.
4. **Inhalt bei `restored`** (`backup-restore-result.tsx`): Unter `outcome.restored.text` kommt eine Liste `backup.restore.outcome.restored.check.*` (`data-restore-check`), passend zur Hilfe „Was sich ändert“:
   - gesperrte Zugänge sind wieder offen, widerrufene Einladungen und Links für Gäste gelten wieder → unter Personen prüfen und erneut sperren/widerrufen, mit Link `restored.toPeople` auf die Personenliste der Verwaltung (bestehende Pfadkonstante),
   - neue Mitglieder, Zugänge und Funktionen seit dem Backup fehlen,
   - gelöschte Dokumente von Hand erneut löschen.
   Die Zeile zu den Löschungen (`replays`) bleibt. Bei `refused`, `rolled_back` und `rollback_failed` ändern sich die Texte nicht.
5. **Zeile in der Übersicht** (`admin-home.tsx`): Der Hook `useRestoreResult` läuft nach dem Muster von `useCoreFailed` und nur mit `core.modules.manage` **und** `core.accounts.manage`. Er fragt einmal `GET …/restore`. Bei 403/404 oder einem Fehler bleibt er still.
   - Bei unbestätigtem `restored`: Abschnitt (`data-restore-pending`, `secondary-container`) mit `admin.home.restoreDone` „Backup wurde wiederhergestellt – Ergebnis ansehen“ als Link auf `BACKUP_PATH`.
   - Bei `rolled_back` und `rollback_failed`: `admin.home.restoreFailed` „Wiederherstellung gescheitert – Ergebnis ansehen“ in `error-container`.
   - Bei `refused` gibt es keine Zeile.
   - Nach „Verstanden“ ist die Zeile weg, weil sie dasselbe `showResult` nutzt.
6. **Texte:** Neue Schlüssel in `web/app/src/locales/de.json` und `en.json`. Die übrigen Sprachen fallen auf en zurück (`fallbackLng`). Den Text von `progress.signIn` (de und en) ersetzen; in den anderen Sprachdateien gibt es den Schlüssel nicht. Vokabular: Funktion, Zugang, Administration.
7. **Hilfe** `docs/hilfe/{de,en}/backup-wiederherstellen.md`:
   - Schritt 6 wird zu: „… startet neu. Danach siehst du ‚Fertig, das Backup ist eingespielt‘. Melde dich mit **Zur Anmeldung** neu an. Du landest wieder auf **Backup**, oben steht das Ergebnis.“
   - „Was sich ändert“ sagt: Die Karte erinnert an die Prüfung, die Übersicht der Verwaltung zeigt bis „Verstanden“ eine Zeile.
   - Den Schlussabsatz unter „Wenn es nicht klappt“ von „als Karte auf der Seite Backup“ auf „oben auf der Seite Backup“ anpassen.
8. **Tests:**
   - vitest in `pages/admin-backup-restore.test.tsx`: 401 → kein `goTo`, Ansicht `signIn` mit Fokus auf dem Knopf, `sessionStorage` gesetzt; Karte oben vor dem Banner; Fokus auf der Kartenüberschrift; `ack` entfernt sie.
   - `auth-gate`-Test: mit Zeichen → `BACKUP_PATH`, Zeichen gelöscht; mit `weiter` → wie bisher.
   - `admin-home`-Test: drei Zustände der Zeile.
9. **Browsercheck:** neuer Ablauf `web/e2e/flows/core/backup-wiederherstellen-ende.spec.ts` (`core/backup-wiederherstellen-ende`), dazu eine Zeile in `docs/browserpruefung.md`. Er läuft in einem frischen Kontext mit dem Passkey der Einrichtung unter der Sperre `passkey-admin`, wie `core/anmelden`, und ohne Trace. `GET …/restore` spielt `page.route`; der bestehende Ablauf bleibt, wie er ist. Ablauf:
   - anmelden → `/verwaltung/backup` mit gespielter Sitzung `requested` → „Fortschritt ansehen“
   - die eigene Sitzung echt abmelden, das Spiel antwortet 401 (`vos.expectAnswer`, auch `/api/v1/me`) → Ansicht `signIn` bleibt 5 s sichtbar, URL unverändert (Schritt „Anmeldehinweis“)
   - „Zur Anmeldung“ → mit Passkey anmelden → URL `/verwaltung/backup`, gespieltes `result` `restored`: Karte vor dem Banner, im Viewport, Fokus auf ihrer Überschrift, Link zu Personen (Schritt „Ergebnis oben“)
   - `/verwaltung`: Zeile → Link → Karte
   - „Verstanden“ → Karte weg → `/verwaltung` ohne Zeile
   - Zweiter, kurzer Fall: Ergebnis `rolled_back` ohne 401 → Ergebnis im Dialog wie bisher, nach dem Schließen die Karte oben in Fehlerfarbe.
   - Prüft bei 360 px und am Desktop, hell und dunkel, axe.

## Nicht im Umfang
- Kern, API, Bestätigung auf dem Server (bleibt im Browser, wie bisher).
- Andere Sprachen als de/en.
- Kern-Update und Transport, auch wenn sie ähnlich enden.

## Akzeptanzkriterien
1. Nach 401 während einer Wiederherstellung bleibt die Seite stehen: kein `location.assign`, die Ansicht `signIn` zeigt beide Sätze und „Zur Anmeldung“ mit Fokus (vitest, Browsercheck).
2. Nach der Anmeldung mit gesetztem Zeichen ist die URL `/verwaltung/backup`, und das Zeichen ist gelöscht. Ohne Zeichen geht es auf `/`, mit `weiter` zum Modul (vitest `auth-gate`).
3. Eine unbestätigte Ergebniskarte steht im DOM vor dem Banner der Seite, ist hervorgehoben, im Viewport und hat den Fokus auf ihrer Überschrift (Browsercheck).
4. Bei `restored` nennt die Karte die drei Prüfpunkte mit Link auf Personen. Bei `refused`, `rolled_back` und `rollback_failed` gibt es dieselben Texte wie vorher (vitest-Snapshot der Schlüssel).
5. `/verwaltung` zeigt die Zeile bei unbestätigtem `restored` oder `rolled_back`/`rollback_failed`, nicht bei `refused`, nicht ohne beide Rechte, nicht nach „Verstanden“ (vitest, Browsercheck).
6. Ergebnis ohne 401 (Rückweg): Der Dialog zeigt die Ergebnis-Ansicht wie heute, nach „Verstanden“ ist die Karte weg (Browsercheck, zweiter Fall).
7. Neue Texte stehen nur in `de.json`/`en.json`, keine festen Farben; `./scripts/check` und `./scripts/browsercheck --core` sind grün.
8. Die Hilfeseiten de und en beschreiben den neuen Ablauf (Schritt 6, Ergebnis oben, Zeile in der Übersicht).

## Sicherheit & Datenschutz
- Ins `sessionStorage` kommt nur das Zeichen `"1"`: keine Identität, keine IDs, keine Namen. Das Ziel der Weiterleitung ist fest, nicht aus der URL. Die Quittung bleibt in `localStorage` (Ergebnis-ID, wie bisher).
- Die Zeile in der Übersicht und die Karte gibt es nur mit beiden Rechten. Der Kern prüft das ohnehin (403 → still).
- Keine neuen Daten, Logs oder Löschfristen. Das Protokoll in der Karte bleibt ohne personenbezogene Daten (wie bisher).

## Bedienung
Den Assistenten gibt es schon (mit „Später“ und „Jetzt nicht“), dieser Job ändert nur sein Ende. Die Ansicht `signIn` hat bewusst kein „Später“: Ohne Anmeldung geht nichts weiter. Alle Texte laufen über i18n, Farben über Material-3-Tokens. Zielgröße der Knöpfe und Links min. 48 px, sie brechen bei 360 px um.

## Vorbild
Die Karte zum gescheiterten Kern-Update in der Verwaltungs-Übersicht (`useCoreFailed` in `admin-home.tsx`, Ablauf `core/kern-update`): Karte, „Ansehen“, „Verstanden“. Das Muster übernehmen wir für die Zeile. Ein „Was jetzt prüfen“ nach dem Restore wie bei Home Assistant (Hinweis nach dem Neustart) ist nur sinngemäß übernommen.

## Später
- Bestätigung „Verstanden“ auf dem Server statt je Browser, damit die zweite Person der Administration die Zeile nicht auch noch sieht.
- Dasselbe Ende (Hinweis bleibt, Rückkehr zur Seite) für das Kern-Update.
