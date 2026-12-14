# Chat Teil 3d-ii: Oberfläche für Rollengruppen, Testkern mit Rollen, Auskunft mit Rollenbindung, Kleinkram Suche

## Ziel
Seit 3d-i kann der Chat-Server Gruppen an eine Rolle binden („Alle Trainer“), aber die Oberfläche kennt weder Gruppen anlegen noch Gruppeninfo. Danach legt eine Rolleninhaberin die Gruppe ihrer Rolle mit zwei Klicks an (oder öffnet die schon vorhandene) und sieht in der Gruppeninfo, dass die Mitglieder mit der Rolle kommen und gehen. Dazu: Testkern mit Rollenverzeichnis für die Browserprüfung, Rollenbindung in der Auskunft und drei kleine Verbesserungen der Suche.

## Umfang
**Oberfläche `web/chat`:**
- `lib/api.ts`: `Conversation.role: string | null`; `api.roles()` (`GET /api/v1/roles` → `{roles:[{id,name,conversation}]}`), `api.createRoleGroup(role, name, description?)` (`POST /api/v1/conversations/groups` mit `role`, ohne `members`). Store (`lib/chat.ts`): Rollen bei Bedarf laden (Zustand `loading|ok|unavailable`; 503 `roles_unavailable` = `unavailable`, kein Fehlertext), neue Gruppe wie bei `startDirect` in die Liste übernehmen; `role` aus SSE-Ereignissen übernehmen.
- `/neu` (`new-conversation.tsx`): über der Personensuche ein Eintrag „Gruppe für eine Rolle“, nur wenn die Person mindestens eine Rolle hat; sonst unsichtbar (auch bei `unavailable`).
- Neue Seite `/neu/rolle` (`components/new-role-group.tsx`), ein Formular, kein Assistent: Liste der eigenen Rollen (Radiogruppe, nach Name sortiert). Rollen mit vorhandener Gruppe zeigen „Gruppe öffnen“ (Sprung nach `/c/:id`) statt Auswahl. Nach Wahl: Name (vorbelegt mit dem Rollennamen, 1–80 Zeichen wie `MaxName`), Beschreibung optional (bis 500), fester Hinweis „Alle mit der Rolle „{{role}}“ sind Mitglied, auch künftige. Wer die Rolle verliert, verlässt die Gruppe. Neue Mitglieder sehen den ganzen Verlauf.“; Knöpfe „Gruppe anlegen“ und „Abbrechen“. Erfolg → `/c/:id`. Fehler: `role_taken` mit `conversation` → direkt dorthin; ohne Kennung → Text „Für diese Rolle gibt es schon eine Gruppe“; `not_in_role`, `invalid_role` → Text und Rollen neu laden; `roles_unavailable`, `rate_limited`, `network` → passende Texte aus `errors.*`.
- Gruppeninfo für **alle** Gruppen, nur lesend: Menü ⋮ im Gesprächskopf bekommt bei Gruppen „Gruppeninfo“ → `/c/:id/info` (Handy: eigene Ansicht mit Zurück; Desktop: anstelle des Verlaufs). Inhalt: Name, Beschreibung, Mitglieder (Namen aus dem Verzeichnis, „Ehemaliges Mitglied“ wie bisher, Leitung markiert, eigene Person „Du“). Bei Rollengruppen zusätzlich „Mitglieder aus der Rolle „{{role}}“ – sie kommen und gehen mit der Rolle. Hinzufügen, Entfernen und Verlassen gibt es hier nicht.“ Rollenname aus dem Rollen-Store; fehlt er (Rolle schon verloren, Abgleich läuft noch), Text ohne Namen.
- Gesprächskopf von Rollengruppen: Unterzeile „Rolle: {{role}}“ bzw. „Rollengruppe“ (gekürzt, 360 px).
- Texte: neue Schlüssel nur in `locales/de.json` und `en.json` (die übrigen Sprachen sind leer wie bisher), `scripts/i18ncheck` grün.

**Suche (Befunde aus chat-suche-a6a5):**
- `conversation-view.tsx`: Findet ein Sprung (`?m=`) seine Nachricht nach vollständigem Laden nicht (Stelle `jumped.current = location.key` ohne Treffer), erscheint über dem Verlauf `role="status"`: „Diese Nachricht gibt es nicht mehr. Sie wurde gelöscht oder ihre Aufbewahrungsfrist ist abgelaufen.“ Verschwindet beim nächsten Sprung oder Gesprächswechsel.
- `search.tsx`: Pfeil hoch im Suchfeld fokussiert den letzten Treffer (Pfeil runter weiter den ersten); ohne Treffer nichts.
- Hervorhebung: `HIGHLIGHT_MS` entfällt; die Nachricht bleibt hervorgehoben, solange sie den Fokus hat, und endet bei `blur`, nächstem Sprung oder Gesprächswechsel.

**Chat-Server:** `store/privacy.go`: `ExportMembership.GroupRole *string` als `"group_role"` (Rollen-ID oder `null`, bei Direktgesprächen immer `null`); Doku in `modules/chat/README.md` und `docs/datenschutz/chat.md`. Version in `module.json` auf `2026.11.3`.

**Testkern `core/cmd/vos-testcore`:** `GET /api/v1/module/roles` wie `directory` (Basic-Auth des Modul-Clients, starkes ETag, 304, `private, no-cache`). Erfundene Rollen: `trainer` „Trainer“ mit Anna und Bernd, `kasse` „Kasse“ nur mit Clara. Test in `testcore_test.go`.

**Browserprüfung:** neuer Ablauf `web/e2e/flows/chat/rollengruppe.spec.ts` (siehe Kriterium 9), in `docs/browserpruefung.md` beschrieben und von `--module chat` mit ausgeführt.

## Nicht im Umfang
Normale Gruppen von Hand anlegen, Mitglieder hinzufügen/entfernen, verlassen, umbenennen (Oberfläche); Kern-Pakete `memberdir`, `roledir`, `ingress`, `core/cmd/vos` (paralleler Sammeljob, auch das Zusammenlegen von Auth/ETag-Code); andere Sprachen als de/en; Änderungen an der Chat-API außer dem Export.

## Akzeptanzkriterien
1. vitest: `/neu` zeigt „Gruppe für eine Rolle“ nur bei ≥ 1 Rolle; bei 503 kein Eintrag und kein Fehler.
2. vitest: `/neu/rolle` legt eine Gruppe an (Body enthält `role`, `name`, kein `members`) und navigiert nach `/c/:id`; Rolle mit `conversation` zeigt „Gruppe öffnen“; `409 role_taken` mit Kennung navigiert dorthin, ohne Kennung Text; `not_in_role`/`invalid_role` zeigen Text und laden Rollen neu; leerer Name sperrt „Gruppe anlegen“.
3. vitest: Gruppeninfo einer Rollengruppe zeigt Mitglieder, Leitung und Rollenhinweis, keinen Knopf zum Hinzufügen/Entfernen/Verlassen; normale Gruppe ohne Rollenhinweis; Direktgespräch ohne Menüeintrag „Gruppeninfo“.
4. vitest: Sprung auf eine nicht vorhandene Nachricht zeigt den Hinweis (Status), vorhandene Nachricht nicht; Hervorhebung besteht nach 5 s (künstliche Uhr) weiter und endet bei `blur`.
5. vitest: Pfeil hoch im Suchfeld fokussiert den letzten Treffer.
6. Go-Test: `/vos/export` enthält `group_role` = Rollen-ID für eine Rollengruppe, `null` für normale Gruppe und Direktgespräch.
7. Go-Test Testkern: Rollen nur mit richtigem Client-Secret (sonst 401), Antwort sortiert, zweiter Abruf mit `If-None-Match` 304.
8. `no-fixed-colors.test.ts` und `i18ncheck` grün; keine Texte im Code.
9. `./scripts/browsercheck --module chat` grün (360 px/Desktop, hell/dunkel, axe ohne neue Befunde): Ablauf `chat/rollengruppe` – Anna → „Neues Gespräch“ → „Gruppe für eine Rolle“ → „Kasse“ fehlt, „Trainer“ wählen → anlegen bzw. (alle Projekte sind Anna) „Gruppe öffnen“/`role_taken` → Kopf zeigt „Rolle: Trainer“ → Gruppeninfo listet Anna und Bernd, nicht Clara, Rollenhinweis sichtbar, kein Verlassen.
10. `./scripts/check` grün; `vos module validate modules/chat/module.json` grün.

## Sicherheit & Datenschutz
- Rechte prüft weiter nur der Server; die Oberfläche blendet nur aus. Rollennamen hält die Seite nur im Speicher (nicht in session-/localStorage).
- Die Gruppeninfo zeigt nur Mitglieder der eigenen Gruppe (Daten aus `GET /conversations`), nichts Neues über andere. Rollen anderer Personen erfährt man nur über die Mitgliedschaft in der Rollengruppe (so in 3d-i dokumentiert).
- Auskunft: `group_role` schließt die Lücke zwischen `/vos/records` (`conversations.role`) und `/vos/export`; keine neue Datenart, keine neue Löschfrist.
- Testkern: nur erfundene Personen und Rollen; keine Logs mit Subjects.
- Modulgrenze unverändert: Chat nur über `http://core:8080`.

## Bedienung
Kein mehrstufiger Assistent (ein Formular mit „Abbrechen“), daher kein „Später“/„Jetzt nicht“. Material-3-Tokens aus `web/ui`, vorhandene `Button`/Menü-Komponenten, Ziele ≥ 48 px, lange Rollennamen mit `truncate`/`break-words`, nutzbar bei 360 px; Fokus nach dem Öffnen auf der Überschrift, Fehler als `role="alert"`.

## Vorbild
hitobito: Gruppenzugehörigkeit ergibt sich aus der Rolle und wird in der Gruppe als solche angezeigt, nicht von Hand gepflegt. Übernommen: Hinweis statt Bearbeiten-Knöpfen in Rollengruppen.

## Später
- Normale Gruppen in der Oberfläche: anlegen mit Personenauswahl, Mitglieder hinzufügen/entfernen, verlassen, Name/Beschreibung ändern (Leitung).
- Rollengruppe als eigenes Symbol in der Gesprächsliste.
- memberdir/roledir: gemeinsamen Auth-/ETag-Code zusammenlegen (nach dem parallelen Sammeljob).
