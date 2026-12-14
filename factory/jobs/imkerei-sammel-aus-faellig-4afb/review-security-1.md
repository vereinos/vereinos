# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- `?hives=` (`web/imkerei/src/pages/batch/batch-new.tsx`, `initialPicked`): Der Parameter filtert nur `round.hives`. Fremde, unbekannte, nicht aktive oder doppelte IDs fallen weg, bevor etwas in den Zustand kommt. `hiveIds` stammt weiter aus `order`, also aus der Runde, und nie roh aus der Adresse. Der Wert wird nicht als HTML gerendert und auch nicht in Pfade oder Abfragen eingesetzt. Es gibt keine Injection und keinen Weg, Fremd-IDs an den Server zu schicken. Der Server prüft beim Anlegen weiter über `accessCTE` (keine Backend-Änderung).
- Link-Bau (`planning.tsx`, `batchLink`): Die IDs kommen aus den eigenen Einträgen und sind mit `encodeURIComponent` kodiert. `apiaryId` stammt aus den Daten des Stands. Der Link ist relativ und bleibt im Modul, eine offene Weiterleitung gibt es nicht.
- Schreibrecht: Der Knopf erscheint nur bei `batch && canEdit`, und `canEdit` kommt in allen drei Aufrufern wie bisher aus `editHives(role)`. Der Hook läuft ohne `canEdit` nicht (`enabled`). Ein direkter Aufruf der Adresse zeigt weiter `ForbiddenPage` (`BatchNewPage`, unverändert). Die Durchsetzung bleibt auf dem Server.
- `useOfflineBatchReady` (`api/hooks.ts`): Der Hook liest nur über `offlineRound`/`offlineHives` die Schnappschüsse `round:<id>`/`hives:<id>` im an das Konto gebundenen Speicher (dieselben Leser wie die bestehende Offline-Stand-Seite). Er liest nur ohne Netz, holt nichts vom Server und schreibt nichts. Er liefert nur einen Wahrheitswert, und Fehler werden zu `false`.
- Datensparsamkeit: Es kommen keine neuen Schnappschüsse und keine neue Datenart dazu. In der Adresse stehen nur Volk-IDs, keine Namen oder Notizen. `/vos/records`, `/vos/export` und `/vos/erase` bleiben unberührt. Es gibt keine neuen Logs.
- Lieferkette: keine neuen Abhängigkeiten (`ClipboardList` stammt aus dem vorhandenen `lucide-react`).
- i18n-Texte: Die Platzhalter `{{group}}` werden nur mit übersetzten Gruppennamen gefüllt, Eingaben der Nutzer fließen nicht ein.
- Tests und E2E: Sie enthalten keine Geheimnisse und keine echten personenbezogenen Daten.
Urteil: OK
