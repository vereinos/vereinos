# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (laut Job-Angabe, nicht erneut gestartet)

## Befunde
1. [niedrig] `web/imkerei/src/components/queue-status.tsx:9` – Kommentar/Build.md-Notiz „Live-Region bleibt“ ist etwas irreführend: Durch `empty:hidden` wird der `aria-live`-Container, solange `here` (Pfad `/queue`) zutrifft, leer und damit per CSS versteckt, verschwindet also für Screenreader aus dem Accessibility-Tree wie bei `parts.length === 0`. Für das Akzeptanzkriterium „Chip nicht auf /queue anzeigen“ unschädlich (auf der Seite selbst sieht man die Einträge ohnehin), aber der Kommentar/Build-Eintrag suggeriert, die Live-Region bleibe aktiv während man auf /queue ist. → Kommentar präzisieren oder Build-Eintrag entsprechend anpassen; kein Code-Fix nötig.

## Prüfung gegen Spec/Build.md
- Punkt 1 (Rolle in `useKeepHives`/`useKeepPlans`): `useKeepable` in `hooks.ts` prüft `editHives` zentral, `apiary-detail.tsx` verzichtet jetzt auf die doppelte Prüfung; neue vitest-Fälle in `batch-offline.test.tsx` belegen VIEWER (keine Schnappschüsse über Direktlink) und EDITOR (weiterhin `feed:`/`hives:`/`insp:`) – deckt das Akzeptanzkriterium 1 ab.
- Punkt 2 (`/vos/records` offline-queue Text): `vos.go`/`vos_test.go` – „die eigenen Futtersorten“ korrekt zu „die Futtersorten je Stand (am eigenen Stand die eigenen, am fremden die der Halterin oder des Halters; auch archivierte)“ geändert, fehlendes „und“/„and“ vor „der offenen Sammel-Durchsichten“/„the open batch inspections“ ergänzt; Test prüft beide Sprachen und beide Stellen.
- Punkt 3 (`/queue`): Ladehinweis `role="status"` in `EditConflict` während `load()` (mit Test, der die Antwort zurückhält und die Reihenfolge Hinweis→Dialog prüft); Chip in `queue-status.tsx` per `useLocation` auf `/queue` unterdrückt (Tests `offline.test.tsx`, `offline.spec.ts` angepasst, prüfen jetzt „kein Chip“ statt der zuvor trivialen Prüfung); `discardGroupText` in zwei kurze Sätze geteilt (de/en, Test aktualisiert).
- Punkt 4 (gesperrte Bearbeiten-Seite): Link zurück zur Durchsicht (`locked`/`lockedNew`, nicht-fremd) bzw. zum Volk (`foreign` + `unsent`, da die neue Durchsicht einem anderen Konto gehört und für dieses Gerät/Konto nicht erreichbar ist) – durch `edit-offline.test.tsx` und `unsent-offline.test.tsx` für alle drei Fälle (locked, foreign, lockedNew) abgedeckt.
- Punkt 5 (Hilfsfunktion `entriesOwner`): doppelten Ternary in `editState` und `useQueuedCreate` zusammengeführt; Kommentar zum Ternary in `go` (`test/helpers.tsx`) erläutert, warum beide Zweige gleich sind.
- Punkt 6 (Texte prüfen): laut Build.md geprüft, bewusst nicht geändert, mit nachvollziehbarer Begründung (Konsistenz mit bestehenden Formulierungen) – im Umfang der Spec, da nur „anpassen, wenn klar besser“ gefordert war.

## Einfachheit/Stabilität/Ressourcen
- `useKeepable` nutzt die bereits geladene `useApiary`-Query (gleicher Query-Key wie in den aufrufenden Seiten), erzeugt also keinen zusätzlichen Request – nachvollziehbar in den Hinweisen für Reviewer belegt.
- Der zur Laufzeit entstehende Importzyklus `hooks.ts` ↔ `lib/permissions.ts` ist nur auf Funktionsebene (kein Modul-Top-Level-Zugriff) und damit unkritisch; keine neue Abhängigkeit eingeführt.
- Keine toten Codepfade, keine neuen Abhängigkeiten, Diff bleibt klein und auf den Job-Umfang beschränkt (kein Backend außer dem Text in `vos.go`, keine neuen Offline-Features).

## Tests
- Alle geänderten/neuen Verhalten sind durch vitest abgedeckt (Rollen-Gate, Chip-Unterdrückung, Ladehinweis, Rücklinks, Gruppentext) und prüfen beobachtbares Verhalten (sichtbarer Text, Attribute wie `href`, IndexedDB-Inhalt), nicht Implementierungsdetails.
- Der E2E-Flow `offline.spec.ts` wurde so angepasst, dass die „kein Chip“-Prüfung nicht trivial erfüllt ist (vorher wäre sie es nach Netz-Wiederkehr ohnehin gewesen).

Urteil: OK
