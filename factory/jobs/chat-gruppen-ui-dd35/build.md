## Runde 1
Status: FERTIG
Commits: 2877484 chat: create and manage plain groups in the UI
Geändert:
- `web/chat/src/lib/api.ts`: `createGroup`, `updateGroup`, `addMember`, `removeMember` (Subject URL-kodiert).
- `web/chat/src/lib/chat.ts`: Store-Methoden dazu; Ergebnis per `upsert` in die Liste, eigenes Verlassen → `forget(id)`; `403 forbidden` lädt die Liste neu, `404` vergisst die Gruppe (beim Entfernen einer *anderen* Person nur Liste neu laden, weil der Server dort auch `404` gibt, wenn die Person schon weg ist); `nothing_to_change` gilt als Erfolg.
- `web/chat/src/components/new-group.tsx` (neu): `/neu/gruppe`, ein Formular mit Name/Beschreibung/Personen (Kästchen, entfernbare Chips), Hinweis zum Verlauf, Fehler `unknown_subject` (Verzeichnis neu laden, Auswahl auf noch vorhandene Personen beschränkt), `directory_unavailable`/`rate_limited`/`network`/sonst; Eingaben bleiben stehen.
- `web/chat/src/components/group-info.tsx`: Bearbeiten an Ort und Stelle (PATCH nur mit Geändertem, nichts geändert → kein Aufruf), „Mitglieder hinzufügen“, „Entfernen“ je Mitglied mit Dialog, „Gruppe verlassen“ mit Text je Fall (letztes Mitglied / einzige Leitung / sonst), Liveregion, Fehler `role="alert"`; Rollengruppen unverändert ohne Aktionen. `GroupMissing`, `leads`, `infoErrorKey` für die Unterseite.
- `web/chat/src/components/add-members.tsx` (neu): `/c/:id/info/neu`, Personensuche ohne Mitglieder und sich selbst, Klick fügt hinzu, Liveregion, danach Fokus ins Suchfeld (bzw. Überschrift); Nicht-Leitung sieht nur einen Hinweis; Rollengruppe → zurück zur Gruppeninfo.
- `web/chat/src/components/confirm-dialog.tsx` (neu): natives `<dialog>` nach dem Muster der Imkerei, Fokus auf „Abbrechen“, Escape (`cancel`) schließt, Fokus zurück auf den Auslöser oder (wenn der weg ist) auf `fallback`; Bestätigen mit `destructive` (= error-Tokens).
- `web/chat/src/components/people.tsx` (neu): gemeinsame Personensuche (`usePeopleSearch`, `PeopleSearchField`, Falten von Groß-/Kleinschreibung und Akzenten) für `/neu`, `/neu/gruppe`, `/c/:id/info/neu`.
- `web/chat/src/components/errors.ts` (neu): Schlüssel für Formularfehler; `rate_limited`/`network` aus `errors.roleGroup` nach `errors.form` verschoben (gleiche Texte), dazu `errors.form.directory_unavailable`.
- `web/chat/src/components/new-conversation.tsx`: Eintrag „Neue Gruppe“ immer, „Gruppe für eine Rolle“ wie bisher (jetzt mit `BadgeCheck`); Einträge und Personenliste erscheinen erst gemeinsam, wenn Personen und Rollen geladen sind (kein Layout-Sprung).
- `web/chat/src/components/new-role-group.tsx`: Name folgt dem Rollenwechsel nur, solange er dem vorbelegten Rollennamen entspricht (oder leer ist).
- `web/chat/src/components/conversation-list.tsx`: Symbol `Users` „Gruppe“ bzw. `BadgeCheck` „Rollengruppe“ mit `role="img"`, Direktgespräche ohne.
- `web/chat/src/app.tsx`: Wege `/neu/gruppe` und `/c/:id/info/neu`; Listenspalte am Handy mit `min-w-0` (sonst schob ein langer Gruppenname die Seite auf 363 px – fiel in der Browserprüfung auf).
- `web/chat/src/locales/de.json`, `en.json`: neue Schlüssel (`list.group/roleGroup`, `newConversation.group`, `newGroup.*`, `groupInfo.*`, `addMembers.*`, `errors.form.*`, `errors.group.*`, `errors.groupInfo.*`).
- `web/chat/src/groups.test.tsx` (neu): Akzeptanzkriterien 1–7; `roles.test.tsx`: Erwartung der Mitgliederzeile angepasst (Leitung sieht jetzt „Entfernen“ bei Zoë).
- `web/e2e/flows/chat/gruppe.spec.ts` (neu): Ablauf `chat/gruppe` wie in der Spec, eindeutiger Name je Projekt.
- `modules/chat/module.json`: 2026.11.4; `modules/chat/README.md`: Stand 3e, Wege `/neu/gruppe` und `/c/:id/info/neu`, Gruppeninfo nicht mehr nur lesend, Satz zu „Teil 2b“ korrigiert, Grenzen aktualisiert.
- `docs/browserpruefung.md`: Aufruf `--module chat`, Zeilen `chat/suche` (fehlte) und `chat/gruppe`, Tastatur-Abschnitt, Laufzeit; `docs/datenschutz/chat.md`: Stand 3e und Absatz „Gruppen von Hand“ (war noch nicht beschrieben).
Prüfungen: ./scripts/check – grün. `./scripts/browsercheck --module chat` – grün (20/20: chat/grundablauf, chat/gruppe, chat/rollengruppe, chat/suche, sdk/nav in vier Projekten), Bericht `WT/.cache/browsercheck/20261110T091532Z/`. Hinweise (kein Fehler): axe ungeprüft 7, Ziel < 48 px 1 (das Kästchen `input` auf `/neu/gruppe` ist 20 px, das Ziel ist aber das umgebende `label` mit 48 px Höhe – wie die Radios auf `/neu/rolle`). Ein erster Lauf war rot (waagrechtes Scrollen 363 px in `chat/grundablauf` mobil, durch einen langen Gruppennamen aus `chat/gruppe` in der Liste); behoben mit `min-w-0` an der Listenspalte.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Fehlertexte: Die Spec sagt „vorhandene `errors.*`-Texte“ für `directory_unavailable`/`rate_limited`/`network`. Es gab nur die in `errors.roleGroup`; ich habe sie nach `errors.form` verschoben und von beiden Formularen benutzt, `directory_unavailable` ist neu (Text wie `newConversation.unavailable`).
- `/neu`: Gegen den Layout-Sprung habe ich „gemeinsam einblenden“ gewählt: solange Personen oder Rollen laden, steht nur „Lädt …“. Ein reservierter Platzhalter hätte ohne Rolle beim Wegfallen ebenso geschoben.
- `removeMember` einer anderen Person mit `404`: der Server unterscheidet nicht, ob die Person oder man selbst nicht mehr Mitglied ist; die Seite lädt die Liste neu und meldet Erfolg (die Person ist ja weg); ist man selbst weg, zeigt die Gruppeninfo danach „nicht gefunden“.
- Fokus nach „Entfernen“: Der Auslöser verschwindet mit dem Mitglied, der Fokus geht auf die Überschrift „n Mitglieder“ (`tabIndex=-1`).
- Der Bestätigungsdialog merkt sich `document.activeElement` beim Öffnen; in Safari fokussiert ein Mausklick keinen Knopf, dann geht der Fokus nach dem Schließen nicht auf den Auslöser (per Tastatur schon).
- Leitung lässt sich nicht ausdrücklich weitergeben (nicht im Umfang); `chat/gruppe` lässt die Gruppe mit Bernd als neuer Leitung zurück.
