## Runde 1
Status: FERTIG
Commits: 57cb12f imkerei: harvests in the UI (3a-ii)
Geändert:
- `web/imkerei/src/types/harvests.ts` – Formen aus README „Ernten“ (Harvest, Listeneintrag, Eingaben, Grenzen); `types/actions.ts` um `HARVEST` und `harvestId`.
- `web/imkerei/src/lib/harvests.ts` (+ `harvests.test.ts`) – reine Funktionen: Vorbelegung (nur Völker mit Honigzarge, Waben = Summe der Honigzargen, sonst 1), Zahlen der Felder (Waben, Gewicht, Wassergehalt), kg-Summen je Stand/Jahr und je Volk/Jahr, lokale Jahresgrenzen, Text-Schlüssel der Einstufung, letzter gesperrter Tag, Fehlertext je Status/fester Servermeldung; „Jetzt nicht“ nur im Speicher des Tabs.
- `lib/api.ts`, `api/hooks.ts` – alle Harvest-Aufrufe (Liste mit `x-apiary-id`), Schlüssel `['harvests', …]`, nach jedem Schreiben Antwort in den Cache und `['harvests']`, `['actions']`, `['hives']` ungültig; aktive Völker mit Zargen (`includeBoxes=true`) unter `['hives','boxes',id]`.
- `pages/harvest/harvest-wizard.tsx` – Assistent 3 Schritte, „Später“ ohne Merken, Leave-Guard.
- `pages/harvest/harvest-detail.tsx` – Konflikte oben (alert beim ersten Erscheinen, danach region), Völker/Waben, Gewicht + Verteilungstabelle in eigener Scroll-Region, Sorte/Wassergehalt/Notiz, Abschluss mit Bestätigungsdialog, Wiedereröffnen, Entwurf löschen.
- `pages/harvest/harvest-list.tsx`, `apiary-harvests.tsx`, `hive-harvests.tsx`, `harvest-parts.tsx`, `harvest-error.tsx` – Jahresübersicht, Abschnitt am Stand (neueste 5, Erinnerung mit „Fortsetzen“/„Jetzt nicht“, „Ernte starten“), Abschnitt am Volk aus vorhandenen Aktionen, gemeinsame Marken/Texte.
- `app.tsx`, `lib/nav.ts`, `components/hive-actions.tsx`, `lib/actions.ts`, `pages/apiary-detail.tsx`, `pages/hive-detail.tsx` – Routen, Menüeintrag „Ernten“ (`chart`, nach Lager), HARVEST-Aktion ohne Bearbeiten/Löschen mit Link „Ändern über die Ernte“, Zusammenfassung „9,9 kg Honig“.
- `locales/de.json`, `en.json` – `nav.harvests`, `harvest.*`, `actionSummary.harvest`.
- Tests: `harvest.test.tsx` (AK 1–9), `app-nav.test.tsx`, `lib/nav.test.ts` (7 Einträge, aktiv auf `/harvests…` und dem Assistenten), `test/fake-server.ts` (Harvest-Routen), `test/setup.ts` (Erinnerungen zurücksetzen).
- `web/e2e/flows/imkerei/ernte.spec.ts` neu; `grundablauf.spec.ts` – „Ernten“ steht jetzt unter „Mehr“.
- `modules/imkerei/module.json` 2026.11.6; `packaging/module-images.json` ohne `imkerei`; `internal/api/mcptool_test.go` prüft die Manifest-Version hart, daher auf 2026.11.6 (nur Testkonstante, kein Backend-Code).
- `modules/imkerei/README.md` (Stand 3a-ii, Menü, drei Seitenzeilen, Abschnitt „Ernten in der Oberfläche“ mit „Ernten nur mit Netz“), `docs/browserpruefung.md` (Ablauf `imkerei/ernte`, Grundablauf-Menü).
Prüfungen: ./scripts/check – grün („all checks passed“, `# skipped 0`; imkerei 1566 Tests). `./scripts/browsercheck --flow imkerei/ernte` Exit 0 (4/4 Projekte), `--flow imkerei/grundablauf` Exit 0.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Wizard-Stockkarte: „Später“ merkt bewusst nichts (Spec: Ernten nur mit Netz); „Jetzt nicht“ blendet die Erinnerung nur im Speicher des Tabs aus (kein sessionStorage, der Test „keep no API data in the browser“ erlaubt Speicher nur in drafts/session/queue).
- Bekannte 400er werden über die feste `message` des Servers erkannt (wie beim Ableger über feste Felder), angezeigt wird nie der Servertext.
- „Wartezeit bis“ = `until` − 1 ms, formatiert in Ortszeit (Annahme wie überall: Gerät = Vereinszeitzone).
- Gelöschte Völker (`hiveId:null`) lassen sich nicht erneut senden; „Völker speichern“ lässt sie weg (Hinweis steht dabei).
- Völker-Liste der Ernte nutzt `GET /api/hives?apiaryId=&includeBoxes=true` (bestehender Endpunkt, kein Go-Code).
- Parallel-Job rollen-editor-c8d2 ändert ebenfalls `modules/imkerei/module.json`; hier nur die Versionszeile geändert.

## Runde 2
Status: FERTIG
Commits: 5a39114 Merge branch 'main' into factory/imkerei-ernte-3a-ii-74f5 · f508ce1 imkerei: harvests say "network" on an offline apiary snapshot
Geändert:
- `web/imkerei/src/pages/harvest/harvest-wizard.tsx` – Rechte (`may`) und Netz getrennt: ohne Recht weiter `ForbiddenPage`, mit Recht aber Stand nur als Schnappschuss (`a.offline`) Kopf + „Ernten gehen nur mit Netz.“ + „Zum Stand“; Völker werden dann nicht geladen.
- `web/imkerei/src/pages/harvest/harvest-detail.tsx` – bei `a.offline` und Bearbeitungsrecht steht `harvest.offline` über der Lesefassung; „(gelöscht)“ über eigenen Schlüssel `harvest.deletedHive` mit `{{name}}` statt Template-String (`nameOf` entfällt).
- `web/imkerei/src/pages/harvest/apiary-harvests.tsx` – Erinnerung zählt weitere angefangene Ernten („Dazu 2 weitere angefangene Ernten an diesem Stand; die nächste erscheint nach „Jetzt nicht“ hier.“) und verlinkt „Alle angefangenen ansehen“ auf die Übersicht des Standes.
- `web/imkerei/src/lib/harvests.ts` (+ Test) – `toKg` kennt nur kg und g, sonst `null`; Summen zählen eine unbekannte Einheit nicht statt sie als kg zu werten.
- `locales/de.json`, `en.json` – `harvest.deletedHive` (ersetzt `harvest.deleted`), `harvest.reminder.more_one/_other`, `harvest.reminder.all`.
- `web/imkerei/src/harvest.test.tsx` – Assistent mit Schnappschuss (Netz-Text, kein „Keine Berechtigung“, kein Senden), Leserolle mit Schnappschuss bleibt `ForbiddenPage`, Ernte-Seite mit Schnappschuss zeigt Netz-Text ohne Schreibknöpfe, Erinnerung mit drei Entwürfen (Zahl, Link, „Jetzt nicht“ zeigt den nächsten).
Prüfungen: ./scripts/check – grün („all checks passed“, `# skipped 0`; imkerei 1570 Tests). `./scripts/browsercheck --flow imkerei/ernte` Exit 0 (4/4 grün).
Review-Punkte:
- UX 1 [mittel] Schnappschuss → `ForbiddenPage`/stille Lesefassung: behoben (Assistent und Ernte-Seite zeigen `harvest.offline`, Tests).
- UX 2 [niedrig] mehrere Entwürfe hinter „Jetzt nicht“: behoben (Zahl + Link zur Übersicht).
- Code 1 [niedrig] „(gelöscht)“ per Template-String: behoben (`harvest.deletedHive`).
- Code 2 [niedrig] `toKg` unbekannte Einheit als kg: behoben (`null`, zählt nicht).
- UI 1 [niedrig] eigener Ton für „über der Qualitätsgrenze“: nicht übernommen – optionale Gestaltung, keine Text-/Doku-Sache; Bedeutung steht schon über Symbol + Text.
Hinweise für Reviewer:
- Der Schnappschuss-Fall der Ernte-Seite tritt auf, wenn die Ernte noch lädt, der Stand aber nur aus dem Schnappschuss kommt (wechselndes Signal); lädt auch die Ernte nicht, greift wie bisher die Fehlerseite.
- Der Test simuliert das mit `fail['GET /api/apiaries/a1'] = 0` nach `bindTab` + `saveApiaries`.
