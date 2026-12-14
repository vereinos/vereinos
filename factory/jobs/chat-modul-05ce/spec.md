# Modul Chat, Teil 1: Server mit Anmeldung, Gesprächen, Nachrichten und Pflicht-Endpunkten

## Ziel
Vereine stimmen sich heute über WhatsApp-Gruppen ab. Das Chat-Modul (`docs/konzept-chat.md`) soll das ersetzen, ist aber zu groß für einen einzigen Job. Teil 1 liefert den lauffähigen Go-Server ohne Oberfläche. Er kann Anmeldung über den Kern, Gespräche zu zweit und in Gruppen, Nachrichten per API und SSE, die Pflicht-Endpunkte und die Löschfrist. Er ist mit Go-Tests vollständig prüfbar und als Image baubar. Die Oberfläche (Teil 2) und Dateien, Zähler und Hinweise (Teil 3) bauen darauf auf.

## Umfang
**Vorab:** `main` in den Branch mergen. Der Worktree steht auf 6650266, die Entscheidungen im Konzept kamen erst mit 133790e.
**Go-Modul: im Repo-Modul** (`codeberg.org/oerm/vereinos/modules/chat/...`), kein eigenes `go.mod`. Begründung:
- `go vet ./...` und `go test ./...` in `./scripts/check` erfassen den Chat ohne weitere Änderung.
- `modernc.org/sqlite` bleibt eine einzige, gemeinsam gepinnte Version.
- Der Compiler verbietet den Import von `core/internal/*` aus `modules/` (Go-`internal`-Regel). Ein zusätzlicher Test sichert ab, dass kein Paket unter `modules/chat` irgendetwas unter `codeberg.org/oerm/vereinos/core` importiert.
- Keine neue Abhängigkeit. OIDC-Client, JWS/JWKS (ES256) und Migrationen werden mit der Standardbibliothek gebaut, nach dem Vorbild von `core/internal/{modcall,jws,store}` (nachgebaut, nicht importiert).

**Dateien:**
- `modules/chat/module.json`: `id` `chat`, `version` `2026.10.0`, Name de/en „Chat“, `image` `codeberg.org/oerm/vereinos-chat`, `ingress` `{port 8080, path "/"}`, `permissions: []`, `database: "sqlite"`, `resources` `{memory_mb 96, cpu 0.5}`, `egress: false`.
- `modules/chat/cmd/vos-chat` (main). Pakete unter `modules/chat/internal/`: `config`, `vostoken` (Prüfung von ID-Token und Aufruf-Token, JWKS-Cache), `login`, `store` (SQLite, Migrationen `migrations/NNNN_*.sql` per `embed`), `api`, `events` (SSE-Hub), `vos` (Pflicht-Endpunkte), `retention`.
- `modules/chat/Dockerfile`:
  - Build-Kontext ist die Repo-Wurzel; es kopiert nur `go.mod`, `go.sum` und `modules/chat`.
  - Build-Stage mit `golang:1.27@sha256:…`, demselben Pin wie `GO_IMAGE` in `scripts/release`: `CGO_ENABLED=0 -trimpath -ldflags "-s -w"`.
  - Endstufe `scratch` mit `/data` (Eigentümer 65532), `USER 65532:65532`, `ENV GOMEMLIMIT=64MiB`.
- `modules/chat/README.md` (deutsch): Bauen (`docker build -f modules/chat/Dockerfile -t codeberg.org/oerm/vereinos-chat:2026.10.0 .`), Umgebung, API-Übersicht, lokaler Test mit `vos-supervisor install` und `vos-core oidc-client set`.
- `docs/datenschutz/chat.md`. Im Konzept unter „Stand“ ein Satz zu Teil 1.
- `scripts/check`: `gofmt -l core packaging modules`.

**Umgebung** (aus dem Supervisor, `docs/module-anmeldung.md`): `VOS_MODULE_ID`, `VOS_MODULE_URL`, `VOS_OIDC_ISSUER`, `VOS_OIDC_CLIENT_ID`, `VOS_OIDC_CLIENT_SECRET_FILE`, `VOS_CORE_URL`. Dazu eigene Variablen mit Standardwerten, nur für Entwicklung und Tests (der Supervisor reicht keine eigenen Variablen durch): `VOS_CHAT_ADDR` `:8080`, `VOS_CHAT_DATA_DIR` `/data`, `VOS_CHAT_RETENTION_DAYS` `365` (1–3650). Fehlen die `VOS_OIDC_*`-Variablen, startet das Modul trotzdem: `/vos/*` funktioniert, alles für Nutzer antwortet `503 {"error":"sign_in_not_configured"}`.

**Anmeldung:**
- `GET /login` startet den Code-Flow mit PKCE S256, `state` und `nonce` (DB-Tabelle `login_states`, 10 min gültig, nur einmal nutzbar). `?silent=1` setzt `prompt=none`.
- `GET /callback` prüft `state` und den Parameter `iss` (gleich dem Issuer) und löst den Code an `<VOS_CORE_URL>/oidc/token` ein (`client_secret_basic`, Secret aus der Datei).
- Prüfung des ID-Tokens: ES256, JWKS über `<VOS_CORE_URL>/oidc/jwks`, `iss` = `VOS_OIDC_ISSUER`, `aud` = Modul-ID, `exp`/`iat` mit 30 s Toleranz, `nonce`. Bei unbekanntem `kid` lädt das Modul den JWKS höchstens einmal je 60 s neu.
- Danach: `accounts(subject)` upserten, Sitzung anlegen (`sessions`, Cookie-Wert 32 Byte Zufall, in der DB nur SHA-256). Das Cookie ist `HttpOnly`, `SameSite=Lax`, `Path=/`, `Secure` bei https, und gilt **absolut 1 h** (Teil 2 erneuert still mit `?silent=1`). Dann `302 /`.
- `login_required` bei `silent` führt zu `/login`. Andere Fehler ergeben `400` mit Fehlercode.
- `GET /` leitet ohne Sitzung auf `/login`, mit Sitzung auf `/api/v1/me`.

**Daten** (`0001_init.sql`, Regeln wie `core/internal/store/doc.go`: STRICT, Zeiten als RFC 3339 in UTC, nur vorwärts, Prüfsumme der angewandten Migrationen; WAL, `foreign_keys`, `secure_delete`, `busy_timeout`, `temp_store=MEMORY`, ein Schreib-Connection):
- `accounts(subject, first_seen, last_seen)`
- `conversations(id, kind direct|group, name, description, direct_key UNIQUE, created_at)`
- `members(conversation_id, subject, role lead|member, last_read_message_id, joined_at)`
- `messages(id, conversation_id, author_subject NULL, body, reply_to, edited_at, deleted_at, created_at)` mit Index `(conversation_id, id)`
- `sessions`, `login_states`

Keine Namen. Dateien, Rollen-Bindung und Stummschalten kommen später als additive Migrationen.

**API** (JSON, Sitzung nötig). Schreibende Aufrufe nur mit `Content-Type: application/json` und `Origin` = `VOS_MODULE_URL`, sonst `403`. Wer nicht Mitglied eines Gesprächs ist, bekommt `404`.
- `GET /api/v1/me` liefert `{subject}`.
- `GET /api/v1/conversations` liefert je Gespräch: Art, Name, Mitglieder (Subjects mit Rolle), letzte Nachricht (id, Zeit) und `unread`.
- `POST /api/v1/conversations/direct {subject}`: höchstens ein Gespräch je Paar (`200` vorhanden, `201` neu). Partner muss in `accounts` stehen; sich selbst nicht erlaubt (`400`).
- `POST /api/v1/conversations/groups {name 1–80, description ≤500, members[] ≤1000}`: Jedes Konto darf Gruppen anlegen und ist dann Leitung.
- `PATCH /api/v1/conversations/{id}` (Name, Beschreibung; nur Leitung).
- `POST …/{id}/members {subject}` (nur Leitung). `DELETE …/{id}/members/{subject}`: Leitung, oder man selbst zum Verlassen. Geht die letzte Leitung, wird das am längsten anwesende Mitglied Leitung. Ein Gespräch ohne Mitglieder wird gelöscht. Neue Mitglieder sehen den ganzen Verlauf.
- `GET …/{id}/messages?before=|after=&limit=` (Standard 50, höchstens 200).
- `POST …/{id}/messages {body, reply_to?}`: 1–4000 Zeichen, gültiges UTF-8, keine Steuerzeichen außer `\n` und `\t`, nicht nur Leerraum. `reply_to` muss im selben Gespräch liegen.
- `PATCH /api/v1/messages/{id} {body}` und `DELETE /api/v1/messages/{id}`: nur eigene Nachrichten. Löschen leert `body`, setzt `deleted_at` und lässt einen Platzhalter.
- `POST …/{id}/read {message_id}`: der Zeiger geht nur vorwärts.
- Grenzen: Body höchstens 16 KiB. Schreiben je Subject 10/s, Burst 30, sonst `429`.

**Empfangen:** `GET /api/v1/events` (SSE).
- Ereignisse `message.created|updated|deleted`, `conversation.updated` (angelegt, umbenannt, Mitglieder), `conversation.removed`, `read`. Jedes geht nur an aktuelle Mitglieder des Gesprächs (bzw. bei `read` an den Leser selbst).
- `id` ist `<boot>.<seq>`. Ein Ringpuffer im Speicher (1024 Ereignisse) bedient `Last-Event-ID`. Ist die ID unbekannt oder zu alt, kommt ein Ereignis `reset` (der Client lädt neu; Vorbild Zulip-Event-Queue).
- **Jeder Stream endet nach 25 s von selbst**, mit `retry: 1000`. Der Ingress des Kerns bricht nach 30 s ab (`TotalTimeout`), und abgebrochene Anfragen zählen für seinen Circuit-Breaker. `WriteTimeout` wird per `http.ResponseController` nur für den Stream verlängert.
- Höchstens 8 Streams je Subject und 256 insgesamt, sonst `503`.

**Pflicht-Endpunkte:**
- `GET /vos/health`, `GET /vos/export?subject=`, `POST /vos/erase?subject=`, `GET /vos/records`.
- Prüfung des Aufruf-Tokens nach `sdk/pflicht-endpunkte.md`, Schritte 1–5, vor jedem Datenzugriff. Ablehnung genau wie dort beschrieben (`401`).
- **Export:** Mitgliedschaften (Gespräch, Art, Gruppenname, Rolle, Beitritt) und eigene Nachrichten mit Zeiten.
- **Erase** (idempotent, gleiche Antwort für unbekannte Subjects), in einer Transaktion:
  - Eigene Nachrichten: `body` leeren, `author_subject` auf NULL, `deleted_at` setzen.
  - Mitgliedschaften entfernen, mit Übergabe der Leitung. Leere Gespräche löschen.
  - `direct_key`, `accounts`, Sitzungen löschen.
  - Danach `wal_checkpoint(TRUNCATE)`.
  - Abweichung vom Konzepttext („durch ‚Gelöschtes Mitglied‘ ersetzen“): Der **Inhalt** wird ebenfalls entfernt, weil er Daten der Person ist (Art. 17).
- **Records:** JSON mit Zweck, Rechtsgrundlage, Datenarten, Löschfrist (Tage) und Empfängern (keine), de/en. Das ist ein erster Vorschlag, bis `sdk/` einen Vertrag hat.

**Löschfrist** (`retention`): beim Start und stündlich, in Stapeln zu 1000 Zeilen.
- Nachrichten älter als die Frist werden hart gelöscht. Ein Verweis über `reply_to` darf ins Leere zeigen.
- Gespräche ohne Mitglieder sowie Gespräche ohne Nachrichten, die älter als die Frist sind, werden gelöscht.
- Abgelaufene Sitzungen und `login_states` werden gelöscht, ebenso `accounts` ohne Mitgliedschaft, deren `last_seen` älter als die Frist ist.
- Danach `wal_checkpoint(TRUNCATE)`, wenn etwas gelöscht wurde.

**Server:** `ReadHeaderTimeout` 5 s, `ReadTimeout`/`WriteTimeout` 30 s, `IdleTimeout` 90 s, `MaxHeaderBytes` 16 KiB. `slog` als JSON. SIGTERM beendet sauber in höchstens 10 s.

**Katalog: keine Änderung an `packaging/`.** `build-deb` übernimmt `modules/*/module.json` ohnehin, also kommt der Chat mit dem nächsten Release in den Katalog, wie heute schon die Imkerei ohne veröffentlichtes Image. Ein Mensch veröffentlicht das Image vor diesem Release (siehe „Später“).

## Nicht im Umfang
Oberfläche, Topbar, i18n-Texte; Dateien; Ungelesen-Zähler im Kern; Benachrichtigungen; Suche; Gruppen aus Rollen; Konto-Verzeichnis und Anzeigenamen; Abgleich bei Austritt; Einstellungen für Admins (Frist, Kontingente); Backup des SQLite-Volumes; Veröffentlichen des Images; Änderungen am Kern, an `modules/imkerei` und an `docs/architektur.md`.

## Akzeptanzkriterien
1. `./scripts/check` ist grün und prüft `modules/chat` (gofmt, vet, Tests, Manifest). Ein Test schlägt fehl, sobald ein Paket unter `modules/chat` etwas unter `…/vereinos/core` importiert. `go.mod` bekommt keine neue Abhängigkeit.
2. **Aufruf-Token:** Die Prüfung trifft bei allen Fällen aus `sdk/testdata/vos-call/cases.json` das Feld `valid`. `/vos/*` ohne Token, mit ID-Token oder mit Token für einen anderen Pfad bzw. eine andere Methode ergibt die `401`-Antwort aus dem SDK, byte-gleich.
3. **Anmeldung** gegen einen Fake-Kern (`httptest`, eigener ES256-Schlüssel):
   - Erfolg setzt das Cookie und legt `accounts` an.
   - Abgelehnt werden: falsches `state`, wiederverwendetes `state`, falsches `iss`/`aud`/`nonce`, abgelaufenes Token, `alg` ≠ ES256, unbekannter `kid` (Neuladen nur einmal je 60 s).
   - Nach 1 h ist die Sitzung ungültig (Uhr im Test einspeisbar).
   - In der DB steht kein Cookie-Wert im Klartext.
4. **Ohne Anmeldung eingerichtet:** `/vos/health` mit gültigem Token ergibt `200`, `/api/v1/me` und `/login` ergeben `503`.
5. **Gespräche:**
   - Zwei gleichzeitige `POST …/direct` (A→B und B→A) ergeben genau ein Gespräch.
   - Ein Direktgespräch mit sich selbst oder einem unbekannten Subject wird abgelehnt.
   - Gruppe: Anlegen macht zur Leitung. Nur die Leitung fügt hinzu, entfernt und benennt um. Verlässt die letzte Leitung die Gruppe, wird das älteste Mitglied Leitung. Mit dem letzten Mitglied verschwindet das Gespräch.
   - Ein neues Mitglied liest alte Nachrichten.
6. **Nachrichten:**
   - Grenzen 1/4000 Zeichen (Runen), Steuerzeichen, reiner Leerraum, `reply_to` aus einem anderen Gespräch: jeweils `400`.
   - Nur der Autor bearbeitet oder löscht. Eine gelöschte Nachricht bleibt als Platzhalter mit leerem `body`.
   - Die Seiten mit `before`/`after` sind lückenlos.
   - `unread` zählt nur fremde, nicht gelöschte Nachrichten nach dem Lesezeiger. Der Lesezeiger geht nicht rückwärts.
7. **Zugriff:** Ein Nicht-Mitglied bekommt auf jeden Gesprächs- und Nachrichten-Endpunkt `404`. Schreiben ohne passendes `Origin` oder ohne JSON ergibt `403`. Ohne Sitzung gibt es `401`.
8. **SSE** (Tabellentest mit zwei Clients):
   - Mitglieder bekommen `message.created` mit ID. Ein Nicht-Mitglied und ein entferntes Mitglied bekommen nichts mehr.
   - `Last-Event-ID` innerhalb des Puffers liefert die fehlenden Ereignisse, eine fremde Boot-ID oder eine zu alte ID liefert `reset`.
   - Der Stream endet nach der eingestellten Dauer (im Test kurz, Standard 25 s) und beginnt mit `retry:`.
   - Der 9. Stream eines Subjects ergibt `503`.
   - Der Test läuft mit `-race`.
9. **Export/Erase:**
   - Der Export enthält die eigenen Nachrichten und Mitgliedschaften, aber keine Nachricht anderer.
   - Nach dem Erase gilt: kein `body` und kein `subject` der Person mehr in der DB, auch nicht in der WAL-Datei (Byte-Suche in den Dateien nach dem Checkpoint). Die Nachrichten der anderen bleiben.
   - Ein zweiter Erase und ein Erase für ein unbekanntes Subject geben dieselbe Antwort.
10. **Löschfrist:** Mit eingespeister Uhr verschwinden alte Nachrichten, leere bzw. verwaiste Gespräche, abgelaufene Sitzungen und alte `accounts`. Jüngere Daten bleiben.
11. **Migrationen:** Ein frisches Öffnen legt das Schema an, ein erneutes ändert nichts. Eine geänderte, bereits angewandte Migration lässt den Start mit Fehler enden.
12. **Logs:** Über einen Ablauf aus Anmeldung, Senden, Export und Erase enthält keine Log-Zeile ein Subject, einen Nachrichtentext, ein Token, ein Cookie, ein Secret oder eine Query (gefangener `slog`-Handler).
13. **Image** (optional mit Docker, im Test nicht `-short`, sonst manuell): Der Build gelingt, das Image ist unter 25 MB groß und läuft als 65532. Unter `vos-supervisor install` mit `--catalog modules --no-pull` gelingt die Anmeldung über den Kern, und `vos-core module-health chat` ergibt `200`. `docker stats` im Leerlauf zeigt unter 30 MB.

## Sicherheit & Datenschutz
- **Personenbezug:**
  - Gespeichert werden nur das pseudonyme `subject` (pairwise je Modul), die Nachrichtentexte und die Zeiten. Keine Namen, keine E-Mail.
  - Löschfrist 12 Monate ab dem Senden. Konten ohne Gespräch werden 12 Monate nach der letzten Anmeldung gelöscht. Sitzungen leben 1 h, `login_states` 10 min.
  - Rechtsgrundlage nach Konzept (Art. 6 Abs. 1 b bzw. f). Beschrieben in `docs/datenschutz/chat.md` und `/vos/records`.
- **Restrisiken** (in der Doku): keine E2E, wer root hat, kann mitlesen. Ein gesperrtes Konto behält eine laufende Sitzung höchstens 1 h.
- **Grenzen:**
  - Nur Kern-API über `VOS_CORE_URL`, `egress: false`, kein Import aus `core/`.
  - Secret nur aus der Datei, nie geloggt oder in der Umgebung.
  - `/vos/*` nur mit Aufruf-Token. `erase` ist `POST`; der künftige DSGVO-Job im Kern (#24) ruft es so auf.
  - Die DB-Datei hat `0600`. Container wie im Supervisor gehärtet (read-only, `/data` als einziges beschreibbares Volume).
- **Rechte:** Jedes angemeldete Konto darf chatten und Gruppen anlegen (Entscheidung 2026-10-26). Keine `provides.rights`, keine Kern-Berechtigungen.

## Bedienung
Entfällt in Teil 1: keine Oberfläche, die API gibt nur Fehlercodes (`{"error":"…"}`) und keine Texte zurück.

## Vorbild
- Home-Assistant-Add-on: Modul nur über Ingress und Supervisor.
- Zulip-Event-Queue: Ereignis-IDs, `reset`, wenn der Client zu weit zurückliegt.
- Stockkarte: Kalenderversion.
- hitobito: Gruppen aus Rollen, erst in Teil 3.

## Später
- [ ] Kern: Konto-Verzeichnis für Module – `GET /api/v1/module/accounts` über den Rückweg (pairwise `subject` + Anzeigename aktiver Konten, Recht `core.members.read` o. ä.), Voraussetzung für Namen und Direktgespräche mit allen Konten im Chat
- [ ] Chat Teil 2: PWA unter der Modul-Adresse (React, `web/ui`-Tokens, `<vos-topbar>`, i18n de/en, Handy zuerst: Liste und Verlauf), stille Sitzungserneuerung mit `prompt=none`, Anzeigenamen über das Konto-Verzeichnis, „Ehemaliges Mitglied“
- [ ] Chat Teil 3a: Dateien (25 MB je Datei, 5 GB je Verein, SHA-256-Ablage, Typprüfung, `Content-Disposition`), in Export, Erase und Löschfrist
- [ ] Chat Teil 3b: Ungelesen-Summe in der oberen Leiste (Kern-Vertrag nötig) und Benachrichtigungen ohne Text (höchstens 1 je Gespräch und 10 min, stummschaltbar; `core.notifications.send`)
- [ ] Chat Teil 3c: Suche mit SQLite FTS5 in den eigenen Gesprächen
- [ ] Chat Teil 3d: Gruppen aus Rollen und Abgleich bei Austritt bzw. Sperre (Kern-Ereignisse oder Verzeichnis)
- [ ] Chat: Einstellungen für Admins (Löschfrist, kürzere Frist je Gruppe, Kontingente)
- [ ] Supervisor: Backup für Module mit `database: "sqlite"` (Volume `vos-mod-<id>-data`, konsistent per SQLite-Backup-API im Modul oder kurzem Stopp)
- [ ] Release: Image `codeberg.org/oerm/vereinos-chat:2026.10.0` bauen und veröffentlichen (Mensch), bevor ein `.deb` mit dem Chat im Katalog erscheint
- [ ] SDK: Verträge `records.v1` und `export.v1` für die Pflicht-Endpunkte; Chat und Imkerei daran angleichen
- [ ] Kern: Ingress hält `text/event-stream` länger offen als 30 s (spart Reconnects im Chat)
