## Runde 1
Status: FERTIG
Commits: 559ac9b imkerei: receipts at stock movements and honey lots (3d) · 36dcb07 Merge branch 'main' into factory/imkerei-belege-3d-8f3b · 6ac9408 imkerei: receipts in the stock history and on the lot page
Geändert:
- `modules/imkerei/internal/store/migrations/0017_attachments.sql` – Tabelle `attachments` (STRICT, `target_kind`-CHECK inkl. sale/invoice/cash_report, ohne FK), Indizes `(owner_sub,target_kind,target_id)`, `(sha256)` und zusätzlich `(target_id)` für die Trigger; Trigger: UPDATE geschützter Zeilen verboten, DELETE geschützter nur ohne Bewegung und ohne `medicine_record_holds`-Zeile (`kind='ACQUISITION' AND source_id`), AFTER DELETE auf `stock_movements`/`honey_lots` löscht ungeschützte Belege; dazu `attachment_orphans` (nur SHA-256) als Warteschlange für `Collect`, gefüllt von einem AFTER-DELETE-Trigger auf `attachments`.
- `modules/imkerei/internal/files/` (neu) – angepasste Kopie von chat/files: `Receive` (streamt mit Limit, sniffing vor dem ersten Schreiben, nur PDF/JPEG/PNG/WebP, sonst `ErrUnsupported`), `StripJPEG` (entfernt APP1 auch zwischen Scans und alles nach EOI, nur Standardbibliothek), `Keep`/`Collect`/`Sweep` unter einem Lock (Keep räumt die Temp-Datei in jedem Fall), `Serve` mit den Kopfzeilen aus Konzept §9, `FreeBytes` (statfs auf linux/darwin/freebsd, sonst „unbekannt“).
- `modules/imkerei/internal/store/attachments.go` (neu) – Anlegen mit Ziel-, Anzahl- (20) und Kontingentprüfung in derselben immediate-Transaktion, Liste/Lesen/Löschen je Ziel mit `owner_sub`, `DeleteUnreferencedBlobs`/`HasBlob` über alle Halterinnen, Export (held), `deleteFreeAttachments`.
- `store/holds.go`, `store/members.go` – `PurgeHolds` und `Erase` löschen freie geschützte Belege; Export bekommt `Attachments`.
- `modules/imkerei/internal/api/attachments.go` (neu), `server.go` – 8 Routen (`apiRight(RightWrite)` bzw. `apiUpload` = `apiWith` mit `bodyMultipart`, Origin-Prüfung bleibt), Slots 2/Person (429), 507 vor dem Lesen, 413/415/400/409, `/vos/export/files/{id}`; nach jedem schreibenden `/api`-Aufruf `Files.Collect` (eine Lesezeile, solange nichts verwaist ist), damit jeder Löschweg (Charge, Abfüllung, Stand, Volk, Aktion …) die Dateien nach dem Commit wegräumt.
- `api/vos.go` – `data.attachments` (mit `targetKind`, `targetId`, `held`) und `files` im Export, Collect nach Erase, Datenarten `attachments` und `attachment_orphans` in `/vos/records`.
- `cmd/imkerei/main.go` – `files.Open`, `Sweep` beim Start (alles ohne Zeile), stündlich `Collect` nach `PurgeHolds`, neue Variable `IMKEREI_MIN_FREE_MB` (Standard 512).
- `scripts/browsercheck` – setzt `IMKEREI_MIN_FREE_MB=1`, weil `/data` dort ein 64-MB-tmpfs ist (sonst 507).
- `0016_containers.sql` – war in Runde 1 ein Platzhalter; beim Merge mit main durch die echte Datei von imkerei-gebinde ersetzt. `store.go migrate` nicht angefasst.
- `web/imkerei/src/api/attachments.ts`, `components/attachments-panel.tsx` (neu) – Liste (aufklappbar, lädt erst beim Öffnen), Öffnen im neuen Tab, „Foto aufnehmen“ (nur `(pointer: coarse)`, `capture="environment"`), „Datei wählen“, Fortschritt per XHR, HEIC→JPEG per Canvas oder Hinweis „Maximale Kompatibilität“, Schloss + „Aufbewahrt wie das Bestandsbuch“, Löschen mit ConfirmDialog, offline aus mit Hinweis, Fehlertexte je Status/Code.
- `stock-history-dialog.tsx` (+2 Zeilen), `lot-detail.tsx` (+2 Zeilen), Locales de/en (neuer Block `attachments`, additiv), `test/fake-server.ts` (Belege-Routen, FormData, Fake-XHR), `inventory.test.tsx` (erwarteter Text der Bewegung endet jetzt auf „Belege“).
- Tests: `files/files_test.go`, `store/attachments_test.go`, `api/attachments_test.go`, Konformität mit `files` in `vos_test.go`, `src/attachments.test.tsx`, E2E `lager.spec.ts`/`honig.spec.ts`.
- Doku: Modul-README (Abschnitt „Belege“, API, Umgebung, Pflicht-Endpunkte, Datenarten), `docs/datenschutz/imkerei.md`.
- `module.json` 2026.11.15. `packaging/module-images.json` war auf main schon `{}` – kein Eintrag `imkerei` zu entfernen.
Prüfungen: ./scripts/check – grün (`# skipped 0`). Browserprüfung `--flow imkerei/lager` und `--flow imkerei/honig`: je 4/4 grün (360 px/Desktop, hell/dunkel, CSP, Konsole, axe).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Akzeptanzkriterien → Tests: AC1 `TestMigration0017` (von 15 und 16), AC2/7 `TestAttachmentsAPI`, AC3 `TestAttachmentTypes` + `files.TestDetect`, AC4 `TestAttachmentJPEG` + `files.TestStripJPEG`, AC5 `TestAttachmentLimits`/`TestAttachmentDefaultLimit` (echte 10 MB + 1)/`TestAttachmentConcurrentUploads` (jeweils Temp-Ordner leer), AC6 `TestAttachmentRoles`, AC8 `TestAttachmentsGoWithTheirTarget` (api + store) + `files.TestDuplicateRacesCollect`, AC9 `TestAttachmentsErase` + `store.TestEraseAndPurgeAttachments`, AC10 `TestVosConformance/medicine record held` (mit zwei Belegen, `RetainedData` um `attachments` erweitert), AC11 `TestAttachmentLogs`, AC12 `attachments.test.tsx` + E2E.
- Eigene Entscheidungen: `attachment_orphans` statt Verzeichnis-Scan in `Collect` (billig, auch für Kaskaden); `Collect` nach jedem schreibenden `/api`-Aufruf statt an einzelnen Routen; 10 MB = 10 000 000 Byte (passt mit Multipart-Rahmen unter die 10 MiB des Ingress); Upload-Lesefrist 5 min per `ResponseController`; 20 je Ziel → `409 attachment_limit` (Spec nennt keinen Status); `Sweep(cutoff)` statt `Sweep(now)` (Start: alles, stündlich wäre `now-SweepAge`, wird derzeit nur beim Start gerufen); Fehlercodes stehen im Feld `message` (NestJS-Form des Moduls).
- Bei abgelaufenem Bestandsbuch (keine Sperre) löscht `/vos/erase` auch die geschützten Belege sofort (`TestEraseAfterTheHold`).
- Mit Exif geht die Drehung eines Fotos verloren (im README vermerkt).

## Runde 2
Status: FERTIG
Commits: 32e74c6 imkerei: clearer receipt texts, photo shrinking, metadata of PNG/WebP (vorher `git merge main`: bereits aktuell)
Geändert:
- `web/imkerei/src/components/attachments-panel.tsx`: Schutztext in Alltagssprache, Schloss mit sichtbarer Beschriftung und `title`, Hinweis und Rückfrage vor dem Hochladen an ein Arzneimittel, Zustand „Foto wird vorbereitet …“ / „Beleg angehängt.“ in `role="status"`, Knöpfe während der Vorbereitung gesperrt, Löschknopf mit Text „Löschen“ (aria-label mit Dateiname bleibt), Anzahl in der Zusammenfassung (ohne Belege dezenter), Fokusring an `<summary>`, `min-w-0`/`break-words` am Schloss-Hinweis, Panel verschwindet bei 403.
- `web/imkerei/src/api/attachments.ts`: `toJpeg` ersetzt `heicToJpeg` (HEIC und Bilder über 10 MB, erst volle Größe, dann längste Seite 4000 px und weiter je ×0,75, höchstens 5 Versuche, JPEG 0,85); `RECORD_HOLD_YEARS = 5` (Spiegel von `store.HoldYears`); nach Upload/Löschen an einer Bewegung wird auch der Verlauf neu geladen (Anzahl).
- `stock-history-dialog.tsx`: gibt `count` und `medicine` (TREATMENT + PURCHASE/ADJUSTMENT, deckungsgleich mit `holdAcquisitions`) mit; `types/inventory.ts`: `attachments?`.
- Locales de/en: neue Schlüssel (`titleCount`, `protectedText`, `medicineHint`, `attachTitle`/`attachText`/`attach`, `preparing`, `done`, `deleteButton`), neue Texte für `protected`, `deleteText`, `error.tooLarge` (Tipp), `error.quota` (andere Buchungen, geschützte nicht löschbar), `error.storage` („die Person, die VereinOS betreut“), `error.protected` (wie der Schutztext).
- `store/inventory.go`, `api/inventory.go`: Zahl der Belege je Bewegung (Unterabfrage über Index `attachments_target_id`), nur in `GET …/items/{id}/movements` (eigener Typ `movementListJSON`, damit Export und POST-Antwort unverändert bleiben); Golden `inventory-movements.json` nachgezogen.
- `files/png.go` (neu): `StripPNG` verwirft `eXIf`, `tEXt`, `zTXt`, `iTXt`, `tIME` und alles nach IEND; jeder Chunk hat seine eigene CRC, der Rest bleibt Byte für Byte.
- `files/webp.go` (neu): `StripWebP` verwirft `EXIF` und `XMP `, löscht die Kennzeichen Exif/XMP in `VP8X` und schreibt die RIFF-Größe am Ende per `WriteAt` (Offset 4); `Receive` bildet den Hash bei WebP danach aus der Datei. Alles nach dem Container/Bildende wird bei allen Bildern verworfen (zählt aber gegen das Limit).
- `api/attachments.go`: `SetWriteDeadline(uploadTime + 30 s)` zusätzlich zur Lesefrist; `validName` mit `' '`/`' '`; Kommentar `collectFiles`.
- `api/server.go`: `statusWriter` bekommt `Unwrap()` – **Befund nebenbei:** ohne das erreichte `http.NewResponseController` die Verbindung hinter `logged` nie, die Lesefrist aus Runde 1 war also wirkungslos (Fehler wurde ignoriert). `apiWith` ruft `collectFiles` nur noch bei Status < 400.
- `cmd/imkerei/main.go`: Doc-Kommentar wieder an `loadZone`.
- Doku: README (Annahme, Datenarten), `docs/datenschutz/imkerei.md`, `/vos/records` (Text: Bilder ohne Exif/XMP statt nur JPEG).
- Tests: `files.TestStripPNG`, `files.TestStripWebP` (je mit Receive, Hash/Größe, kaputte Strukturen), `api.TestAttachmentSlowUpload` (echter Server mit Read-/WriteTimeout 200 ms, Body über ~0,7 s; scheitert ohne die Änderung mit „use of closed network connection“), `api.TestMovementAttachmentCount`, Vitest: Warnung + Rückfrage am Arzneimittel, Anzahl + 403, Verkleinern großer Fotos mit Statusanzeige, Tipp wenn Verkleinern scheitert, Texte; E2E `lager.spec.ts` bestätigt die Rückfrage.
Prüfungen: ./scripts/check – grün (`# skipped 0`). Browserprüfung `--flow imkerei/lager` und `--flow imkerei/honig`: je 4/4 grün.
Review-Punkte:
- UX 1 [hoch] Schutztext: behoben (Schloss „Gesetzlich aufbewahrt, nicht löschbar“ + Satz „Belege zu Tierarzneimitteln gehören zum Bestandsbuch. Das Gesetz verlangt, sie 5 Jahre aufzubewahren …“; `error.protected` gleich formuliert). Die Zahl kommt aus `RECORD_HOLD_YEARS` (Spiegel von `HoldYears`, kein eigener Server-Wert, weil die Liste ein Array ist und eine Konstante dafür kein neues Feld rechtfertigt). Den Satz „danach verschwindet er von selbst“ habe ich bewusst nicht übernommen: Solange das Konto besteht, löscht das Modul geschützte Belege nicht von selbst (nur nach `/vos/erase` mit der Sperre).
- UX 2 [mittel] Hinweis + Rückfrage: behoben (`medicine` vom Aufrufer, Hinweis oben, Dialog „Beleg „…“ anhängen?“ mit „Anhängen“/„Abbrechen“).
- UX 3 [mittel] Große Fotos: behoben (Canvas → JPEG; scheitert es, Tipp „niedrigere Auflösung oder PDF verkleinern“; PDF über 10 MB bekommt denselben Tipp).
- UX 4 [mittel] storage/quota: behoben.
- UX 5–8 [niedrig]: behoben (Anzahl, Status vorbereiten/angehängt, Löschknopf mit Text und klarer Dialogtext, 403 blendet aus; Helfer erreichen `/api/inventory` und `/api/honey` ohnehin nicht).
- Security 1: behoben mit Test (s. o., inkl. `Unwrap`). Die Auslieferung großer Dateien bekommt keine eigene Schreibfrist (nicht verlangt; 10 MB in 30 s ≈ 2,7 Mbit/s).
- Security 2: behoben (PNG/WebP), mit Tests; Doku/Records angepasst.
- Code 1–3: behoben.
- UI 1, 3, 4: behoben. UI 2 (`<progress>` im Dunkelmodus): axe in der Browserprüfung ohne Befund, keine Änderung.
Hinweise für Reviewer:
- `StripWebP` braucht `io.WriterAt` (Größe steht vorn, ist aber erst am Ende bekannt); `countingWriter.WriteAt` reicht an die Datei durch und merkt sich Fehler als `WriteError`.
- PNG verliert auch `tIME` und Text-Kommentare – bewusst, alle sind optional.
- `count` ist nur im Verlauf; die Charge zeigt weiter „Belege“ ohne Zahl (keine Zählung in der Charge, kein neuer Umfang).
