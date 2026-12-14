# Chat Teil 3d-i: Rollenverzeichnis für Module, Rollengruppen und Abgleich bei Austritt bzw. Sperre (Server)

## Ziel
Heute bleiben gesperrte und ausgetretene Konten in Chat-Gruppen stehen, und „Alle Trainer“ muss die Gruppenleitung von Hand pflegen. Danach entfernt der Chat inaktive Konten von selbst aus allen Gruppen, und eine Gruppe kann an eine Rolle des Kerns gebunden werden: Mitglieder kommen und gehen mit der Rolle. Dieser Teil liefert Kern-Vertrag und Chat-Server; die Oberfläche folgt in 3d-ii.

## Umfang
**Kern (ohne Migration):**
- Neues Paket `core/internal/roledir` nach Vorbild `memberdir`: `GET`/`HEAD /api/v1/module/roles`, nur über den Rückweg (sonst 404), Basic-Auth des Modul-Clients, Recht `core.roles.read` im gespeicherten Manifest (steht schon in der erlaubten Liste und in `sdk/module.schema.json`), Query-Parameter → 400, starkes `ETag` mit `304`, `Cache-Control: private, no-cache`.
- Antwort: `{"roles":[{"id":"trainer","name":"Trainer","members":["<sub>",…]}]}`. Nur nicht eingebaute Rollen (`builtin = 0`, also ohne `admin`), nur aktive Konten (`accounts.disabled_at IS NULL`, Personen ohne Konto fehlen), `members` mit den paarweisen Subjects des Moduls und nach `sub` sortiert, Rollen nach `id`; Rollen ohne aktive Inhaber erscheinen mit leerer Liste.
- Eintrag in die Allowlist in `core/cmd/vos-core/backchannel.go` und Verdrahtung wie `memberdir_wiring.go`. `core/internal/ingress` wird nicht angefasst.
- Doku: `sdk/kern-erreichen.md` (Tabelle + Abschnitt „Rollenverzeichnis“), `docs/datenschutz/mitgliederverzeichnis.md` um Rollen ergänzen (oder eigene Datei `rollenverzeichnis.md`, verlinkt).

**Chat (`modules/chat`):**
- `module.json`: Berechtigung `core.roles.read`, Version `2026.11.2`. Fehlt die Berechtigung (ältere Installation → 403), laufen Chat und Austritts-Abgleich weiter; nur Rollengruppen sind dann nicht verfügbar.
- Neues Paket `internal/roles` nach Vorbild `internal/directory` (nur im Speicher, ETag, höchstens alle 5 min, Zeitlimit 5 s, `MaxBody` 4 MiB, gilt nach 15 min ohne Erfolg als nicht verfügbar).
- Migration `0005_role_groups.sql`: `conversations.role_id TEXT` (NULL = normale Gruppe; `CHECK (role_id IS NULL OR kind = 'group')`) mit eindeutigem Teilindex – höchstens eine Gruppe je Rolle. Der Rollen**name** wird nicht gespeichert, nur die ID.
- `POST /api/v1/conversations/groups` nimmt optional `"role":"<id>"` an (dann ohne `members`). Erlaubt nur, wenn die anlegende Person die Rolle gerade hat (sonst 403 `not_in_role`); unbekannte Rolle 400 `invalid_role`; schon gebunden 409 `role_taken` mit der ID der bestehenden Gruppe, falls die Person dort Mitglied ist; Rollen nicht verfügbar 503 `roles_unavailable`. Mitglieder sind sofort alle Inhaber, die anlegende Person ist Leitung. `MaxMembers` gilt für Rollengruppen nicht.
- `GET /api/v1/roles`: die Rollen (`id`, `name`) der angemeldeten Person mit Kennung einer schon gebundenen Gruppe, als Grundlage für 3d-ii. `GET /api/v1/conversations` liefert `role` je Gruppe.
- In Rollengruppen lehnt der Server Hinzufügen und Entfernen von Hand sowie Verlassen mit 409 `role_bound` ab (Stummschalten bleibt); Name und Beschreibung ändern bleibt der Leitung vorbehalten.
- Abgleich-Arbeiter (`internal/reconcile`), alle 5 min und kurz nach dem Start: (a) **Austritt/Sperre:** Ein Subject, das in einer Gruppe steht, aber im Mitgliederverzeichnis fehlt, wird aus allen Gruppen entfernt (bestehende `removeMembership`-Regeln: Leitung geht an das am längsten anwesende Mitglied, leere Gruppen werden gelöscht). Direktgespräche bleiben unverändert („Ehemaliges Mitglied“). (b) **Rollengruppen:** Mitglieder = aktive Inhaber der Rolle; fehlende kommen dazu (sehen den ganzen Verlauf, Entscheidung 2026-10-26), wer die Rolle nicht mehr hat, geht. Wird eine Rolle gelöscht, bleibt die Gruppe als normale Gruppe bestehen (`role_id` → NULL).
- Schutz vor Fehlabgleich: Entfernt wird nur nach zwei erfolgreichen Abrufen (Verzeichnis bzw. Rollen) mindestens 10 min auseinander, in denen das Subject jeweils fehlte; nie bei leerem Verzeichnis oder nicht verfügbaren Daten. Hinzufügen geschieht sofort.
- Folgen wie bei Änderungen von Hand: SSE-Ereignisse an Betroffene (Gespräch erscheint/verschwindet), Zähler neu melden. Kein Systemtext im Verlauf.
- Doku: `modules/chat/README.md`, `docs/konzept-chat.md` (Stand), `docs/datenschutz/chat.md`, `/vos/records` (Kern als Quelle der Rollenzugehörigkeit).

## Nicht im Umfang
Oberfläche (Rolle wählen beim Anlegen, Hinweis „Mitglieder aus Rolle …“, ausgeblendete Knöpfe) – das ist 3d-ii. Gruppen aus Abteilungen bzw. mehreren Rollen, Ausnahmen („Rolle Trainer ohne Person X“), Verlassen einer Rollengruppe, Systemnachrichten „… ist beigetreten“, Push vom Kern bei Rollenänderung (Webhooks/Ereignisse), Kern-Migration, Änderungen am Ingress.

## Akzeptanzkriterien
1. Kern-Test (tabellengetrieben, wie `memberdir_test.go`): ohne Rückweg 404, falsche/fremde Client-Daten 401, ohne `core.roles.read` 403, Query 400, POST 405; Antwort enthält keine eingebauten Rollen, keine gesperrten Konten, Subjects je Modul verschieden, sortiert; zweiter Abruf mit `If-None-Match` ergibt 304 ohne Body.
2. Wiring-Test in `core/cmd/vos-core`: `/api/v1/module/roles` ist über den Rückweg erreichbar, über die öffentliche Adresse nicht.
3. Logs des Kerns und des Chats enthalten nie Subject, Name, Konto- oder Rollen-ID von Personen, nur Modul, Grund, Anzahl, Status (Test mit Log-Puffer).
4. Chat-Store-Test: Migration 0005 läuft auf einer Datenbank mit Daten aus 0001–0004; zweite Gruppe an dieselbe Rolle scheitert; `role_id` bei `direct` wird abgelehnt.
5. API-Test: Gruppe mit Rolle anlegen klappt nur für Inhaber (403 `not_in_role` sonst), 409 `role_taken`, 400 `invalid_role`, 503 `roles_unavailable` bei 403/Ausfall des Kerns; Hinzufügen/Entfernen/Verlassen in Rollengruppen ergibt 409 `role_bound`.
6. Abgleich-Test mit `fakecore`: Person verliert Rolle → nach zwei Abrufen ≥ 10 min (künstliche Uhr) nicht mehr Mitglied, nach nur einem noch Mitglied; neue Inhaberin wird beim nächsten Lauf Mitglied und liest alte Nachrichten.
7. Abgleich-Test: gesperrtes Konto (fehlt im Verzeichnis) verlässt nach zwei Abrufen alle Gruppen, bleibt in Direktgesprächen; war es letzte Leitung, wird ein anderes Mitglied Leitung; leere Gruppe wird gelöscht. Taucht es wieder auf, kommt es in Rollengruppen zurück, in normale Gruppen nicht.
8. Abgleich-Test: leeres Verzeichnis, 5xx, Zeitüberschreitung oder 403 entfernen niemanden.
9. Rolle im Kern gelöscht → Gruppe bleibt mit allen Nachrichten als normale Gruppe.
10. Betroffene bekommen das passende SSE-Ereignis, der Zähler wird neu gemeldet (Test).
11. `./scripts/check` grün; `vos module validate modules/chat/module.json` grün.

## Sicherheit & Datenschutz
- Rollenzugehörigkeit ist ein personenbezogenes Datum: der Kern gibt sie nur Modulen mit erteiltem `core.roles.read` (Installationsdialog zeigt „Rollen und ihre Vergabe sehen“), nur paarweise Subjects, keine eingebauten Rollen (wer Admin ist, bleibt verborgen). Abrufe kommen nicht ins Prüfprotokoll (wie Mitgliederverzeichnis), die Erteilung schon (`oidc.client_set`).
- Der Chat hält Rollennamen und -inhaber nur im Speicher; gespeichert wird nur die Rollen-ID an der Gruppe (Löschfrist: mit der Gruppe). Mitgliedschaft in einer Rollengruppe zeigt den anderen Mitgliedern die Rolle – das steht in `docs/datenschutz/chat.md` und `/vos/records`.
- Rechte prüft der Server: wer die Rolle nicht hat, kann keine Rollengruppe dazu anlegen und nicht hineinkommen. Gesperrte verlieren den Zugang schon heute sofort über das Token; der Abgleich räumt nur die Mitgliederlisten auf.
- `/vos/erase` und `/vos/export` unverändert gültig; Erase entfernt die Person auch aus Rollengruppen (Abgleich fügt sie nicht wieder hinzu, solange sie im Verzeichnis fehlt).
- Modulgrenze: Der Chat nutzt nur `http://core:8080` und `sdk/vosauth`, keine Kern-Pakete.

## Vorbild
hitobito: Rollen bestimmen die Gruppenzugehörigkeit, Listen ergeben sich aus Rollen statt aus Handpflege. Übernommen: Mitgliedschaft folgt der Rolle, keine manuellen Ausnahmen in der ersten Fassung.

## Später
- 3d-ii: Oberfläche (Rolle beim Anlegen wählen, Hinweis in der Gruppeninfo, Knöpfe ausblenden, i18n de/en, Browserprüfung).
- Gruppen aus Abteilungen, mehrere Rollen je Gruppe, Ausnahmen, Verlassen mit Merkliste.
- Ereignis vom Kern bei Rollen- oder Kontoänderung statt 5-min-Abfrage.
