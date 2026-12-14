# Code-Review Runde 2
Prüfungen: kein volles ./scripts/check (Absprache). Gezielt grün: vitest (person-change, person-wizard lib und Seiten, 4 Dateien, 96 Tests), `pnpm typecheck`, `go test ./docs/hilfe/` (je 51 Zeilen, unter 60), i18ncheck ohne Fehler für de/en.

## Befunde
1. [niedrig] web/app/src/pages/person-change.tsx:~497 – Bei der Wiederholung wird `rebaseDraft(draft, cur)` mit dem Entwurf aus dem Render-Closure aufgerufen und `base` danach auf den frischen Stand gesetzt. Das ist korrekt (eigene Differenz bleibt, Fremdänderungen werden nicht zurückgedreht), aber nur durch Tests mit zwei Fällen belegt → optional ein Test „zweite Wiederholung nach Teilerfolg“ ergänzen.
2. [niedrig] web/app/src/pages/person-change.tsx (save) – `lost`/`ownLoss` stammt noch aus dem Render vor dem Neuladen. Wirkt nur auf die Navigation nach dem Speichern; der Pfad „mehr als bestätigt“ setzt `ownConfirmed` zurück, daher unkritisch → kein Handlungsbedarf.

## Geprüft
- `retryPlan`: harte Grenze, liefert null bei Aufgaben außerhalb des bestätigten Plans; `save()` setzt dann Shown/Done/Bestätigung/Selbst-Häkchen zurück und kehrt nicht still zurück (Fehlertext plus Hinweis). Korrekt.
- `rebaseDraft`: Rollen und Gruppen behandeln die Fälle (fremd entzogen, fremd vergeben, selbst gewählt, selbst abgewählt) richtig; `changed` vergleicht die Basis mit heute. `readChangeDraft` verwirft alte Entwürfe ohne `base`.
- `planChange(own)`: Reihenfolge fremd Entziehen→Vergeben, eigen Vergeben→Entziehen; Tests vorhanden.
- `ownLoss`: Vergleich über `roleKey` (mit Abteilung), Rückgabe `RoleChoice[]`, Aufrufer nutzt `roleName`. Gruppenrollen ohne Abteilung bleiben über `{role:id}`; vertretbar.
- `runTasks`: `keyOf` Pflicht, kein Cast mehr; beide Aufrufer (`person-wizard.tsx` mit `taskKey`, `person-change.tsx` mit `changeTaskKey`) angepasst, keine Regression, 2a-Tests grün.
- i18n: `check.unchanged` entfernt und nirgends mehr verwendet; `unchangedHint` vorhanden; de/en gleich.
- UX/UI-Vorschläge: Knopf „Änderungen speichern“ mit sichtbarem Grund, Link zur Personenseite bei gesperrtem Zugang, Listenbeschriftungen mit `aria-labelledby`, Selbst-Entzug als Gruppe, Hinweis bei fehlenden Leserechten, Abteilungslink sichert den Entwurf – umgesetzt.
- Hilfe: 51 Zeilen je Sprache, Test grün.
- Nicht ausgeführt: E2E (`person-aendern.spec.ts`), laut build.md textunabhängig über i18n-Schlüssel.

Urteil: OK
