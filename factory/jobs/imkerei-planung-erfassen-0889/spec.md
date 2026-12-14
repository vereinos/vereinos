# Imkerei 2b-iii-c: geplante Durchsicht erfassen mit Vorbelegung, danach die nächste vorschlagen

## Ziel
„Durchsicht erfassen“ in der Planung öffnet heute nur das Bearbeiten-Formular der Planung: Status „Geplant/Überfällig“, Datum der Planung, leere Beobachtungen. Am Stand muss die Imkerin Status, Tag und die Werte, die sich seit der letzten Durchsicht kaum geändert haben, jedes Mal neu eintragen und danach die nächste Durchsicht von Hand planen. Mit diesem Job ist das Formular passend vorbelegt (abgeschlossen, heute, ausgewählte Werte der letzten Durchsicht, deutlich markiert). Nach dem Speichern schlägt die Seite den nächsten Termin nach der Häufigkeit vor, auch ohne Netz, wenn die Häufigkeit auf dem Gerät liegt.

## Umfang
Annahmen:
- **Neue Route `/inspections/:id/record`** (`app.tsx`) = `InspectionEditPage` im Modus `record`. Eine Route statt Router-State, damit Neuladen die Vorbelegung behält. Ist die Durchsicht nicht (mehr) `SCHEDULED`/`OVERDUE`, leitet die Route mit `replace` auf `/edit` um, ohne Vorbelegung. Speichern läuft über die bestehenden Wege: mit Netz `updateInspectionCommand` mit `ifUpdatedAt`, ohne Netz `plan.record` mit `ifOpen` (2g-ii-c-ii-b-ii). Sperren und `recordable` bleiben, wie sie sind.
- **Vorbelegung** (`defaults` in `pages/inspection-form.tsx`, über neue Prop `record?: { carried?: Partial<Observations>; from?: string }` an `InspectionForm`): Status `COMPLETED`, Tag heute, Uhrzeit jetzt (wie beim Neu-Erfassen). Die Notiz der Planung und ihre Aktionen bleiben. Hat die Planung schon eigene Beobachtungen, werden keine übernommen.
- **Übernommen** aus der letzten abgeschlossenen Durchsicht des Volks werden nur Größen, die sich zwischen zwei Durchsichten langsam ändern und die die Imkerin ohnehin nachzählt: `totalFrames`, `strength`, `honeyStores`, `pollenStores`, `honeyFrames`, `pollenFrames`.
- **Nicht übernommen**, mit Begründung:
  - Brut (`eggsFrames`, `uncappedBroodFrames`, `cappedBroodFrames`, `droneBroodFrames`, `cappedBrood`, `uncappedBrood`): Brut ändert sich innerhalb von Tagen, und fehlende Brut löst in `score` die Warnung „weisellos?“ aus. Ein übernommener Wert könnte diese Warnung verdecken.
  - `queenSeen`, `swarmCells`, `supersedureCells`, `queenCells`, `broodPattern`: das sind Beobachtungen des Tages. Ein übernommenes „Königin gesehen“ oder „keine Schwarmzellen“ wäre eine falsche Aussage.
  - `nectarFrames`, `emptyFrames`: ändern sich in der Tracht schnell bzw. ergeben sich aus den anderen Werten.
  - `additionalObservations` (Verhalten, Varroa, Schädlinge) und `reminderObservations`: Momentbefund bzw. Auslöser für Erinnerungen. Übernommen würden sie Warnungen und Bewertung verdoppeln.
  - Notizen (Freitext zu jener Durchsicht), Aktionen (Fütterung/Behandlung buchen Lager und Bestandsbuch, doppelt wäre falsch), Wetter (gilt nur für jenen Tag).
- **Welche Durchsicht zählt als letzte:** neueste `COMPLETED` des Volks vor jetzt, nicht die Planung selbst, höchstens 90 Tage alt (Werte aus dem Herbst helfen im Frühjahr nicht). Mit Netz aus `useInspections(hiveId)`, ohne Netz aus `useLocalInspections(hiveId)`, also `insp:` plus wartende erfasste Durchsichten. Hilfsfunktion `lastCompleted(list, excludeId, now)` und `carriedObservations(ins)` in neuer Datei `lib/prefill.ts`.
- **Hinweis über dem Formular:** „Vorbelegt aus der Durchsicht vom {Datum}: … Bitte prüfen.“ mit Knopf „Übernommene Werte leeren“; der Knopf setzt nur diese Felder auf leer. Speichern geht auch ohne weitere Änderung.
- **Einstieg:** `components/planning.tsx` nur in `Row`: der Link „Durchsicht erfassen“ zeigt auf `/record` statt `/edit`. Das ist die einzige Änderung an planning.tsx (Absprache mit imkerei-sammel-aus-faellig-4afb).
- **Nächste vorschlagen:** Nach erfolgreichem Speichern im Modus `record` (gesendet oder wartend) geht es zur Volk-Seite mit `HiveDetailState.planNext = { day }`, dabei ist `day` der erfasste Tag. Die Volk-Seite (`pages/hive-detail.tsx`, Netz- und Offline-Ansicht) zeigt einmalig die Karte `components/plan-next.tsx`: Datumsfeld vorbelegt mit `nextDay(day, frequencyDays, now)` (neu in `lib/schedule.ts`: Tag plus Häufigkeit, nie vor heute) und Knopf „Planen“, der `planCreateCommand` über `useSubmit` sendet (ohne Netz in die Warteschlange, Gruppe Volk, Status `SCHEDULED`, ganztägig wie `PlanDialog`). Außerdem „Jetzt nicht“. Eigene kleine Form statt `PlanDialog`, weil planning.tsx gesperrt ist.
- **Häufigkeit ohne Netz:** `saveHives` speichert zusätzlich `frequencyDays` (Zahl, kein Personenbezug) in `hives:`, `minimalHive` setzt daraus `settings.inspection.frequencyDays`. Fehlt der Wert (alter Schnappschuss), wird **nicht** auf 7 zurückgefallen: Das Feld startet bei heute mit dem Hinweis „Ohne Netz ist die Häufigkeit nicht bekannt – Tag selbst wählen“. Keine IndexedDB-Version, keine Migration, kein Backend-Code.
- **Keine Karte**, wenn für das Volk schon eine offene Planung nach dem erfassten Tag besteht (mit Netz aus `useInspections`, ohne Netz aus den lokalen Planungen) oder wenn das Volk archiviert ist bzw. das Recht fehlt.
- i18n de+en. Doku: README Imkerei (Planung, „Ohne Netz“, Feld in `hives:`), `/vos/records` (`vos.go`/`vos_test.go`) nur, falls dort die Felder von `hives:` aufgezählt sind. `docs/browserpruefung.md` (Tabelle `imkerei/planung` und `imkerei/planung-offline`).

## Nicht im Umfang
- Sammel-Durchsicht aus fälligen Völkern starten (paralleler Job), Runde mit `openInspectionId`, Änderungen an `PlanDialog`/`DayForm`.
- Vorbelegung beim normalen „Neue Durchsicht“ ohne Planung; Auswahl der übernommenen Felder durch die Nutzerin.
- Backend-Änderungen, Migration (Modul 0013 bleibt frei), Verschlüsselung (Entscheidung 2026-11-02).

## Akzeptanzkriterien
1. vitest `lib/prefill.ts`: `lastCompleted` nimmt die neueste `COMPLETED` vor jetzt, überspringt die Planung selbst, Geplante/Abgesagte und Durchsichten älter als 90 Tage. `carriedObservations` liefert genau die sechs Felder, `null`-Werte bleiben leer.
2. vitest `nextDay`: Tag plus Häufigkeit über die Sommerzeit hinweg; liegt das Ergebnis in der Vergangenheit, kommt heute.
3. vitest Formular (mit Netz, Fake-Server): `/inspections/:id/record` einer Planung mit Notiz zeigt „Abgeschlossen“, heute, die Notiz der Planung, `strength`/`totalFrames` der letzten Durchsicht und den Hinweis mit Datum. `queenSeen`, Brutwerte, Verhalten, Notiz und Aktionen der letzten Durchsicht sind leer. „Übernommene Werte leeren“ leert nur die sechs Felder. Speichern ohne Änderung sendet `PATCH` mit `status: COMPLETED`. Eine Planung mit eigenen Beobachtungen behält diese.
4. vitest: `/record` einer schon abgeschlossenen Durchsicht leitet auf `/edit` um, ohne Vorbelegung. Ohne vorherige Durchsicht (oder älter als 90 Tage) erscheinen weder Hinweis noch übernommene Werte.
5. vitest offline (`fake-indexeddb`): `/record` einer `recordable` Planung belegt aus `insp:` vor. Speichern legt genau einen `plan.record` mit `ifOpen` und `status: COMPLETED` an, ohne Request.
6. vitest Volk-Seite: nach Speichern erscheint die Karte mit Tag = erfasster Tag + `frequencyDays`. „Planen“ sendet `planCreateCommand` (offline genau ein wartender `plan.create`), „Jetzt nicht“ schließt sie. Neuladen zeigt sie nicht wieder. Liegt schon eine spätere offene Planung vor, gibt es keine Karte. Offline ohne `frequencyDays` in `hives:`: Feld = heute, Hinweistext, kein Rückfall auf 7.
7. vitest `saveHives`/`minimalHive`: `frequencyDays` wird gespeichert und gelesen, alte Schnappschüsse ohne das Feld funktionieren weiter.
8. vitest `planning.tsx`: „Durchsicht erfassen“ zeigt auf `/inspections/:id/record` (mit und ohne Netz).
9. Browserprüfung `imkerei/planung` erweitert: erst eine Durchsicht mit Volksstärke und „Königin gesehen: ja“ erfassen, dann planen. „Durchsicht erfassen“ zeigt Abgeschlossen, heute, die Volksstärke, „Königin gesehen“ leer. Speichern zeigt am Volk den Vorschlag heute+3 (Häufigkeit 3), „Planen“ legt ihn unter „Geplante Durchsichten“ an. `imkerei/planung-offline` Ablauf 3 erweitert: Vorbelegung ohne Netz, nach dem Speichern Karte mit Vorschlag, „Planen“ wartet, mit Netz ist die Planung auf dem Server. 360 px/Desktop, hell/dunkel, axe ohne Befund.
10. i18n-Tests, `no-fixed-colors`, `save-only.test.ts` grün, `./scripts/check` grün. Die Browserprüfungen `planung`, `planung-offline`, `volk-offline` und `bearbeiten-offline` sind grün.

## Sicherheit & Datenschutz
- Keine neue Datenart mit Personenbezug: Die Vorbelegung liest nur, was schon da ist (Server bzw. `insp:` nach Entscheidung 2026-11-03, Variante A). Neu im Browser ist nur die Zahl `frequencyDays` in `hives:`, mit denselben Fristen (7 Tage, nur unter `ownStore`, Löschen bei Kontowechsel).
- Rechte unverändert: Die Route `/record` prüft wie `/edit` `editHives`, der Server prüft vor `ifUpdatedAt`/`ifOpen`. Die Karte erscheint nur mit Schreibrecht und nicht bei archivierten Völkern.
- Fachliche Sicherheit: Keine übernommenen Tagesbefunde, Brutwerte oder Aktionen (siehe Umfang), damit keine falschen Beobachtungen, verdeckten Warnungen oder doppelten Bestandsbuchungen entstehen. Übernommene Werte sind sichtbar markiert und lassen sich leeren.
- Keine Werte, Notizen oder IDs in Logs oder Konsole. Modulgrenzen: `web/imkerei`, `web/e2e`, Doku; Backend nur Text in `vos.go`, falls nötig.

## Bedienung
Kein mehrstufiger Assistent. Die Karte „Nächste Durchsicht planen“ ist ein einzelner, abweisbarer Hinweis mit „Planen“ und „Jetzt nicht“; ein „Später“ entfällt, weil sie nicht wiederkehrt. Ohne Netz bleibt „Planen“ aktiv mit „Ohne Netz – wird später übertragen“. Ansagen über `role="status"`, Fokus nach dem Speichern auf der Kartenüberschrift. Ziele ≥ 48 px, Material-3-Tokens, alle Texte über i18n (de, en), Titel der Seite „Durchsicht erfassen“.

## Vorbild
Stockkarte/Hive-Pal: Häufigkeit am Volk als Grundlage des Vorschlags (`suggestDay`). Das Vorbelegen „wie letzte Durchsicht“ kennen auch Papier-Stockkarten (Spalten werden fortgeschrieben). Übernommen wird nur, was fortgeschrieben wird, nicht der Tagesbefund.

## Später
- `DayForm` aus planning.tsx mit `plan-next.tsx` zusammenführen, sobald imkerei-sammel-aus-faellig-4afb gemergt ist.
- Online-Erfassen ebenfalls mit `ifOpen` (heute schon durch `ifUpdatedAt` geschützt).
- Vorbelegung für „Neue Durchsicht“ ohne Planung und in der Sammel-Durchsicht.
