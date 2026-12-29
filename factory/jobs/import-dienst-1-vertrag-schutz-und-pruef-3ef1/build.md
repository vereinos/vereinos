## Runde 1
Status: FERTIG

Commits:
- d270ff073 chat: raise to 2026.12.1 for the changed SDK
- 03c82e3b3 Import contract for modules: manifest, protected bodies, checks
- f7641c886 calendar: month view keeps events of today that are over

Geändert:
- `core/internal/manifest/imports.go`, `manifest.go`, `sdk/module.schema.json`: Vertrag 3, `provides.imports`, `ImportKind`, `HasMemberImport`. Das Muster der Namen steht jetzt einmal unter `$defs/text`, `$defs/label` verweist darauf.
- `core/internal/oidc/calltoken.go`, `core/internal/modcall/{modcall,verify}.go`, `sdk/vosauth/call.go`, `vosauthtest`: Claim `vos_body_sha256`, Prüfung als Schritt 6, `CallTokenBody` für Tests. Die übrigen geänderten Test-Signer folgen nur der neuen Signatur von `CallToken`.
- `sdk/testdata/vos-call/body-cases.json`, `body-jwks.json`: 23 Fälle, erzeugt mit `-update-body`. `cases.json` und `jwks.json` sind unverändert.
- `sdk/contracts/vos-import-*.v1.json`, `vos-error.v1.json` (`forbidden`), `sdk/vosconform/import.go`: Schemas und Prüffunktionen.
- `core/internal/modcall/import.go`: `ImportCheck`, `ImportSave`, noch ohne Aufrufer.
- `core/internal/store/migrations/0058_import_member_modules.sql`: beide Trigger auf `erasure_member_modules` erweitert.
- `sdk/vosconform/conformtest/import.go`: `conformtest.Import` mit Selbsttest (ein korrektes Modul, zehn Module mit je einem Fehler).
- Doku laut Spec, dazu ein Satz in `docs/mitglieder.md` und `CHANGELOG.md`.
- `modules/chat`: 2026.12.1, Pin aus `packaging/module-images.json` entfernt.
- **Außerhalb der Spec:** `web/app/src/pages/calendar.tsx` mit Test, siehe Prüfungen.

Prüfungen:
- `./scripts/check` – grün, zuletzt auf dem Stand von f7641c886.
- `./scripts/browsercheck --core` – im dritten Lauf grün (232/232, `.cache/browsercheck/20261228T203358Z`). Davor:
  - Lauf 1 rot: Ablauf `kalender` in allen vier Projekten. Ursache ist ein Fehler, der schon auf `main` ist: Die Monatsansicht rechnet „heute“ ab der aktuellen Uhrzeit statt ab Mitternacht, beendete Termine fehlen in der Tagesliste. Der Ablauf legt einen Termin von 19 bis 21 Uhr an und scheitert deshalb nach 21 Uhr. Behoben in einem eigenen Commit; der neue Test ist ohne die Korrektur rot. Der Commit lässt sich einzeln weglassen, der Browsercheck ist dann abends rot.
  - Lauf 2 rot: `person-aendern` (desktop-dunkel) mit HTTP 500. Im Log des Kerns steht der bekannte `disk I/O error (6410)` bei `POST /api/v1/auth/invite/finish`. Ohne Änderung wiederholt.

Review-Punkte: keine (Runde 1)

Hinweise für Reviewer:
- **Rechte und Daten:** Ein Modul mit einem Feld `type: member` bekommt künftig Löschung und Auskunft der Mitglieder (Migration 0058). Keine neue Tabelle, kein neues Kern-Recht, keine neue Abhängigkeit, nichts unter `.claude/`. Im laufenden Kern ruft niemand den Import auf.
- **Änderung für Module:** Hinter `CallGuard` ist `Body` ohne den Claim immer leer. Bisher sah ein Handler einen ungeschützten Inhalt; kein Modul im Repository nutzt das.
- Festlegungen, die die Spec offen lässt:
  - Beide Antworten tragen auch `contract`, `module` und `kind`, wie `vos-club-export.v1`.
  - Antwort auf `save` höchstens 64 KiB.
  - Falsche Zellwerte sind Fehler der Zeile, `400` gilt nur für Verstöße gegen den Vertrag.
  - Stehen weniger als 500 Fehler in der Liste, muss jede Zeile aus `failed` darin vorkommen.
- `ImportOptions` hat zusätzlich `Stored`: Ohne den gespeicherten Eintrag kann das Werkzeug nicht erkennen, ob ein Modul Bestehendes ändert.
- `not_sent` umfasst auch Anfragen, die der Kern selbst nicht abschickt (kein `state`, über 4 MiB). Sobald eine Verbindung stand, ist jeder Fehler `unclear`.
- Bekannte Abweichungen zwischen Schema und `manifest.Parse` stehen als `schemaOK` in `imports_test.go`: Verweise zwischen Feldern, doppelte Namen und Kreise sieht nur der Kern; `null` lehnt nur das Schema ab.
- Nicht geprüft: Den Abbruch des Moduls nach 30 Sekunden kann `conformtest.Import` nicht sehen (so dokumentiert). Der Race-Detector lief nicht, das Go-Image hat kein cgo.

## Runde 2
Status: FERTIG

Commits:
- 904054930 Import contract: distinct names, field help, fixed call errors

Geändert:
- `core/internal/manifest/imports.go`, `imports_test.go`, `sdk/module.schema.json`: eindeutige Namen, Hilfetext `description` je Feld.
- `core/internal/modcall/modcall.go`, `import_test.go`: feste Fehlertexte bei Aufrufen mit Inhalt.
- `core/internal/records/records.go`: Verzeichnis nennt Module mit Mitgliedern in einer Import-Liste.
- `sdk/pflicht-endpunkte.md`, `docs/module-anbieten.md`, `docs/datenschutz/loeschung.md`, `modules/chat/CHANGELOG.md`: Texte aus den Reviews.

Prüfungen:
- `./scripts/check` – grün auf dem committeten Stand.
- Import-Tests in `modcall` und `manifest` je 15-mal wiederholt – grün.
- `./scripts/browsercheck --core` – Lauf 1 rot (230/232, `.cache/browsercheck/20261228T210813Z`): `import-einschalten` in desktop-hell und mobile-dunkel mit HTTP 500. Im Log des Kerns steht zu beiden `disk I/O error (6410)` bei `POST /api/v1/club-import/members`, der bekannte Fehler. Ohne Änderung wiederholt, Lauf 2 grün.

Review-Punkte:
- Code 1 (Namen): behoben. Listennamen sind je Sprache eindeutig. Ein Feldname darf weder Name noch Spaltenname eines anderen Felds sein. **Strenger als verlangt:** Das gilt bei Feldern über beide Sprachen hinweg, damit eine deutsche Vorlage auch bei englischer Oberfläche eindeutig bleibt. Und `number_headers` darf den eigenen Feldnamen nicht wiederholen, weil er für den Namen des Mitglieds steht.
- Code 2 (`save` mit Zeilenfehler): behoben, Satz im Vertrag.
- Code 3 (Verzeichnis): behoben, nur Text (de/en), keine neuen Daten.
- Security 1 (Fehlertexte): behoben. Bei Aufrufen mit `Body` gibt es nur noch `context.Canceled`, `context.DeadlineExceeded`, `ErrNoConnection`, `ErrConnectionLost` und `ErrInvalidAnswer`; vom ursprünglichen Fehler bleibt nichts erhalten. `TestImportNotHTTP` lässt ein Modul die Zellen in sechs Formen roh zurückschicken und prüft Fehler und Log. Aufrufe ohne Inhalt sind unverändert.
- UX 1 bis 4: behoben. Das Beispiel für `message` nennt jetzt, was in der Tabelle zu tun ist.
- UX 5 (Hilfetext): ergänzt. `description` je Feld, freiwillig, de und en Pflicht, je 1–200 Zeichen, ohne Steuerzeichen; in Schema, Prüfung, Tests und Doku.
- UI: keine Befunde.

Für Job 2 festgehalten:
- **Zustimmung nicht hier gebaut.** Sie braucht eine Angabe in der API, Oberfläche und eine Regel für Updates. Sie muss vor dem ersten Release mit Vertrag 3 nennen, dass das Modul Kennungen von Mitgliedern erhält, und auch für schon installierte Module eingeholt werden, bevor der Import das erste Pseudonym sendet.
- Zellen über 1000 Zeichen und Anfragen über 4 MiB muss der Kern selbst abfangen und verständlich melden.
- Spaltennamen zuerst nach der Regel des Vertrags vergleichen (Groß/klein und Rand egal). `clubimport.normalize` wirft auch Satzzeichen weg und kann dadurch zwei erlaubte Namen gleich machen.

Für Job 3 festgehalten: Die zweite Spalte eines Mitgliedsfelds (Nummer) hat keinen eigenen Namen im Manifest. Der Kern muss ihn für die Vorlage so bilden, dass er mit keinem anderen Feld zusammenfällt.

Hinweise für Reviewer:
- Rechte, gespeicherte Daten, Abhängigkeiten und `.claude/` sind unverändert gegenüber Runde 1. Kein SDK-Etikett.
- Die Regeln zu den Namen kann das Schema nicht prüfen; die Fälle stehen mit `schemaOK: true` in `imports_test.go`.

## Runde 3
Status: FERTIG

Commits:
- 73b169979 Processing record: clearer recipients of the member register

Geändert:
- `core/internal/records/records.go`: Empfänger von `member_register` (de und en), nur Text.

Prüfungen:
- `./scripts/check` – grün; der geprüfte Stand wurde unverändert committet.
- `./scripts/browsercheck --core` – im ersten Lauf grün (232/232, `.cache/browsercheck/20261228T214604Z`), kein „disk I/O error“ gemeldet.

Review-Punkte:
- UX 1 (Empfänger): behoben. „Nur“ steht nicht mehr über beiden Fällen, Module mit Import-Liste sind ein eigener Satz. Abweichung vom Vorschlag: „Beim Import“ / „during the import“ ergänzt, weil ein Modul mit Import-Liste zusätzlich eine der Berechtigungen haben kann und darüber mehr erhält.
- Sachlich geprüft gegen `sdk/pflicht-endpunkte.md`, `spec.md` und `manifest/imports.go`: Ein Mitgliedsfeld kommt beim Modul nur als Pseudonym an.

Hinweise für Reviewer: Keine Änderung an Verhalten, Rechten, Daten oder Abhängigkeiten.
