## Runde 1
Status: FERTIG
Commits: 19d0420c beitraege: module skeleton with settings, rates, reductions, payers
Geändert:
- `modules/beitraege/module.json` – Manifest 2026.11.1 nach Spec (Rechte, `right_requires`, `role_hints` kassenwart/beitraege-lesen, sqlite, 64 MB, CPU 0.5, kein Egress; ohne `provides.setup`, `data_key`, `guest_rights`)
- `modules/beitraege/Dockerfile`, `Dockerfile.inputs`, `Dockerfile.dockerignore`, `NOTICE` – eine Build-Stufe `FROM --platform=$BUILDPLATFORM` (golang gepinnt), `scratch`, 65532, `/data`, `GOMEMLIMIT`, LICENSE-3RD-PARTY und SBOM nur für Go; fakecore und Testschlüssel bleiben aus dem Kontext
- `modules/beitraege/cmd/beitraege` – Umgebung `BEITRAEGE_ADDR`/`BEITRAEGE_DATA`, `VOS_*`, OIDC, `net/http` mit Zeitlimits, Beenden bei SIGTERM; `TestImports` (nur Standardbibliothek, `modernc.org/sqlite`, `sdk/vosauth`; Tests dürfen den Rest von `sdk/`), `TestImage` (nur mit `VOS_BEITRAEGE_IMAGE_TEST=1`)
- `internal/session` – Kopie der Imkerei-Sitzungen (Cookie `beitraege`), Fehlerseiten als Klartext-Code, Logout `204` (es gibt noch keine Seiten)
- `internal/coredir` – Client für `/api/v1/module/departments` und `/register` (Basic-Auth, ETag je Seite, `next`/`cursor`, Cache 30 s, fehlende ID frühestens nach 2 s neu); liest aus dem Register nur `member`, Namen kommen nicht in den Speicher
- `internal/fakecore` – Testkern: JWKS, Token-Endpunkt, Abteilungen/Beitragsarten, Register mit Seiten und ETag, Status-Schalter
- `internal/store` – SQLite, eigene Tabelle `schema_migrations` (STRICT), Migration 0001 mit `settings`, `fee_rates`, `reductions`, `member_reductions`, `payers` (alle STRICT, CHECKs spiegeln die API-Regeln, `payers` ohne `mandate_id`), Export/Löschung je Mitglied und Konto
- `internal/api` – Routen nach Spec, Rechteprüfung je Route, Origin-Prüfung, 64 KiB, Fehler `{"error":"<code>"}`, `/vos/*` mit `subject_kind`, `vos-records.v2`
- `docs/datenschutz/beitraege.md` – jede Datenart aus `/vos/records` mit Zweck, Frist, Empfänger (Test `TestRecordsDocumented`)
- `modules/beitraege/README.md` – „noch ohne Oberfläche“, API, Umgebung, Abschnitt „Noch nicht im Release“
- **Zusatz Orchestrator – Ausschluss aus dem Release:** `packaging/unreleased-modules` (Liste, `beitraege # until B4a: no web UI yet`). `packaging/write-catalog` lässt gelistete Module aus dem Katalog des Pakets und lehnt einen Pin für sie ab; `packaging/write-pins` verlangt für sie keinen Digest und lehnt einen ab; `scripts/release` baut/veröffentlicht für sie kein Image. Tests in `packaging/unreleased_test.go` (Datei gültig, Einträge sind Module mit Image und ohne Pin; write-catalog/write-pins mit gelistetem Modul; release überspringt vor dem Bau). `TestWriteCatalogRepository` (in `pins_test.go`) erwartet für gelistete Module keinen Katalog-Eintrag. Manifest-Validierung, `TestDockerfileInputs` und alle Go-Tests decken das Modul weiter ab. Mit B4a die Zeile löschen.

Prüfungen: ./scripts/check – grün. Zusätzlich `TestImage` lokal mit Docker gebaut und gestartet (read-only, cap-drop ALL, 65532, Volume, `/vos/health` mit Aufruf-Token): grün (Testbinary per `go-run go test -c`, da kein lokales Go).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Warum Liste statt Feld in module.json:** Ein neues Manifest-Feld hätte Schema (`sdk/module.schema.json`) und Kern-Parser (`core/internal/manifest`) geändert, während parallel Kern-Jobs laufen; die Liste betrifft nur die Paketier-Skripte und ist mit einer Zeile wieder weg. `scripts/catalog-sign` liest nur die Pins und braucht deshalb keine Änderung.
- **Export für Konten** enthält die Zahler-Zeilen mit `updated_by_sub`, aber ohne Pseudonyme der Mitglieder (Vertrag: keine Kennungen anderer Personen); je Zeile nur Zahlart und „zahlt selbst“.
- **Erase eines zahlenden Mitglieds** setzt bei den Kindern `payer_member = NULL` (wie Spec/Konzept). Damit ist „Zahler fehlt“ in den Daten nicht von „zahlt selbst“ zu unterscheiden; das Konzept stützt sich ab B2a auf `mandate_id = NULL`. B1b sollte das bei „Mitglied ohne Zahler“ im Blick haben (ggf. eigene Markierung).
- `needs_proof` einer Ermäßigung lässt sich nicht abschalten, solange ein Mitglied ein Prüfdatum dazu hat (`409 in_use`) – nicht in der Spec, hält aber die Regel „Prüfdatum nur bei `needs_proof`“.
- Unbekannte `reduction_id` bei Ermäßigungen je Mitglied ergibt `422 unknown_reduction` (Spec nennt keinen Code).
- Nach der Anmeldung leitet `/callback` auf `/` weiter, das bis B4a `404` ist.
- Der Kern-Cache prüft bei Bedarf (30 s frisch); in diesen 30 s geht ein Schreiben auch ohne erreichbaren Kern durch, wenn die IDs gerade bestätigt wurden. AC10 ist für den kalten bzw. abgelaufenen Cache getestet.
- Gleiche Prüfreihenfolge überall: Session (401) → Origin (403) → Recht (403) → Content-Type (415) → Body (413/400) → Kern (503/422) → Datenbank (404/409).

## Runde 2
Status: FERTIG
Commits: 156ba520 beitraege: forget erased members in the register cache
Geändert:
- `modules/beitraege/internal/coredir/coredir.go` – neue Methode `ForgetMember`: nimmt das Pseudonym aus dem Register-Cache und markiert die Liste als veraltet, damit die nächste Prüfung beim Kern nachfragt (mit ETag)
- `modules/beitraege/internal/api/server.go`, `vos.go` – `Directory` hat `ForgetMember`; `/vos/erase?subject_kind=member` ruft sie vor `Store.EraseMember` auf
- `modules/beitraege/internal/api/vos_test.go` – `TestEraseForgetsMember`: Familie anlegen (Anna im Cache bestätigt) → Testkern entfernt Anna → erase → `POST /api/member-reductions`, `PUT /api/payers/<anna>` und `PUT /api/payers/<ben>` mit `payer_member: anna` ergeben `422 unknown_member`, der Export bleibt leer. Gegenprobe ohne den Aufruf in `erase`: Der Test schlägt fehl.
- `modules/beitraege/internal/coredir/coredir_test.go` – `TestForgetMember`: Das Pseudonym ist sofort unbekannt, beim Kern wird neu abgefragt, andere Pseudonyme bleiben bekannt, und ein Aufruf vor dem ersten Abruf löst keine Panik aus
- `internal/session/session.go`, `oidc.go` – Die Sitzung übernimmt den Anzeigenamen nicht mehr (Feld `Name` entfernt, bis B4a)
- `internal/api/records.go`, `docs/datenschutz/beitraege.md` – Beim Eintrag `sessions` ist der Anzeigename gestrichen (de/en)
- `packaging/write-pins` – überlange Kommentarzeile umgebrochen
- `modules/beitraege/README.md` – Satz zum 30-Sekunden-Fenster ergänzt, in dem ein Schreiben trotz nicht erreichbarem Kern durchgeht, und dass ein gelöschtes Mitglied sofort aus diesem Fenster herausfällt

Prüfungen: ./scripts/check – grün

Review-Punkte:
- Security 1 (mittel, Forget vor EraseMember): behoben, mit Test wie verlangt
- Security 2 (niedrig, Anzeigename in der Sitzung): behoben, auch in Records und Datenschutz-Doku
- Code 1 (niedrig, `unreleased()` dreifach): nicht geändert. Der Review hält das für vertretbar, die Funktion fällt mit B4a weg.
- Code 2 (niedrig, lange Kommentarzeile write-pins): behoben
- Code 3 (niedrig, 30-s-Fenster im README): behoben

Hinweise für Reviewer:
- `ForgetMember` setzt `fetched` auf null. Dadurch fragt die nächste Prüfung eines beliebigen Pseudonyms den Kern einmal neu ab, meist bekommt sie `304`. Ist der Kern dann nicht erreichbar, ergibt das Schreiben `503`. Das ist Absicht: lieber sicher als aus dem Cache.
- Führt der Kern das Pseudonym noch (Löschung vor dem Entfernen aus dem Register), wird es nach dem neuen Abruf wieder als bekannt geführt. Maßgeblich ist der Kern.
