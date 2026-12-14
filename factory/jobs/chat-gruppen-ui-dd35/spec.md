# Chat Teil 3e: normale Gruppen in der Oberfläche

## Ziel
Der Chat-Server kann seit Teil 2/3d-i normale Gruppen anlegen, Mitglieder hinzufügen und entfernen, verlassen und umbenennen, aber in der Oberfläche gibt es nur Direktgespräche und Rollengruppen. Wer im Verein eine kleine Runde braucht (Festausschuss, Fahrgemeinschaft), muss heute auf WhatsApp ausweichen. Danach legt jedes Mitglied eine Gruppe mit Personen aus dem Verzeichnis an, die Leitung pflegt Name, Beschreibung und Mitglieder in der Gruppeninfo, und jede Person kann eine normale Gruppe verlassen.

## Umfang
**Chat-Server:** keine API-Änderung. Es gelten die vorhandenen Endpunkte `POST /conversations/groups {name, description?, members}`, `PATCH /conversations/{id}`, `POST/DELETE /conversations/{id}/members…`. `module.json` wird auf `2026.11.4` gesetzt (neue Oberfläche im Image). README: Stand „Teil 3e“, Tabelle der Wege um `/neu/gruppe` ergänzen, Gruppeninfo nicht mehr „nur lesend“, Satz „kommen mit Teil 2b“ korrigieren.

**Oberfläche `web/chat`:**
- `lib/api.ts`: `createGroup(name, description, members)`, `updateGroup(id, {name?, description?})`, `addMember(id, subject)`, `removeMember(id, subject)`. Store (`lib/chat.ts`): Ergebnis in die Liste übernehmen wie `startDirect`/`createRoleGroup`; nach eigenem Verlassen `forget(id)` und Navigation nach `/`. Das Personenverzeichnis (`GET /people`) bleibt nur im Arbeitsspeicher.
- `/neu`: zweiter Eintrag „Neue Gruppe“ (immer sichtbar, jedes Mitglied darf anlegen) über der Personensuche, neben „Gruppe für eine Rolle“.
- Neue Seite `/neu/gruppe` (`components/new-group.tsx`), **ein Formular, kein Assistent**: Name (1–80 Zeichen), Beschreibung (optional, bis 500), Personen auswählen mit derselben Suche wie `/neu` (ohne einen selbst; Groß-/Kleinschreibung und Akzente egal) als Checkbox-Liste; gewählte Personen als entfernbare Chips über der Liste; Hinweis „Neue Mitglieder sehen den ganzen Verlauf.“; Knöpfe „Gruppe anlegen“ (gesperrt ohne gültigen Namen; mindestens eine weitere Person ist **nicht** Pflicht) und „Abbrechen“. Erfolg → `/c/:id`. Fehler `unknown_subject` → Text und Verzeichnis neu laden; `directory_unavailable`, `rate_limited`, `network` → vorhandene `errors.*`-Texte. Eingaben bleiben bei Fehlern stehen.
- Gruppeninfo `/c/:id/info` (`group-info.tsx`) für **normale** Gruppen:
  - Leitung: „Bearbeiten“ öffnet an Ort und Stelle Name/Beschreibung mit „Speichern“/„Abbrechen“ (`PATCH`, nur geänderte Felder; `nothing_to_change` gilt als Erfolg).
  - Leitung: „Mitglieder hinzufügen“ → Unterseite `/c/:id/info/neu` mit der Personensuche, ohne Personen, die schon Mitglied sind; ein Klick fügt hinzu und bestätigt über eine Liveregion; Zurück zur Gruppeninfo.
  - Leitung: je Mitglied (nicht man selbst) „Entfernen“ mit Bestätigungsdialog (`aria-label` mit Namen).
  - Alle: „Gruppe verlassen“ mit Bestätigungsdialog. Ist man das letzte Mitglied: Text „Die Gruppe wird mit allen Nachrichten gelöscht.“; ist man die einzige Leitung: „Die Leitung geht an das am längsten anwesende Mitglied.“
  - Bestätigungsdialog: kleine eigene Komponente `components/confirm-dialog.tsx` mit nativem `<dialog>` nach dem Muster von `web/imkerei/src/components/modal.tsx` (nicht importiert, da Modulgrenze der Workspaces), Fokus auf „Abbrechen“, Escape schließt, Fokus zurück auf den Auslöser.
  - Rollengruppen bleiben wie in 3d-ii: keine dieser Aktionen (Server antwortet ohnehin `409 role_bound`); Umbenennen durch die Leitung bleibt dort ebenfalls aus (Später).
  - `403 forbidden` (Leitung inzwischen verloren) → Text, Gesprächsliste neu laden; `404` → „Gespräch nicht gefunden“ wie bisher.
- Gesprächsliste: Gruppen bekommen ein Symbol (lucide `Users`), Rollengruppen ein eigenes (lucide `BadgeCheck` o. ä.) jeweils mit `role="img"` und Namen („Gruppe“, „Rollengruppe“); Direktgespräche keins.
- Kleinkram aus chat-rollengruppen-ui-80a7: (a) `/neu/rolle`: hat die Person den Namen geändert, überschreibt ein Rollenwechsel ihn nicht mehr (nur solange er dem vorbelegten Rollennamen entspricht); (b) `/neu`: kein Layout-Sprung, solange Rollen laden (Platz für den Eintrag reservieren bzw. Einträge erst nach `ok|unavailable` gemeinsam einblenden, ohne Verschieben der Personenliste).
- Texte: neue Schlüssel in `locales/de.json` und `en.json`, `i18ncheck` grün.

**Browserprüfung:** neuer Ablauf `web/e2e/flows/chat/gruppe.spec.ts`, in `docs/browserpruefung.md` beschrieben (Tabelle der Abläufe; dazu die fehlende Zeile `chat/suche`) und von `--module chat` mit ausgeführt.

## Nicht im Umfang
Ausdrückliches Weitergeben der Leitung oder mehrere Leitungen (der Server hat dafür keinen Endpunkt, nur die automatische Übergabe beim Verlassen); Gruppenbild; Systemtexte im Verlauf („Anna hat Clara hinzugefügt“); Rollengruppen bearbeiten; Admin-Einstellungen; andere Sprachen als de/en; Änderungen an Kern oder `web/ui`.

## Akzeptanzkriterien
1. vitest: `/neu` zeigt „Neue Gruppe“ immer; „Gruppe für eine Rolle“ wie bisher; beim Laden der Rollen ändert sich die Position der Personenliste nicht (Test auf festen Platzhalter bzw. gemeinsames Einblenden).
2. vitest: `/neu/gruppe` sendet `POST /conversations/groups` mit `name`, `description`, `members` (gewählte Kennungen, ohne eigene, kein `role`) und navigiert nach `/c/:id`; leerer oder > 80 Zeichen langer Name sperrt „Gruppe anlegen“; Chip „Entfernen“ hebt die Auswahl auf; `unknown_subject` zeigt Text und lädt `/people` neu; Eingaben bleiben nach Fehler erhalten.
3. vitest Gruppeninfo, normale Gruppe als Leitung: „Bearbeiten“ → `PATCH` nur mit geändertem Feld, Anzeige aktualisiert; „Entfernen“ bei Bernd → Dialog → `DELETE …/members/<bernd>`; „Abbrechen“ im Dialog sendet nichts und gibt den Fokus zurück.
4. vitest Gruppeninfo als einfaches Mitglied: kein „Bearbeiten“, kein „Hinzufügen“, kein „Entfernen“; „Gruppe verlassen“ → Dialog → `DELETE …/members/<ich>` → Gespräch weg aus der Liste, Navigation nach `/`. Als letztes Mitglied nennt der Dialog das Löschen der Gruppe.
5. vitest: `/c/:id/info/neu` listet keine vorhandenen Mitglieder und nicht einen selbst; Klick sendet `POST …/members {subject}` und meldet über `role="status"`.
6. vitest: Rollengruppe zeigt weiterhin keine Aktionen (Test aus 3d-ii bleibt grün); `403 forbidden` beim Hinzufügen zeigt Text und lädt die Liste neu.
7. vitest: Liste zeigt Symbol „Gruppe“ bzw. „Rollengruppe“, Direktgespräch keins; `/neu/rolle`: geänderter Name bleibt beim Rollenwechsel, unveränderter folgt der Rolle.
8. `no-fixed-colors.test.ts`, `i18ncheck` und `./scripts/check` grün; `vos module validate modules/chat/module.json` grün.
9. `./scripts/browsercheck --module chat` grün (360 px/Desktop, hell/dunkel, axe ohne neue Befunde), Ablauf `chat/gruppe`: Anna → „Neues Gespräch“ → „Neue Gruppe“, Fokus auf Überschrift → Name „Gruppe <projekt> <zufall>“, Bernd wählen → anlegen → `/c/:id`, Kopf zeigt den Namen → ⋮ „Gruppeninfo“ → „Bearbeiten“, neuer Name, Speichern → „Mitglieder hinzufügen“, Clara hinzufügen → zurück, Clara steht in der Liste → Clara „Entfernen“ per Tastatur bestätigen (Fokus im Dialog, Escape schließt einmal ohne Wirkung) → „Gruppe verlassen“ bestätigen → `/`, die Gruppe fehlt in der Liste. Jedes Projekt legt seine eigene Gruppe an (eindeutiger Name), damit die Projekte sich nicht stören.

## Sicherheit & Datenschutz
- Rechte prüft nur der Server (Leitung, `role_bound`, Mitgliedschaft); die Oberfläche blendet nur aus.
- Personenverzeichnis (`/people`, aus `core.members.read`) und Auswahl nur im Arbeitsspeicher, nie in `localStorage`/`sessionStorage`; Entwurf der neuen Gruppe wird nicht gespeichert.
- Neue Mitglieder sehen den ganzen Verlauf (Entscheidung): der Hinweis steht beim Anlegen und auf der Hinzufügen-Seite, damit die Leitung das weiß, bevor sie jemanden hinzufügt.
- Verlassen als letztes Mitglied löscht die Gruppe mit Nachrichten und Dateien (Serverregel); der Dialog sagt es vorher. Keine neue Datenart, keine neue Löschfrist; `docs/datenschutz/chat.md` nur prüfen, ob „Gruppen von Hand“ schon beschrieben ist, sonst einen Satz ergänzen.
- Modulgrenzen: keine Änderung an Kern, `web/ui` oder Imkerei; Dialog wird im Chat nachgebaut.

## Bedienung
Kein mehrstufiger Assistent (Formulare mit „Abbrechen“), daher kein „Später“/„Jetzt nicht“. Material-3-Tokens aus `web/ui`, vorhandene `Button`/`Input`/`Textarea`/Menü, Ziele ≥ 48 px, lange Namen mit `truncate`/`break-words`, nutzbar bei 360 px. Fokus nach Seitenwechsel auf der Überschrift, Fehler `role="alert"`, Bestätigungen über eine Liveregion. Zerstörende Knöpfe im Dialog mit `error`-Tokens. Alle Texte über i18n (de + en).

## Vorbild
Signal/WhatsApp-Gruppeninfo (Mitgliederliste mit Leitung, „Gruppe verlassen“ ganz unten, Bestätigung) und hitobito für die Trennung von Rollen- und Handgruppen. Übernommen: ein Ort (Gruppeninfo) für alle Verwaltung, Verlassen immer mit Rückfrage.

## Später
- Leitung ausdrücklich weitergeben bzw. weitere Leitung ernennen (braucht neuen Server-Endpunkt).
- Rollengruppen: Name/Beschreibung durch die Leitung in der Oberfläche ändern (Server kann es).
- Systemtexte im Verlauf bei Mitgliederwechsel; Gruppenbild.
