# Imkerei 1b: Helfer und Freigaben

## Ziel
Imkerinnen und Imker arbeiten oft zu zweit oder mit Helfern am Stand. Heute sieht nur der Halter (`owner_sub`) seine Stände und Völker. Danach gibt der Halter einen Stand an andere Vereinsmitglieder frei, die er aus dem Mitgliederverzeichnis des Kerns auswählt. Die Rollen sind EDITOR (Völker pflegen) und VIEWER (nur lesen), mit denselben Pfaden und JSON-Formen wie `apiary-sharing` in Stockkarte.

## Umfang
Entscheidungen (mit Begründung):
- **Direkt hinzufügen statt Einladungslink:** Der Halter wählt eine Person aus dem Verzeichnis, die Freigabe ist sofort `ACTIVE`. Einladungslinks und `PENDING` braucht Stockkarte nur, weil es kein Verzeichnis hat. `pendingMemberships` bleibt `0`.
- **Rollen wie Stockkarte:** Eigentümer ist weiter `apiaries.owner_sub` (Rolle `OWNER`). Freigaben haben `EDITOR` oder `VIEWER`. Die Rechte des Kerns gelten zusätzlich und zuerst: Wer `imkerei.staende.lesen` nicht hat, bekommt auch über eine Freigabe `403`.
- **Wer aus dem Verzeichnis verschwindet** (gesperrt, ausgetreten, gelöscht): Die Freigabe wirkt **sofort nicht mehr**. Sie gibt keinen Zugriff mehr, steht nicht in der Mitgliederliste und nicht in der Auswahl. Gelöscht wird sie aber erst **30 Tage** nach dem ersten Fehlen (`missing_since`). Grund: Eine kurze Sperre oder ein fehlerhafter Abruf (etwa eine leere Liste) soll nicht alle Freigaben des Vereins vernichten. Taucht das `sub` wieder auf, wird `missing_since` gelöscht. Beim Austritt löscht ohnehin `/vos/erase` sofort. Ein gesperrter Halter ändert nichts an den Freigaben seiner Stände; über seine Daten entscheidet `/vos/erase`.
- **Anzeigenamen werden nie gespeichert**, nur `member_sub`. Namen kommen zur Laufzeit aus dem Verzeichnis-Cache im Speicher.

Dateien unter `modules/imkerei/`:
- `internal/directory` (neu): Client für `GET <VOS_CORE_URL>/api/v1/module/members` mit HTTP Basic (`VOS_OIDC_CLIENT_ID`, Secret aus der Datei). Er nutzt `If-None-Match`/`ETag` und hält das Ergebnis im Speicher (Menge der `sub` mit Namen, Zeit des letzten Erfolgs).
  - Neu geladen wird nur bei Bedarf und höchstens alle 5 Minuten. Ausnahme: Ein unbekanntes `sub` beim Hinzufügen erzwingt höchstens einmal je 30 s einen Abruf.
  - Parallele Abrufe werden zu einem zusammengefasst. Zeitlimit 5 s, Body höchstens 4 MiB, keine Query-Parameter.
  - Nach jedem erfolgreichen Abruf gleicht der Client `missing_since` im Store ab und löscht abgelaufene Freigaben. Zusätzlich läuft stündlich ein Abgleich im Hintergrund, damit die 30-Tage-Frist auch ohne Benutzer greift.
  - **Fail closed:** Ist der letzte erfolgreiche Abruf älter als 15 Minuten (Kern weg, `403` ohne Berechtigung, Anmeldung nicht eingerichtet), zählen Freigaben nicht. Dann sehen und ändern nur Halter ihre eigenen Stände.
- `internal/store`: Migration `0002_apiary_members.sql`, Tabelle `apiary_members` mit `id` (UUID), `apiary_id` (FK `ON DELETE CASCADE`), `member_sub`, `role` (`CHECK` EDITOR|VIEWER), `status` (immer `ACTIVE`, Spalte für Stockkarte-Form), `joined_at`, `missing_since` (NULL), `UNIQUE(apiary_id, member_sub)`, Index auf `member_sub`. Alle Lese- und Schreibabfragen bekommen statt `owner` einen Akteur (`sub` und „Freigaben gültig“) und ermitteln die Rolle in SQL: Eigentümer, oder Freigabe mit `missing_since IS NULL`.
- **Rechte je Rolle** (ohne Zugriff `404`; sieht man den Stand, fehlt aber die Rolle: `403` „You have view-only access…“):
  - Stand lesen, Völker lesen: OWNER, EDITOR, VIEWER.
  - Volk anlegen, ändern, archivieren: OWNER, EDITOR. Ein Volk umziehen (`apiaryId`) geht nur, wenn die Rolle an Quelle **und** Ziel reicht.
  - Stand ändern oder löschen, Volk endgültig löschen (`…/permanent`), Freigaben verwalten: nur OWNER. Endgültiges Löschen ist bewusst strenger als Stockkarte, weil es nicht umkehrbar ist und Daten des Halters betrifft.
- `GET /api/apiaries` und `GET /api/apiaries/{id}` liefern eigene und freigegebene Stände mit echtem `role` und `isShared`. `GET /api/hives` ohne `apiaryId` liefert alle lesbaren Völker.
- **Endpunkte** (Formen aus `shared-schemas/src/apiaries/apiary-sharing.schema.ts`):
  - `GET /api/apiaries/{id}/members` liefert `[ApiaryMember]`.
  - `POST /api/apiaries/{id}/members` mit `{"userId","role"}` antwortet `201`. Neu gegenüber Stockkarte, ersetzt Einladungen. Ist das `sub` nicht im Verzeichnis: `400`. Bei sich selbst oder doppelt: `409`.
  - `PATCH /api/apiaries/{id}/members/{memberId}` mit `{"role"}`. `status` ist erlaubt, aber nur mit dem Wert `ACTIVE`.
  - `DELETE /api/apiaries/{id}/members/{memberId}` antwortet `204`.
  - `DELETE /api/apiaries/{id}/members/me` antwortet `204`: Ein Helfer verlässt den Stand. Wer dort nicht Helfer ist, bekommt `404`.
  - `ApiaryMember` ist `{id, userId (= sub), userName (aus dem Cache), role, status, joinedAt}`. Abweichung von Stockkarte: `userEmail` entfällt, `userId` ist keine UUID.
  - `GET /api/directory` liefert `{"members":[{"userId","name"}]}`: die Auswahl, ohne den Aufrufer, nach `name` sortiert. Das Recht dafür ist `imkerei.staende.schreiben`. Ist das Verzeichnis nicht verfügbar: `503 directory_unavailable`.
- `/vos/export`:
  - Je eigenem Stand kommt `members:[{role,status,joinedAt}]` dazu, ohne `sub` Dritter.
  - Neu ist `memberships:[{apiaryId,role,status,joinedAt}]` für die Stände, an denen das Subject Helfer ist.
- `/vos/erase`: löscht wie bisher die eigenen Stände (Freigaben per Kaskade) und zusätzlich alle Zeilen mit `member_sub = subject`.
- `/vos/records`:
  - Neuer Eintrag `apiary_members`: Zweck, Datenarten, Frist (30 Tage nach Fehlen im Verzeichnis), Empfänger = Halter.
  - Neuer Eintrag `directory` mit Speicherort `memory`: `sub` und Anzeigename aller aktiven Konten, nur im Arbeitsspeicher bis zum nächsten Abruf oder Neustart.
  - Bei `apiaries` und `hives` werden die Empfänger „Halter und von ihm freigegebene Helfer“.
- `module.json`: `permissions` wird `["core.members.read"]`, die Version bleibt.
- `README.md`: Abschnitte Freigaben, Rollen, Verzeichnis und Datenarten.

## Nicht im Umfang
Einladungslinks und Annahme durch den Helfer (`PENDING`), Eigentum übertragen, Rolle `OWNER` für Helfer, Oberfläche (Etappe 2), Benachrichtigung an den Helfer, Kern-Code, `modules/chat`, Supervisor.

## Akzeptanzkriterien
1. `./scripts/check` ist grün. Der Importtest aus 1a gilt weiter: keine neue Abhängigkeit, keine Kern-Pakete.
2. Gegen einen `httptest`-Kern prüft der Directory-Test:
   - Basic-Auth wird mitgeschickt.
   - Der zweite Abruf schickt `If-None-Match`, und `304` behält die Liste.
   - Innerhalb von 5 Minuten gibt es keinen zweiten Abruf (feste Uhr).
   - 10 parallele Anfragen ergeben 1 Abruf.
   - Ist der Kern länger als 15 Minuten nicht erreichbar, gelten Freigaben nicht mehr. Bei `403` vom Kern ebenso.
3. Rollen-Matrix als tabellengetriebener API-Test (OWNER/EDITOR/VIEWER/Fremder × jeder Endpunkt aus „Rechte je Rolle“) mit den Status `200/201/204`, `403` bzw. `404`. Ein Fremder bekommt immer `404`, nie `403`.
4. IDOR:
   - EDITOR von Stand A legt kein Volk in Stand B an, auch wenn er die ID kennt, und zieht kein Volk dorthin um (`404`).
   - Mit `memberId` aus Stand A lässt sich über `/apiaries/B/members/{memberId}` nichts ändern (`404`).
   - Über `x-apiary-id`/`apiaryId` eines fremden Stands kommt `404`.
5. Freigabe ohne Kern-Recht: VIEWER-Freigabe ohne `imkerei.staende.lesen` ergibt `403`. EDITOR-Freigabe ohne `imkerei.staende.schreiben` darf lesen, aber nicht schreiben.
6. Verschwinden:
   - Fehlt das `sub` eines Helfers im nächsten Abruf, bekommt er sofort `404`. Er fehlt in `GET …/members` und `GET /api/directory`, die Zeile bleibt mit `missing_since`.
   - Taucht er wieder auf, ist der Zugriff zurück.
   - Nach 30 Tagen (feste Uhr) ist die Zeile gelöscht.
7. `POST …/members`: Ein `sub` außerhalb des Verzeichnisses ergibt `400`, sich selbst `409`, doppelt `409`, `role:"OWNER"` `400`, ein unbekanntes Feld `400`.
8. Golden-Tests (`testdata/`) für Mitgliederliste, Hinzufügen, Verzeichnis und einen freigegebenen Stand in der Liste (`role:"EDITOR"`, `isShared:true`).
9. `/vos/export` des Halters zeigt `members` ohne fremdes `sub`, der Export des Helfers seine `memberships`. `/vos/erase` des Helfers entfernt nur seine Freigaben, die Stände des Halters bleiben. `/vos/erase` des Halters entfernt seine Stände samt Freigaben. `/vos/records` enthält `apiary_members` und `directory`.
10. Datenbank: In keiner Spalte stehen Anzeigenamen (Test: Namen der Test-Konten per `LIKE` über alle Text-Spalten suchen, ohne Treffer). Migration 0002 läuft auf einer 1a-DB mit Daten, die Daten bleiben unverändert.
11. Der Log-Test aus 1a wird um Freigaben, Verzeichnisabruf und Abgleich erweitert. In den Logs steht kein `sub`, kein Name, keine Mitglieds-ID und kein Basic-Auth-Header.

## Sicherheit & Datenschutz
- **Neu gespeichert:** `member_sub` (pseudonym je Modul), Rolle, Zeitpunkte. Kein Name, keine E-Mail. Der Verzeichnis-Cache liegt nur im Speicher.
- **Zugriff für Helfer:** Mit der Freigabe sieht der Helfer auch Ort und Koordinaten des Stands (oft der Wohnort). Das entscheidet der Halter bewusst. Etappe 2 weist im Dialog darauf hin.
- **Löschfristen:** Eine Freigabe endet, wenn der Halter sie entfernt, der Helfer den Stand verlässt, der Stand gelöscht wird, `/vos/erase` läuft (sofort) oder das Konto 30 Tage im Verzeichnis fehlt.
- **Im Zweifel geschlossen:** Ohne frisches Verzeichnis zählen keine Freigaben. Halter arbeiten weiter.
- **Modulgrenzen:** Das Modul spricht nur mit `VOS_CORE_URL`, keine Kern-Importe. Das Secret steht nur im Header, nie im Log.

## Bedienung
Keine neue Oberfläche, die Auswahl und den Freigabedialog baut Etappe 2. Fehlertexte bleiben englisch in der NestJS-Form wie in 1a.

## Vorbild
Stockkarte `ApiaryMember`, `apiary-sharing.controller.ts`, `ApiaryPermissionGuard` (VIEWER nur GET) und `apiaries.service.ts` `findAll` (eigene oder freigegebene Stände, `role`, `isShared`). hitobito: Rollen je Gruppe, hier je Stand.

## Später
- [ ] Annahme durch den Helfer (`PENDING`, `pendingMemberships`) und Benachrichtigung über `sdk/notifications.md`.
- [ ] Eigentum übertragen (zweiter OWNER), Einladungslinks für Personen außerhalb des Vereins (bewusst nicht).
- [ ] Gemeinsames Go-Paket für den Verzeichnis-Client in `sdk/` (Chat braucht dasselbe).
