# Imkerei Etappe 2e: Oberfläche Freigaben

## Ziel
Halterinnen und Halter können einen Stand heute nur über die API für Helfer freigeben (Backend seit 1b). Danach geben sie ihn in der Oberfläche frei: Helfer aus dem Mitgliederverzeichnis wählen, Rolle ändern, Freigabe entfernen. Helfer können einen fremden Stand selbst verlassen, und nach Entzug oder Verlassen verschwinden die Offline-Kopien des Stands vom Gerät.

## Umfang
Kein Backend-Code, keine Migration: Die Endpunkte reichen (`GET/POST /api/apiaries/{id}/members`, `PATCH/DELETE …/members/{memberId}`, `DELETE …/members/me`, `GET /api/directory`, Fehler `409`/`503 directory_unavailable`, siehe `modules/imkerei/README.md#freigaben`).
- `web/imkerei/src/lib/api.ts`: `members`, `addMember`, `updateMember`, `removeMember`, `leaveApiary`, `directory`; Typen `ApiaryMember`, `DirectoryEntry` in `src/types`.
- `web/imkerei/src/api/hooks.ts`: `useMembers(apiaryId)` (Schlüssel `['apiary-members', id]`), `useDirectory(enabled)` (`['directory']`, erst wenn der Dialog offen ist), beide `gcTime: 0`, nie auf dem Gerät; Mutationen invalidieren `['apiary-members', id]` und `keys.apiaries`. `useLeaveApiary(id)`: nach Erfolg `forgetApiary(id)`, Query-Cache des Stands entfernen, `keys.apiaries` invalidieren.
- `useApiary`: antwortet der Server mit `404` (Stand nicht mehr erreichbar), ruft der Hook `forgetApiary(id)` auf.
- `web/imkerei/src/lib/offline.ts`: neue Funktion `forgetApiary(id)` – entfernt den Stand aus dem `APIARIES`-Schnappschuss und löscht `round:`, `hives:`, `plan:`, `insp:`, `feed:` des Stands sowie `batch:`-Grundlagen des Stands, deren Gruppe nicht wartet (gleiche Regel wie `saveApiaries`). `queue.ts` wird nicht angefasst.
- Neue Komponente `web/imkerei/src/components/apiary-sharing.tsx` (nach Stockkarte `sharing-tab`, als Abschnitt „Helfer“ statt Tab), eingebunden in `pages/apiary-detail.tsx` (nur Online-Ansicht, nicht im Schnappschuss-Zweig):
  - Halter (`manageApiary(role)`): Liste der Freigaben (Name, sonst „Unbekannte Person“; Rolle; „seit <Datum>“), leer: „Noch keine Helfer.“ Je Zeile Rollenwahl (natives `<select>` „Ansehen“/„Bearbeiten“, speichert sofort, Statusmeldung per `aria-live`) und „Entfernen“ mit `ConfirmDialog`.
  - „Helfer hinzufügen“ öffnet `Modal`: Suchfeld (filtert lokal nach Name, ohne Groß-/Kleinschreibung), Radiogruppe der Personen ohne bereits freigegebene (höchstens 50 sichtbar, sonst Hinweis „Suche eingrenzen“), Rolle als Radiogruppe (Vorgabe „Ansehen“), „Hinzufügen“/„Abbrechen“. `503` → „Das Mitgliederverzeichnis ist gerade nicht erreichbar. Bitte später erneut versuchen.“; `409` → „Diese Person hat schon eine Freigabe.“; leeres Verzeichnis → „Keine weiteren Mitglieder im Verzeichnis.“
  - Helfer (`isShared`): Hinweis mit eigener Rolle und Knopf „Stand verlassen“ (`ConfirmDialog`, Text: Zugriff endet sofort, Offline-Kopien auf diesem Gerät werden gelöscht, wieder hinzufügen kann nur die Halterin/der Halter); danach Weiterleitung nach `/apiaries`. Braucht nur das Recht „lesen“.
- Ohne Netz: alle Schreibknöpfe aus mit `useOfflineReason()` (kein `queue`), Text „Freigaben nur mit Netz.“; der Abschnitt erscheint nur, wenn die Liste geladen ist, sonst Fehler mit „Erneut versuchen“.
- i18n `locales/de.json` + `en.json` (Bereich `sharing.*`), Tests (vitest), `modules/imkerei/README.md` (Statuszeile „Seit 2e …“, Abschnitt Oberfläche), `docs/browserpruefung.md` und `web/e2e/flows/imkerei/freigaben.spec.ts`.

## Nicht im Umfang
Annahme einer Freigabe mit Benachrichtigung, Eigentum übertragen, Verzeichnis-Client nach `sdk/` (alle aus „Folgen aus imkerei-helfer-1745“, brauchen Entscheidungen bzw. Backend). Freigaben ohne Netz/Warteschlange. Änderungen an `queue.ts` (Kontobindung), Startseite (2f-i), Stand-Formular/CSP (2h-iii-b). Anzeige der Halterin/des Halters beim Helfer (kein Endpunkt).

## Akzeptanzkriterien
1. Halter sieht am eigenen Stand den Abschnitt „Helfer“ mit allen gültigen Freigaben; Helfer und Personen ohne Recht „schreiben“ sehen keine Verwaltung (vitest mit `me.rights`).
2. Hinzufügen: Dialog lädt `/api/directory` erst beim Öffnen, blendet schon Freigegebene aus, filtert per Suche, sendet `{userId, role}`; danach steht die Person in der Liste (vitest).
3. Rollenwechsel sendet `PATCH {role}` und zeigt die neue Rolle; Entfernen erst nach Bestätigung, `DELETE …/members/{id}` (vitest).
4. `503` und `409` zeigen die Texte aus „Umfang“; das Formular bleibt erhalten (vitest).
5. Ohne Netz sind Hinzufügen, Rollenwahl, Entfernen und Verlassen aus und per `aria-describedby` begründet; es wird nichts in die Warteschlange gelegt (vitest).
6. Helfer verlässt den Stand: `DELETE …/members/me`, danach enthält der Gerätespeicher keine Schlüssel `round:`/`hives:`/`plan:`/`insp:`/`feed:` dieses Stands und der Stand fehlt in `offlineApiaries()`; Weiterleitung nach `/apiaries` (vitest).
7. Entzug durch die Halterin: Der nächste Online-Abruf der Stand-Liste löscht die Kopien (bestehendes `saveApiaries`, Test „goes with its apiary“ deckt es ab); zusätzlich löscht ein `404` von `GET /api/apiaries/{id}` sie sofort (neuer vitest). Rollenwechsel EDITOR→VIEWER: nach dem Listenabruf zeigt der Schnappschuss `VIEWER`, ohne Netz gibt es keine Schreibknöpfe (vitest mit `saveApiaries`).
8. Freigaben-Liste und Verzeichnis landen nie im Gerätespeicher (vitest: `snapshotKeys()` unverändert nach Öffnen des Dialogs).
9. Alle Texte in de und en (`i18n.test.tsx` grün), keine festen Farben (`no-fixed-colors.test.ts`).
10. Browserablauf `imkerei/freigaben`: Stand anlegen → „Helfer hinzufügen“ → „Bernd Bienenfreund“ als „Ansehen“ → Rolle „Bearbeiten“ → Netz aus: Knöpfe aus mit Begründung → Netz an → „Entfernen“ (Dialog: Fokus auf „Abbrechen“, Escape schließt) → Liste leer. 360 px/Desktop, hell/dunkel, axe ohne neue Befunde. Verlassen ist nur per vitest geprüft (Testkern hat eine Person), das steht unter „Bekannte Befunde“.

## Sicherheit & Datenschutz
Rechte prüft der Server; die Oberfläche blendet nur aus (`manageApiary`, Verlassen nur bei `isShared`). Namen aus dem Verzeichnis und die Freigaben (pseudonymes `userId`) bleiben nur im Speicher (`gcTime: 0`), nie in IndexedDB, Logs oder Fehlermeldungen. Neue Datenart auf dem Gerät gibt es nicht; der Gerätespeicher wird nur verkleinert. Kein Zugriff auf Kern-Pakete, nur Modul-API.

## Bedienung
Kein Assistent (ein kurzer Dialog, wie andere Dialoge im Modul); deshalb kein „Später“/„Jetzt nicht“. Material-3-Tokens und `Button` aus `web/ui`, `Modal`/`ConfirmDialog` aus dem Modul, Zielgrößen ≥ 48 px, alle Texte über i18n (de + en).

## Vorbild
Stockkarte `sharing-tab`: Liste mit Rollenwahl und Entfernen, Hinzufügen-Dialog. Übernommen ohne E-Mail-Einladung und ohne Annahme (Auswahl aus dem Verzeichnis, gilt sofort).

## Später
Annahme mit Benachrichtigung über den Kern, Eigentum übertragen, gemeinsamer Verzeichnis-Client in `sdk/` (Backlog „Folgen aus imkerei-helfer-1745“); Name der Halterin/des Halters beim Helfer anzeigen; Abgleich wartender Offline-Einträge eines entzogenen Stands in der Warteschlange.
