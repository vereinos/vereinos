## Runde 1
Status: FERTIG
Commits: 1201e12 imkerei: keep waiting entries of another account until decided
Geändert:
- `web/imkerei/src/lib/offline.ts` – `bindAccount` gibt `{state:'bound'|'foreign',count|'failed'}` zurück; bei fremdem Konto mit Einträgen bleiben `meta` und Datenbank unverändert, ohne Einträge wird wie bisher geleert; neu `discardForeign(me)` unter `withSyncLock` (zählt neu, `clearAll`, `putMeta`, `refreshQueue`; hat ein anderer Tab das neue Konto inzwischen gebunden, bleibt alles).
- `web/imkerei/src/api/hooks.ts` – `useMe`: bei `foreign` `accountUnbound()` und `Me.foreignEntries`; neu `useDiscardForeign()` (`discardForeign` → `accountBound` → alle Abfragen ungültig, `keys.me` eingeschlossen).
- `web/imkerei/src/types/index.ts` – Feld `foreignEntries` (nur Client).
- `web/imkerei/src/lib/api.ts` – `api.logout()` (`POST /logout`, ohne Anmelde-Umleitung).
- `web/imkerei/src/components/foreign-entries.tsx` (neu) – Entscheidungsseite: Titel+Text in `role="alert"`, Hinweissatz, primärer Knopf mit Autofokus, zweiter Knopf `destructive` mit `ConfirmDialog` (Fokus „Abbrechen“, `offlineOk`); scheitert `/logout`, bleibt die Seite mit Fehlerhinweis statt zum Kern zu gehen (sonst käme man mit der Sitzung der neuen Person zurück).
- `web/imkerei/src/app.tsx`, `components/layout.tsx` – bei `foreignEntries > 0` statt der Routen die Seite; `Layout bare` lässt Menü (`vos-nav`) und Chip weg, die Leiste bleibt.
- `web/imkerei/src/pages/queue.tsx` – Zusatz (s. u.): bei `wrongAccount` nur Anzahl + Hinweis, keine Liste, kein Dialogtext mit Namen.
- `web/imkerei/src/locales/de.json`, `en.json` – `foreignEntries.*` (Pluralformen bei Text und Rückfrage), `queue.wrongAccountCount_*`.
- `web/imkerei/src/foreign-entries.test.tsx` (neu) – AK 1–8 und Zusatz.
- `web/imkerei/src/offline.test.tsx` – vier Tests auf das neue Verhalten umgestellt (Leeren nur noch ohne Einträge; Sperr-Test erwartet jetzt `foreign` und unveränderte Einträge; die „Leeren scheitert“-Tests legen den Eintrag erst nach dem gescheiterten Binden an, damit `clearAll` überhaupt läuft).
- `web/imkerei/src/test/fake-server.ts` – `POST /logout` (HTML-Antwort, `loggedOut`).
- `modules/imkerei/README.md` – Absätze „Konto“, „Fristen“, „Zwei Tabs“, „Restrisiko“ und Datenarten-Zeile „Browser“ auf den neuen Stand (kein stilles Leeren, Gate mit Anzahl, Verbleib beim Abmelden, kein `beforeunload`, Abmelde-Rückfrage erst mit Leisten-Ereignis, `/queue` bei 412 nur Anzahl).
- `modules/imkerei/internal/api/vos.go` – `offline-queue`-Retention (de/en): Schnappschüsse beim Kontowechsel, wartende Befehle erst nach ausdrücklichem Verwerfen.

Prüfungen:
- `./scripts/check` – grün (gofmt, vet, Go-Tests, Manifeste, Typecheck, vitest 604 Tests inkl. i18n und no-fixed-colors).
- `./scripts/browsercheck --flow imkerei/offline` – Exit 0, alle 4 Projekte grün, 0 Befunde, Selbsttest erkannt (axe, console, csp, overflow); Hinweise: axe ungeprüft 1, Ziele < 48 px (mobil) 2. Ordner `WT/.cache/browsercheck/offline1`.
- `./scripts/browsercheck --flow imkerei/sammel-offline` – Exit 0, alle 4 Projekte grün, 0 Befunde; Hinweise: axe ungeprüft 2, Ziele < 48 px (mobil) 9. Ordner `WT/.cache/browsercheck/sammel1`.
- Umgebung: wie in sdk-modul-menue-65b6 ein `docker`-Shim mit `DOCKER_BUILDKIT=0` nur im Scratchpad vorn im `PATH` (buildx fehlt). Keine Änderung an System oder Repository; `vos-test-core`/`vos-test-imkerei` nicht angefasst, kein Prune, kein Push.

Akzeptanzkriterien:
1. `bindAccount with another account › with entries reports them and changes nothing` – `foreign`/2, `commands`, `snapshots`, `meta` gleich.
2. `… with snapshots only empties the store and binds, as before`.
3. `discardForeign › empties entries and snapshots and binds the new account`; dass der Abgleich startet, zeigt der App-Test zu AK 7 (danach geht ein neuer Eintrag mit `X-Imkerei-Account` des neuen Kontos raus).
4. `the page … › shows only their number and the two choices` – Anzahl, genau zwei Knöpfe (+ Sprunglink), keine Namen/Notiz, kein `/queue`-Link, kein `vos-nav`, Fokus auf „Mit dem vorigen Konto anmelden“, einziger Abruf `GET /api/me`.
5. Im selben Test: nach `syncNow({force:true})` keine schreibende Anfrage.
6. `"Mit dem vorigen Konto anmelden" ends the session …` – `POST /logout`, `goTo(coreUrl)`, nichts gelöscht; dazu Fehlerfall ohne Navigation.
7. `discarding asks first; …` – Rückfrage mit Fokus „Abbrechen“, Abbrechen lässt alles, Bestätigen zeigt „Neuer Stand“ der neuen Person.
8. `a tab of the previous account › gets 412 …` – Tab A gebunden, `bindAccount(B)` = `foreign`, `meta` bleibt A, Abgleich A bekommt 412, `wrongAccount`, beide Einträge `waiting`.
9. i18n-Test, `no-fixed-colors`, `./scripts/check` grün.
10. Nicht erweitert: Der Testkern (`core/cmd/vos-testcore`) kennt genau eine Testperson (`anna`, fest im Code, „asks nothing“). Ein zweites Konto hieße den Testkern ändern, was die Spec ausschließt (keine Änderung am Kern). Die vitest-Tests decken Gate, Fokus, Logout, Verwerfen und 412 mit dem Fake-Server ab, der genau das `X-Imkerei-Account`-Verhalten des Moduls nachbildet; das reicht.

Zusatz (Vorgabe des Orchestrators, Datenschutz): `/queue` zeigt im Zustand `wrongAccount` keine Volk-, Stand- oder Sammelnamen und keine Notizen mehr, nur „Diese Einträge gehören zu einem anderen Konto. …“ und „n Einträge warten auf diesem Gerät.“; „Jetzt senden“/„Verwerfen“ entfallen, ein vorher gewählter Verwerfen-Dialog wird nicht mit Namen gefüllt. Getestet im AK-8-Test. Damit ist der zweite Punkt unter „Später“ der Spec erledigt.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- `bindAccount` liefert jetzt ein Objekt statt `boolean`; alle Aufrufer geprüft (nur `useMe`, Tests ignorieren den Wert).
- `discardForeign` setzt `roundsAt` nicht, damit die Runden des neuen Kontos sofort geladen werden.
- Der primäre Knopf geht nur nach erfolgreichem `/logout` zum Kern; offline zeigt die Seite stattdessen „Das Abmelden im Modul hat nicht geklappt …“. Das Verwerfen geht auch offline (`offlineOk`), da es nur lokal löscht.
- `foreignEntries` bleibt bei Netzausfall über `orOffline` (vorher geladene Daten) erhalten; ein Neustart offline zeigt wie bisher die Schnappschüsse aus dem Speicher (`offlineMe` aus `meta`, das noch der vorigen Person gehört) – unverändert und im README als Restrisiko genannt.

## Runde 2
Status: FERTIG
Commits: 775e6f0 imkerei: write snapshots only for the account the tab bound
Geändert:
- `web/imkerei/src/lib/sync.ts` – `boundAccount()` exportiert, damit andere Teile das gebundene Konto des Tabs lesen können.
- `web/imkerei/src/lib/offline.ts` – `ownStore()`: Schnappschüsse nur, wenn der Tab ein Konto gebunden hat und `meta.account` genau dieses ist. Die Prüfung steht am Anfang von `saveApiaries`, `saveRound`, `saveHives`, `saveBatches` und `saveBatch`. `refreshRounds` bricht bei abweichendem Konto ab, bevor es `roundsAt` schreibt.
- `web/imkerei/src/lib/api.ts` – `ACCOUNT_HEADER` liegt jetzt hier (`save.ts` importiert ihn, kein Import-Kreis). Die Abrufe, aus denen Schnappschüsse werden (`apiaries`, `round`, `activeHives`, `batches`, `batch`), nehmen ein optionales `account` und schicken dann `X-Imkerei-Account`.
- `web/imkerei/src/api/hooks.ts` – `readAs()`/`keepAs()`: Diese Abrufe laufen mit dem gebundenen Konto. Gespeichert wird nur, wenn der Tab danach noch dasselbe Konto gebunden hat. `refreshRounds` lädt direkt über `api.round(id, account)`.
- `web/imkerei/src/test/helpers.tsx` – `bindTab(me)`: `bindAccount` plus `accountBound`, wie es `useMe` macht, und wartet den angestoßenen Lauf ab.
- `web/imkerei/src/offline.test.tsx`, `batch-offline.test.tsx`, `foreign-entries.test.tsx` – Tests, die Schnappschüsse direkt anlegen, binden jetzt mit `bindTab`. Sonst schrieben sie nichts mehr, und die Prüfungen der Datensparsamkeit liefen ins Leere.
- `web/imkerei/src/foreign-entries.test.tsx` – drei neue Tests (siehe Review-Punkt 1).
- `web/imkerei/src/test/fake-server.ts` – importiert `ACCOUNT_HEADER` aus `lib/api`.
- `modules/imkerei/README.md` – „Restrisiko“ ergänzt (Punkt 2). In „Konto“ steht jetzt, dass Schnappschüsse nur für das gebundene Konto geschrieben werden und die Abrufe dafür den Header tragen. Unter „Zwei Tabs“ ist der Satz zu Formularen ohne Header angepasst.

Prüfungen:
- `./scripts/check` – grün (vitest 607 Tests).
- `./scripts/browsercheck --flow imkerei/offline --out .cache/browsercheck/offline2` – Exit 0, alle 4 Projekte grün, 0 Befunde. Hinweise: axe ungeprüft 1, Ziele < 48 px (mobil) 2, wie in Runde 1.
- `./scripts/browsercheck --flow imkerei/sammel-offline --out .cache/browsercheck/sammel2` – Exit 0, alle 4 Projekte grün, 0 Befunde. Hinweise: axe ungeprüft 2, Ziele < 48 px (mobil) 9, wie in Runde 1.
- Umgebung wie in Runde 1: `docker`-Shim mit `DOCKER_BUILDKIT=0` nur im Scratchpad. Testcontainer nicht angefasst, kein Prune, kein Push.

Review-Punkte:
- Security 1 [mittel] – behoben, und zwar über den Vorschlag hinaus. Die Prüfung „gebunden und gleich `meta.account`“ allein reicht für den beschriebenen Fall nicht. Tab A ist an A gebunden, `meta` ist A, beide Bedingungen sind erfüllt. Kommen die Abrufe mit Bs Cookie zurück, bevor `/api/me` den Wechsel meldet, würden Bs Daten trotzdem gespeichert. Darum schicken die Abrufe für Schnappschüsse zusätzlich `X-Imkerei-Account`. Der Server prüft den Header schon heute für jede Route unter `/api`, auch für GET (`apiWith`), und antwortet bei einer fremden Sitzung `412`. Das Backend bleibt unverändert. Tests:
  - `a tab bound to no account writes none; …` – Tab B ungebunden nach `foreign`, alle fünf `save*` mit Bs Daten, die Schnappschüsse bleiben unverändert.
  - `a tab bound to another account than the store writes none either` – Tab an B gebunden, `meta` gehört A, nichts wird geschrieben.
  - `a tab still bound to the previous account reads with it: …` – Tab A offen, Sitzung wird Bs, Fokus-Refetch vor der Antwort von `/api/me`: `GET /api/apiaries` trägt A, bekommt `412`, kein „Neuer Stand“, Schnappschüsse unverändert. Danach zeigt der Tab die Entscheidungsseite, `boundAccount()` ist `null`.
  - Gegenprobe gemacht: Ohne Header schlägt der dritte Test fehl, ohne `ownStore` die ersten beiden.
- Security 2 [niedrig] – behoben. Das Restrisiko nennt jetzt auch, dass offline oder nach Neuladen ohne Netz `/queue` und der Chip die Einträge der vorigen Person mit Namen zeigen.
- UX 1 [niedrig] – nicht geändert. Die Fehlermeldung steht schon direkt über den Knöpfen, nicht darunter, und ist `role="alert"`, wird also vorgelesen. Ein zusätzliches Verschieben des Fokus würde den Fokus vom Knopf nehmen, den man zum erneuten Versuch braucht.
- UX 2 und 3 [niedrig] – nur Hinweise, ohne Änderung.

Hinweise für Reviewer:
- Folge für die Oberfläche: Ein offener Tab der vorigen Person bekommt nach dem Kontowechsel für Stand-Liste, Runde und Sammel-Durchsichten `412` und zeigt kurz den allgemeinen Fehler, bis sein `/api/me` die Entscheidungsseite bringt. Vorher zeigte er die Daten der neuen Person. Die Formulare und andere Abrufe tragen den Header weiterhin nicht.
- Ein ungebundener Tab (offline gestartet, `bindAccount` gescheitert, `foreign`) schreibt gar keine Schnappschüsse mehr. Online bindet `useMe`, bevor Routen erscheinen, deshalb ändert sich im Normalfall nichts.
