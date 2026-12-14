# Oberfläche: Mitgliederliste, Mitglied anlegen und bearbeiten, Austritt erfassen (#11)

## Ziel
Wer im Verein die Mitglieder pflegt, kann das bisher nur über die rohe API `/api/v1/members` tun. Nach diesem Job gibt es in der Verwaltungsoberfläche eine Mitgliederliste (aktiv/ausgetreten/alle) mit sprachgerechter Sortierung. Dort legt man Mitglieder an, bearbeitet sie und erfasst den Austritt. Die Oberfläche zeigt dabei, bis wann die Daten noch gespeichert bleiben. Das funktioniert auf dem Handy (360 px) und am Desktop.

## Umfang
- **Voraussetzung:** Die Anmeldung aus #5 (kern-anmeldung-2a0b) ist in `main`, also `AuthProvider`/`useAuth().refresh`, `AuthGate`, `ApiError` in `lib/auth.ts` und `components/text-field.tsx`. Der Job baut darauf auf und ändert diese Dateien nicht, mit Ausnahme der Routen in `app.tsx`. Es gibt **keine Änderung an Go-Code oder API** und keine Migration.
- **Entscheidung „total“ und Sortierung:** Die API bekommt kein `total`. `lib/members.ts` lädt mit `status=all&limit=500` Seite für Seite (`offset` += 500), bis eine Seite weniger als 500 Einträge hat, höchstens 20 Seiten (10 000 Mitglieder). Die Oberfläche filtert dann nach `status` und sortiert mit `Intl.Collator(<UI-Sprache>, {sensitivity:'base', numeric:true})` nach Nachname, Vorname, `id`. So stimmen Anzahl und Sortierung (Ö bei O), ohne die API zu ändern. Ein Verein hat typischerweise weniger als 2000 Mitglieder, das sind höchstens 4 Anfragen. Ist die Grenze von 20 Seiten erreicht, erscheint ein Hinweis „Liste unvollständig“.
- **Blättern:** Zuerst werden 50 Zeilen angezeigt, „Weitere anzeigen“ hängt 50 an. Darüber steht „50 von 312“. Das hält das DOM klein.
- `lib/members.ts`:
  - Typen: `Member`, `MemberInput`.
  - Funktionen: `listAllMembers(signal)`, `getMember(id)`, `createMember(input)`, `updateMember(id, changes)` (PATCH nur mit geänderten Feldern), `leaveMember(id, leftOn)`.
  - Technik: `fetch` mit `credentials:'same-origin'`, 15 s Zeitlimit. Fehler kommen als `ApiError(status, code, fields)`.
  - Antworten werden auf Form geprüft wie in `fetchStatus`.
- `lib/use-api-error.ts` (Hook) bestimmt bei jedem Fehler einer Mitglieder-Anfrage, was passiert:
  - 401 ruft `refresh()` auf, der Wächter leitet dann auf `/anmelden` um.
  - 403 ergibt den Zustand `forbidden`.
  - 404 ergibt `notFound`.
  - Netzwerkfehler, 5xx, `invalid_body`, 413 und 415 ergeben `error` (mit „Erneut versuchen“).
- **Seiten und Routen** (in `app.tsx` innerhalb von `AppShell`):
  - `pages/members.tsx`: `/mitglieder`, Filter als Suchparameter `?status=active|left|all`, Standard `active`.
  - `pages/member-new.tsx`: `/mitglieder/neu`.
  - `pages/member-edit.tsx`: `/mitglieder/:id`.
  - Gemeinsames Formular `components/member-form.tsx`: Vorname, Nachname, Eintritt (`<input type="date">`), dazu ein Abschnitt „Austritt“.
- **Navigation:** Das Ziel „Mitglieder“ (Icon `Users`) kommt in `destinations.ts`. In `navigation.tsx` wird `end` nur für `/` gesetzt, damit „Mitglieder“ auch auf Unterseiten aktiv bleibt.
- **Datumsanzeige:** `Intl.DateTimeFormat(<UI-Sprache>, {dateStyle:'medium', timeZone:'UTC'})` auf `Date.UTC(y,m,d)`. So verschiebt die Zeitzone das Datum nicht.
- i18n-Schlüssel `members.*` und `nav.members` kommen in `de.json` und `en.json`. Für jeden Feld-Fehlercode der API gibt es einen eigenen Text: `required`, `too_long`, `invalid_chars`, `invalid_date`, `before_joined`, `after_left`.
- Tests (vitest, `fetch`-Stub): `pages/members.test.tsx`, `pages/member-edit.test.tsx`, `lib/members.test.ts`.

## Nicht im Umfang
- Suche, Filter über den Status hinaus, Spaltenauswahl, Import/Export, Druck/PDF.
- Austritt zurücknehmen und sofortiges Löschen (Art. 17). Beides gibt es in der API nicht.
- Rechte vorab abfragen, also Schaltflächen ohne `write` ausblenden. Dafür fehlt ein Endpunkt, deshalb wird 403 erst bei der Aktion behandelt.
- Offline-Cache und PWA-Zwischenspeicher für Mitgliederdaten.
- Hinweis „ungespeicherte Änderungen“ beim Verlassen der Seite.
- CLI.

## Akzeptanzkriterien
1. `./scripts/check` ist grün. Die bestehenden Tests (gleiche Schlüssel in de/en, keine festen Farben, Fokusring) decken die neuen Dateien mit ab.
2. Bei 3 Seiten mit je 500, 500 und 12 Mitgliedern macht `listAllMembers` genau 3 Aufrufe mit `offset=0`, `500` und `1000`. Bei 20 vollen Seiten bricht es ab und meldet `truncated:true`.
3. Die Liste zeigt „Özdemir“ (de) zwischen „Oberhuber“ und „Pohl“, nicht hinter „Zander“. Bei gleichem Nachnamen entscheidet der Vorname.
4. Der Filter Aktiv/Ausgetreten/Alle wechselt ohne neue Anfrage. Die Anzahl stimmt, und der Filter steht in der URL (`?status=left`).
5. Bei 120 aktiven Mitgliedern sind zuerst 50 Zeilen zu sehen. „Weitere anzeigen“ zeigt 100, danach 120. Dann verschwindet die Schaltfläche, und der Fokus geht auf die erste neu angezeigte Zeile.
6. Zustände der Liste, jeweils als eigener Test:
   - Laden: `role="status"`.
   - Leer ohne Mitglieder: Text und Schaltfläche „Erstes Mitglied anlegen“.
   - Leer im Filter: eigener Text.
   - Fehler: `role="alert"` und „Erneut versuchen“ lädt neu.
   - 403: Hinweis „Keine Berechtigung, Mitglieder zu sehen“.
   - 401: `refresh()` wird aufgerufen und `/anmelden` erscheint.
7. Anlegen:
   - Leere Felder werden im Browser als `required` markiert, ohne Anfrage.
   - Ein 400 mit `{"fields":{"family_name":"invalid_chars"}}` zeigt den Text zum Code am Feld, mit `aria-invalid` und `aria-describedby`. Der Fokus geht auf das erste fehlerhafte Feld.
   - Bei Erfolg geht es zu `/mitglieder` mit der Statusmeldung „Mitglied angelegt“.
8. Bearbeiten: PATCH enthält nur die geänderten Felder. „Speichern“ ist ohne Änderung deaktiviert. Bei 404 erscheint „Mitglied nicht gefunden“ mit einem Link zur Liste. Bei 403 beim Speichern erscheint „Keine Berechtigung zum Ändern“, die Eingaben bleiben erhalten.
9. Austritt:
   - Ein Datum eingeben und bestätigen führt zu `POST …/leave`.
   - Danach zeigt die Seite den Status und „Gespeichert bis einschließlich {erase_after}, danach automatisch und endgültig gelöscht“.
   - Bei Austritt in der Zukunft steht in Liste und Seite „Austritt zum {Datum}“, der Status bleibt aktiv.
   - `before_joined` wird am Feld angezeigt.
   - Ein vorhandener Austritt lässt sich ändern.
10. Datenschutz: Ein Test durchsucht nach allen Abläufen `localStorage`, `sessionStorage` und die aufgerufenen URLs bzw. `location`. Dort stehen keine Namen oder Daten, nur IDs und `status`. `console.*` wird in den Mitglieder-Dateien nicht aufgerufen (Test per `vi.spyOn`).
11. Bei 360 px Breite gibt es keinen waagerechten Scrollbalken. Zeilen und Schaltflächen sind mindestens 48 px hoch. Das prüft ein Test per Klassen bzw. `test/media.ts`, die Prüfung im Browser macht der Mensch.

## Sicherheit & Datenschutz
- **Rechte** prüft nur der Server (`core.members.read`/`write`). Die Oberfläche zeigt 403 nur verständlich an und gibt nicht preis, ob eine `id` existiert.
- **Personendaten** liegen nur im React-Zustand der Seite. Sie landen nicht in `localStorage`, `sessionStorage`, IndexedDB oder Service-Worker-Cache. Beim Verlassen der Seite werden sie verworfen.
- **URLs und Router-State** enthalten nur die `id` (UUID, pseudonym) und den `status`. Meldungen über Seiten hinweg („Mitglied angelegt“) sind ohne Namen.
- Fehlertexte kommen aus i18n und wiederholen nie die Eingabe. Es gibt kein `console.log` mit Antworten.
- Namensfelder haben `autocomplete="off"`. Sonst würde der Browser die Daten des Admins vorschlagen oder fremde Namen in sein Autofill-Profil übernehmen.
- Die API sendet `Cache-Control: no-store`. Die Oberfläche cacht nichts zusätzlich.
- Ist die Liste vollständig geladen, liegen höchstens 10 000 Datensätze mit 3 Feldern im Speicher. Das ist vertretbar, weil die Person das Leserecht ohnehin hat.
- **Löschfrist:** Vor dem Bestätigen des Austritts steht ein Hinweis auf die automatische, endgültige Löschung nach der Aufbewahrungsfrist. Danach zeigt die Seite `erase_after`.
- **Modulgrenzen:** Das betrifft nur die Kern-Oberfläche, Module sind nicht beteiligt.

## Bedienung
- **Kein Assistent:** Anlegen ist ein einschrittiges Formular mit drei Feldern und kein Prozess. Ein Assistent mit „Später“/„Jetzt nicht“ würde nur Klicks hinzufügen. Die Assistent-Regel greift später beim Import (KI-Assistent) und beim Einrichtungsassistenten #10. Der leere Zustand ist der Einstieg: kurzer Erklärtext und „Erstes Mitglied anlegen“.
- **Liste** als M3-Liste mit zwei Zeilen:
  - Überschrift: „Nachname, Vorname“.
  - Darunter: „Mitglied seit {Datum}“, „Austritt zum {Datum}“ oder „Ausgetreten am {Datum}“.
  - Die ganze Zeile ist ein Link.
  - Ab `expanded` (840 px) steht das Datum rechts.
- **Filter** als M3-Segmented-Button (`role="radiogroup"`), auf 360 px einzeilig.
- „Mitglied anlegen“ ist ein gefüllter Button im Seitenkopf.
- **Formular:**
  - M3-Outlined-Felder (`TextField`), sichtbare Labels.
  - Austritt als eigener Abschnitt unter dem Formular mit eigener Schaltfläche („Austritt erfassen“ bzw. „Austrittsdatum ändern“).
  - „Abbrechen“ führt zurück zur Liste.
- Beim Seitenwechsel geht der Fokus auf die `h1`. Meldungen kommen per `aria-live`. Alles ist per Tastatur bedienbar (WCAG 2.2 AA). Es gibt nur Material-3-Tokens und alle Texte über i18n (de + en).

## Vorbild
- **hitobito:** Personenliste mit Reitern für die Filter, Zeile führt zur Detailseite, Bearbeiten auf eigener Seite.
- **OpenJVerein:** Austritt als eigenes Datum am Mitglied, ausgetretene Mitglieder als eigener Filter.
- **Material 3:** Lists (two-line), Segmented buttons, Outlined text fields.

## Später
- Optional additiv `total` in der API, sobald serverseitige Suche oder Filter kommen. Sprachgerechte Sortierung im Server (Collation) für sehr große Vereine.
- Suche nach Namen (clientseitig über die geladene Liste, später serverseitig), weitere Filter, Import/Export (KI-Assistent), Druckliste.
- Eigene Rechte in `/api/v1/auth/status`, um Schaltflächen ohne `write` auszublenden.
- Austritt zurücknehmen, Löschen auf Antrag, Auskunft (Art. 15/20) aus der Detailseite.
- „Speichern und weiteres anlegen“, Warnung bei ungespeicherten Änderungen.
