## Runde 1
Status: FERTIG (ERFOLGREICH)
Commits: e60155a imkerei: round mode, quick check and one save path with client IDs
Geändert:
- `modules/imkerei/internal/store/inspections.go` – `ErrReplay` (wrappt `ErrIDTaken`); `createInspectionTx` prüft nach `writableHive` die vorhandene ID: gleiches `hive_id` und `created_by_sub` = Aufrufer → gespeicherter Stand (id, hive, status, date) mit `ErrReplay`, sonst `ErrIDTaken`. `InspectBatchHive` reicht `ErrReplay` weiter → bleibt `409`.
- `modules/imkerei/internal/store/quickchecks.go` – optionale Client-ID, Wiederholung bei gleicher Person, gleichem Volk und Stand (nach Auflösung des Stands über das Volk) → `ErrReplay` mit gespeicherter Schnellkontrolle.
- `modules/imkerei/internal/api/inspections.go`, `quickchecks.go` – `ErrReplay` → `200`, Feld `id` bei Schnellkontrollen (UUID, kleingeschrieben, sonst `400`).
- `modules/imkerei/internal/api/apiaries.go` – Text zu `409` allgemein („This id is taken already“), weil er jetzt auch für Schnellkontrollen gilt.
- `internal/api/inspections_test.go`, `quickchecks_test.go` – `TestInspectionReplay`, `TestQuickCheckReplay` (tabellengetrieben: Wiederholung, Großschreibung, abweichender Body, andere Person, anderes Volk/Stand, Viewer 403, kein Zugriff 404; genau eine Zeile, Aktionen einmal, Rähmchen nur einmal 10→12; Batch-`inspect` mit vergebener ID 409), Validierung `id`.
- `web/imkerei/src/lib/save.ts` (+ `save.test.ts`) – `newId`, `SaveCommand`, drei Bauer, `submit` über das jetzt exportierte `request`, `Commands` (gleicher Befehl je Scope und Eingabe bis Erfolg/409).
- `src/api/hooks.ts` – `useSubmit` (macht `inspections`, `hives`, `actions`, `round`, `quick-checks` ungültig), `useRound`, `useQuickChecks`, `useDeleteQuickCheck`; Create/Update/Plan/Reschedule/Cancel-Hooks und die `api.*`-Funktionen dazu entfernt.
- `src/pages/inspection-form.tsx`, `src/components/planning.tsx` – über `useSubmit`/Befehle.
- `src/pages/round/` (round-state, round-controls, round-page) – Stand-Modus; `src/app.tsx` Route `/apiaries/:id/round`; `src/pages/apiary-detail.tsx` „Runde starten“.
- `src/components/quick-check.tsx` – Dialog, Knopf, Abschnitt „Schnellkontrollen“ am Volk (`hive-detail.tsx`).
- `src/components/states.tsx` – `SaveError` (Runde/Schnellkontrolle), `MutationError saving` (0/409-Texte für Formular/Planen).
- `src/types/index.ts`, `locales/de.json`/`en.json` – Typen und Texte.
- Tests: `round.test.tsx` (Runde, Einstieg, Schnellkontrolle, fehlende Schlüssel de/en), `save-only.test.ts` (Quelltext-Test AK 5), `flows.test.tsx` (neues Formular schickt `id`, Wiederholung nach `0` gleiche `id`), angepasste `planning`/`flows`/`boxes-actions` (die `id` kommt jetzt aus dem Browser), `test/fake-server.ts` (Client-IDs, Round, Quick-Checks).
- `web/e2e/flows/imkerei/am-stand.spec.ts` – AK 9.
- `modules/imkerei/README.md` – Stand 2c-i, Oberfläche (Runde, Speichern, Schnellkontrolle, Abschnitt am Volk), API-Tabelle, Durchsichten, Stand-Modus, Schnellkontrolle.

Prüfungen:
- `./scripts/check` – grün (Go-Tests, vet, gofmt, Typecheck, vitest 15+ Dateien, e2e-unit).
- `./scripts/browsercheck --flow am-stand` – grün (Exit 0, 4 Projekte).
- `./scripts/browsercheck` komplett – grün (Exit 0), report.md:

```
# Browserprüfung imkerei: grün (Exit 0)
| imkerei/am-stand    | desktop-dunkel/desktop-hell/mobile-dunkel/mobile-hell | grün | 0 |
| imkerei/grundablauf | desktop-dunkel/desktop-hell/mobile-dunkel/mobile-hell | grün | 0 |
| imkerei/planung     | desktop-dunkel/desktop-hell/mobile-dunkel/mobile-hell | grün | 0 |
Selbsttest: erkannt axe, console, csp, overflow.
Hinweise, kein Fehler: axe ungeprüft 9, Ziele < 48 px (mobil) 11
```
  Die Hinweise im neuen Ablauf sind die schon bekannten (Sprunglink „Zum Inhalt springen“ 32×24, Brotkrume „Stände“ 45×48) und `color-contrast (ungeprüft)` hinter dem offenen Modal (axe kann den Hintergrund nicht bestimmen).

Umgebung: `buildx` fehlt; wie in sdk-modul-menue-65b6 lag ein `docker`-Shim (setzt `DOCKER_BUILDKIT=0`, ruft `/usr/bin/docker`) nur im Scratchpad vorn im `PATH`. System und Repo unverändert, `vos-test-core`/`vos-test-imkerei` nicht angefasst, kein Prune.

Review-Punkte: – (Runde 1)

Abweichungen / Entscheidungen:
- Fehlertexte: Runde und Schnellkontrolle zeigen genau die Texte der Spec (`0`, `403`, `404`, `409`). Formular und Planen zeigen bei `0` und `409` die neuen Texte, bei `403`/`404` die bisherigen („Dafür fehlt dir die Berechtigung.“ …), damit bestehende Tests und Seiten gleich bleiben.
- „Wiederholen benutzt denselben Befehl“: `Commands` hält den Befehl je Scope (Formular, Volk der Runde, Dialog) und Eingabe; der Schlüssel enthält das Datum „jetzt“ nicht, sonst wäre jede Wiederholung ein neuer Befehl. Eine geänderte Eingabe ergibt einen neuen Befehl mit neuer `id` (Spec); Restrisiko: Kam der erste `POST` trotz `0` an, entsteht dann eine zweite Durchsicht – Thema für 2g.
- `SaveCommand.id` ist die Kennung des Befehls, `body.id` die des Datensatzes (für 2g bei mehreren `update` auf dieselbe Durchsicht eindeutig).
- Fortschritt im Kopf: „Volk 2 von 5 · 1 erledigt“ (Position und erledigt); am Ende „n von m Völkern in x Minuten“ zählt gespeicherte plus heute schon erledigte Völker.
- Bei `doneInspectionId` gibt es statt Speichern „Weiter“ (springt ohne Speichern zum nächsten offenen Volk).
- `409`-Text des Servers auf „This id is taken already“ verallgemeinert (Oberfläche zeigt nie Servertexte).

Hinweise für Reviewer:
- Rechteprüfung vor dem ID-Vergleich: `writableHive`/`requireRole` laufen in beiden Store-Funktionen vor der Abfrage der ID.
- Eine Wiederholung mit abweichendem Body antwortet `200` mit dem alten Stand und übernimmt nichts (so verlangt; README nennt es).
- `save-only.test.ts` sucht `'POST'|'PATCH'` gefolgt von `/api/inspections|quick-checks` (ohne Kommentare) und `method: 'POST'` nach dem Pfad.
