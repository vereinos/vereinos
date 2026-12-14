## Runde 1
Status: FERTIG
Commits: e107cc6 Imkerei: share apiaries with helpers in the UI (2e)
Geändert:
- `web/imkerei/src/components/apiary-sharing.tsx` (neu): Abschnitt „Helfer“ (Halter: Liste, Rollen-`<select>`, Entfernen mit `ConfirmDialog`, Dialog „Helfer hinzufügen“ mit Suche, Radiogruppe ≤ 50, Rolle; Helfer: eigene Rolle und „Stand verlassen“); ohne Netz alles aus mit „Freigaben nur mit Netz.“
- `web/imkerei/src/pages/apiary-detail.tsx`: bindet `<ApiarySharing>` nur im Online-Zweig ein (ganz am Ende, nach dem Löschdialog des Stands, damit `flows.test.tsx` weiter den ersten `<dialog>` findet); Kopfkommentar angepasst.
- `web/imkerei/src/lib/api.ts`: `members`, `addMember`, `updateMember`, `removeMember`, `leaveApiary`, `directory` (nur ergänzt).
- `web/imkerei/src/types/index.ts`: `ApiaryMember`, `DirectoryEntry`.
- `web/imkerei/src/api/hooks.ts`: Schlüssel `keys.members`/`keys.directory`; `useMembers`, `useDirectory(enabled)` (beide `gcTime: 0`, `503` ohne Wiederholung), `useAddMember`/`useUpdateMember`/`useRemoveMember` (invalidieren Freigaben und `keys.apiaries`), `useLeaveApiary` (forgetApiary, Query-Cache des Stands entfernen, Liste invalidieren); `useApiary` ruft bei `404` `forgetApiary` (nur `.catch` am Abruf ergänzt).
- `web/imkerei/src/lib/offline.ts`: `forgetApiary(id)` – Stand aus `apiaries`, `round:`/`hives:`/`plan:`/`insp:`/`feed:` und `batch:`-Grundlagen ohne wartende Gruppe weg; wie `saveApiaries` nur bei `ownStore()`. `queue.ts` unberührt.
- `web/imkerei/src/locales/de.json`, `en.json`: Bereich `sharing.*` (nach `role` eingefügt, nicht am Dateiende, um Konflikte mit parallelen Jobs zu verringern).
- `web/imkerei/src/test/fake-server.ts`: `…/members`-Routen und `/api/directory`.
- `web/imkerei/src/sharing.test.tsx` (neu, 22 Tests): AK 1–8.
- `web/e2e/flows/imkerei/freigaben.spec.ts` (neu): Browserablauf nach AK 10.
- `modules/imkerei/README.md`: Statuszeile „Seit 2e …“ („Freigaben“ aus „Alles Weitere“ gestrichen), Absatz „Freigaben“ im Abschnitt Oberfläche (Anker `freigaben-oberflaeche`).
- `docs/browserpruefung.md`: Zeile `imkerei/freigaben`, Hinweis „Stand verlassen“ nur per vitest, Fokus/Escape-Satz ergänzt.
Prüfungen: ./scripts/check – grün (zweimal, ohne sporadische Fehler). ./scripts/browsercheck (alle Abläufe, 89 Tests, 310 s) – grün, Exit 0; Ordner `.cache/browsercheck/20261103T154526Z`. Im ersten Einzellauf von `imkerei/freigaben` war der Fokus nicht im Suchfeld (das Verzeichnis lädt erst nach dem Öffnen, `Modal` fokussiert vorher „Abbrechen“); behoben mit `autoFocus` am Suchfeld, vitest prüft es jetzt mit.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Hinweise (kein Befund) des neuen Ablaufs: Radioknöpfe 20 × 20 px (Ziel ist das ganze `<label>` mit `min-h-12`, gleiches Muster wie die Lager-Dialoge); axe „color-contrast ungeprüft“ im Dialog „Freigabe entfernen“ (Hintergrund hinter dem modalen Dialog, wie bei den übrigen `ConfirmDialog`s). „Zum Inhalt springen“/„Stände“ < 48 px sind alt.
- Spec sagt, das Verlassen stehe unter „Bekannte Befunde“. In `docs/browserpruefung.md` ist dieser Abschnitt ausschließlich für Einträge in `allow.ts` reserviert („nur für echte Befunde …“); deshalb steht der Hinweis unter „Was nicht geprüft wird“.
- `forgetApiary` schreibt wie `saveApiaries` nur, wenn der Tab das Konto gebunden hat (`ownStore`); der `apiaries`-Schnappschuss behält dabei seinen Zeitstempel.
- Nach dem Verlassen fragt die Seite den Stand nicht erneut ab (vitest prüft: genau ein `GET /api/apiaries/a1`), weil die Weiterleitung im selben Render-Schub wie das Entfernen aus dem Cache passiert.
- `useDirectory` wird in einer Unterkomponente aufgerufen, die nur bei offenem Dialog existiert; so fällt das Verzeichnis mit `gcTime: 0` nach dem Schließen aus dem Speicher.
- Bei `409`/`503` bleibt der Dialog mit Suche, Auswahl und Rolle offen; ein erneuter Versuch sendet dieselben Werte (vitest).
- `README.md`-Kopfzeile „Stand: Etappe 2d-iii“ habe ich bewusst nicht geändert (wurde zuletzt auch bei 2h/2g nicht mitgezogen; weniger Konfliktfläche mit den parallelen Jobs).

## Runde 2
Status: FERTIG
Commits: 3c67bbe Imkerei: show loading line for apiary shares, wrap leave cleanup
Geändert:
- `web/imkerei/src/components/apiary-sharing.tsx`: Während die Freigaben-Liste zum ersten Mal lädt, zeigt der Abschnitt „Helfer“ die Überschrift und `state.loading` („Wird geladen …“) als `role="status"`, so wie der Hinzufügen-Dialog. Bisher blieb die Fläche leer.
- `web/imkerei/src/api/hooks.ts`: In `useLeaveApiary` stehen die zu entfernenden Query-Schlüssel jetzt als Liste `gone`, je Schlüssel eine Zeile, statt in einer langen `for`-Zeile.
- `web/imkerei/src/sharing.test.tsx`: Neuer Test „shows a loading line while the shares are on their way“. Er hält `GET /api/apiaries/a1/members` zurück, prüft den Lade-Hinweis, gibt die Antwort frei und prüft, dass danach die Liste statt des Hinweises erscheint. Muster wie in `batch.test.tsx`.
Prüfungen: `./scripts/check` grün im ersten Lauf. `./scripts/browsercheck --flow imkerei/freigaben` grün (Exit 0, 4/4 Projekte, 0 Befunde, Bericht `.cache/browsercheck/20261103T155755Z`). vitest `src/sharing.test.tsx` 23/23.
Review-Punkte:
- UX 1 (niedrig, Lade-Hinweis): behoben. Das weicht bewusst von der Spec-Zeile ab, nach der der Abschnitt erst mit geladener Liste erscheint. Der Auftrag dieser Runde verlangt den Hinweis. Für Rollen ohne Verwaltung erscheint weiterhin nichts, und es wird auch nichts geladen.
- Code (Stilfrage, lange `for`-Zeile): behoben.
- UX 2 (Radioknöpfe 20×20 px) und UX 3 (axe-Kontrast im `ConfirmDialog`): nicht geändert. Beides sind modulweite Muster, und der Auftrag schließt sie für diese Runde aus.
Hinweise für Reviewer: Der Lade-Zustand verwendet denselben `titleId`/`aria-labelledby` wie die geladene Ansicht. Die Überschrift springt also nicht. Zusätzlich angekündigt wird nur der Status-Text.
