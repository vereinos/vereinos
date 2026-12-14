# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (Exit 0; gofmt, vet, Go-Tests, Modul-Manifeste, shellcheck, typecheck, vitest 24 Dateien/621 Tests imkerei, report/allow-Tests grün)

## Befunde
1. [niedrig] `web/imkerei/src/pages/hive-detail.tsx:180` – `onQuickCheck` nutzt `hiveName` (aus `hive.data?.name`) für die Ansage, das zum Zeitpunkt des Schnellkontroll-Callbacks bereits sicher gesetzt ist; keine funktionale Auswirkung, nur als Hinweis für künftige Refactorings (Typ erlaubt `undefined`, `t()` interpoliert dann `undefined`). Kein Handlungsbedarf, da praktisch nicht erreichbar.
2. [niedrig] Abweichungen aus `build.md` sind nachvollziehbar begründet (Knopf-Text „Durchsicht erfassen“ statt „anlegen“ bleibt konsistent mit dem Online-Pfad; eigener i18n-Schlüssel für die Schnellkontroll-Ansage; `['hives', id, 'form']` als neuer Query-Key mit dokumentierter Invalidierung über Präfix/`useReplaceBoxes`). Keine der Abweichungen widerspricht der Spec inhaltlich.

## Prüfung gegen Akzeptanzkriterien
1–8 sind durch `hive-offline.test.tsx` (Verhalten, nicht Implementierung) abgedeckt; stichprobenhaft gelesen: `offlineHiveById` (lib/offline.ts:287-295) durchsucht alle `hives:*`, gibt `null` bei unbekanntem Volk/abgelaufenem Schnappschuss, liefert nur die fünf Felder plus leere Bewertung und `offlineAt` (minimalHive). `useFormHive` (api/hooks.ts:297-311) fällt ohne `apiaryId` auf `offlineHiveById` zurück und schreibt unter `keys.formHive`, nie unter `keys.hive` – das Bearbeiten-Formular bleibt bei der Fehleransicht (AK 7, Test Zeile 176). Die Volk-Seite ohne Netz (hive-detail.tsx:106-146) zeigt Name/Status/SnapshotHint/Knöpfe/Warteschlangen-Link/Hinweis, keine Durchsicht-Liste, Zargen, Bearbeiten. `InspectionCreatePage` sendet `inspection.create` mit `{hiveId, hiveName, apiaryName}` als Ziel und navigiert bei `queued` zur Volk-Seite mit Ansage (AK 3, 4). Die Stand-Seite zeigt die Völker-Liste nur bei `editHives` und vorhandenem Schnappschuss (apiary-detail.tsx, AK 8). Die Doku (README, `/vos/records`, `docs/browserpruefung.md`) wurde konsistent ergänzt, keine Logikänderung in `vos.go` (nur Texte).

## Einfachheit, Stabilität, Ressourcen, Konventionen
- Keine neuen Abhängigkeiten, keine neuen Datenarten; Modulgrenzen eingehalten (`web/imkerei` und Doku).
- `offlineHiveById` iteriert über `snapshotKeys()`, keine künstliche Begrenzung – nachvollziehbar begründet (Anzahl ist durch `saveApiaries`/`refreshRounds`/`useKeepHives` ohnehin begrenzt), kein unbegrenztes Wachstum ersichtlich.
- `useKeepHives` lädt nur bei `navigator.onLine` und ohne Polling (Event-getrieben über Komponenten-Mount/Apiary-Wechsel).
- Rechte werden weiterhin serverseitig geprüft; der Schnappschuss steuert nur die Anzeige.
- Keine IDs in Anzeige/Konsole; `role="status"`/`aria-live` für Ansagen vorhanden; i18n-Texte in de/en ergänzt (durch i18n-Test grün bestätigt).

Urteil: OK
