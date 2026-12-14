## Runde 1
Status: FERTIG
Commits: 5c34443 imkerei: start a batch inspection from the due groups (2b-iii-d)
Geändert:
- `web/imkerei/src/pages/batch/batch-new.tsx`: liest `?hives=` (`useSearchParams`), `initialPicked` kreuzt nur gelistete Völker der Runde an (unbekannte/doppelte fallen weg, Reihenfolge der Runde); mit Parameter Hinweis `batch.preselectedDue` unter der Liste, auch in `aria-describedby` der Fieldset. Anlegen, Start, Offline, Client-ID, Entwurf unverändert.
- `web/imkerei/src/components/planning.tsx`: `Groups` bekommt `batch?: { apiaryId }`; Überschriftenzeile als `flex flex-wrap justify-between`, bei `overdue`/`today` und `canEdit` ein Link-Knopf (outline, `ClipboardList`, `min-h-12` aus der Button-Größe) auf `/apiaries/<id>/batch/new?hives=…` (eindeutige IDs in Listenreihenfolge, `batchLink`). Gesetzt in `DueInspections`, `OfflineDue`, `ApiaryDue`; nicht in `PlannedInspections`/`OfflinePlanned`. Sonst nichts in der Datei angefasst (Absprache mit imkerei-planung-erfassen-0889).
- `web/imkerei/src/api/hooks.ts`: `useOfflineBatchReady(apiaryId, enabled)` – mit Netz true; ohne Netz liest er nur IndexedDB (`offlineRound` + `offlineHives`, beide frisch), nur wenn enabled (= `batch && canEdit`); neuer Schlüssel `keys.batchReady`.
- `web/imkerei/src/locales/de.json`, `en.json`: `planning.batchStart`, `planning.batchFromGroup`, `batch.preselectedDue`.
- `web/imkerei/src/batch-due.test.tsx` (neu): `initialPicked`; Vorauswahl mit Parameter/unbekannter ID/nur unbekannt (`batch.pickOne`)/ohne Parameter; AK 2 (A dazu, B ab → `hiveIds: ['h1']`, UUID); VIEWER → Verboten; Durchgang aus „Heute“ bis PATCH `{CANCELLED, ifOpen}`; ohne Netz Anlegen/Start/Durchsicht/plan.cancel in der Warteschlange mit Vorauswahl (Chip „4 warten“), ohne `round:` kein Knopf.
- `web/imkerei/src/planning.test.tsx`, `overview.test.tsx`: neue `describe`-Blöcke am Ende (Link mit IDs, Reihenfolge, Duplikate, en, VIEWER, nicht auf der Volk-Seite; Übersicht mit/ohne Schreibrecht, ohne Netz nur mit Schnappschuss `round:`).
- `web/e2e/flows/imkerei/sammel-faellig.spec.ts` (neu): AK 6, zwei Tests (Stand mit Netz; Übersicht ohne Netz).
- `docs/browserpruefung.md`: Tabellenzeile `imkerei/sammel-faellig`, Ablauf in der Liste „ohne Neuladen“ ergänzt.
Prüfungen: ./scripts/check – grün (Lauf 4). Läufe 1–3 waren unter hoher Last (load 70–90 durch parallele Jobs) rot: einmal mein Test (Label der Planung noch ohne Datum – Test wartet jetzt darauf, kein Produktfehler), sonst nur Zeitüberschreitungen in `web/app/src/pages/admin-modules-manage.test.tsx` (nicht angefasst; einzeln 15/15 grün). Bei load ~15 komplett grün.
Browserprüfung: `./scripts/browsercheck` über alle Abläufe: 101 grün, nur `imkerei/sammel-faellig` rot (Fehler im neuen Ablauf: die abgesagte Planung steht mit „Abgesagt“ in der Liste der Durchsichten → 2 Einträge; ohne Netz kam das Label mit Datum aus dem Cache). Ablauf korrigiert, danach `./scripts/browsercheck --flow imkerei/sammel-faellig` grün in allen 4 Projekten (360 px/Desktop, hell/dunkel), axe ohne Befund; Hinweise „Ziele < 48 px“ betreffen nur vorhandene Elemente (Skip-Link, Brotkrumen, Checkbox), nicht den neuen Knopf. Den Gesamtlauf habe ich nach der Korrektur nicht wiederholt (nur der neue Ablauf hat sich geändert).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Zugänglicher Name abweichend vom Beispiel der Spec: „Sammel-Durchsicht starten mit den Völkern unter „Heute““ statt „Sammel-Durchsicht mit den Völkern unter ‚Heute‘ starten“. Grund: Konvention des Moduls (Test in planning.test.tsx) und WCAG 2.5.3 – der Name beginnt mit dem sichtbaren Text. Die Gruppe wird weiter genannt.
- Die Tests für batch-new stehen in einer neuen Datei `batch-due.test.tsx` statt in `batch.test.tsx`, um Konflikte mit tests-wackelig-a29d ganz zu vermeiden; `batch.test.tsx` ist unverändert.
- `useOfflineBatchReady` folgt `useOnline()`. Liefert der Server bei vorhandenem Browser-Netz nichts (Status 0), zeigt die Übersicht zwar die Gerätedaten, der Knopf ist dann aber ohne Schnappschuss-Prüfung da; die Sammel-Seite fällt wie bisher über `orOffline` auf den Schnappschuss zurück oder zeigt den Fehler.
- `web/node_modules` im Worktree per `pnpm install --frozen-lockfile` angelegt (nicht in Git), damit `./scripts/check` die Oberfläche prüft. Protokolle in `WT/.cache/`.

## Runde 2
Status: FERTIG
Commits: b80d5ad imkerei: drop dead upcoming check from the batch button in groups
Geändert:
- `web/imkerei/src/components/planning.tsx`: in `Groups` die tote Bedingung `bucket !== 'upcoming'` am Sammel-Knopf entfernt (alle drei Aufrufer mit `batch` – `ApiaryDue`, `DueInspections`, `OfflineDue` – übergeben nur `['overdue', 'today']`; die Aufrufer mit `upcoming` übergeben kein `batch`). Doc-Kommentar sagt jetzt, dass `batch` nur dort gesetzt wird. Keine Verhaltensänderung.
Prüfungen: `pnpm --filter @vereinos/imkerei test` – grün (1325/1325); `pnpm --filter @vereinos/imkerei typecheck` – grün. Den vollen `./scripts/check` macht laut Auftrag der Orchestrator beim Merge.
Browserprüfung: `./scripts/browsercheck` über ALLE Abläufe (Gesamtlauf nach der Ablauf-Korrektur aus Runde 1): Exit 0, `result: ok`, 80/80 Läufe grün (20 Abläufe × 4 Projekte, 109 Playwright-Tests), 0 Befunde, darunter `imkerei/sammel-faellig` in allen 4 Projekten. Selbsttest erkannt (axe, console, csp, overflow). Nur Hinweise: axe ungeprüft 63, Ziele < 48 px (mobil) 54. Bericht in `WT/.cache/browsercheck/runde2-alle/`, Protokoll `WT/.cache/browsercheck-runde2.log`.
Review-Punkte:
- review-code-1 Nr. 1 (toter Zweig `bucket !== 'upcoming'`): behoben.
- review-code-1 Nr. 2 (Wortstellung aria-label): begründet nicht übernommen, wie in Runde 1 (WCAG 2.5.3, Name beginnt mit dem sichtbaren Text); laut Auftrag bleibt der Wortlaut.
Hinweise für Reviewer:
- `report.md` des Browserchecks listet in der Tabelle nur 12 Zeilen (3 Abläufe), `report.json` enthält alle 80 Läufe. Das betrifft das Berichtsskript, nicht diesen Job; maßgeblich ist `report.json`.
