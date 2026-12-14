# Code-Review Runde 1
Prüfungen: ./scripts/check – grün

Geprüft: Diff main...HEAD (37 Dateien) gegen spec.md und build.md, Prüfpunkt R1-a bis R1-f, Tests je Akzeptanzkriterium.

## Befunde
1. [niedrig] modules/finanzen/internal/session – Die Kopie aus spenden, die selbst eine Kopie aus beitraege ist, bringt es auf drei Exemplare, nur der Kommentar und der Cookie-Name weichen ab. Ein gemeinsames Paket (z. B. `sdk/vosession`) liegt nahe, am besten zusammen mit `coredir` (Rollenprüfung) und dem Kern der `fakecore`. Das ist ein eigener Job und kein Mangel dieses Jobs, weil die Spec die Kopie ausdrücklich vorsieht. → Als Backlog-Eintrag aufnehmen, bevor ein viertes Modul kopiert.
2. [niedrig] store/accounts.go `SetOpening` – Die Prüfung „Barkasse nicht negativ“ läuft vor der Jahresprüfung. Ein negativer Betrag für ein unbekanntes Jahr ergibt deshalb `400 invalid` statt `404 year_not_found`. Das verstößt nicht gegen die Spec, aber die Reihenfolge der Fehler ist nicht festgelegt. → Optional: erst Konto und Jahr prüfen, dann den Betrag. Mit F1b-i ohnehin neu zu sortieren.
3. [niedrig] store/years.go – `fiscal_years.year` ist per CHECK auf 2000 bis 9999 begrenzt, `OpenYear` prüft den oberen Rand über „laufendes Jahr + 1“. Beides ist konsistent. Die Konstante 2000 steht aber zweimal (Go und SQL). → Kein Handlungsbedarf, nur zur Kenntnis.

## Bewertung
- **R1-a** ist exakt umgesetzt. Das erste Jahr liegt zwischen 2000 und dem laufenden Jahr, jedes weitere ist `MAX+1` und höchstens laufendes Jahr + 1, Jahre werden nie gelöscht (Trigger) und „heute“ ist Europe/Berlin. `TestYears` deckt dazu Jahreswechsel Berlin gegen UTC, Lücke, Doppel, Vorjahr vor dem ersten Jahr, Typfehler und unbekannte Felder ab. Die Fehlercodes `400 invalid` und `409 year_not_next` sind vom Builder gewählt und stimmig dokumentiert.
- **R1-b** ist umgesetzt. `Areas` hat genau vier Werte, Go und CHECK prüfen sie, ungültige Werte ergeben `400 invalid`.
- **R1-c** ist umgesetzt. `code` und `kind` sind per Trigger und im PATCH (unbekanntes Feld wird abgelehnt) unveränderlich. Der Modus ist bei `CASH` Pflicht und bei `BANK` NULL (Go und CHECK). Konten werden nie gelöscht und die 50er-Grenze wird in derselben Transaktion mit `_txlock=immediate` geprüft. Die zusätzliche Einschränkung „`iban_last4` nur bei `BANK`“ dient der Datensparsamkeit, ist dokumentiert und unkritisch.
- **R1-d** ist umgesetzt. Eine Barkasse darf nicht negativ sein, der Betrag ist auf ±10^11 Cent begrenzt (Go und CHECK) und `OPENING_SET` entsteht nur bei echter Änderung (idempotent). Ein geschlossenes Jahr ergibt `year_not_found`; das ist in F1a nicht erreichbar und für F4a sinnvoll vorbereitet.
- **R1-e:** Die README nennt § 63 Abs. 3 AO und den Hinweis zu § 141 AO. Das ist per `TestRecordsDocumented` abgesichert. Es gibt keine USt-Felder.
- **R1-f:** Alle Fristen stehen nur in `internal/retention`. Der Trigger gegen frühes DELETE im Prüfprotokoll wird bei jedem Start aus `retention.AuditYears` neu geschrieben, damit gibt es keine zweite Quelle für die 10 Jahre.
- **Manifest:** Es entspricht der Spec (nur `core.roles.read`, sechs Rechte, `right_requires`, `role_hints` mit `lesen`). Die Datei `packaging/unreleased-modules` ist ergänzt, `module-images.json` unverändert.
- **Stabilität und Ressourcen:** Zeitlimits sind gesetzt (Server 10/30/30/120 s, Client mit Dial-, Header- und Gesamtlimit), der Rollenabruf hat ein eigenes Limit und der Kernausfall ergibt `503 core_unavailable`. Der Shutdown ist sauber. Es gibt keine Abfragen in Schleifen, keine neue Abhängigkeit und kein Polling.
- **Tests je AK:**
  - AK 1: `TestImports`
  - AK 2: `TestImage`, hinter `VOS_FINANZEN_IMAGE_TEST`, vom Builder gelaufen
  - AK 3: `TestSchema`, `TestChecks`, `TestAuditRetained` (UPDATE, DELETE nach Alter, Format der Einträge)
  - AK 4: `TestKeyState`, `TestRestorePending`
  - AK 5: `TestRights` (alle Routen mit 401, 403, 2xx, fremder Origin, fehlendem Origin und 413, dazu der Kassenprüfer)
  - AK 6: `TestSettings`, `TestSettingsRole`
  - AK 7: `TestYears`
  - AK 8 und 9: `TestCreateAccount`, `TestTooManyAccounts`, `TestPatchAccount`, `TestOpening`
  - AK 10: `retention_test`
  - AK 11: `TestConformance`, `TestAccountExportErase`, `TestRecordsDocumented`
  - AK 12: `TestLogs` (prüft Subjects, Rollen, Kontonamen, Beträge, `iban_last4` und Konto-ID)

  Die Tests prüfen Verhalten über die HTTP-Schnittstelle und nicht die Implementierung.
- **Konventionen:** Englische Kommentare und Bezeichner, `log/slog`, Fehler mit `%w` eingepackt, keine Änderung an `web/`, Kern oder fremden Modulen. Es gibt keinen toten Code, und die generische `Opt[T]` für PATCH ist klein und gerechtfertigt.

Keine Befunde der Schwere hoch oder mittel.

Urteil: OK
