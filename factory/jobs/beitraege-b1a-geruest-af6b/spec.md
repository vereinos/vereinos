# Beiträge B1a: Modul-Gerüst, Einstellungen, Sätze, Ermäßigungen, Zahler

## Ziel
Die Kassenwartin hat heute nur Excel, um zu verwalten, was eine Beitragsart kostet, wer ermäßigt ist und wer für wen zahlt. Danach gibt es das Modul `beitraege` als eigenen Container, nach dem Konzept (`docs/konzept-beitraege.md`, E1–E13, Abschnitt 10 Zeile B1a). Es hält diese Stammdaten unter Mitglieds-Pseudonymen, prüft sie gegen den Rückweg des Kerns und erfüllt die Pflicht-Endpunkte. Darauf bauen die Sollstellung (B1b) und die Oberfläche (B4a) auf.

## Umfang
- **Ordner `modules/beitraege/`** nach dem Muster von `modules/imkerei`, nur Go und ohne Web-Stufe:
  - `module.json`, `Dockerfile` (eine Stufe `FROM --platform=$BUILDPLATFORM` für den Go-Build, dann `scratch`, Nutzer 65532, `/data`, `GOMEMLIMIT`, LICENSE-3RD-PARTY und SBOM wie bei imkerei), `Dockerfile.inputs`, `Dockerfile.dockerignore`, `NOTICE`, `README.md`
  - `cmd/beitraege`: Umgebung `BEITRAEGE_ADDR`/`BEITRAEGE_DATA`, `VOS_CORE_URL`, OIDC wie bei imkerei; `net/http` mit Zeitlimits; Beenden bei SIGTERM
- **Manifest:**
  - `id` beitraege, `version` **2026.11.1**, Name „Beiträge“/„Membership fees“, `image` `codeberg.org/oerm/vereinos-beitraege`, `ingress` 8080 `/`
  - `permissions`: `core.departments.read`, `core.register.read`
  - `rights`: `beitraege.lesen`, `.verwalten`, `.einziehen`, `.einrichten` mit `right_names` de/en; `right_requires`: alle drei übrigen Rechte setzen `.lesen` voraus
  - `role_hints`: `kassenwart` („Kassenwart“, alle vier Rechte) und `beitraege-lesen` („Beiträge ansehen“, nur `.lesen`, für den Vorstand)
  - `database` sqlite, 64 MB, CPU 0.5, `egress` false
  - Es fehlen bewusst: `provides.setup`, `data_key`, `guest_rights`
  - `packaging/module-images.json` bleibt unverändert (noch kein veröffentlichtes Image)
- **`internal/session`:** Anmeldung (`/login`, `/callback`, `/logout`) und Sitzungen im Speicher mit den Rechten aus `vos_rights`. Angelehnt an `modules/imkerei/internal/session`, aber als eigene Kopie: Module importieren einander nicht. Die Prüfung der Tokens kommt aus `sdk/vosauth`.
- **`internal/coredir`:** Client für `GET /api/v1/module/departments` und `/register` (Basic-Auth, ETag, Cache im Arbeitsspeicher, Seiten über `next`). Er liefert die Menge der gültigen `fee_type_id` und Pseudonyme. Ein Testkern (`internal/fakecore`) liefert beide Antworten.
- **`internal/store`:** SQLite (`modernc.org/sqlite`) mit eigener Migrationstabelle, Migration 0001. Alle Tabellen sind `STRICT`, IDs UUIDv4, Beträge in Cent als `INTEGER`. Es gibt **keine Kern-Migration.**
  - `settings` (id=1): `proration` FULL|MONTHS|NEXT (Vorgabe MONTHS, E4), `lead_days` 1–10 (2), `prenotice_days` 1–60 (14), `mandate_prefix` `^[A-Z0-9]{1,10}$` oder NULL
  - `fee_rates`, `reductions`, `member_reductions` wie im Konzept Abschnitt 4
  - `payers`: `member` PK, `payer_member`, `method` DEBIT|TRANSFER, `updated_by_sub`; **ohne** `mandate_id`
- **API** (JSON, Fehler als `{"error":"<code>"}`, Body höchstens 64 KiB). Lesen braucht `beitraege.lesen`, Schreiben `beitraege.verwalten`, `PUT /api/settings` braucht `beitraege.einrichten`:
  - `GET`/`PUT /api/settings`
  - `GET`/`POST /api/fee-rates`, `PUT`/`DELETE /api/fee-rates/{id}`
  - dasselbe für `/api/reductions` und `/api/member-reductions` (`?member=`)
  - `GET /api/payers` (`?member=`), `PUT`/`DELETE /api/payers/{member}`
- **Pflicht-Endpunkte** `/vos/health`, `/vos/export`, `/vos/erase`, `/vos/records` (v2) mit `subject_kind=account|member` nach `sdk/pflicht-endpunkte.md`.
- **Doku:** `docs/datenschutz/beitraege.md` (Datenarten, Zweck, Frist, Empfänger) und `README.md` des Moduls („noch ohne Oberfläche“).
- **Annahmen:**
  - `valid_from` eines Satzes ist immer der 1. eines Monats.
  - `due_offset_days` liegt zwischen 0 und Länge des Zeitraums − 1 (MONTH 27, QUARTER 89, HALF 180, YEAR 364).
  - PERCENT hat den Wert 1–100, FIXED 1–10⁷ Cent.
  - Je Mitglied gilt höchstens eine Ermäßigung zur gleichen Zeit, weil der Sollposten nur eine Kopie hält.
  - Zahlerketten gibt es nicht: Wer für andere zahlt, hat selbst kein `payer_member`.
  - `core.memberships.read` kommt erst mit B1b, `data_key` erst mit B2a (Datensparsamkeit). Der Update-Dialog fragt dann nach.
  - Andere Pfade als `/api`, `/vos` und die Anmeldung ergeben 404.

## Nicht im Umfang
- Gläubiger-Felder, `key_check`, `restore_ack`, `purpose_template` (B2a/B2b/B3a)
- Mandate, `payers.mandate_id`, `audit` (B2a)
- Sollposten, Zahlungen, Sollstellung (B1b)
- Oberfläche, Einrichtungs-Assistent, i18n-Dateien (B4a/B4b)
- `provides.exports`/`tools`, Abteilungsleitung mit Geltungsbereich (VS 4b), Fristlauf (nichts in B1a hat eine eigene Frist)

## Akzeptanzkriterien
1. `./scripts/check` ist grün. Dazu gehören: `vos module validate modules/*/module.json` mit dem neuen Manifest (Version 2026.11.1, Felder wie oben), `packaging` (`TestDockerfileInputs`, `TestModuleImages`, `TestWriteCatalogRepository`) und gofmt/vet.
2. Ein Test in `cmd/beitraege` hält fest, dass nur die Standardbibliothek, `modernc.org/sqlite` und `sdk/vosauth` importiert werden. Ein Image-Test (nur mit `VOS_BEITRAEGE_IMAGE_TEST=1`, Muster chat) baut das Image und startet es read-only als 65532; `/vos/health` antwortet dann.
3. Store-Test: Eine leere Datenbank bekommt das Schema, ein zweiter Start ändert nichts. Alle Tabellen sind `STRICT`, `payers` hat keine Spalte `mandate_id`.
4. Rollen-Tabellentest über jede `/api`-Route:
   - ohne Sitzung 401, ohne passendes Recht 403, mit Recht 2xx
   - `PUT /api/settings` nur mit `.einrichten`
   - schreibende Anfragen mit fremder `Origin` ergeben 403, ein Body über 64 KiB ergibt 413
5. `GET /api/settings` liefert ohne Einträge die Vorgaben (MONTHS, 2, 14, null). Ein `PUT` mit ungültigem Wert (Tabellentest je Feld) ergibt `400 invalid` und ändert nichts.
6. Sätze:
   - Eine `fee_type_id`, die der Testkern nicht kennt, ergibt `422 unknown_fee_type`.
   - Ein doppeltes `(fee_type_id, valid_from)` ergibt `409 conflict`.
   - Betrag außerhalb 0–10⁷, `valid_from` nicht am Monatsersten oder `due_offset_days` außerhalb der Grenze ergeben `400 invalid`.
   - `GET` sortiert nach `fee_type_id`, `valid_from`.
7. Ermäßigungen: Name 1–64, Art und Wert wie oben, sonst `400`. `DELETE` einer Ermäßigung, die ein Mitglied nutzt, ergibt `409 in_use`.
8. Ermäßigungen je Mitglied:
   - Ein unbekanntes Pseudonym ergibt `422 unknown_member`.
   - `valid_to < valid_from` ergibt `400`.
   - Eine Überschneidung mit einer anderen Ermäßigung desselben Mitglieds ergibt `409 overlap`.
   - `proof_checked_on` ist nur bei `needs_proof` erlaubt.
9. Zahler:
   - `PUT` ohne `payer_member` heißt „zahlt selbst“. `payer_member == member` ergibt `400`.
   - Ein unbekanntes Pseudonym ergibt `422`.
   - Eine Kette ergibt `409 payer_chain`: Der Zahler hat selbst einen Zahler, oder das Mitglied zahlt schon für andere.
   - `updated_by_sub` ist das Subject der Sitzung.
10. Ist der Kern nicht erreichbar oder antwortet mit 5xx, ergeben schreibende Anfragen mit Prüfung gegen den Rückweg `503 core_unavailable` und schreiben nichts. Lesende Anfragen gehen weiter.
11. `conformtest.Run` ist grün mit `MemberSubject`/`UnknownMemberSubject`, Raw-Prüfungen und `RequireRecordsV2`. Außerdem gilt:
    - `erase` mit `subject_kind=member` löscht die eigenen `member_reductions` und die eigene `payers`-Zeile und setzt `payer_member = NULL`, wo das Mitglied für andere zahlt. Test: Elternteil mit zwei Kindern.
    - `export` mit `subject_kind=member` enthält die eigenen Ermäßigungen und Zahlart, aber keine fremden Pseudonyme (nur „zahlt für n Mitglieder“).
    - Bei `account` enthält `export` die Zahler-Zeilen mit `updated_by_sub`, und `erase` setzt das Feld auf NULL.
12. Ein Log-Test fängt `slog` während Schreiben, Export und Löschung ab. Darin stehen keine Pseudonyme, Subjects, Beträge oder Namen von Ermäßigungen. `docs/datenschutz/beitraege.md` nennt jede Datenart aus `/vos/records` mit Zweck und Frist.

## Sicherheit & Datenschutz
- **Rechte:** Die Rechte kommen nur aus dem ID-Token des Kerns. Nichts steht in `guest_rights`. Das Modul sieht nur die Kern-API (Basic-Auth des eigenen Clients) und importiert kein `core/internal` und kein anderes Modul.
- **Personenbezug:** Mitglieder kennt das Modul nur als Pseudonym, Namen speichert es nicht (E2). Ermäßigungen je Mitglied und Zahler (lit. b) werden mit dem Mitglied gelöscht (`subject_kind=member`). Sätze und Ermäßigungsarten haben keinen Personenbezug; über ihre Frist entscheidet die Kassenwartin. `updated_by_sub` (lit. f, Nachvollziehbarkeit) wird bei Löschung des Kontos geleert.
- **Kein Nachweis:** Gespeichert wird nur das Datum „Nachweis geprüft am“, nie der Nachweis selbst.
- **Logs:** nur Anzahlen, Routen und Fehlercodes.
- **Härtung:** read-only, rootless, kein Egress; CSRF über die Prüfung derselben Origin wie bei imkerei.

## Vorbild
- **OpenJVerein:** Beitragsgruppen mit historisierten Beträgen und Zahler getrennt vom Mitglied; das übernehmen wir als `fee_rates` und `payers`.
- **Technisch:** `modules/imkerei` (Store, Migrationen, Session, `vos.go`, Dockerfile) und `modules/chat` (fakecore, Image-Test).

## Später
- **B1b:** Sollstellung mit `core.memberships.read`, Storno, Zahlungen, Erase/Export für Posten
- **B2a:** `data_key`, Mandate, `payers.mandate_id`, `audit`
- **B2b:** Gläubiger-Felder in `settings`
- **B4a:** Oberfläche mit `GET /api/fee-types` (Beitragsarten samt aktuellem Satz)
- **B4b:** `provides.setup`
- **Gemeinsames Paket:** Die Anmeldung und Sitzungen der Module nach `sdk/` holen, statt sie dreifach zu kopieren (eigener Job).
