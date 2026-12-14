## Runde 1
Status: FERTIG
Commits: 4429b88 Imkerei: actions and harvest drafts without network
Geändert:
- `modules/imkerei/internal/store/migrations/0020_offline_create.sql` – `client_id`/`client_hash` an `actions` und `harvests`; CHECK auf die Spalte `client_hash`, eindeutig über partielle Unique-Indizes `(created_by_sub, client_id)` bzw. `(apiary_id, client_id)` (SQLite kann per `ALTER TABLE` keine UNIQUE-Tabellenbedingung anfügen; Wirkung gleich).
- `modules/imkerei/internal/store/migrations/0019_varroa.sql` – **Platzhalter `SELECT 1;`**, weil 0019 (W1 Varroa) noch fehlt. Gleicher Dateiname wie in der Spec von W1: beim Merge die echte Datei nehmen. `TestMigrations` erwartet 20.
- `store/clientid.go` – `ErrClientIDReused`, Fingerabdruck (SHA-256 über JSON der Eingabe) und `repeatOf` (Suche nach Kennung, nur nach der Rechteprüfung aufgerufen).
- `store/actions.go`, `store/harvests.go` – `Action.ClientID`/`HarvestInput.ClientID`; neue `CreateActionOnce`/`CreateHarvestOnce` liefern `created`. `CreateAction`/`CreateHarvest` bleiben als dünne Hülle (48 Testaufrufe unverändert). Reihenfolge: `writableHive`/`requireRole` (EDITOR) → Kennung → bei neuem Datensatz `resolveDetails`, Insert, `bookConsumption`, Status.
- `store/members.go` – beim Löschen (`/vos/erase`) und Ablauf eines Verfassers werden `client_id`/`client_hash` der Aktionen ohne Verfasser geleert.
- `api/actions.go`, `api/harvests.go`, `api/batches.go`, `api/apiaries.go`, `api/server.go` – Feld `clientId` (UUID, sonst 400), `201`/`200`, `409 client_id_reused`; `clientId` bei PUT einer Ernte ist 400.
- `api/vos.go` – `/vos/records` `offline-queue`: Zweck und Kategorien um eigenständige Aktionen, Ernte-Entwürfe und `treat:` ergänzt.
- `module.json` 2026.11.18, Pin `imkerei` in `packaging/module-images.json` entfernt, `mcptool_test.go` Version.
- Web: `lib/save.ts` (`actionCreateCommand`, `harvestCreateCommand`, clientId = Eintrags-ID), `lib/queue.ts` (Arten, `harvestGroup`, `reason` am Eintrag), `lib/sync.ts` (`reasonOf`: merkt nur bekannte Codes, nie den Servertext), `lib/offline.ts` (Schnappschuss `treat:` mit `{id,name,unit,withdrawalPeriodDays,builtIn}`, mit `feed:` geladen und gelöscht, in `saveApiaries` auch bei fehlendem Schreibrecht entfernt), `api/hooks.ts` (`useTreatmentProducts` mit Rückfall auf `treat:`, `useKeepHives`/`refreshRounds` halten `treat:`, `invalidateSaved` auch Ernten; tote `useCreateAction`/`useCreateHarvest` und `api.createAction`/`api.createHarvest` entfernt).
- `components/hive-actions.tsx` – neue Aktionen über `useSubmit` mit Offline-Ziel, wartende Liste mit „wartet“/„Konflikt“, „Bearbeiten“ aus der Warteschlange (Router-State `editAction`); `action-form.tsx` Prop `treatmentOnline` (Durchsicht bleibt online-only), lange Speichern-Beschriftung bricht um.
- `pages/hive-detail.tsx` – `HiveActions` auch in der Offline-Ansicht des Volks.
- `pages/harvest/harvest-wizard.tsx` – ohne Netz aus `hives:`, `harvest.create`, danach `/harvests?apiaryId=` mit „Ernte wartet auf Übertragung.“; „Bearbeiten“ (State `from`); `harvest-list.tsx` zeigt wartende Entwürfe; `apiary-harvests.tsx`/`apiary-detail.tsx` „Ernte starten“ auch ohne Netz.
- `pages/queue.tsx` – eigene Texte für unbekanntes Mittel/Futtersorte/Volk, Kennung mit anderem Inhalt, 400/422, 403, 404; „Bearbeiten“ + „Verwerfen“.
- i18n: nur neue Schlüssel in `de.json`/`en.json`.
- Tests: `store/clientid_test.go`, `api/clientid_test.go`, `web/imkerei/src/offline-create.test.tsx`, Anpassungen bestehender Tests, FakeServer mit `clientId`-Prüfung; Browser-Ablauf `web/e2e/flows/imkerei/aktionen-offline.spec.ts`, Doku `docs/browserpruefung.md`, `modules/imkerei/README.md`.

Prüfungen:
- Go (gofmt, vet, alle Tests, fuzz), Manifeste, i18n, shellcheck: grün im `./scripts/check`.
- Web einzeln grün: `pnpm typecheck`; `web/imkerei` 74 Dateien / 2058 Tests; `web/app` grün (mit `--maxWorkers=4`, die vorher scheiternde Datei auch einzeln); `@vereinos/e2e unit` 59 pass, `# skipped 0`.
- `./scripts/check` als Ganzes **rot nur durch Zeitlimits**: Last auf dem Rechner 100–150 (W1/W3–W6 parallel). Je Lauf scheiterten andere, von dieser Änderung unberührte Tests mit „Test timed out“ (zuletzt 3 in `imkerei/src/i18n.test.tsx` nach 30 s, davor `web/app`), alle einzeln grün. Bitte bei normaler Last erneut laufen lassen.
- `./scripts/browsercheck --flow aktionen-offline`: grün in allen 4 Projekten (mobile/desktop, hell/dunkel), ohne axe-Fehler (Ordner `.cache/browsercheck/20261119T144219Z`). Voller Lauf: alle gelaufenen 73 Ablauf×Projekt grün, aber Zeitlimit 600 s wegen Last überschritten (Exit 2, desktop-dunkel lief nicht).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Fehlername: die Spec nennt `errClientIDReused`; exportiert als `store.ErrClientIDReused`, weil die API ihn auf 409 abbildet.
- `treat:` speichert zusätzlich `builtIn`, damit der Dialog ohne Netz Standard- und Halter-Mittel trennen kann (keine Personendaten). Gespeichert werden nur die Mittel, die eine Behandlung an diesem Stand nennen darf (`keeperProducts`).
- Der Fingerabdruck einer Aktion umfasst die Eingabe wie empfangen (Volk, Art, Datum, Notiz, Details, clientId); ohne Datum zählt „kein Datum“, nicht „jetzt“.
- „Bearbeiten“ legt einen neuen Eintrag mit neuer Kennung an und verwirft danach den abgelehnten; anschließend startet ein Abgleich, damit die dahinter gehaltenen Einträge derselben Gruppe weiterlaufen.
- Merge mit W1: `0019_varroa.sql` (add/add) mit der echten Datei auflösen; `TestMigrations` `want` bleibt 20, `laterColumns` um W1-Spalten ergänzen falls nötig.

## Merge mit W1
Status: FERTIG
Commits: 9c69bf2 Merge branch 'main' into factory/imkerei-offline-aktionen-6ac5; 426333c Imkerei: align tests with migration 0020 and the renamed lot label
Konflikte und Auflösung:
- `modules/imkerei/internal/store/migrations/0019_varroa.sql` (add/add): Datei von main übernommen, der W2-Platzhalter entfällt; `0020_offline_create.sql` bleibt.
- `modules/imkerei/internal/store/store_test.go`: `TestMigrations` erwartet 20 Migrationen.
- `web/imkerei/src/lib/save.ts`: Importe beider Seiten (`ActionInput`, `HarvestCreate` und `VarroaCountInput`); `SaveKind` hat `varroaCount.create`, `action.create`, `harvest.create` (automatisch zusammengeführt), Kopfkommentar nennt alle.
- Automatisch zusammengeführt und geprüft: `queue.ts` (alle drei Arten), Locales, Fake-Server, `apiary-detail.tsx`, `hive-detail.tsx`, `api/vos.go`, `members.go`, README, `docs/browserpruefung.md`.
Nachgezogen:
- Offline-Banner (de/en) nennt jetzt neben den Varroa-Zählungen auch Aktionen am Volk und Ernte-Entwürfe; `varroa.test.tsx` prüft den erweiterten Satz.
- `varroa_test.go` (`TestMigration0019`): Schemaversion gegen `latest(t)` statt fest 19.
- `offline-create.test.tsx`, `treatments.test.tsx`: main hat das Feld in „Charge des Mittels (optional)“ umbenannt.
Modulversion bleibt 2026.11.18.
Prüfungen: `./scripts/check` grün (`# skipped 0`, imkerei 2110 Tests, app 2191); `./scripts/browsercheck --flow aktionen-offline` grün 4/4 (`.cache/browsercheck/20261119T153348Z`), `--flow varroa` grün 4/4 (`.cache/browsercheck/20261119T153509Z`).
