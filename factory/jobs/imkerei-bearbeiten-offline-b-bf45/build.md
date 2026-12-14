## Runde 1
Status: FERTIG
Commits: db5ea59 imkerei: view and edit waiting new inspections on the device
Geändert:
- `web/imkerei/src/lib/queue.ts`: `replaceCreate(id, body, label)` unter `withSyncLock` – ersetzt den `body` des wartenden `inspection.create` (`{...neu, id, hiveId}`), `'replaced' | 'conflict' | 'gone'`.
- `web/imkerei/src/lib/insp-local.ts`: `createdInspection(entry)` (ohne `score`, Verfasser `null`, Aktionen `${id}-${i}`, `offlineAt = createdAt`, `unsent: true`, fehlende Beobachtungen `null`), `isCreateOf`, `unsentInspection`; `localInspection` prüft zuerst die wartenden `inspection.create`, `localInspections` listet sie mit (nicht `batch.inspect`).
- `web/imkerei/src/api/hooks.ts`: `useInspection` liefert eine wartende neue Durchsicht ohne Request (auch mit Netz), Schlüssel ändern sich mit dem Zustand des Eintrags (`editState` erweitert); neu `useReplaceCreate` (danach `syncNow({added:true})`) und `useQueuedCreate` (liest den Eintrag für „Neu erfassen“ einmal); `useSubmit` macht nach einem wartenden `inspection.create` die Durchsichten ungültig, damit „Letzte Durchsichten“ sie sofort zeigt.
- `web/imkerei/src/pages/inspection-detail.tsx`: bei `unsent` „Noch nicht übertragen – nur auf diesem Gerät gespeichert.“ statt `SnapshotHint`; Marke, „Bearbeiten“ ab `editHives`, ohne „Löschen“/Verfasser (bestehende Logik für `local`).
- `web/imkerei/src/pages/inspection-form.tsx`: `InspectionEditPage` speichert bei `unsent` über `replaceCreate` (nie `PATCH`); `'replaced'` → Detailseite mit `editQueued`, `'conflict'` → Sperre mit eigenem Text (`lockedNew`) und Link `/queue`, `'gone'` → Hinweis (`role="status"`), Durchsicht wird neu vom Server geladen, Formular neu ohne alte Eingabe. `InspectionCreatePage` liest Router-State `{from}`, belegt das Formular über `prefill` vor (Datum, Notizen, Beobachtungen, Aktionen; Wetter wird mitgeschickt), sendet neuen Befehl mit neuer Kennung und verwirft danach den alten Eintrag; fehlt er, bleibt das Formular leer.
- `web/imkerei/src/pages/queue.tsx`: „Neu erfassen“ bei `inspection.create` → `/hives/:hiveId/inspections/create` mit `{from: entry.id}`; andere Arten unverändert.
- `web/imkerei/src/pages/hive-detail.tsx`: Liste aus `localInspections` enthält die wartenden neuen; `SnapshotHint` nur nach einem echten Schnappschuss.
- `web/imkerei/src/locales/{de,en}.json`: `inspection.offline.unsent`, `.lockedNew`, `.gone`, `inspection.prefilled`.
- `web/imkerei/src/unsent-offline.test.tsx`: neue vitest-Datei (AK 1–5).
- `web/e2e/flows/imkerei/bearbeiten-offline.spec.ts`: Ablauf 3 „Wartende neue Durchsicht ohne Netz bearbeiten“.
- `modules/imkerei/README.md`, `docs/browserpruefung.md`: Doku („Wartende neue Durchsichten“, `/queue`-Zeile, Ablauf 3).

Prüfungen:
- `./scripts/check` – grün (Exit 0; imkerei 680 Tests).
- `./scripts/browsercheck --flow imkerei/bearbeiten-offline` – grün (Exit 0), `.cache/browsercheck/20261103T101858Z/report.md` im Worktree.
- `./scripts/browsercheck` komplett – grün (Exit 0, alle Abläufe inkl. `volk-offline`, `offline`, `grundablauf`), Bericht: `/home/[geschwärzt]/vereinos/.worktrees/imkerei-bearbeiten-offline-b-bf45/.cache/browsercheck/20261103T102039Z/report.md`.

Review-Punkte: – (Runde 1)

Abweichungen / Entscheidungen:
- `replaceCreate` behandelt einen Eintrag im Zustand `sending` wie `waiting`: unter dem Sync-Lock sendet kein Lauf, `sending` kann dann nur von einem geschlossenen Tab stammen (initQueue setzt es ohnehin zurück).
- Beim Bearbeiten einer wartenden neuen Durchsicht ersetzt der neue `body` den alten ganz. Damit unveränderte Aktionen und das Wetter der Runde nicht verloren gehen, schickt das Formular die Aktionen immer mit (`toActionInput`) und übernimmt `temperature`/`weatherConditions`.
- Zusatztext `inspection.prefilled` im vorbelegten Formular (nicht in der Spec), damit klar ist, dass der alte Eintrag nach dem Speichern verschwindet; `lockedNew` statt des Textes aus c-ii-a, weil „anderswo geändert“ bei einem abgelehnten `POST` (403/404/409) nicht stimmt.
- Im Fall `'gone'` zeigt die Seite kurz „Laden“, bis die Durchsicht vom Server kommt, dann das Formular mit dem Server-Stand und dem Hinweis.

Hinweise für Reviewer:
- `useInspection` fragt zuerst `unsentInspection` (IndexedDB) ab, erst danach den Server – Reihenfolge wichtig für AK 4.
- `useQueuedCreate` (`staleTime: Infinity`, `gcTime: 0`) hält die Vorbelegung, auch nachdem `discard` den Eintrag entfernt hat.

## Runde 2
Status: FERTIG
Commits: 7013477 imkerei: show and edit waiting new inspections of own account only
Geändert:
- `web/imkerei/src/lib/queue.ts`: gebundenes Konto liegt jetzt hier (`setBoundAccount`/`boundAccount`, benachrichtigt die Queue-Abonnenten), neu `ownEntries()` = `boundAccount() !== null && !wrongAccount && meta.account === boundAccount()`; `replaceCreate` prüft das unter dem Sync-Lock und gibt sonst `'foreign'` zurück, ohne etwas zu ändern (`ReplaceOutcome`).
- `web/imkerei/src/lib/sync.ts`: nutzt `setBoundAccount`/`boundAccount` aus queue.ts und exportiert `boundAccount` weiter (gleiche API); der Umzug vermeidet einen Importzyklus sync → insp-local → sync.
- `web/imkerei/src/lib/insp-local.ts`: `unsentInspection`, `localInspection` und `localInspections` nehmen wartende `inspection.create` nur über `ownCreates()` (leer, wenn `ownEntries()` falsch) – dann fragt `useInspection` den Server.
- `web/imkerei/src/api/hooks.ts`: Abfrageschlüssel (`editState`) enthalten jetzt auch den Kontozustand (`!` bei wrongAccount, gebundenes Konto oder `-`), damit nach einem 412 bzw. `accountUnbound` nicht der zwischengespeicherte lokale Stand stehen bleibt; `useReplaceCreate` macht bei `'foreign'` nichts ungültig.
- `web/imkerei/src/pages/inspection-form.tsx`: Ergebnis `'foreign'` → Hinweis statt Formular mit Link „Zur Warteschlange“.
- `web/imkerei/src/locales/{de,en}.json`: `inspection.offline.foreign` („Die Einträge auf diesem Gerät gehören zu einem anderen Konto. Deine Änderung wurde nicht gespeichert. Mehr dazu in der Warteschlange.“).
- `web/imkerei/src/unsent-offline.test.tsx`: Block „entries of another account“ – je für wrongAccount, accountUnbound und fremdes Konto im Speicher: Durchsicht wird nicht gezeigt, `replaceCreate` liefert `'foreign'` ohne Änderung; Detailseite fragt nach einem 412 den Server und zeigt nichts mehr vom wartenden Eintrag; Bearbeiten-Seite zeigt den Hinweis, wenn das Konto vor dem Speichern wechselte.
Prüfungen: ./scripts/check – grün (Exit 0). `./scripts/browsercheck --flow imkerei/bearbeiten-offline` – grün (Exit 0), `.cache/browsercheck/20261103T103028Z` im Worktree.
Review-Punkte:
- Security 1 (Lesen ohne Kontobindung): behoben (`ownEntries` in `unsentInspection`/`localInspection`/`localInspections`, Schlüssel mit Kontozustand, vitest).
- Security 2 (`replaceCreate` ohne Kontoprüfung): behoben (Prüfung unter dem Lock, `'foreign'`, Hinweis auf der Bearbeiten-Seite, vitest).
- Niedrige Hinweise aus Code/UI/UX: nicht übernommen – alle als „keine Änderung nötig“ bzw. bestehendes Muster markiert, Textänderung an `inspection.prefilled` nicht trivial genug für diese Runde.
Hinweise für Reviewer:
- `ownEntries` gilt nur für die Anzeige/Änderung wartender neuer Durchsichten; gespeicherte Schnappschüsse (`insp:`) und die Projektion wartender Änderungen darauf sind unverändert (Bestand aus c-ii-a).
- `setBoundAccount` ruft `setQueueState({})`, damit auch `accountUnbound` die Seiten neu rendern lässt.

## Runde 3
Status: FERTIG
Commits: e014735 imkerei: prefill and discard "Neu erfassen" for own account only
Geändert:
- `web/imkerei/src/api/hooks.ts`: `useQueuedCreate` liest den abgelehnten Eintrag nur, wenn `ownEntries()` gilt (sonst `null`); der Abfrageschlüssel enthält den Kontozustand wie `editState` (`!`, gebundenes Konto oder `-`), damit nach einem 412 neu (leer) gelesen wird.
- `web/imkerei/src/pages/inspection-form.tsx`: `discard(prefill.id)` nach dem Speichern nur, wenn `ownEntries()` zu diesem Zeitpunkt noch gilt; der Eintrag eines anderen Kontos bleibt.
- `web/imkerei/src/test/helpers.tsx`: `go` nimmt auch eine Zahl (Zurück/Vor im Verlauf), für den Ablauf aus dem Review.
- `web/imkerei/src/unsent-offline.test.tsx`: zwei Tests – „Neu erfassen“, Zurück, 412 (`wrongAccount`), Vor: Formular leer, ohne „Vorbelegt“, Speichern lässt den alten Eintrag stehen; Store wechselt das Konto, während das vorbelegte Formular offen ist: POST geht, alter Eintrag bleibt. Beide schlagen ohne den Fix fehl (gegengeprüft).
Prüfungen: ./scripts/check – grün (Exit 0; imkerei 690 Tests). Keine Browserprüfung (laut Auftrag nur vitest).
Review-Punkte:
- Security 2/1 (niedrig, `useQueuedCreate` ohne `ownEntries`): behoben (Prüfung im `queryFn`, Kontozustand im Schlüssel, `discard` nur bei eigenem Konto, vitest).
Hinweise für Reviewer:
- Der 412 wird im ersten Test über `setQueueState({ paused: true, wrongAccount: true })` nachgestellt (genau das setzt `run()` in `lib/sync.ts` bei `'account'`); ein echter Lauf schickt nichts, weil der abgelehnte Eintrag die Gruppe sperrt.
- Wechselt der Kontozustand bei offenem Formular, lädt `useQueuedCreate` neu und das Formular startet leer (Eingaben gehen verloren) – gewollt, der Fall betrifft nur Kontowechsel.
