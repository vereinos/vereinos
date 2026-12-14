# Code-Review Runde 3
Prüfungen: ./scripts/check – grün
Geprüft: Commit 936e4e56 (nur Oberfläche, kein Go-Code).

## Bewertung
- Ursache stimmt: `useChange` wartet im Hook-`onSuccess` auf `invalidateQueries`. `key={updated_at}` hängt ClubForm neu ein, und das Spender-Detail wird nach dem Löschen zu „nicht gefunden“. `mutate(..., { onSuccess })` ruft die Aufruf-Callbacks nur bei einem Observer mit Listenern auf. `mutateAsync` hängt an der Mutation selbst und erfüllt sich auch nach dem Unmount.
- Lösung korrekt:
  - Settings: `.then(ok, fail)` hat beide Zweige, es gibt keine unbehandelte Ablehnung. `onSaved` ist `setMessage` der weiter eingehängten SettingsPage.
  - Spender löschen: Die Ablehnung wird bewusst geschluckt, der Fehler steht über `remove.error` im Dialog. `navigate` aus der ausgehängten Komponente funktioniert; der Test belegt es mit `app.path() === '/donors'`.
  - Doppeltes Absenden: `save.isPending` und `disabled` schützen weiter. Nach dem Neu-Einhängen ist der Zustand der neuen ClubForm frisch und nicht mehr „pending“. Ein zweites Absenden in diesem kurzen Fenster ist theoretisch möglich, aber harmlos: gleiche Daten, letzter Schreibvorgang gewinnt.
  - `unknown_role`: Der Fehler kommt ohne Neuladen, also ohne Unmount. `focusFirstError` läuft in der Ablehnung als Mikrotask nach dem Zustandswechsel. Das ist eher später als der frühere `onError`-Aufruf und deshalb nicht schlechter.
- Tests stellen das Rennen nach: `holdOnly` hält gezielt `GET /api/settings/mail` bzw. `GET /api/donors`. Die Tests warten zuerst auf den Zwischenzustand (neue Einstellungen sichtbar bzw. Spender „nicht gefunden“) und geben erst dann frei. Laut Build waren beide vor dem Fix rot. `holdOnly` ist klein und räumt das Gate bei Freigabe auf.
- Andere Stellen in web/spenden/src, geprüft per `grep mutate(`:
  - Weitere `mutate(..., {onSuccess})`-Aufrufe: donor-dialog (2×), cancel-dialog, revoke-dialog, donation-dialog, Bescheid anlegen und löschen in settings.tsx.
  - Deren Host wird beim Neuladen nicht ausgehängt, weil er nicht an den Daten hängt. Das einzige `key=` auf Daten ist `settings.tsx:110`. Die Dialoge hängen an Seiten mit bereits vorhandenen Daten (`list.isPending` nur beim ersten Laden).
  - setup.tsx nutzt kein `useChange`.
  - Die Einschätzung des Builders trifft zu.

## Befunde
1. [niedrig] web/spenden/src/api/hooks.ts:114 – Die Falle bleibt strukturell bestehen: Jeder künftige `mutate(..., {onSuccess})` auf einer Komponente, die durch die Invalidierung ausgehängt wird, verliert still sein Feedback. → Kurzer Hinweis am Kommentar von `useChange` („Aufruf-Callbacks gehen verloren, wenn die Komponente durch das Neuladen ausgehängt wird; dann `mutateAsync`“). Kein Blocker.
2. [niedrig] web/spenden/src/pages/settings.tsx:138 – Die Promise-Kette hat kein `void`. Der Rest der Datei markiert bewusst ignorierte Promises mit `void` (donor.tsx tut es). → Der Konsistenz halber `void` davorsetzen, falls die Lint-Regel `no-floating-promises` aktiv ist; ein Fehler ist es nicht.

Urteil: OK
