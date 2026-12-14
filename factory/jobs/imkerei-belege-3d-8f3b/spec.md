# Imkerei 3d: Belege an Lagerbewegungen und Honigchargen

## Ziel
Bisher kann eine Imkerin ihren Erwerbsnachweis (Rechnung vom Tierarzt, Lieferschein Gläser, Untersuchungsbefund) nur auf Papier oder im Fotoalbum aufheben. Danach hängt sie Belege (PDF, JPEG, PNG, WebP) direkt an eine Lagerbewegung oder eine Honigcharge, am Handy auch als frisches Foto. Belege zum Erwerb von Tierarzneimitteln bleiben so lange erhalten wie das Bestandsbuch.

## Umfang
- **Migration `0017_attachments.sql`** (Modul imkerei; 0016 und 0018 sind reserviert): Tabelle `attachments` (`STRICT`) nach Konzept Abschnitt 4: `id, owner_sub, sha256, name, type, size, target_kind, target_id` (ohne FK), `protected (0|1), retain_until?, created_by_sub?, created_at`. `target_kind` hat den CHECK `movement|lot|sale|invoice|cash_report`, damit Verkauf/Rechnung/Kasse (3e/3f) ohne Tabellenumbau anhängen können. In 3d gibt es nur Routen für `movement` und `lot`. Indizes `(owner_sub, target_kind, target_id)` und `(sha256)`.
- **Trigger:** `UPDATE` auf Zeilen mit `protected = 1` ist verboten. `DELETE` einer geschützten Zeile geht nur, wenn weder `stock_movements.id` noch `medicine_record_holds.source_id` gleich `target_id` existiert. Für geschützte Belege bleibt `retain_until` also `NULL`, sie leben so lange wie Bestandsbuch-Eintrag bzw. Sperr-Zeile. `AFTER DELETE` auf `stock_movements` und `honey_lots` löscht die ungeschützten Anhänge des Ziels. So räumt jeder Löschweg mit auf (Löschen der Charge, Löschen der Abfüllung, Erase, Kaskaden).
- **Geschützt** ist ein Anhang, wenn er beim Anlegen an einer Bewegung `PURCHASE`/`ADJUSTMENT` eines Postens der Kategorie `TREATMENT` hängt, also an einem Eintrag des Bestandsbuchs (wie `recordEntries` in `store/holds.go`). Alle anderen Anhänge sind ungeschützt.
- **Paket `modules/imkerei/internal/files`**: angepasste Kopie von `modules/chat/internal/files`. Ablage `<IMKEREI_DATA>/files/<ab>/<sha256>` (0700/0600), Temp unter `files/tmp`, `Keep`/`Collect`/`Sweep` unter einem Lock, `Serve` mit den Kopfzeilen aus Konzept Abschnitt 9. Neu: `Detect` nur für PDF/JPEG/PNG/WebP, HEIC und alles andere ergibt `415`. `StripJPEG` entfernt APP1-Segmente (Exif, XMP) und läuft nur mit der Standardbibliothek. Der Hash wird erst über die bereinigte Datei gebildet. Ein Import über die Modulgrenze geht wegen `internal` nicht, daher die Kopie.
- **Store** `store/attachments.go`: anlegen (Ziel und Kontingent in derselben `immediate`-Transaktion prüfen), auflisten, lesen und löschen je Ziel, immer mit `owner_sub`. Dazu `DeleteUnreferencedBlobs`/`HasBlob` für alle Halterinnen, also mit geschützten und gesperrten Anhängen.
- **Routen** (alle `apiRight(RightWrite, …)`, Upload als `multipart/form-data` mit der Origin-Prüfung von `apiWith`):
  `GET|POST /api/inventory/movements/{id}/attachments`, `GET|DELETE /api/inventory/movements/{id}/attachments/{attId}`,
  dieselben vier unter `/api/honey/lots/{id}/attachments…`. `GET …/{attId}` liefert die Datei aus, die Liste liefert nur Metadaten. `DELETE` einer geschützten Zeile gibt `409 attachment_protected`.
- **Grenzen (E8, Annahmen):** 10 MB je Datei (`http.MaxBytesReader`, sonst `413`), 250 MB je Halterin und 5 GB je Modul als Summe `size` der Zeilen (sonst `413 quota_exceeded`). Höchstens 2 gleichzeitige Uploads je Person (sonst `429`). Bleiben im Volume weniger als 512 MB frei, gibt es `507`. Je Ziel höchstens 20 Anhänge. Der Dateiname hat 1–200 Zeichen ohne Steuer- und Bidi-Zeichen, sonst `400`.
- **Fristlauf/Start:** `Sweep` verwaister Temp-Dateien und Blobs beim Start. Nach dem Fristlauf der `medicine_record_holds` werden die dann freien geschützten Anhänge gelöscht und danach `Collect` aufgerufen.
- **`/vos/erase`:** ungeschützte Anhänge gehen über die Trigger mit. Geschützte bleiben mit unverändertem `target_id` stehen und werden über die Sperr-Zeile aufgelöst. Dateien entfernt `Collect` erst nach dem Commit.
- **`/vos/export`:** neuer Datenteil `attachments` (Metadaten, gesperrte Einträge mit `held: true` gekennzeichnet) und `files` in `vos-export.v1`. `GET /vos/export/files/{id}?subject=…` liefert nur Anhänge dieses `subject`, sonst `404`. Das Muster ist `modules/chat/internal/vos`.
- **`/vos/records`** und `docs/datenschutz/imkerei.md`: Datenart „Belege“ mit Zweck und Frist (Konzept Abschnitt 8). Modul-README bekommt den Abschnitt Belege.
- **Oberfläche** (`web/imkerei`): Komponente `attachments-panel.tsx` (Liste, Ansehen, Anhängen, Löschen) im Verlauf eines Lagerpostens je Bewegung (`stock-history-dialog.tsx`) und in `lot-detail.tsx`. API in `api/attachments.ts`. Läuft nur online.
- **Version:** `modules/imkerei/module.json` auf `2026.11.15`, Eintrag `imkerei` aus `packaging/module-images.json` entfernen (endgültige Nummer beim Merge).

## Nicht im Umfang
Anhänge an Verkauf, Rechnung und Kassenbericht samt Routen mit `imkerei.verkauf` (3e/3f), Prüfkette `seq/row_sha256/prev_sha256` und `chain_anchors` für Belege (3e-i), `retain_until` nach AO (3f), Anhänge an Bewegungen beim Anlegen (erst die Bewegung speichern, dann anhängen), Offline-Warteschlange für Belege, Vorschaubilder, Virenscanner (E7), HEIC-Bibliothek, E-Rechnung-XML.

## Akzeptanzkriterien
1. Die Migration 0017 läuft auf einer Datenbank mit dem Stand von 0015 und dem Stand von 0016 (falls vorhanden). `PRAGMA foreign_key_check` bleibt leer. Ein `UPDATE` auf einen geschützten Anhang scheitert am Trigger.
2. Ein Upload eines PDF an die eigene Bewegung gibt `201` mit `id, name, type, size, protected`. Laden gibt dieselben Bytes zurück, mit `Content-Security-Policy: default-src 'none'; sandbox`, `nosniff`, `no-store`, `Cross-Origin-Resource-Policy: same-origin`. Die `Content-Disposition` ist bei PDF `attachment` und bei Bildern `inline`.
3. Typ-Tabellentest: PDF/JPEG/PNG/WebP werden angenommen. HEIC, HTML, SVG, ZIP und ein PDF mit Client-MIME `text/html` werden nach Inhalt beurteilt, Fremdes gibt `415`.
4. Ein JPEG mit Exif-GPS und XMP wird ohne APP1-Segmente gespeichert, bleibt dekodierbar (`image/jpeg`), und der gespeicherte `sha256` gehört zum bereinigten Inhalt.
5. Grenzen-Tabellentest: 10 MB + 1 Byte gibt `413`. Ist das Kontingent der Halterin oder des Moduls überschritten, gibt es `413 quota_exceeded` (prüfbar über die Testoptionen). Ein dritter gleichzeitiger Upload gibt `429`. Zu wenig Freiplatz (über die Test-Hook) gibt `507`. Ein ungültiger Dateiname gibt `400`. In keinem Fall bleibt eine Temp-Datei liegen.
6. Rollen-Tabellentest je Route (Bewegung und Charge): die Halterin `2xx`. Fremde Bewegung oder Charge und unbekannte ID geben dasselbe `404`. Sitzung nur mit `imkerei.helfen` gibt `403`, Sitzung nur mit `staende.lesen` gibt `403`. Ein `POST` ohne passende Origin gibt `403`.
7. Ein Anhang an `PURCHASE` eines `TREATMENT`-Postens ist `protected: true`, `DELETE` gibt `409 attachment_protected`. Ein Anhang an einen Zugang von Gläsern ist ungeschützt und lässt sich löschen (`204`).
8. Löscht man eine Charge oder eine Abfüllung (deren `PRODUCTION`-Bewegung), verschwinden die ungeschützten Anhänge. Die Datei wird erst nach dem Commit gelöscht und bleibt erhalten, solange eine andere Zeile (auch einer anderen Halterin) denselben `sha256` hat. Ein Test für Duplikat-gegen-`Collect` wie in chat ist grün.
9. `/vos/erase` mit Arzneimittel-Zugang und Beleg sowie einer Charge mit Beleg: Der Chargen-Beleg und seine Datei sind weg. Der Arzneimittel-Beleg bleibt samt Datei und erscheint im Export mit `held: true`. Nach dem Fristlauf mit vorgestellter Uhr sind Sperr-Zeile, Anhang und Datei weg. `foreign_key_check` bleibt leer.
10. `/vos/export` besteht `sdk/vosconform` mit `files`. `/vos/export/files/{id}` liefert für das richtige `subject` die Bytes, für ein fremdes `subject` `404`.
11. In den Logs aller Tests stehen weder Dateinamen noch Hashes noch Pfade (Log-Test wie `log_test.go`).
12. Oberfläche (vitest + `./scripts/browsercheck`): Im Bewegungsverlauf und in der Charge lässt sich ein Beleg anhängen. Am Handy (360 px) gibt es „Foto aufnehmen“ (`capture="environment"`) und „Datei wählen“. Geschützte Belege zeigen ein Schloss statt „Löschen“. Offline ist der Bereich deaktiviert und zeigt einen Hinweis. Hell und dunkel, CSP, axe sind ohne Befund, alle Texte stehen in de und en.

## Sicherheit & Datenschutz
- Nur die Halterin über `imkerei.staende.schreiben`. Jede Abfrage läuft mit `owner_sub`, das Ziel wird in derselben Transaktion geprüft, fremd und unbekannt geben `404`. Helfer und Gäste haben keinen Zugriff, `imkerei.helfen` bleibt unverändert.
- Belege können Personen enthalten (Lieferant, Tierarzt). Zweck ist der Nachweis von Erwerb und Herkunft. Ungeschützte Belege leben mit ihrem Eintrag, Arzneimittel-Erwerb mit dem Bestandsbuch (Art. 108 VO (EU) 2019/6, `HoldYears`). Gelöscht wird auf Wunsch über das Ziel bzw. `/vos/erase`.
- Der Typ wird per Sniffing bestimmt, nie aus dem Client-MIME, und beim Ausliefern erneut erkannt. Exif/GPS werden serverseitig entfernt. Es gibt keine neue Abhängigkeit (Standardbibliothek).
- Logs enthalten keine Dateinamen, Hashes, Pfade, Losnummern oder Lieferanten. Fehler aus `files` tragen keinen Pfad.
- Dateien liegen nur im Modul-Volume und werden vom verschlüsselten Backup (`imkerei.db` + `files/`) erfasst. Es gibt keinen Zugriff auf Kern-Pakete oder fremde Volumes.

## Bedienung
- Der Bereich „Belege“ ist eine aufklappbare Liste mit Name, Typ, Größe und Datum. Antippen öffnet die Datei in einem neuen Tab (Bilder inline, PDF als Download).
- Die Schaltflächen heißen „Foto aufnehmen“ (nur mobil) und „Datei wählen“. Während des Hochladens gibt es eine Fortschrittsanzeige, die Fehler (`413/415/429/507`) erscheinen als verständliche Texte. Bei HEIC versucht Safari die Umwandlung per Canvas in JPEG. Wo das nicht geht, erscheint der Hinweis „Kamera auf ‚Maximale Kompatibilität‘ stellen“ (E14).
- Löschen läuft über einen Bestätigungsdialog mit „Löschen“ und „Abbrechen“. Geschützte Belege zeigen „Aufbewahrt wie das Bestandsbuch“. Es gibt keinen Assistenten, deshalb kein „Später“ und kein „Jetzt nicht“. Alle Texte laufen über i18n (`locales/de`, `locales/en`), die Tokens kommen aus `web/ui`.

## Vorbild
Stockkarte `Document`/`Photo` (Typen, 20 MB) übernehmen wir als Datenidee, aber mit lokalem Speicher nach SHA-256 statt S3 und 10 MB. Technisches Muster ist `modules/chat/internal/files` (Keep/Collect/Sweep, Serve-Kopfzeilen).

## Später
Belege an Verkauf, Rechnung und Kassenbericht mit Prüfkette und `retain_until` (3e-i/3f, die Spalten sind dafür vorbereitet), Beleg direkt im Zugangsdialog, Vorschaubilder, gemeinsames `files`-Paket für chat und imkerei unter `sdk/`, Offline-Belege.
