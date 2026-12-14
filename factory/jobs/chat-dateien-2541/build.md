# Build: chat-dateien-2541 (Chat Teil 3a: Dateien)

## Runde 1
Status: FERTIG
Commits: 51ec2a4 chat: files on messages, uploaded in pieces
Geändert:
- `modules/chat/internal/store/migrations/0002_files.sql` – Tabellen `attachments` und `blobs` (STRICT, FK mit CASCADE auf Gespräch und Nachricht, `sha256`/`thumb_sha256` als FK auf `blobs`, damit eine noch benutzte Blob-Zeile nicht gelöscht werden kann).
- `modules/chat/internal/store/files.go` (neu) – Reservieren mit Kontingent in einer Schreibtransaktion, offene Uploads je Konto, `SetReceived` als Compare-and-swap, Abschluss, Vorschaubild, Abbruch, Zugriff (`File`, `ExportFile`), Löschen unbenutzter Blob-Zeilen, Export-Metadaten, Anhängen an Nachrichten.
- `modules/chat/internal/store/messages.go`, `privacy.go`, `store.go` – Nachrichten tragen `attachments`; Löschen einer Nachricht entfernt Anhänge; Export mit `attachments`; Erase löscht alle Uploads der Person; Löschfrist mit abgelaufenen Uploads.
- `modules/chat/internal/files/files.go` (neu) – Ablage `<data>/files/<ab>/<sha256>` (0700/0600), Zwischendateien unter `files/tmp/`, `WriteAt` mit gepooltem 32-KiB-Puffer, `Inspect` (SHA-256, Typ), `Detect` (nur JPEG/PNG/WebP sind Bilder), `Keep`/`Collect`/`Sweep` unter einer Sperre, `Serve` mit `ServeContent` und allen Headern; Fehler ohne Pfade (die enthalten Hashes).
- `modules/chat/internal/api/files.go` (neu), `api.go` – Upload-Endpunkte, Middleware für `application/octet-stream`, Gleichzeitigkeitsgrenzen (16 gesamt, 2 je Konto, 1 je Upload), Dateinamen bereinigen, Downloads, `/me` mit `files`, Nachrichten mit `attachments`, Collect nach Löschen.
- `modules/chat/internal/vos/vos.go` – `/vos/export/files/{id}`, Erase räumt Zwischendateien und unbenutzte Inhalte ab und checkpointet erneut, neue Datenarten in `/vos/records`.
- `modules/chat/internal/retention/retention.go` – nach `Purge` noch `Collect` und `Sweep`, Zählung im Log ohne Kennungen.
- `modules/chat/internal/config/config.go` – `VOS_CHAT_MAX_FILE_MB` (1–100, Standard 25) und `VOS_CHAT_QUOTA_MB` (100–1 048 576, Standard 5120), MiB.
- `modules/chat/cmd/vos-chat/main.go` – Verdrahtung.
- Tests: `api/files_test.go` (AK 1–8, Senden, Namen, Slots), `files/files_test.go` (Rechte, WriteAt, Detect, Collect/Sweep, Wettlauf Dublette ↔ Bereinigung), `retention_test.go` (AK 11), `vos_test.go` (AK 9, 10), `main_test.go` (Log-Test um Upload, Download, Export-Datei, Erase erweitert, AK 12), `image_test.go` (Upload in frisches Volume als 65532, AK 14), bestehende Tests an `/me` und Migration 0002 angepasst.
- `modules/chat/module.json` – Version 2026.10.2; `Dockerfile` – Tag im Kommentar.
- `web/chat/src/lib/upload.ts` (neu) – Upload in Stücken, Fortsetzen nach 409, Wiederholen bei 429/Netz, Vorschaubild per `createImageBitmap` + Canvas (480 px, WebP sonst JPEG).
- `web/chat/src/lib/api.ts`, `lib/chat.ts`, `lib/format.ts` – Typen, Upload-Aufrufe, Zustand der Dateien je Gespräch (nacheinander hochladen, entfernen, mit der Nachricht senden), Dateigröße.
- `web/chat/src/components/file-chips.tsx`, `attachments.tsx` (neu), `composer.tsx`, `conversation-view.tsx` – Büroklammer, Chips mit Fortschritt (`role="progressbar"`) und Entfernen, EXIF-Hinweis, Bild mit Vorschau/`alt`/`noopener`, Datei-Karte mit `download`.
- `web/chat/src/locales/de.json`, `en.json` – neue Texte; `files.test.tsx` (neu), `i18n.test.tsx`, `test/helpers.tsx` – Tests (AK 13).
- `modules/chat/README.md`, `docs/datenschutz/chat.md`, `docs/konzept-chat.md` – API, Umgebung, Ablage, Backup-Hinweis, Datenarten, Restrisiken, Stand.

Prüfungen:
- `./scripts/check` – grün (gofmt, vet, Go-Tests, Manifeste, shellcheck, Typen und Tests aller Web-Pakete).
- `go test -race ./modules/chat/...` in `golang:1` mit `CGO_ENABLED=1` (`docker run --rm`) – grün.
- `VOS_CHAT_IMAGE_TEST=1 … -run TestImage` – grün (45 s; Testbinary mit `./scripts/go-run go test -c` gebaut und auf dem Host gestartet, da kein lokales Go). Container, Volume und Image des Tests sind danach entfernt.
- AK 1: `TotalAlloc` wuchs beim Upload von 25 MiB um etwa 1 MB (Grenze 8 MiB).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- „MB“ in den Grenzen ist MiB (`25 << 20`); AK 2 prüft genau `25 MiB + 1`.
- „Offene Uploads“ für `429 too_many_uploads` zählen nur unfertige Uploads (sonst ließen sich keine 10 Dateien für eine Nachricht vorbereiten); fertige, nicht gesendete zählen im Kontingent und verfallen nach 1 Stunde.
- Ein Stück über 4 MiB oder über `size` hinaus verwirft den ganzen Upload (Zeile und Zwischendatei), wie in der Spec. Ein abgebrochener Request (Lesefehler) schneidet die Zwischendatei auf den letzten bestätigten Stand zurück; der Client setzt fort.
- Sperrreihenfolge: `hub.InOrder` → Datei-Sperre (Erase); Upload-Abschluss nimmt nur die Datei-Sperre. Blob-Zeilen werden nur unter der Datei-Sperre gelöscht (`Collect`), Anhangzeilen dürfen überall verschwinden.
- Scheitert der Commit nach `rename`, bleibt die neue Datei liegen und `Sweep` räumt sie nach 1 Stunde ab (bewusst nicht sofort löschen, falls eine alte Blob-Zeile ohne Datei existiert).
- Das Vorschaubild zählt ins Kontingent, wird aber nicht vorab reserviert (≤ 256 KiB).
- Dateinamen: Steuerzeichen → `400 invalid_name`; zusätzlich zur Spec werden Bidi-Steuerzeichen (z. B. U+202E) zu `_`, damit „Rechnung‮fdp.exe“ nicht wie eine PDF aussieht.
- `type` in der API ist der aus dem Inhalt erkannte Typ ohne Parameter (z. B. `application/pdf`, `text/html`); ausgeliefert wird trotzdem alles außer JPEG/PNG/WebP als `application/octet-stream`. Der Typ bei der Auslieferung wird erneut aus den ersten 512 Byte gelesen.
- Die Oberfläche lädt Dateien nacheinander hoch (hält die Grenze von 2 Anfragen je Konto ein) und hält sie im Store je Gespräch, damit ein Gesprächswechsel Uploads nicht abbricht. Fehlerhafte Dateien blockieren das Senden von Text nicht und fallen beim Senden weg.
- Für die EXIF-„Hilfe“ gibt es noch keine Hilfeseite im Chat; der Hinweis steht unter den Chips im Eingabefeld und im Verarbeitungsverzeichnis.
- Der Image-Test braucht für den Upload-Teil `--network host` (Linux), weil der nachgebaute Kern auf 127.0.0.1 läuft.

Status: OK

## Runde 2
Status: FERTIG
Commits: 7b044c9 chat: count previews in the quota, keep picture size, retry
Geändert:
- `modules/chat/internal/store/files.go` – `SetThumbnail(…, Preview, quota, …)` prüft in derselben Schreibtransaktion: Zählt der Inhalt noch nicht (kein Anhang verweist per `sha256` oder `thumb_sha256` darauf) und gilt `usedBytes + size > quota`, dann `ErrQuota` (→ `507 quota_exceeded`). Neu `MaxUnsentUploads = 2 × MaxAttachments = 20` je Konto (offen oder fertig, nicht gesendet) in `CreateUpload` → `429 too_many_uploads`. `Attachment` trägt `thumbnail_width`/`thumbnail_height` (omitempty).
- `modules/chat/internal/store/migrations/0002_files.sql` – Spalten `thumb_width`, `thumb_height` (NOT NULL DEFAULT 0, CHECK ≥ 0). 0002 direkt ergänzt, weil die Migration noch nicht auf `main` ist.
- `modules/chat/internal/files/size.go` (neu) – `PreviewSize`: Maße nur aus dem Kopf (PNG über `png.DecodeConfig`, JPEG über `jpeg.DecodeConfig`, beide Standardbibliothek und ohne Pixel zu dekodieren; WebP von Hand aus `VP8 `/`VP8L`/`VP8X`), Seiten 1–2048 px, sonst nicht ok.
- `modules/chat/internal/files/files.go` – `Keep(ctx, st, …)`: Scheitert der Commit nach `rename`, wird unter der Sperre `HasBlob` geprüft (mit `context.WithoutCancel`) und die Datei ohne Zeile sofort gelöscht; der Dublettenzweig führt ebenfalls `syncDir` aus.
- `modules/chat/internal/api/files.go` – `putThumbnail` nimmt nur Vorschaubilder mit lesbarer Größe (`415` sonst) und übergibt Kontingent und Maße; `api.go` – `removeMember` ruft `collect`, wenn das Gespräch mit dem letzten Mitglied verschwindet.
- Go-Tests: `TestPreviewQuota` (507 bei vollem Kontingent, Datei sofort weg, gezählter Inhalt geht, 415 ohne lesbare Größe), `TestOpenUploadsPerAccount` erweitert (20 nicht gesendete, danach 429, nach dem Senden wieder frei), `TestLeaveLastCollects`, `TestKeepFailedCommit` (neu/Dublette/Zeile ohne Datei), `TestPreviewSize` (tabellengetrieben inkl. WebP-Varianten, Signatur ohne Kopf, zu groß), `TestUpgrade` (DB nur mit 0001 → volle Migrationen, Daten bleiben, neue Tabellen nutzbar), `TestTypes` prüft Maße in der Sendeantwort. Testbilder in `api/files_test.go` sind jetzt echte 4 × 3-Bilder.
- `web/chat/src/lib/chat.ts` – `attach` übernimmt die passenden Dateien und liefert `{code: 'too_many_files', count}`; `retryFile` für Fehler außer `file_too_large`, `quota_exceeded`, `storage_full`, `not_signed_in` (die gewählte `File` bleibt dafür im Speicher, bis die Datei fertig, entfernt oder endgültig gescheitert ist); 401 setzt den Chip auf `not_signed_in`, dann Erneuerung; `PendingFile.image` aus dem Browser-Typ.
- `web/chat/src/lib/upload.ts` – Vorschaubild liefert Maße mit, ein zweiter Versuch nach 429/Netz; `lib/api.ts` – Felder `thumbnail_width/height`.
- `web/chat/src/components/attachments.tsx` – Bild mit `width`/`height` (auf höchstens 288 px Höhe skaliert) und `aspect-ratio`, `h-auto max-w-full`; `aria-label` „… in neuem Tab öffnen“ am Link. `file-chips.tsx` – Knopf „Noch einmal hochladen“ (`RotateCw`, `aria-label`), EXIF-Hinweis nur mit Bild. `composer.tsx` – Hinweis mit Anzahl, `too_many_attachments`.
- `web/chat/src/locales/de.json`, `en.json` – `files.retry`, `errors.too_many_files_one/_other`, `errors.too_many_attachments`; Fehlertexte sagen nicht mehr „Entferne die Datei“, wo ein neuer Versuch geht.
- `web/chat/src/files.test.tsx` – Teilübernahme (8 + 5 → 10, „3 Dateien wurden nicht angehängt“, de/en mit Plural), Erneut versuchen nach 429 und 500, kein Knopf bei endgültigen Fehlern, 401 → Chip-Text, EXIF nur mit Bild, Bildmaße/`aspect-ratio`/`aria-label`, Vorschaubild nach 429 erneut.
- `modules/chat/README.md`, `docs/datenschutz/chat.md` – Vorschaubild im Kontingent, 20 nicht gesendete Uploads, Maße aus dem Kopf, Antwortformat, neue Bedienung, Restrisiko „Dubletten über die Antwortzeit“.

Prüfungen:
- `./scripts/check` – grün (gofmt, vet, Go-Tests, Manifeste, Typen und Tests aller Web-Pakete; chat 122 Tests).
- `go test -race -count=1 ./modules/chat/...` in `golang:1` mit `CGO_ENABLED=1` (`docker run --rm`) – grün.
- Image-Test (`VOS_CHAT_IMAGE_TEST=1`) in dieser Runde nicht erneut gelaufen: Er lädt kein Vorschaubild hoch, und die geänderte Migration läuft in allen Store-/API-Tests.

Review-Punkte:
- Security 1 (mittel, Vorschaubild umgeht Kontingent) – behoben: Prüfung in `SetThumbnail` in derselben Transaktion, dazu höchstens 20 nicht gesendete Uploads je Konto; Tests.
- Security 2 (Commit nach `rename` gescheitert) – behoben: `HasBlob` unter der Sperre, Datei ohne Zeile sofort gelöscht; Test.
- Security 3 (letztes Mitglied tritt aus) – behoben: `collect` nach `RemoveMember` mit `Deleted`; Test.
- Security 4 (Timing der Dublette) – behoben, soweit möglich: `syncDir` auch im Dublettenzweig, Restrisiko im Verarbeitungsverzeichnis.
- UI 1 (mittel, Layout-Sprung) – behoben. Wahl: Maße serverseitig aus dem Kopf, nicht vom Client: Sie sind dann verlässlich (ein Client kann keine falschen Maße behaupten, die den Verlauf verzerren), es braucht kein neues Feld im Upload-Protokoll, und das Lesen ist begrenzt (Vorschaubild ≤ 256 KiB liegt ohnehin im Speicher, `DecodeConfig` liest nur bis IHDR/SOF, WebP nur 30 Byte). Kein `x/image/webp` (wäre eine neue Abhängigkeit). Der Client kennt die Maße seines Canvas und setzt sie für den eigenen Anhang sofort.
- UI 2 (`aria-label` am Bildlink) – behoben.
- UX 1 (mittel, Erneut versuchen) – behoben für `network`, `too_many_uploads` und alle sonstigen Codes; nicht für „zu groß“, „Speicher voll“ und abgelaufene Sitzung (ein neuer Versuch hilft dort nicht).
- UX 2 (mittel, 10er-Grenze) – behoben: passende Dateien kommen dazu, der Hinweis nennt die Zahl der übrigen (Plural de/en).
- UX 3 (`too_many_attachments`) – behoben: eigener Text im Client.
- UX 4 (Sitzungsablauf) – behoben: Chip zeigt `not_signed_in` („Hänge die Datei danach noch einmal an“). Dateien über die Anmeldung hinweg zu merken ginge nur mit IndexedDB und bleibt außen vor.
- UX 5 (EXIF-Hinweis) – behoben: nur, wenn der Browser eine Datei als `image/*` meldet (auch HEIC, das ebenfalls EXIF trägt).
- Code 1 (Upgrade-Test) – behoben: `TestUpgrade`.
- Code 2 (Vorschaubild nach 429/Netz) – behoben: ein zweiter Versuch nach `RETRY_DELAY`.

Hinweise für Reviewer:
- `0002_files.sql` wurde geändert statt eine `0003` anzulegen, weil 0002 noch nicht auf `main` ist. Wer den Branch schon lokal mit Daten gestartet hat, bekommt `ErrMigrationChanged` und muss die Test-DB löschen.
- Ein ersetztes Vorschaubild zählt bis zum Commit noch mit (konservativ): Bei sehr knappem Kontingent kann das Ersetzen eines Vorschaubilds `507` ergeben, obwohl danach Platz frei wäre.
- Ein Vorschaubild, dessen Größe sich nicht lesen lässt oder über 2048 px liegt, ergibt jetzt `415` (vorher genügte die Signatur). Die Oberfläche erzeugt höchstens 480 px.
- `PreviewSize` prüft für WebP nur den ersten Chunk; ein `VP8X` nennt die Leinwand, nicht die Bildgröße – für die Platzreservierung ist das richtig.

Status: OK

## Runde 3
Status: FERTIG
Commits: dfebb61 chat: block sending with failed files, always check preview quota
Geändert:
- `web/chat/src/lib/chat.ts` – `send` sendet nicht, solange ein Chip im Fehlerzustand ist (`failed_files`); neu `isImage(file)`: `image/*` oder, bei leerem bzw. `application/octet-stream`-Typ, Endung `.heic/.heif/.jpg/.jpeg/.png/.webp/.avif/.tif/.tiff`.
- `web/chat/src/components/composer.tsx` – Senden gesperrt, solange eine Datei einen Fehler hat; Hinweis `data-failed` unter dem Feld (per `aria-describedby` verknüpft), mit Anzahl und je nachdem, ob ein Chip „Noch einmal hochladen“ anbietet, „Lade sie noch einmal hoch oder entferne sie“ bzw. „Entferne sie“.
- `web/chat/src/locales/de.json`, `en.json` – `files.failed_one/_other`, `files.failedRetry_one/_other`.
- `web/chat/src/files.test.tsx` – Fehlerfälle (413/507 de/en): Senden mit Text gesperrt, Hinweistext, nach Entfernen frei; neuer Test: nach Netzfehler gesperrt (auch per Submit), nach „Noch einmal hochladen“ gehen Text und Datei; Zählung „2 Dateien …“; EXIF-Hinweis für `IMG_0042.HEIC` ohne Typ, nicht für `liste.txt`; tabellengetriebener Test für `isImage`.
- `modules/chat/internal/store/files.go` – `SetThumbnail` prüft `used + size > quota` immer, ohne Ausnahme für schon gespeicherte Inhalte.
- `modules/chat/internal/api/files_test.go` – `TestPreviewQuota`: bei vollem Kontingent ergeben neuer, fremder (anderes Konto, anderes Gespräch) und eigener Inhalt dieselbe `507`-Antwort; mit Platz geht der eigene Inhalt (`204`) und belegt nichts zusätzlich. Mit dem alten Code schlägt der Test fehl (fremder Inhalt gab `204`).
- `docs/datenschutz/chat.md` – Vorschaubild-Prüfung ohne Ausnahme, neues Restrisiko „Dubletten über das Kontingent“, EXIF-Erkennung über die Endung; `modules/chat/README.md` – Senden gesperrt bei Fehlern, EXIF-Erkennung, Vorschaubild-Kontingent.
Prüfungen:
- `./scripts/check` – grün (chat 137 Tests).
- `go test -race -count=1 ./modules/chat/...` in `golang:1` mit `CGO_ENABLED=1` (`docker run --rm`) – grün.
Review-Punkte:
- UX 1 (mittel, gescheiterte Anhänge fallen still weg) – behoben: Senden gesperrt, solange ein Chip einen Fehler hat, mit Hinweis, was zu tun ist (de/en, Plural); auch `store.send` selbst lehnt ab. Gewählt statt „nach dem Senden melden“, weil so nichts unbemerkt fehlt und die Person vor dem Senden entscheidet.
- UX 2 (niedrig, EXIF über Endung) – behoben: `isImage` mit Endungsprüfung, nur wenn der Browser keinen oder einen generischen Typ meldet (ein konkreter Nicht-Bild-Typ wie `application/pdf` gewinnt).
- Security 1 (niedrig, Bestätigungsorakel in `SetThumbnail`) – behoben mit „immer prüfen“: Das ist die einfachere Variante (eine Abfrage weniger, keine Fallunterscheidung) und verrät gar nichts, auch nichts über eigene Inhalte. Preis: Nahe am vollen Kontingent wird auch ein Vorschaubild abgelehnt, das keinen Platz zusätzlich bräuchte; die Datei geht dann ohne Vorschaubild (Karte statt Bild), was bei vollem Speicher vertretbar ist. Die Dublettenzählung beim Upload bleibt als indirekter Kanal und steht jetzt als Restrisiko im Verarbeitungsverzeichnis.
Hinweise für Reviewer:
- Die Kontingentprüfung beim Vorschaubild ist jetzt etwas strenger als die tatsächliche Belegung (Inhalt schon gespeichert → zählt trotzdem beim Prüfen); das ist gewollt.
- Ein Chip mit `not_signed_in` (Sitzungsablauf) sperrt das Senden ebenfalls, bis er entfernt ist; der Chip-Text sagt bereits, die Datei neu anzuhängen.
- Für den Race-Test habe ich kurz ein eigenes Docker-Volume (`vos-gomod`) angelegt und danach wieder entfernt.

Status: OK
