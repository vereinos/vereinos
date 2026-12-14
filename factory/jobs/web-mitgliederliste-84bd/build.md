# Build: web-mitgliederliste-84bd

## Runde 1
Status: FERTIG
Commits:
- (Merge `main` per Fast-Forward auf a018bf3, enthält #5 Anmeldung und die verdrahtete Mitglieder-API)
- 6d0e101 web: member list, add and edit members, record leaving

Geändert:
- `web/app/src/lib/members.ts` (neu): Typen `Member`/`MemberInput`, `listAllMembers` (status=all, limit 500, offset += 500, höchstens 20 Seiten, `truncated`), `getMember`, `createMember`, `updateMember` (PATCH nur mit übergebenen Feldern), `leaveMember`. Dazu `changedFields`, `sortMembers` (Intl.Collator, sensitivity base, numeric, dann Vorname und id), `filterMembers`, `formatDate` (UTC, dateStyle medium), `today`. fetch mit `credentials:'same-origin'`, 15 s Zeitlimit, Formprüfung jeder Antwort, Fehler als `ApiError` aus `lib/auth.ts`.
- `web/app/src/lib/use-api-error.ts` (neu): `apiProblem()` (401 → unauthenticated, 403 → forbidden, 404 → notFound, 400 `invalid` mit Feldern → invalid, alles andere → error) und `useApiError()`, das bei 401 `refresh()` aufruft.
- `web/app/src/components/member-form.tsx` (neu): `MemberForm` (Vorname, Nachname, Eintrittsdatum; Pflichtfeldprüfung ohne Anfrage; Feldfehler mit Text je Code; Fokus aufs erste fehlerhafte Feld) und `LeaveSection` (Austrittsdatum, Hinweis auf die Löschung vor dem Bestätigen, „Austritt erfassen“ bzw. „Austrittsdatum ändern“). Außerdem `useSubmitError` für die einheitliche Fehlerabbildung beim Speichern.
- `web/app/src/components/page-heading.tsx` (neu): h1 bekommt beim Seitenwechsel den Fokus und setzt den Tab-Titel (ohne Personendaten).
- `web/app/src/pages/members.tsx`, `member-new.tsx`, `member-edit.tsx` (neu): Liste, Anlegen, Bearbeiten mit Austritt, alle Zustände aus der Spec.
- `web/app/src/app.tsx`: drei Routen innerhalb von `AppShell` (rein additiv).
- `web/app/src/components/destinations.ts`: Ziel „Mitglieder“ mit Icon `Users`.
- `web/app/src/components/navigation.tsx`: `end={to === '/'}` statt `end` (eine Zeile).
- `web/app/src/components/app-shell.tsx`: `useEffect` → `useLayoutEffect` für den Standardtitel. Sonst überschreibt die Shell beim ersten Laden den Seitentitel, weil Eltern-Effekte nach Kind-Effekten laufen.
- `web/app/src/app.test.tsx`: Der Test „unbekannte Route“ nutzte `/mitglieder/42`, das jetzt eine echte Route ist; jetzt `/gibt-es-nicht`.
- `web/app/src/locales/de.json`, `en.json`: `nav.members` und `members.*` mit eigenen Texten für `required`, `too_long`, `invalid_chars`, `invalid_date`, `before_joined`, `after_left` und einem Rückfalltext für unbekannte Codes.
- Tests: `lib/members.test.ts`, `pages/members.test.tsx`, `pages/member-edit.test.tsx` und der Helfer `test/members.tsx`. Der Helfer enthält eine kleine Mitglieder-API im Speicher hinter dem fetch-Stub und zeichnet alle Router-Locations auf.

Prüfungen: `./scripts/check` grün, mit Node (Web: 154 + 16 Tests, Typecheck) und ohne Node im PATH (Web übersprungen).

Prüfung im Browser: Kern mit `golang:1-alpine`, `CGO_ENABLED=0` gebaut, UI mit `pnpm -C web build` eingebettet. Gestartet auf `http://localhost:<freier Port>` mit passender `VOS_PUBLIC_URL` und `VOS_DATA_DIR` im Scratchpad. Durchlauf mit Playwright/Chromium 1243 und virtuellem CTAP2-Authenticator über CDP: Einrichtung per Passkey und Navigation über „Mitglieder“.
- Leerer Zustand mit „Erstes Mitglied anlegen“. Leeres Formular: 0 Anfragen, Felder markiert, Fokus im Vornamen.
- 8 Mitglieder angelegt. Reihenfolge: Adler, Ärztin Anton, Ärztin Berta, Bald, Oberhuber, Özdemir, Pohl, Zander. „Mitglied angelegt.“ erscheint, nach Reload nicht mehr.
- Bearbeiten: Der PATCH-Body war `{"given_name":"Zoë"}`. „Speichern“ ist ohne Änderung `aria-disabled` und behält nach dem Speichern den Fokus.
- `before_joined` steht am Feld, der Fokus liegt dort. Austritt 30.06.2025 → „Ausgetreten“, „Gespeichert bis einschließlich 31.12.2028, …“ (Aufbewahrung 3 Jahre). Austritt in der Zukunft → „Aktiv“ und „Austritt zum …“. Das Datum lässt sich ändern.
- Filter Aktiv/Ausgetreten/Alle: 7/1/8, URL `?status=left|all`, keine zusätzliche Anfrage. Pfeiltasten wechseln den Filter, Tab springt auf die erste Zeile, Enter öffnet sie. Fokusringe 3 px solid.
- 121 Mitglieder über die API angelegt: 50 → 100 → 120 Zeilen, „50 von 120“, der Fokus liegt auf Zeile 51 bzw. 101, danach ist die Schaltfläche weg.
- Liste, Bearbeiten und Anlegen bei 360 px und 1280 px, jeweils hell und dunkel: kein waagerechter Überlauf, kein Bedienelement unter 48 px.
- Englisch: Titel „Members – VereinOS“, „Left on Dec 31, 2024“.
- localStorage und sessionStorage leer, keine Namen in API-URLs, CacheStorage leer, Konsole ohne Fehler aus dem Code. Nur Netzwerkmeldungen des Browsers für das gewollte 400/404.

Prozesse danach beendet und Testdaten (Datenverzeichnis, Binary, Screenshots) gelöscht. Im Browserlauf ist mir die Filterbreite aufgefallen: „Ausgetreten“ wurde bei gleich breiten Segmenten abgeschnitten, auch auf dem Desktop. Behoben, die Segmente richten sich jetzt nach der Textbreite (`flex-auto`).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Abweichung „deaktiviert“:** „Speichern“ ohne Änderung und „Austrittsdatum ändern“ ohne neues Datum sind `aria-disabled` und blass (opacity-38), nicht `disabled`. So behält der Button nach dem Speichern den Tastaturfokus (WCAG 2.4.3). Das folgt dem Muster der Anmeldeseiten. Ein Klick bewirkt nichts.
- **401** setzt keinen eigenen Seitenzustand: Die Seite bleibt im Ladezustand, `refresh()` lässt den Wächter auf `/anmelden` umleiten (getestet).
- **Datenschutz:**
  - Der Tab-Titel ist bewusst nie der Name („Mitglied bearbeiten – VereinOS“), weil Titel in der Browser-Historie landen.
  - Router-State enthält nur `{status}` (Rückweg zum Filter) bzw. `{notice:'created'}`. Die Meldung wird nach dem Anzeigen aus dem History-Eintrag entfernt.
  - Namensfelder haben `autocomplete="off"` und zusätzlich `spellcheck=false`, weil erweiterte Rechtschreibprüfungen Text an Cloud-Dienste schicken.
- **Austritt ohne Datum:** Das Feld ist anfangs leer. Ein versehentlicher Klick auf „Austritt erfassen“ ergibt deshalb nur „Bitte fülle dieses Feld aus.“ statt eines nicht rücknehmbaren Austritts.
- **Live-Regionen** nutzen `empty:sr-only` statt `empty:hidden`. Damit bleiben sie im Accessibility-Baum und werden verlässlich angesagt.
- Der Hinweis zur Prüfung bei 360 px aus Akzeptanzkriterium 11 läuft als Klassentest (`min-h-12`/`min-h-18`, keine festen Breiten, `wrap-anywhere` für lange Namen). Der echte Browserlauf oben bestätigt ihn.
- Die Änderung an `app-shell.tsx` (Layout-Effekt) ist eine Zeile. Parallel arbeitet kern-totp-30e5 an `app.tsx`/Einstellungsmenü. Meine Änderungen an `app.tsx`, `navigation.tsx` und `destinations.ts` sind rein additiv bzw. eine Zeile.

## Runde 2
Status: FERTIG
Commits: 7a2ed3e web: clearer member texts, neutral 403, reload on bfcache restore

Geändert:
- `web/app/src/locales/de.json`, `en.json`: `members.fieldErrors.invalid_chars` ohne Fachjargon und mit Handlungsanweisung. Neuer Schlüssel `members.notice.leftUntil` für die Meldung nach dem Austritt.
- `web/app/src/pages/member-edit.tsx`: Die Austrittsmeldung nutzt `leftUntil` statt `left` + `detail.erase` (kein doppeltes „gespeichert“). Der 403-Hinweis nutzt `bg-surface-container-high text-on-surface` statt `bg-error-container`.
- `web/app/src/pages/members.tsx`: 403-Hinweis wie oben neutral.
- `web/app/src/components/app-shell.tsx`: `pageshow`-Listener, der bei `event.persisted` neu lädt (bfcache). Steht in `useEffect` und wird beim Aushängen entfernt.
- `web/app/src/lib/reload.ts` (neu): `reloadPage()` als eigenes Modul, damit der Test es ersetzen kann. In jsdom lässt sich `location.reload` nicht überschreiben.
- `web/app/src/lib/members.ts`: `call()` bricht sofort mit `ApiError(0,'aborted')` ab, wenn das Signal schon abgebrochen ist.
- `web/app/src/components/member-form.tsx`: Kommentar, warum Live-Regionen `empty:sr-only` nutzen.
- Tests:
  - `components/app-shell.test.tsx` (neu): `persisted:false` lädt nicht neu, `persisted:true` genau einmal, nach dem Aushängen nicht mehr.
  - `lib/members.test.ts`: Bei bereits abgebrochenem Signal geht keine Anfrage raus. Bei Abbruch zwischen zwei Seiten bleibt es bei einer Anfrage.
  - `pages/member-edit.test.tsx`: neuer Text für `invalid_chars`, Austrittsmeldung ohne „gespeichert. Gespeichert“, neuer Test für 403 beim Laden (kein Formular, keine Fehlerfarbe).
  - `pages/members.test.tsx`: 403 ohne Fehlerfarbe.

Prüfungen: `./scripts/check` grün mit Node (Web: 159 + 16 Tests, Typecheck) und ohne Node im PATH (Web übersprungen). Danach `node_modules` und `.cache` entfernt. Einen Build gab es nicht. `git status --short --ignored` ist leer.

Review-Punkte:
- UX 1 [mittel] `invalid_chars`: behoben. de: „Der Name braucht mindestens einen Buchstaben. Hast du ihn aus anderem Text kopiert? Dann leere das Feld und tippe den Namen neu ein, damit keine unsichtbaren Zeichen mitkommen.“ en sinngemäß gleich.
  - Den vorgeschlagenen Text „Bitte nur Buchstaben, Leerzeichen, Bindestrich oder Apostroph verwenden“ habe ich bewusst nicht übernommen. Er wäre falsch: Der Kern (`core/internal/members/members.go:377/394`) erlaubt auch Ziffern, Punkt und andere sichtbare Zeichen. Er lehnt nur ab, wenn kein Buchstabe vorkommt oder wenn Steuer-, Format- oder Zeilentrennzeichen enthalten sind. Der neue Text nennt genau diese beiden Ursachen in Alltagssprache und sagt, was zu tun ist.
- UX 2 [niedrig] doppeltes „gespeichert“: behoben. Die Meldung lautet jetzt „Austritt gespeichert. Die Daten werden bis einschließlich {Datum} aufbewahrt und danach automatisch und endgültig gelöscht.“ Die Zusammenfassungskarte zeigt unverändert „Gespeichert bis einschließlich …“, dort steht der Satz allein.
- UX 3 [niedrig] 403 in Fehlerfarbe: behoben. Liste und Bearbeiten nutzen `bg-surface-container-high` und `text-on-surface`. `role="alert"` bleibt, damit der Zustand angesagt wird, wenn er den Ladehinweis ersetzt.
- Security 1 [niedrig] bfcache: behoben, zentral in `AppShell`. Damit greift die Abhilfe nur, wo Personendaten gerendert werden. `AuthProvider` habe ich nicht genommen, weil Anmelde- und Einrichtungsseiten keine solchen Daten haben. Ein `pageshow`-Listener verhindert den bfcache nicht, anders als `unload`. `Cache-Control: no-store` für `index.html` ist eine Go-Änderung und bleibt wie vorgegeben außerhalb dieses Jobs.
- Code 1 [niedrig] `signal?.aborted` am Anfang von `call()`: behoben, mit Test.
- Code 2 [niedrig] `empty:sr-only` gegenüber `empty:hidden`: begründet beibehalten. Ein Element mit `display:none` liegt nicht im Accessibility-Baum. Erscheint der Text zusammen mit dem Element, sagen manche Screenreader-Browser-Kombinationen ihn nicht an. Die Begründung steht jetzt auch als Kommentar in `member-form.tsx`. Bestehende Stellen mit `empty:hidden` (`sign-in.tsx`, `setup.tsx`, `settings-menu.tsx`) habe ich nicht angefasst, denn `settings-menu.tsx` ändert der parallele Job kern-totp-30e5. Vereinheitlichen sollte ein eigener kleiner Job.

Hinweise für Reviewer:
- Gemeinsame Dateien: Nur `app-shell.tsx` ist betroffen, mit einem zusätzlichen `useEffect` und einem Import. `app.tsx`, `settings-menu.tsx` und `navigation.tsx` sind in dieser Runde unverändert.
- Der bfcache-Test löst ein echtes `PageTransitionEvent` in jsdom aus. `reloadPage` ist per `vi.mock` ersetzt.
- In dieser Runde gab es keinen Browserlauf. Die Änderungen betreffen Texte, eine Farbklasse und einen Event-Listener, alle sind per Test abgedeckt.
