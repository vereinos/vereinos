# Sammeljob Imkerei: Planung, Sammel-Durchsicht, Lageplan, i18n-Test

## Ziel
Nach 2b-iii-c (Erfassen aus der Planung), 2b-iii-d (Sammel-Durchsicht aus fälligen Völkern), dem Lageplan und tests-wackelig-a29d sind kleine Folgen offen. Zwei Formulare machen dasselbe, das Online-Erfassen einer Planung ist schwächer geschützt als das Offline-Erfassen, und die Lageplan-Zellen haben keine Obergrenze. Dazu kommt `i18n.test.tsx`, der unter Last rot wird. Danach ist der Code einheitlicher, die Tests sind stabil, und „Neue Durchsicht“ startet wie das Erfassen einer Planung mit den übernommenen Werten.

## Umfang
1. **i18n-Test stabil** (Muster aus `docs/tests-unter-last.md`, Abschnitt admin-modules-manage). `web/imkerei/src/test/helpers.tsx` exportiert `unmountAll()`, und auch `afterEach` nutzt es. In `web/imkerei/src/i18n.test.tsx` baut `visit()` nach jedem Pfad alle Apps ab, ebenso jede weitere Folge von `renderApp`-Aufrufen in den `screens`-Tests. „render in X“ wird geteilt: Pfadliste je Pfad als `it.each` über Pfad × Sprache, die Fehlerzustände (leer, 500, 403, 0, ohne Netz, 401) als eigene Tests. Jeder Test prüft weiter `missing` auf leer, kein `testTimeout` wird geändert. Ebenso, nur mit Abbauen zwischen den Renders: in `web/app` der Test „has no "Add module" …“ (`admin-modules-manage.test.tsx`) und die Tests „renders in X“ in `src/i18n.test.tsx` (dort braucht `test/render.tsx` einen gleichwertigen Helfer). Messung vorher und nachher mit `LOAD=4 scripts/flaky-repeat …` kommt in `docs/tests-unter-last.md`, die erledigten Punkte unter „Offen“ fallen weg.
2. **`DayForm` und `plan-next.tsx` zusammenführen.** `DayForm` samt `daySchema` zieht aus `components/planning.tsx` nach `components/day-form.tsx` (exportiert). Neue Props: `closeLabel` (Standard `action.cancel`), `submitIcon?` und `layout: 'dialog' | 'card'`. Bei `dialog` bleiben die Knöpfe wie heute (rechts, Abbrechen zuerst), bei `card` wie heute in `PlanNext` (links, Planen zuerst). `Card` in `plan-next.tsx` nutzt `DayForm` mit `withNotes={false}`, `closeLabel={t('planNext.notNow')}` und `CalendarPlus`. Eigenes Schema und eigenes `useForm` entfallen, der Kopfkommentar ebenfalls. Verhalten, Texte und Fokus auf der Überschrift bleiben gleich.
3. **Online-Erfassen mit `ifOpen`.** In `InspectionEditPage` (`pages/inspection-form.tsx`) ruft der Modus `record` im Zweig ohne `planned` `updateInspectionCommand(ins.id, input, ins.updatedAt, { ifOpen: true })` auf. Der Modus `edit` bleibt unverändert. Eine 409 zeigt die vorhandene Meldung (Zeile mit `saving={statusOf(save.error) !== 409}`). Kein Go-Code wird geändert, der Server kann `ifOpen` schon.
4. **Obergrenze für das Lageplan-Raster.** `lib/layout.ts` bekommt `MAX_CELLS = 400`. Ist `rows × cols` größer, zeigen beide Achsen nur noch die belegten Werte. Ist es dann immer noch größer, enthält `cells` nur die belegten Plätze, leere Zellen entfallen. `gridRow`/`gridColumn` bleiben die Indizes der Achsen, das CSS-Raster stellt sie richtig dar. `hive-layout.tsx` bleibt unverändert, ausgenommen die nötige Typ- oder Kommentaranpassung.
5. **Vorbelegung bei „Neue Durchsicht“.** `InspectionCreatePage` lädt die Historie des Volks wie der Modus `record`: mit Netz `useInspections`, ohne Netz oder ohne Antwort `useLocalInspections`. Daraus wird `lastCompleted(…, '')` an `InspectionForm` übergeben, als `record={{ carried, from }}`. So erscheinen derselbe Hinweis „Vorbelegt aus …“, „Übernommene Werte leeren“ und die Feldhinweise. Gibt es keine passende Durchsicht oder kommt das Formular aus der Warteschlange (`state.from`), bleibt es wie heute. Annahme: Neue Texte sind nicht nötig. Werden doch welche gebraucht, kommen sie in de + en.
6. **Knopf „Sammel-Durchsicht“ bei stummem Server.** `Groups` in `planning.tsx` bekommt `batch?: { apiaryId; fromDevice?: boolean }`, und `OfflineDue` setzt `fromDevice: true`. `useOfflineBatchReady(apiaryId, enabled, fromDevice)` prüft den Schnappschuss (`round:` + `hives:`), wenn `!network || fromDevice`. Damit erscheint der Knopf nicht, wenn das Browser-Netz da ist, der Server aber nicht antwortet und kein Schnappschuss vorliegt.
7. Kleine Befunde („niedrig“) behebt der builder in derselben Runde (Regel 2026-11-03).

Richtwert: ≤ ~600 geänderte Zeilen inklusive Tests, keine Migration, keine neue Abhängigkeit.

## Nicht im Umfang
Go-Backend, Sammel-Durchsicht-Formular (`pages/batch/*`), Zeitzonen, alles unter „Bleibt im Backlog“.

## Akzeptanzkriterien
1. `LOAD=4 scripts/flaky-repeat imkerei src/i18n.test.tsx 20` ist 20/20 grün. Kein Test der Datei hält mehr als eine App gleichzeitig gerendert (Prüfung im Review: nach jedem `renderApp` in einer Schleife folgt `unmountAll()`). Dieselben Pfade, Sprachen und Fehlerzustände wie vorher sind abgedeckt.
2. `LOAD=4 scripts/flaky-repeat app src/pages/admin-modules-manage.test.tsx 20` und `… app src/i18n.test.tsx 20` sind 20/20 grün, die Messung steht in `docs/tests-unter-last.md`.
3. `grep -n "useForm\|z.object" web/imkerei/src/components/plan-next.tsx` findet nichts. `planning.test.tsx`, `plan-offline.test.tsx` und `record-prefill.test.tsx` sind ohne inhaltliche Änderung grün. Ein Test prüft in der Karte: „Planen“ steht vor „Jetzt nicht“, und ein Tag in der Vergangenheit zeigt `validation.notPast`.
4. Test mit FakeServer: Eine Planung wird über `/inspections/:id/record` erfasst, und der PATCH-Body enthält `ifOpen: true` und `ifUpdatedAt`. Über `/edit` enthält er kein `ifOpen`. Hat der Server die Planung inzwischen anders abgeschlossen (409), bleibt das Formular stehen und zeigt die Konfliktmeldung, es gibt keine Navigation.
5. `lib/layout.test.ts`, tabellengetrieben: (a) 2×3 dicht, unverändert. (b) Zeilen 0..19 dicht und 25 verstreute Spalten: ≤ 400 Zellen, nur belegte Werte je Achse. (c) 30 Völker auf verschiedenen Zeilen und Spalten (30×30 > 400): `cells.length === 30`, alle Völker enthalten, `gridRow`/`gridColumn` eindeutig je Platz. (d) Dubletten bleiben in einer Zelle.
6. Test: Volk mit abgeschlossener Durchsicht vor 10 Tagen (Stärke 7, Honigwaben 3). „Neue Durchsicht“ zeigt „Vorbelegt aus …“ und die Werte, „Übernommene Werte leeren“ leert sie. Ist die Durchsicht älter als 90 Tage oder gibt es keine, gibt es weder Hinweis noch Werte. Mit `state.from` gilt die Vorbelegung aus der Warteschlange und nicht die Historie. Dasselbe ohne Netz aus den Gerätedaten. Ablauf in de und en ohne fehlende Schlüssel.
7. Test (overview oder planning): Browser online, `GET /api/apiaries` mit Status 0, kein Schnappschuss `round:`: Die fälligen Völker aus dem Gerät erscheinen, aber kein Knopf „Sammel-Durchsicht starten“. Mit Schnappschuss ist der Knopf da.
8. `./scripts/check` ist grün (führt der builder aus).

## Sicherheit & Datenschutz
Keine neuen Daten, Endpunkte oder Rechte. Die Vorbelegung nutzt nur Daten, die heute schon auf der Seite bzw. im Gerät liegen (Variante A vom 2026-11-03), und nur die Felder aus `CARRIED`. `ifOpen` verschärft nur eine Vorbedingung. Die Obergrenze schützt vor überlangem DOM bei manipulierten Positionen (0–1000 vom Server erlaubt). Der Knopf ohne Schnappschuss entfällt jetzt dort, wo die Sammel-Seite sonst ins Leere liefe. Tests nur mit Testdaten.

## Bedienung
Keine neuen Assistenten. Die Karte „Nächste Durchsicht planen“ behält „Jetzt nicht“, die Formulare behalten „Abbrechen“. Alle Texte laufen über i18n (de + en), keine festen Farben.

## Schon erledigt
- `TestConcurrentDeliverSameKey`: Die Behebung im Code (Wiederholung in `moveIn`, `core/internal/inbox/files.go`, Test `TestCommitRenameRefused`) ist gemergt, siehe `docs/tests-unter-last.md`. Offen ist nur die Gegenprobe unter Windows (siehe unten).

## Bleibt im Backlog
- `TestConcurrentDeliverSameKey` auf Windows nachprüfen: braucht den Windows-Rechner des Maintainers.
- Vorbelegung auch in der Sammel-Durchsicht: eigenes Formular mit Entwurf und Offline-Weg, zu groß für hier.
- Ein gemeinsamer Knopf für „Überfällig“ und „Heute“: Bedienentscheidung, 4afb hat bewusst einen Knopf je Gruppe gewählt.
- Bei mehreren offenen Planungen eines Volks alle erledigen: braucht eine Änderung der Batch-Semantik im Backend.
- Kurz nach Mitternacht kein „erledigen“: soll laut Backlog mit der Zeitzone des Vereins im Backend gelöst werden, eigener Job.
- Lageplan: Ziehen und Ablegen bzw. Pfeiltasten, Tauschen in einem Schritt (Sammel-`PATCH`), Minikarte, benannte Reihen: jeweils eigene Features mit Bedien- oder API-Entscheidung.
- Lageplan ohne Netz für Leserechte: bräuchte `hives:` auf dem Gerät auch ohne Schreibrecht, also eine Datenschutzabwägung durch den Maintainer.

## Vorbild
Die Vorbelegung folgt Stockkarte bzw. der Papier-Stockkarte (nur langsam veränderliche Werte, `lib/prefill.ts`), die Obergrenze dem `MAX_SPAN`-Gedanken aus Stockkartes `hives-layout`.
