## Runde 1
Status: FERTIG
Commits: a9406f2 imkerei: site plan of the hives at an apiary (2f-iii)
Geändert:
- `web/imkerei/src/types/index.ts` – `Hive.positionRow?/positionCol?`, `HiveInput.positionRow/positionCol: number | null`.
- `web/imkerei/src/lib/layout.ts` (neu) – reine Raster-Logik `hiveLayout` (`rows`, `cols`, `cells` mit allen Plätzen zeilenweise inkl. leerer, `unplaced`); Achse > 20 Werte nur belegte; Name-Sortierung per `localeCompare`, dann `id`.
- `web/imkerei/src/components/hive-layout.tsx` (neu) – `HiveLayout` (Grid in `role="region"`, `tabIndex=0`, `overflow-x-auto`, Spalten `minmax(7rem,1fr)`, Platzierung per React-`style`), `LayoutSwitch` (zwei Knöpfe mit `aria-pressed`, Muster aus dem Umschalter Liste/Karte der Stand-Liste), `useLayoutView` (`?view=plan`, `replace`), `usePositionText` (Wert+1).
- `web/imkerei/src/pages/apiary-detail.tsx` – Umschalter und Lageplan online (nur mit mindestens einem nicht archivierten Volk) und offline (`OfflineHives`, Hinweis bei altem Schnappschuss ohne `positionRow`).
- `web/imkerei/src/pages/hive-form.tsx` – Fieldset „Platz“ mit „Reihe“/„Platz in der Reihe“ (`inputMode="numeric"`, 1–1001), ein Hilfetext für beide (per `aria-describedby` am Fieldset), zod „beide oder keins“ mit Fehler am leeren Feld, `toInput` −1/`null`, Vorbelegung +1.
- `web/imkerei/src/pages/hive-detail.tsx` – „Platz: Reihe 2 · Platz 3“ in den Stammdaten.
- `web/imkerei/src/lib/offline.ts` – `StoredHive`/`saveHives` mit `positionRow/positionCol` (auch `null`); `minimalHive` übernimmt einen vorhandenen Platz.
- `web/imkerei/src/locales/de.json`, `en.json` – neue Texte unter `layout.*`, `hive.field.position*`, `validation.position*`, Plural `layout.shared_one/_other`.
- `web/imkerei/src/test/fake-server.ts` – lässt einen `null`-Platz wie der Server (omitempty) aus der Antwort weg.
- `web/imkerei/src/lib/layout.test.ts`, `web/imkerei/src/lageplan.test.tsx` (neu) – Tests aller Akzeptanzkriterien 1–5.
- `web/imkerei/src/flows.test.tsx`, `batch-offline.test.tsx` – Erwartungen an den `POST`-Body und die Felder in `hives:` um die zwei Felder ergänzt.
- `web/e2e/flows/imkerei/lageplan.spec.ts` (neu), `docs/browserpruefung.md` – Browserablauf und Tabellenzeile; der Abschnitt „Tastatur und Fokus“ nennt den Ablauf.
- `modules/imkerei/README.md` – `/apiaries/:id`, `/hives/create|edit` und `hives:` unter „Ohne Netz“.
Prüfungen: ./scripts/check – grün. Erster Lauf rot nur in `web/app` (`admin-modules-manage.test.tsx`, Zeitlimit 5 s bei Last ~23, Code nicht angefasst), Wiederholung grün; Protokolle `WT/.cache/check-r1-first.log`, `WT/.cache/check-r1.log`. `./scripts/browsercheck` (alle Abläufe, ohne parallelen check) – grün, Exit 0, 101 Läufe bestanden, `imkerei/lageplan` in allen vier Projekten grün (`WT/.cache/browsercheck/20261103T191029Z/`).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Akzeptanzkriterium 7 widerspricht sich: Volk 1 bekommt per Formular „Reihe 1 / Platz 2“ = gespeichert (0,1); „Volk 2 per API auf (0,1)“ kann so nicht „links von Volk 1“ stehen, und Volk 3 auf (0,1) soll später erst die Dublette ergeben. Umgesetzt: Volk 2 per API auf (0,0) (links), Volk 3 später auf (0,1) (Dublette mit Volk 1). Damit sind beide geprüften Aussagen erfüllt.
- „Netz aus (ohne Neuladen): Lageplan aus dem Schnappschuss“: Ohne Netz zeigt die Stand-Seite die Daten, die die Seite schon geladen hat (`orOffline`), nicht den Schnappschuss. Deshalb lädt der Ablauf vorher `/hives` mit Netz neu und geht dann ohne Netz und ohne Neuladen über Menü und Stand-Liste zum Stand, der jetzt aus dem Schnappschuss kommt („Ohne Netz – Stand vom …“).
- Der Offline-Lageplan steht wie die Offline-Völkerliste nur ab `EDITOR` da: `hives:` wird nur für Personen mit Schreibrecht gespeichert (unverändert). Für VIEWER gibt es ohne Netz also keinen Lageplan.
- Ohne Netz gilt ein Schnappschuss als alt, wenn ein Eintrag den Schlüssel `positionRow` nicht hat (neue speichern `null`).
- Ein Volk mit nur einem Wert lädt das Formular leer vor (gilt als ohne Platz, wie im Lageplan). Speichern schickt dann `null`/`null` und räumt den halben Wert auf.
- Der Umschalter erscheint online nur, wenn es nicht archivierte Völker gibt. Die archivierten bleiben in beiden Ansichten in ihrem eigenen Abschnitt.
- Bei vielen verstreuten Plätzen (> 20 je Achse) wächst das Raster auf (belegte Reihen × belegte Spalten) Zellen. Das ist bei Ständen in Vereinsgröße unkritisch.

## Runde 2
Status: FERTIG
Commits: 85a8ec1 imkerei: site plan scroll hint, optional place legend, clearer prefill
Geändert:
- `web/imkerei/src/components/hive-layout.tsx` – die scrollbare Region bekommt per `aria-describedby` eine nur für Screenreader sichtbare Beschreibung (`sr-only`, vor der Region, damit der Textinhalt der Region gleich bleibt); Name bleibt „Lageplan“.
- `web/imkerei/src/pages/hive-form.tsx` – Legende „Platz (optional)“, Hilfetext steht jetzt direkt unter der Legende vor den beiden Feldern (weiter per `aria-describedby` am Fieldset); Vorbelegung über die Hilfsfunktion `placeFields(initial)` statt der über Kreuz geprüften Felder, gleiches Verhalten (nur beide Werte oder keiner).
- `web/imkerei/src/locales/de.json`, `en.json` – `layout.scrollHint` („Lässt sich waagerecht scrollen, auch mit den Pfeiltasten.“ / „Scrolls sideways, also with the arrow keys.“), `hive.field.positionLegend` („Platz (optional)“ / „Place (optional)“). `hive.field.position` bleibt für die Stammdaten am Volk („Platz“).
- `web/imkerei/src/lageplan.test.tsx` – prüft die Beschreibung der Region, die Legende und den Hilfetext über `aria-describedby`.
- `web/e2e/flows/imkerei/lageplan.spec.ts` – `toHaveAccessibleDescription(layout.scrollHint)` an der Region.
Prüfungen: ./scripts/check – grün im ersten Lauf (`WT/.cache/check-r2.log`). `./scripts/browsercheck --flow imkerei/lageplan` – grün, Exit 0, alle vier Projekte, 0 Befunde (`WT/.cache/browsercheck/20261103T192031Z/`, Protokoll `WT/.cache/browsercheck-r2.log`).
Review-Punkte:
- UI 1 (Region ohne Scroll-Hinweis): behoben, s. o.
- UX 1 (Hilfetext-Platzierung, „optional“): behoben – „(optional)“ in der Legende wie bei anderen optionalen Feldern, Hilfetext vor die Felder gezogen.
- UX 2 (Positionsangabe plus Dubletten-Text): nicht geändert – Review sagt selbst „Keine Änderung nötig“, die Doppelinformation verlangt die Spec.
- UX 3 (kein Umschalter bei nur archivierten Völkern): nicht geändert – laut Review konsistent mit der Liste und kein Fehler; wäre eine Verhaltensänderung.
- Code 1 (Zellenzahl bei vielen verstreuten Plätzen): nicht übernommen – betrifft Verhalten/Robustheit, nicht Text oder Lesbarkeit, und liegt außerhalb dieser Kleinkram-Runde; das Risiko steht bereits in den Hinweisen der Runde 1. Kandidat für eine Folge, falls gewünscht.
- Code 2 (Vorbelegung liest sich wie vertauscht): behoben über `placeFields`.
- Code 3: nur Vermerk, nichts zu tun.
Hinweise für Reviewer:
- Die Beschreibung der Region ist bewusst unsichtbar (`sr-only`); sehende Nutzer erkennen das Scrollen an der Scrollleiste.
- Kein Verhalten geändert; der Prettier-Lauf ohne Projektkonfiguration wurde verworfen, Formatierung entspricht dem Bestand.
