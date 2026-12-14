# Gastkonten 5b: Imkerei für Gäste am Handy

## Ziel
Helfer ohne eigene Stände (Gäste wie Tom, aber auch Mitglieder, die nur mithelfen) landen heute in der Imkerei auf der nackten Liste „Stände“ und müssen sich zum Volk durchklicken. Danach öffnen sie auf dem Handy eine Startseite „Heute“ mit den freigegebenen Ständen, der Halterin und dem, was dort heute zu tun ist, und erfassen auch ohne Netz, ohne dass Einträge zwischen Konten auf demselben Gerät sichtbar werden. Vereine bekommen dazu einen Rollenvorschlag „Imkerei-Helfer“ für Mitglieder.

## Umfang
- **Startseite für Helfer** `web/imkerei/src/pages/helper-home.tsx`: In `app.tsx` zeigt `/` bei `helpOnly(rights)` diese Seite statt `<Navigate to="/apiaries">`. In `lib/nav.ts` sieht man den Eintrag `/` (Text `nav.today` „Heute“) mit `RIGHT_READ` **oder** `RIGHT_HELP`. Für Konten mit dem Recht zum Lesen bleibt die Übersicht (`overview.tsx`) unverändert.
- Je freigegebenem Stand eine Karte (eine Spalte, Handy zuerst, Schaltflächen mindestens 48 px): Name des Stands, „von *Anna Imkerin*“ (`ownerName`, nur online; offline weggelassen, wie heute nie auf dem Gerät gespeichert), Rolle als Abzeichen („Bearbeiten“/„Ansehen“, `RoleBadge`), fällige und überfällige Durchsichten von heute (gleiche Quelle wie die Übersicht: `useDueInspections` online, `useDeviceDue` offline, `dueOfModule`/`dueOnDevice`, `ApiaryDue`).
  - Rolle **EDITOR**: „Runde am Stand“ (`/apiaries/:id/round`, Schnellkontrolle), „Sammeldurchsicht“ (`/apiaries/:id/batch/new`), je fälligem Volk „Durchsicht starten“. Eine Fütterung erfasst man wie bisher am Volk über „Aktion erfassen“. Die Karte verlinkt den Stand.
  - Rolle **VIEWER**: nur „Ansehen“ und der Satz „Hier kannst du nur ansehen.“ Es gibt keine Schaltflächen zum Erfassen.
  - Sortierung: zuerst Stände mit fälligen Durchsichten, dann nach Name.
  - Leer: „Noch nichts freigegeben. Sobald dir jemand einen Stand freigibt, steht er hier.“ Bei mehr als 20 Ständen erscheint ein Link „Alle Stände“.
- **Offline auf der Startseite:** Ohne Netz kommen die Stände aus dem Gerät (`useStoredApiaries`, `SnapshotHint`). Warten Einträge (`QueueStatus` bzw. `getQueueState().own`), zeigt die Seite: „*N* Einträge sind noch nicht gesendet. Geh vor dem Abmelden online, sonst sendet sie erst deine nächste Anmeldung auf diesem Handy (höchstens 14 Tage).“ mit Link zu `/queue`.
- **Offline-Prüfung mit Gast-Rechten:** Mit `rights=['imkerei.helfen']` und den Konten `sub-tom` und `sub-gina` laufen Vitest-Fälle für `refreshRounds`, Warteschlange, Snapshots und Kontowechsel. Wo das Verhalten bei Futtersorten der Halterin abweicht (`/api/users/feed-types` ohne `apiaryId` gibt für Helfer `403`), wird der Fehler behoben: Der Loader fragt je Stand mit `apiaryId`. Weitere Änderungen an Warteschlange oder Fristen gibt es nicht.
- **Rollenvorschlag** in `modules/imkerei/module.json`: `{ "role": "imkerei-helfer", "name": { "de": "Imkerei-Helfer", "en": "Beekeeping helper" }, "rights": ["imkerei.helfen"] }`. Begründung: Ein Mitglied, das nur bei anderen mithilft, sieht die Imkerei sonst gar nicht, weil Gast-Rechte nur für Gäste berechnet werden. `imkerei.helfen` hat keine Voraussetzung (`right_requires`), der Vorschlag ist also vollständig.
- **Browserprüfung mit echter Gast-Sitzung:** `core/cmd/vos-testcore` bekommt neben `LanguageCookie` ein Cookie `vos_testcore_person` mit dem Wert `tom` oder `gina`, das ein Ablauf je Browser-Kontext setzt. Fehlt es, meldet sich wie heute Anna an. Für Tom und Gina gibt `token` `sub`/`name` der Person aus, dazu `vos_guest: true` und `vos_rights` gleich `provides.guest_rights` des Manifests. Die Leiste meldet `account.guest: true`. Der neue Ablauf `web/e2e/flows/imkerei/gast-handy.spec.ts`: Anna legt einen Stand mit Volk an und gibt ihn Tom als EDITOR frei. Tom öffnet in einem eigenen Kontext mit 360 px die Startseite, startet die Runde und erfasst eine Schnellkontrolle offline. Er sieht den Hinweis auf wartende Einträge, geht online, der Eintrag geht raus. Danach öffnet Gina in einem neuen Kontext die Seite und sieht den Leertext.
  - Begründung für die Änderung unter `core/`: `vos-testcore` ist reines Prüfwerkzeug, liegt nicht im Release (`TestNoDevelopmentFlags`/Paketprüfung) und ändert keinen Kern-Code unter `core/internal`.
- **Version:** Imkerei `2026.11.10` → `2026.11.11`. Hat `imkerei-honig-3c-ii` die `.11` schon gemergt, nimmt dieser Job die nächste freie Nummer. In `packaging/module-images.json` steht heute kein Pin für die Imkerei, das bleibt so.
- **Texte und Doku:** Neue Texte gibt es auf Deutsch und Englisch in `web/imkerei/src/locales` (übrige Sprachen nach `scripts/i18ncheck`). Abschnitt „Helfer und Gäste“ in `modules/imkerei/README.md`: Startseite, Rollenvorschlag, Abmelden mit wartenden Einträgen. Der Ablauf kommt in `docs/browserpruefung.md`.

## Nicht im Umfang
- Kern-Code unter `core/internal`, Leiste und `/gast/abmelden`: Das Abmelden kann das Modul nicht abfangen, deshalb steht der Hinweis nur auf der Startseite.
- Honig-, Lager-, Ernte- und Futtersorten-Seiten (parallel läuft `imkerei-honig-3c-ii`). Die Übersicht für Halter bleibt unverändert.
- Neue Server-Endpunkte und Änderungen an der Allowlist (`helperRoutes`/`helperPrefixes`).
- Sammel-Fütterung am Stand.

## Akzeptanzkriterien
1. Vitest: Mit nur `imkerei.helfen` zeigt `/` die Seite „Heute“ und nicht `/apiaries`. Das Menü enthält genau „Heute“ und „Stände“. Mit `imkerei.staende.lesen` erscheint wie bisher die Übersicht.
2. Vitest: Eine EDITOR-Karte zeigt den Namen des Stands, „von Anna Imkerin“, „Runde am Stand“, „Sammeldurchsicht“ und je fälligem Volk „Durchsicht starten“ mit den richtigen Links. Eine VIEWER-Karte zeigt nur „Ansehen“ und den Hinweis, ohne Schaltflächen zum Erfassen.
3. Vitest: Stände mit fälligen Durchsichten stehen vor den übrigen. Ohne Freigaben erscheint der Leertext. Bei 21 Ständen gibt es den Link „Alle Stände“.
4. Vitest: Offline zeigt die Startseite die Stände aus dem Gerät ohne Namen der Halterin und mit `SnapshotHint`. Fällige Durchsichten kommen aus `useDeviceDue`.
5. Vitest: Bei 2 wartenden eigenen Einträgen erscheint der Hinweis mit „2“ und Link zu `/queue`. Ohne wartende Einträge erscheint er nicht.
6. Vitest: `refreshRounds` legt für Tom (nur `imkerei.helfen`) Runde, Völker, Pläne und Futtersorten der Halterin für EDITOR-Stände an, für VIEWER-Stände nicht. Kein Aufruf geht ohne `apiaryId` an `/api/users/feed-types`.
7. Vitest: Tom erfasst offline eine Schnellkontrolle, danach bindet die Seite Gina (`/api/me` mit anderem `sub`). Gina sieht weder Toms Eintrag noch seine Stand-Snapshots, und nichts wird mit Ginas Sitzung gesendet. Meldet sich Tom innerhalb von 14 Tagen wieder an, geht der Eintrag raus. Nach 14 Tagen ist er verworfen.
8. `vos module validate modules/*/module.json` ist grün. Der Vorschlag `imkerei-helfer` enthält nur `imkerei.helfen`. `module.json` hat Version `2026.11.11` (oder die nächste freie), `packaging/module-images.json` hat keinen Eintrag `imkerei`.
9. Go-Test `vos-testcore`: Ohne Cookie enthält das ID-Token `sub` von Anna und kein `vos_guest`. Mit `tom` enthält es Toms `sub`, `vos_guest: true` und `vos_rights` = `["imkerei.helfen"]`, die Leiste meldet `account.guest`. Ein unbekannter Cookie-Wert führt zu Anna und nicht zu einem Fehler.
10. `./scripts/browsercheck --flow imkerei/gast-handy` gibt Exit 0: Der Ablauf aus dem Umfang läuft bei 360 px und auf dem Desktop, hell und dunkel, ohne CSP-Verstöße, ohne Konsolenfehler und ohne axe-Befunde.
11. `./scripts/check` ist grün. Bestehende Abläufe unter `imkerei/*` sind grün.

## Sicherheit & Datenschutz
- Die Rechte prüft weiter nur der Server (`helperRoute`, `SharesOnly`, Rolle am Stand). Die Startseite liest ausschließlich Endpunkte, die schon auf der Allowlist stehen.
- Der Name der Halterin wird nur angezeigt und nie auf dem Gerät gespeichert. Gäste sehen keine Namen anderer Gastgeber (unverändert `NameFor`).
- Warteschlange und Snapshots bleiben an das Konto gebunden. Die Fristen bleiben: Einträge 14 Tage, Snapshots 7 Tage. Neue Datenarten und neue Löschfristen gibt es nicht, `/vos/records` bleibt unverändert.
- Der Rollenvorschlag weist niemandem etwas zu. Die Administration bestätigt ihn im Zustimmungsdialog. `guest_rights` bleiben unverändert, deshalb ist keine erneute Gast-Zustimmung nötig.
- Die Gast-Personen des Test-Kerns sind erfunden, das Cookie gibt es nur im Prüfwerkzeug.

## Bedienung
- Handy zuerst: eine Spalte, wichtigste Aktion je Karte oben, alles per Daumen erreichbar. Farben nur aus Material-3-Tokens, alle Texte über i18n.
- Die Startseite ist kein Assistent, deshalb gibt es kein „Später“/„Jetzt nicht“. Den Hinweis auf wartende Einträge kann man nicht wegklicken, er verschwindet, sobald alles gesendet ist.

## Vorbild
Stockkarte bzw. Hive-Pal: Dashboard mit fälligen Durchsichten, wie in der Übersicht. Home-Assistant-Companion-App: Startansicht nur mit dem, was der Person freigegeben ist.

## Später
- Sammel-Fütterung am Stand für Helfer.
- Ein Gast verlässt einen Stand von der Startseite aus (heute auf der Stand-Seite).
- Abmelden im Kern mit Warnung bei wartenden Einträgen (bräuchte einen Vertrag Modul → Leiste).
- Handprüfung auf der VM mit echtem Gast-Link und Handy (Backlog-Handprüfung von Job 4b/5).
