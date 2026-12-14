# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Kein Go-Code, keine neuen Endpunkte, Rechte, i18n-Schlüssel oder Abhängigkeiten (Diff `main...HEAD`, 19 Dateien, nur `web/`, `docs/`, Modul-README). Lieferkette unverändert.
- Vorbelegung „Neue Durchsicht“ (`pages/inspection-form.tsx`, `useCarried`): Daten kommen aus `useInspections(hiveId)` (Server, dort autorisiert) bzw. `useLocalInspections` (vorhandene Gerätedaten). Übernommen werden über `carriedObservations` nur die `CARRIED`-Felder (Rahmen, Stärke, Futter/Pollen, Waben); keine Aktionen, keine Notizen. Es kommen keine neuen Daten in den Browser und es wird nichts zusätzlich gespeichert (nur ein `useRef` im Speicher). `excludeId=''` ist unkritisch. Bei `state.from` ist die Abfrage abgeschaltet (`hiveId` undefined), es gilt die Vorbelegung aus der Warteschlange.
- Prüfreihenfolge in `InspectionCreatePage`: `ForbiddenPage` kommt vor dem neuen `Loading`. Bei 403/404 des Listenabrufs geht es über `isError` auf die Gerätedaten zurück, es bleibt also nicht dauerhaft beim Laden hängen und es wird nichts offengelegt.
- `ifOpen` (`lib/save.ts:92`, Aufruf in `InspectionEditPage`): wird nur im Modus `record` ohne `planned` gesendet und verschärft die Vorbedingung auf dem Server zusätzlich zu `ifUpdatedAt`. `edit` ist unverändert. Bei 409 bleibt das Formular stehen, es wird nichts überschrieben. Auch in der Warteschlange geht nichts verloren, eine 409 erscheint dort als abgewiesener Eintrag.
- `fromDevice`-Pfad (`useOfflineBatchReady`, `Groups`/`Due`/`ApiaryDue`, `OfflineOverview`): Der Knopf wird nur angezeigt. Es werden nur vorhandene IndexedDB-Schnappschüsse (`round:`/`hives:`) gelesen, mit Netz ändert sich am Verhalten nichts. Der Knopf erscheint seltener als vorher, Rechte (`canEdit`) bleiben wie gehabt.
- Lageplan-Obergrenze (`lib/layout.ts`): Ab 400 Zellen werden beide Achsen kompakt, danach entstehen nur die belegten Plätze, direkt aus der Map gebaut und nicht in einer Schleife über die Achsen. Damit wächst das DOM höchstens mit der Zahl der Völker, auch wenn Positionen bis 1000 manipuliert sind. `rowAt`/`colAt` finden jeden belegten Wert, weil die Achsen aus genau diesen Werten gebaut sind. Kein Injection-Pfad, React escapt die Ausgabe.
- `DayForm` (`components/day-form.tsx`): Zod-Validierung (Datum per Regex, nicht in der Vergangenheit, Notizen ≤ `MAX_NOTES`) unverändert übernommen. Die endgültige Prüfung bleibt auf dem Server.
- Tests (`create-prefill.test.tsx`, `day-form.test.tsx`, Ergänzungen): nur Testdaten, keine Geheimnisse. Testhelfer `unmountAll` ohne Sicherheitsbezug.
- Keine personenbezogenen Daten in Logs, keine KI-Aufrufe, `/vos/export` und `/vos/erase` nicht berührt.
Urteil: OK
