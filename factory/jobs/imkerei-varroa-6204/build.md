# Build imkerei-varroa-6204

## Runde 1
Status: FERTIG
Commits: 03e5d3c imkerei: varroa counts with thresholds and "treatment needed" (W1) · 698b1ad imkerei: help page and browser flow for varroa counts · b81401c e2e: treatments flow expects the medicine batch as Ch.-B. (W6) · Merges mit main 95a0a82 (W6 Begriffe) und 87c090f (fa42892), beide ohne Konflikt

Geändert:
- `modules/imkerei/internal/store/migrations/0019_varroa.sql` – `varroa_counts` (STRICT, CHECKs: Methode, Tage `YYYY-MM-DD`, 1–30 Tage nur bei Milbenfall, `bee_grams` 1–500 nur bei Proben, `mites` 0–100000, Notiz ≤ 1000, Index `(hive_id, date)`), `varroa_thresholds`, `varroa_threshold_reviews`.
- `store/varroa_defaults.go` – Vorgaben je Monat mit Quellenkommentar je Wert, Vermerk „Vorgabe vom Maintainer bestätigt 2026-11-19“ (Nachricht des Koordinators).
- `store/varroa.go` – Zählungen (anlegen idempotent über Client-`id`, Liste, löschen OWNER/eigene), `VarroaValue` (Kennzahl), Schwellen (lesen eigene/des Stand-Besitzers, setzen mit `confirmed_at`, zurücksetzen), `VarroaStatus(ctx, actor, now)`, Export-Helfer.
- `store/members.go`, `hives.go`, `split.go` – `varroa_counts` in `authoredTables` (Erase/Reconcile entkoppeln), Export (Zählungen im Volk, eigene Schwellen, `AuthoredVarroaCounts`), Erase der Schwellen; Umzug des Volks nimmt `apiary_id` mit; Rückgängig eines Ablegers mit Zählungen ist Konflikt `varroaCounts`.
- `api/varroa.go`, `api/server.go` – Endpunkte laut Spec; `/api/varroa-counts` als Helfer-Präfix, `GET /api/varroa/status` und `GET /api/varroa/thresholds?apiaryId=` als Helfer-Routen; `Config.Now` auch für den Status.
- `api/vos.go` – Export (`varroaCounts` je Volk, `authoredVarroaCounts`, `varroaThresholds`), `/vos/records` (`varroa_counts` mit Zweck „Bestandsgesundheit/Varroa-Überwachung“, Frist wie Durchsichten; `varroa_thresholds`, `varroa_threshold_reviews`); Goldens der Exporte aktualisiert.
- Tests Go: `store/varroa_test.go` (Kennzahlen, Migration 0019 auf Stand 0018 und zweiter Start, CHECK-Grenzen, Status-Tabelle, Freigaben, Export/Erase, Schwellen), `api/varroa_test.go` (Rechte inkl. Helfer mit `RightHelp`, VIEWER 403, fremder Stand 404, Wiederholung ohne Dublette, Helfer löscht nur Eigenes, Validierung ohne Werte in Antworten, Status, Schwellen, Export/Erase); `store_test.go`/`sales_test.go` auf 19 Migrationen.
- `modules/imkerei/module.json` 2026.11.18; `packaging/module-images.json` ohne `imkerei`.
- Oberfläche: `types/varroa.ts`, `lib/varroa.ts` (gleiche Kennzahl-Fälle wie Go, Zusammenführen mit Warteschlange, „Jetzt nicht“ nur im Gerät), `api/varroa-hooks.ts` (eigene Datei, damit `hooks.ts` der Parallel-Jobs unberührt bleibt), `components/varroa-count.tsx` (Dialog, Abschnitt mit Kurve und Liste, `TreatmentBadge`, Hinweis für „Heute“), `pages/varroa-thresholds.tsx`; `lib/save.ts`/`queue.ts` neue Art `varroaCount.create`.
- Eingehängt mit kleinen, abgegrenzten Zeilen: `hive-detail.tsx` (je eine Zeile `<VarroaSection …/>` online und offline), `hive-list.tsx`, `apiary-detail.tsx` (Abzeichen), `overview.tsx` (Hinweise `varroa` und `thresholds`), `helper-home.tsx`, `quick-check.tsx` („Milben zählen“), `app.tsx`, `lib/nav.ts`, `inventory-page.tsx` (Link „Varroa-Schwellen“ neben Behandlungsmitteln), `types/actions.ts` (Split-Grund).
- Locales de/en: nur neue Schlüssel (`varroa.*`, `queue.kind.varroaCount.create`, `split…reason.varroaCounts`).
- Tests UI: `lib/varroa.test.ts`, `varroa.test.tsx` (Dialog mit Schwelle, Validierung, Schnellkontrolle → Dialog, Kurve+Liste+Löschen, Abzeichen an Volk/Stand/Übersicht/Heute, offline in Warteschlange → nach Netz genau einmal, Schwellen-Seite mit Vorgabe-Hinweis/Speichern/Zurücksetzen, „Später“/„Jetzt nicht“); `test/fake-server.ts` mit Varroa-Routen; `errors.test.tsx` um „Zählung erfassen“ ergänzt; `no-fixed-colors.test.ts` erlaubt `lib/varroa.ts` (nur ein Merker, keine API-Daten).
- Doku: `modules/imkerei/README.md` (Abschnitt Varroa, API-Tabelle, Helfer-Routen), Hilfe `docs/hilfe/de|en/imkerei-varroa.md` (+ Liste in `hilfe_test.go`).
- `web/e2e/flows/imkerei/varroa.spec.ts` – neuer Ablauf; `behandlungen.spec.ts` erwartet seit W6 „Ch.-B.“ (in main rot, siehe Hinweise).

Prüfungen: `./scripts/check` – Go-Teil, Fuzz, Manifeste, i18n, shellcheck grün; Web-Teil scheiterte in zwei Läufen an je einem Timeout eines nicht betroffenen Tests (chat `i18n.test.tsx`, app `members.test.tsx`, imkerei `batch.test.tsx`) bei Last ~115 durch Parallel-Jobs. Einzeln nachgeprüft: typecheck grün, chat 272/272, app 2158/2158, imkerei `batch.test.tsx` 24/24 und alle übrigen imkerei-Dateien grün (2098 + 24), e2e-unit 59/0; keine übersprungenen Tests. `./scripts/browsercheck --flow varroa`: grün in allen 4 Projekten (360 px/Desktop, hell/dunkel, CSP, Konsole, axe ohne Befund; Hinweis „axe ungeprüft“ für Farbkontrast der SVG-Achsentexte wie bei `verlauf`). Voller Lauf: 66/69 grün, dann Zeitlimit 600 s (Last); die 3 roten waren `behandlungen` (Text „Ch.“ vs. „Ch.-B.“ aus W6), nach der Korrektur `--flow behandlungen` grün in allen 4 Projekten.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Tage sind Kalendertage `YYYY-MM-DD` (nicht Zeitstempel), damit die CHECKs „ganze Tage 1–30“ in SQL halten; „danach keine TREATMENT“ heißt: Behandlung am Zähltag (lokal) oder später nimmt den Hinweis weg. `VarroaStatus` lässt Völker ohne Zählung der letzten 45 Tage aus (statt sie ohne `countId` zu liefern).
- `PUT /api/varroa/thresholds` speichert immer alle 12 Monate (eine Zeile je Monat = „eigener Wert“, NULL = keine Bewertung); Zurücksetzen löscht Zeilen und Bestätigung. Helfer lesen die Schwellen der Halterin nur mit `apiaryId` (ohne `confirmedAt`), für das Ergebnis im Dialog; ohne Netz zeigt der Dialog „Schwelle ohne Netz nicht bekannt“.
- „Jetzt nicht“ auf der Schwellen-Seite merkt sich nur das Gerät (`localStorage`, wie beim Honig-Intro), „Später“ schließt den Hinweis für den Besuch; der Übersichts-Hinweis bleibt bis zum Speichern.
- Listen/Status laden neu, sobald eine wartende Zählung die Warteschlange verlässt (Query-Key enthält die wartenden IDs), so musste `invalidateSaved` in `hooks.ts` nicht geändert werden.
- `behandlungen.spec.ts`: W6 hat „Ch.“ zu „Ch.-B.“ geändert, der Ablauf in main erwartete noch „Ch.“ – hier mitkorrigiert; ggf. mit einem gleichen Fix eines anderen Jobs zusammenführen.
- Neue Hilfeseite `imkerei-varroa` ändert die erwartete Seitenliste in `docs/hilfe/hilfe_test.go` (Merge-Stelle für andere Jobs mit neuen Hilfeseiten).

## Runde 2
Status: FERTIG
Commits: 2e09c9b imkerei: varroa review fixes (offline banner, hints, layout) · `git merge main` vorher: bereits aktuell (fa42892 enthalten)

Geändert:
- `web/imkerei/src/locales/de.json`/`en.json` – `offline.banner` nennt „Varroa-Zählungen“/„varroa counts“; `varroa.thresholds.reviewText` kurz ohne Namen und Schätz-Vorbehalt; `varroa.per10g` ohne Klammer („1,2 Milben je 10 g, etwa 1,2 % Befall“); `treatmentNeededText` handlungsorientiert, neuer Schlüssel `varroa.treatmentRecord` („Behandlung eintragen“).
- `components/varroa-count.tsx` – Hinweis „Behandlung nötig“ mit Link „Behandlung eintragen“ auf `/hives/<id>/inspections/create` (nur mit Bearbeitungsrecht; Behandlungen sind Aktionen einer Durchsicht); `aria-live` nur auf dem Ergebnistext statt auf dem ganzen Abschnitt; Methoden-Segmente als `grid-cols-3` mit gleich breiten Dritteln, lange Namen brechen im Segment um (`hyphens-auto wrap-anywhere`), die Rundungen bleiben an den Enden, kein `-ml-px`-Versatz in einer zweiten Zeile mehr.
- `pages/varroa-thresholds.tsx` – Abzeichen „Vorgabe – bitte prüfen“ einmal im Titel des Hinweiskastens; nach „Später“/„Jetzt nicht“ einmal über den Monaten, nicht mehr an jedem Monat; Raster `grid-cols-1 min-[420px]:grid-cols-2`.
- `varroa.test.tsx` – Abzeichen genau 1× (auch nach „Später“ und nach dem Zurücksetzen), Link „Behandlung eintragen“ mit Ziel, Banner ohne Netz nennt Varroa-Zählungen, neuer Probentext.
- `docs/hilfe/de|en/imkerei-varroa.md` – Quellen und Vorbehalt „Mai, Juni, Oktober und Proben sind Schätzungen“ jetzt nur hier (an die Oberfläche angeglichen), Abzeichen einmal oben, „Behandlung eintragen“ erklärt; `modules/imkerei/README.md` entsprechend.
- Kein Versionssprung (Imkerei 2026.11.18 unveröffentlicht).

Prüfungen: `./scripts/check` – grün im zweiten Lauf (✓ all checks passed, e2e-unit 59/0, skipped 0). Erster Lauf bei Last ~115 rot: Timeout in nicht betroffenem `batch.test.tsx` („have no missing keys in en“, 15 s) und SIGKILL im app-Lauf; ohne Änderung wiederholt. `./scripts/browsercheck --flow varroa` – grün in allen 4 Projekten (360 px/Desktop, hell/dunkel; Dialog mit Milbenfall und Puderzucker, Volk mit Verlauf, Schwellen-Seite vor und nach dem Speichern; CSP, Konsole, axe ohne Befund; Hinweis „axe ungeprüft 1“ wie in Runde 1, SVG-Achsentexte), Bericht `.cache/browsercheck/20261119T145648Z`.

Review-Punkte:
- UX 1 (mittel, Offline-Banner): behoben.
- UX 2 (Schwellen-Prüftext): behoben, Text gekürzt, Quellen/Vorbehalt nur in der Hilfe, beide angeglichen.
- UX 3 (Link „Behandlung eintragen“): behoben; führt zur neuen Durchsicht, da Behandlungen dort als Aktion erfasst werden (keine Vorauswahl der Aktion, um `inspection-form.tsx` der Parallel-Jobs nicht anzufassen).
- UX 4 / UI 3 (Abzeichen an 12 Monaten): behoben, einmal. Speichern-Knopf oben/fest unten nicht übernommen: „kann“-Vorschlag, mit dem einspaltigen Raster wäre ein zweiter Knopf oben eine doppelte Aktion; ein fester Fuß kollidiert mit der Navigationsleiste unten auf dem Handy.
- UX 5 (Ergebnis beim Scrollen sichtbar): nicht übernommen, laut Review „kein Muss“; Ergebnisblock steht direkt unter dem Milbenfeld.
- UX 6 (Probentext): behoben.
- UI 1 (Segmente beim Umbruch): behoben (eine Zeile, gleiche Drittel, Umbruch im Segment).
- UI 2 (aria-live): behoben.
- UI 4 (Raster < 420 px): behoben.
- Code 1–3 (niedrig, Hinweise ohne Handlungsbedarf): keine Änderung; Code 1 (fehlender Status = keine aktuelle Zählung) bleibt für den W3-Job festzuhalten.

Hinweise für Reviewer: Link „Behandlung eintragen“ nutzt die Farbe des Fehler-Hinweises (unterstrichen, fett) statt `text-primary`, damit der Kontrast auf `error-container` hält. Die Segmente nutzen `wrap-anywhere` (Tailwind 4, schon im app-Workspace genutzt).
