## Runde 1
Status: FERTIG
Commits: 9ed3b31 imkerei: keeper name and lot suggestions for helpers
Geändert:
- `modules/imkerei/internal/store/apiaries.go`: `Apiary.OwnerSub` aus `a.owner_sub` in `apiaryColumns`; geht nie ins JSON.
- `modules/imkerei/internal/store/members.go`: neu `HasShares(sub)`: gibt es eine Freigabe eines fremden Stands an sub (auch mit `missing_since`).
- `modules/imkerei/internal/store/inventory.go`: neu `KeeperTreatmentLots`; gemeinsame Hilfen `treatmentItem` (Postensuche, die jetzt auch `syncConsumption` nutzt) und `openLots` (Chargen-Abfrage, die jetzt auch `StockLots` nutzt, gleiche Reihenfolge, `lotEpsilon`).
- `modules/imkerei/internal/api/apiaries.go`: `ownerName` in `apiaryJSON`; `apiaryOut(a, snap)`; `getApiary` ruft `Current` einmal auf und nutzt Snapshot und Frische; `listApiaries` fragt das Verzeichnis nur bei `HasShares`; POST/PATCH/DELETE geben `nil` mit (immer `null`).
- `modules/imkerei/internal/api/inventory.go`, `server.go`: `GET /api/apiaries/{id}/treatment-lots` mit `apiRight(RightWrite, …)`, Antwort `{unit, lots}`; Store-Interface erweitert.
- `modules/imkerei/internal/api/vos.go`: nur Texte in `processing`: `directory` (Zweck, Betroffene, Empfänger), `stock_items` und `stock_movements` (Empfänger).
- Tests Go: neu `store/keeper_lots_test.go` (tabellengetrieben: Halterin, Editor, Viewer, Fremder, ohne Freigaben, unbekanntes Mittel, Posten des Helfers, archiviert; `HasShares`; `OwnerSub`), neu `api/helper_view_test.go` (`TestOwnerName`, `TestApiariesWithoutSharesNoDirectory` mit Zählung `dirCalls`, `TestKeeperLotsAPI` mit genauen Feldern, 403/404/400, archiviert, nur-Lesen-Recht 403, `/api/inventory/*` bleibt 404); `sharing_test.go` neue Zeile in `TestRoleMatrix`; Golden-Dateien um `ownerName` ergänzt; `vos_test.go` nur `failingStore` um die zwei neuen Methoden.
- `web/imkerei/src/lib/permissions.ts`: `StockAccess` und `stockAccessOf(role)`.
- `web/imkerei/src/components/treatment-lot-field.tsx`: Quelle `own` (wie bisher, mit „Im Lager“) oder `keeper` (`useKeeperLots`, ohne Bestandshinweise), dasselbe `<select>`.
- `action-form.tsx`, `treatment-fields.tsx`, `hive-actions.tsx`, `hive-detail.tsx`, `inspection-form.tsx`, `batch/batch-inspect.tsx`: `ownStock` durch `stockAccess` (+ `apiaryId`) ersetzt.
- `api/hooks.ts`, `lib/api.ts`, `types/`: `useKeeperLots` (`gcTime: 0`), `api.keeperLots`, `KeeperLots`, `Apiary.ownerName`.
- `pages/apiary-list.tsx`: Futtersorten-Knopf samt `Droplets` entfernt, „Stand von {{name}}“; `pages/apiary-detail.tsx`: „Halterin/Halter: {{name}}“; `locales/de.json`, `en.json`.
- Tests Vitest: neu `helper-view.test.tsx` (AK 5–8); `test/helpers.tsx` neu `menu()`; `feed-types-archive.test.tsx`, `app-nav.test.tsx` über das Menü statt Kopf-Link; `fake-server.ts` mit Route `treatment-lots` und `keeperLots`.
- `web/e2e/flows/imkerei/grundablauf.spec.ts`: prüft, dass `main` von `/apiaries` keinen Futtersorten-Link hat (der Ablauf erreichte Futtersorten schon über „Mehr“). Andere Flows nutzten den Kopf-Link nicht (`bearbeiten-offline` geht per `page.goto('/feed-types')`, unverändert).
- `docs/browserpruefung.md` (Zeile grundablauf), `docs/datenschutz/imkerei.md` (Betroffene, Verzeichnis-Zweck, Empfänger Lager/Name), `modules/imkerei/README.md` (`/apiaries`, `/apiaries/:id`, API-Tabelle, Lager „Chargen für Helfer“, Chargen-Vorschlag, Rollen, Verzeichnis, Datenarten).
Prüfungen: ./scripts/check – grün. ./scripts/browsercheck (alle Abläufe) – Exit 0, 80/80 grün (360 px/Desktop × hell/dunkel), 109 Playwright-Tests bestanden, Selbsttest erkennt axe/console/csp/overflow; Hinweise wie bisher (axe ungeprüft 68, Ziele < 48 px mobil 52), keine Befunde. Bericht: WT/.cache/browsercheck/helfer-sicht/report.md.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Abweichung von der Spec-Formulierung bei `listApiaries`: Die Spec sagt „Current nur, wenn mindestens ein Stand nicht eigener ist“. `s.actor` rief aber schon vorher immer `Current` auf; um zu wissen, ob ein fremder Stand dabei ist, braucht man die Freigaben. Die Liste erst mit `Shares: true` zu lesen und dann zu filtern würde vor dem Abgleich mit veraltetem `missing_since` entscheiden (Abgleich sonst nur stündlich). Darum fragt `HasShares` (eine billige Abfrage auf `apiary_members`, ohne `missing_since`) zuerst, ob der Person überhaupt ein fremder Stand freigegeben ist; nur dann `Current` und Liste mit `Shares: fresh`. Ergebnis wie gefordert: eine Halterin ohne fremde Freigaben löst keinen Abruf aus (AK 2, gezählt am Test-Kern), auch wenn ihre eigenen Stände geteilt sind.
- AK 1 „ohne frisches Verzeichnis null und 200“: Ohne frisches Verzeichnis sehen Helfer den Stand gar nicht (404, wie bisher, `TestFailClosedAPI`). Getestet ist daher der Fall, dass das frische Verzeichnis die Halterin nicht kennt: `ownerName` `null`, Antwort 200.
- `KeeperTreatmentLots` gibt bei `VIEWER` `&ForbiddenError{Role: RoleViewer}` (`keeperFor` liefert für Rollen unter `EDITOR` nur ""; einzige solche Rolle ist `VIEWER`). `productId` wird vor der Rollenprüfung geprüft (400 auch für Fremde; verrät nichts).
- Konfliktgefahr mit sdk-vertrag-49da: `vos.go` nur Texte in `processing`; `vos_test.go` nur zwei Methoden an `failingStore` direkt nach `StockLots`.
- Später (aus der Spec, nicht umgesetzt): Browserprüfung aus Helfersicht (braucht zweite Person im Testkern), Menge aus dem Lager vorschlagen, Name ohne Netz.

## Runde 2
Status: FERTIG
Commits: 97ef406 imkerei: report the actual role in keeper lots, no false actions prop
Geändert:
- `web/imkerei/src/pages/apiary-list.tsx` – `actions` bekommt bei leerer Liste `undefined` statt `false` (Ternary).
- `modules/imkerei/internal/store/access.go` – `keeperFor` gibt zusätzlich die tatsächliche Rolle des Akteurs zurück.
- `modules/imkerei/internal/store/inventory.go` – `KeeperTreatmentLots` meldet `ForbiddenError` mit dieser Rolle statt pauschal `RoleViewer`.
- `modules/imkerei/internal/store/treatments.go`, `feeding.go` – Aufrufer ignorieren die neue Rolle (keine Verhaltensänderung).
Prüfungen: ./scripts/check – grün; ./scripts/browsercheck --flow imkerei/grundablauf – grün (4/4, Exit 0)
Review-Punkte:
- UI `apiary-list.tsx:134` `false` als `actions` – behoben.
- Code `KeeperTreatmentLots` pauschal `RoleViewer` – behoben (tatsächliche Rolle aus `keeperFor`; heute ist das unterhalb von EDITOR nur VIEWER, der bestehende Test prüft das weiter).
Hinweise für Reviewer: Reine Kleinkram-Runde, kein weiteres Verhalten geändert; keine neue Rolle eingeführt, daher kein neuer Testfall.
