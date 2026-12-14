# Chat Teil 3a: Dateien

## Ziel
Im Chat lassen sich bisher nur Texte schicken; Fotos vom Arbeitseinsatz, Protokolle als PDF oder Listen landen deshalb weiter in WhatsApp oder per E-Mail. Nach diesem Job hängt man bis zu 10 Dateien an eine Nachricht. Bilder erscheinen als Vorschau im Verlauf, alles andere als Datei-Karte zum Herunterladen. Dateien sehen nur die Mitglieder des Gesprächs, und sie hängen an Löschfrist, Auskunft und Löschung wie Nachrichten. Der Chat bleibt dabei im Ressourcen-Budget.

## Umfang
**Annahmen** (begründet, sonst nicht blockierend):
- **Hochladen in Stücken:** Der Ingress des Kerns lässt höchstens 10 MiB je Anfrage und 30 s zu (`docs/ingress.md`). Dieser Job ändert den Kern nicht. Deshalb geht ein Upload in Stücken: Der Client schickt 2 MiB je Stück, der Server nimmt höchstens 4 MiB an. Das klappt auch noch mit etwa 1 Mbit/s. Vorbild ist tus (Offset).
- **Einstellbar** über `VOS_CHAT_MAX_FILE_MB` (Standard 25, erlaubt 1–100) und `VOS_CHAT_QUOTA_MB` (Standard 5120, erlaubt 100–1 048 576), genauso wie `VOS_CHAT_RETENTION_DAYS`. Eine Einstellung für die Administration kommt später.
- **Kontingent:** Es zählt jeden Inhalt nur einmal (SHA-256) plus alle noch offenen Uploads mit ihrer angemeldeten Größe.
- **Fristen:** Offene oder nicht gesendete Uploads werden nach **1 Stunde** gelöscht. Dateien gesendeter Nachrichten gelten wie die Nachricht (12 Monate). Löscht die Autorin ihre Nachricht, verschwinden auch die Anhänge.

**Server (`modules/chat/`)**
- Migration `0002_files.sql`. Tabelle `attachments`: `id`, `conversation_id`, `uploader_subject`, `message_id` (NULL bis zum Senden), `name`, `size`, `received`, `sha256` (NULL bis fertig), `type`, `image` (0/1), `thumb_sha256`, `created_at`. Tabelle `blobs`: `sha256` PK, `size`, `created_at`. Gezählt wird über Abfragen auf `attachments`, nicht über einen gespeicherten Zähler.
- Neues Paket `internal/files` für die Ablage unter `<data>/files/<ab>/<sha256>` (Ordner `0700`, Dateien `0600`) und Zwischendateien unter `<data>/files/tmp/`. `/tmp` gibt es auf `scratch` nicht.
- Schreiben ins Volume: erst die Zwischendatei, dann `fsync` und `rename`, danach die Transaktion. Einlagern und Löschen von Blobs schützt eine Sperre im Prozess, sonst entsteht ein Wettlauf zwischen Dublette und Bereinigung. Gelöscht wird eine Datei erst nach dem Commit.
- Typprüfung nur über den Inhalt (`http.DetectContentType` auf den ersten 512 Byte). **Nur JPEG, PNG und WebP** gelten als Bild. Alles andere, auch SVG, HTML und PDF, ist eine Datei. Endung und vom Client angegebener Typ zählen nicht.
- API (Sitzung, `Origin` = `VOS_MODULE_URL`, bestehende Ratenbegrenzung; Nicht-Mitglied → `404`):
  - `POST /api/v1/conversations/{id}/uploads {name, size}` → `201 {id, chunk_bytes}`. Fehler: `413 file_too_large`; `507 quota_exceeded`, dabei wird der Platz atomar in derselben Schreibtransaktion geprüft und reserviert; `429 too_many_uploads` ab 3 offenen Uploads je Konto.
  - `PUT /api/v1/uploads/{id}?offset=N`: Rumpf `application/octet-stream`, höchstens 4 MiB und nie über `size` hinaus. Der Server streamt mit `io.CopyBuffer` (32 KiB) und `http.MaxBytesReader`. Antwort `200 {received}`, beim letzten Stück `200 {attachment}`. Falscher Offset → `409 offset_mismatch {received}`. Volle Platte → `507 storage_full`, der Upload wird verworfen.
  - `PUT /api/v1/uploads/{id}/thumbnail`: höchstens 256 KiB, nur für Bilder, der Inhalt muss JPEG/PNG/WebP sein (sonst `415 unsupported_type`) → `204`. `DELETE /api/v1/uploads/{id}` bricht einen eigenen, nicht gesendeten Upload ab → `204`.
  - `POST …/messages` bekommt `attachments: [id…]`: höchstens 10, eigene, fertig, nicht gesendet, aus demselben Gespräch. `body` darf mit Anhängen leer sein. Nachrichten in API und Ereignissen tragen `attachments: [{id, name, type, size, image, thumbnail}]`.
  - `GET /api/v1/files/{id}` und `/files/{id}/thumbnail` mit `http.ServeContent` (Range, kein Lesen in den Arbeitsspeicher).
  - Header: `X-Content-Type-Options: nosniff`, `Content-Security-Policy: default-src 'none'; sandbox`, `Cross-Origin-Resource-Policy: same-origin`, `Cache-Control: private, no-cache`, `ETag` aus der Anhang-ID (nicht aus dem SHA-256). `Content-Disposition` über `mime.FormatMediaType` (RFC 2231 für Nicht-ASCII). Bilder: echter Typ und `inline`. Alles andere: `application/octet-stream` und `attachment`.
  - `GET /me` liefert zusätzlich `files: {max_bytes, chunk_bytes}`.
- Dateiname: gültiges UTF-8, keine Steuerzeichen, `/` und `\` werden ersetzt, höchstens 255 Byte, leer → `datei`.
- Höchstens 16 gleichzeitige Upload-Anfragen im ganzen Modul und 2 je Konto, sonst `429`.
- `/vos/export` bekommt `attachments` (Metadaten der eigenen Uploads). Neu ist `GET /vos/export/files/{id}?subject=…` mit Aufruf-Token: Inhalt einer eigenen Datei, sonst `404`. Das ist ein erster Vorschlag, bis `sdk/` einen Vertrag hat.
- `/vos/erase`, Löschen einer Nachricht und Löschfrist entfernen die Anhangzeilen. Danach werden Blobs ohne Verweis gelöscht, also Dubletten erst mit dem letzten Verweis. Die stündliche Bereinigung räumt außerdem abgelaufene Uploads samt Zwischendateien auf, Blob-Zeilen ohne Verweis und Dateien ohne Blob-Zeile, die älter als 1 Stunde sind.
- `/vos/records`: neue Datenarten (de/en). `module.json` wird auf `2026.10.2` gehoben.

**Oberfläche (`web/chat/`)**: Büroklammer-Knopf im Eingabefeld für bis zu 10 Dateien. Je Datei ein Chip mit Name, Größe, Fortschritt und Abbrechen. Zu große Dateien lehnt schon der Client ab. „Senden“ ist gesperrt, bis alle Dateien hochgeladen sind. Vom Bild erzeugt der Browser ein Vorschaubild (`createImageBitmap`, Canvas, längste Seite 480 px, WebP oder JPEG) und lädt es hoch. Im Verlauf erscheint ein Bild als `<img loading="lazy" alt={name}>` mit dem Vorschaubild. Ein Klick öffnet das Original in einem neuen Tab (`noopener`). Ohne Vorschaubild erscheint eine Datei-Karte. Andere Dateien: Karte mit Symbol, Name, Größe und `download`-Link. Fehlertexte: zu groß, Speicher des Vereins voll, Netz.

**Doku:** `modules/chat/README.md` (API, Umgebung, Ablage, Backup-Hinweis), `docs/datenschutz/chat.md`, Stand in `docs/konzept-chat.md`.

## Nicht im Umfang
Kernänderungen (Ingress-Limits, Export-ZIP im Kern, Einstellungen in der Verwaltung), Bildvorschau vor dem Senden (bräuchte `img-src blob:` und damit eine eigene CSP), Bilder auf dem Server verkleinern, EXIF entfernen, Virenscan, Drag & Drop und Einfügen, Galerie-Ansicht, kürzere Fristen je Gruppe, Verschlüsselung im Ruhezustand, die Folgebefunde aus Chat 2a, `modules/imkerei/`.

## Akzeptanzkriterien
1. Eine Datei von 25 MB lädt in Stücken hoch und kommt byte-gleich zurück. Während des Uploads wächst `runtime.MemStats.TotalAlloc` im Server um weniger als 8 MiB (die Testdaten kommen aus einem erzeugenden Reader).
2. Eine Datei von 25 MB + 1 Byte ergibt `413 file_too_large`. Ein Stück über 4 MiB und Daten über die angemeldete `size` hinaus ergeben `413`; die Zwischendatei wird gelöscht.
3. Kontingent: 20 gleichzeitige Reservierungen, die zusammen über das Kontingent gehen, ergeben genau so viele `201`, wie hineinpassen; der Rest bekommt `507`. Nach Abbruch oder Ablauf ist der Platz wieder frei.
4. Dieselbe Datei zweimal hochgeladen (auch in verschiedenen Gesprächen) liegt einmal auf der Platte und zählt einmal im Kontingent. Die API-Antworten sind in beiden Fällen gleich, kein SHA-256 nach außen. Die Datei verschwindet erst, wenn der letzte Verweis weg ist.
5. Typprüfung, tabellengetrieben: JPEG, PNG und WebP werden `image` mit `inline`. HTML mit Endung `.jpg`, SVG, PDF und ein PNG mit Endung `.exe` bekommen das Richtige (die ersten drei `application/octet-stream` und `attachment`, das PNG `image`). Ein Vorschaubild, das kein Bild ist, ergibt `415`.
6. Jede Datei-Antwort hat `nosniff`, die CSP `default-src 'none'; sandbox`, `Content-Disposition` mit korrekt kodiertem Umlaut-Namen und ein `ETag` ohne Hash.
7. Ein Nicht-Mitglied, ein ehemaliges Mitglied und eine andere Person bei einem fremden, nicht gesendeten Upload bekommen `404`. Ohne Sitzung `401`, ohne passendes `Origin` beim Schreiben `403`.
8. Falscher Offset → `409` mit `received`, danach lässt sich der Upload fortsetzen.
9. Erase: Danach findet eine byteweise Suche in `chat.db`, WAL und `files/` den Dateiinhalt der Person nicht mehr. Dateien anderer Personen und gemeinsame Dubletten bleiben. Die Antwort ist gleich bei Wiederholung.
10. Export enthält die Metadaten der eigenen Anhänge. `/vos/export/files/{id}` liefert eigene Dateien, fremde ergeben `404`, ohne Token `401`.
11. Bereinigung: Nach Löschfrist, gelöschter Nachricht, abgelaufenem Upload sowie verwaister Datei und Blob-Zeile ist alles weg. Läuft eine Dublette gleichzeitig mit der Bereinigung, fehlt danach keine Datei, auf die die Datenbank zeigt (Test mit Wettlauf).
12. Logs enthalten keine Dateinamen, Hashes oder Kennungen (bestehender Log-Test um Upload, Download und Erase erweitert).
13. Oberfläche (vitest): Stücke mit richtigem Offset, ein Fehler bei 409 wird fortgesetzt, `413` und `507` zeigen übersetzte Texte. Ein Bild erscheint mit Vorschau und `alt`, eine andere Datei als Karte mit `download`. Alle neuen Texte stehen in de und en, keine festen Farben.
14. `./scripts/check` ist grün. Der Image-Test (`VOS_CHAT_IMAGE_TEST=1`) lädt eine Datei hoch, als Nicht-Root ins Volume.

## Sicherheit & Datenschutz
- Zugriff haben nur Mitglieder des Gesprächs, solange sie Mitglied sind; nicht gesendete Uploads nur die Person, die hochlädt. Der Kern sieht keine Inhalte, und es kommen keine Kern-Pakete hinzu (bestehender Import-Test).
- **Datenarten:** Datei (Inhalt, Name, Typ, Größe, Zeit, hochladende Kennung).
  - Zweck: Abstimmung.
  - Frist: 12 Monate mit der Nachricht; nicht gesendet 1 Stunde.
  - Art. 17: sofort.
- Dubletten verraten nichts über fremde Dateien: kein Hash in der API, gleiche Antworten, das Kontingent nur intern.
- Mit `nosniff`, `attachment` und Sandbox-CSP wird kein hochgeladenes HTML oder SVG im Origin des Chats ausgeführt.
- **Restrisiken** (im Verarbeitungsverzeichnis):
  - Kein EXIF-Entfernen, Fotos können Ort und Gerät enthalten. Hinweis in der Hilfe.
  - Gelöschte Dateien können bis zum Überschreiben auf dem Datenträger und in älteren Sicherungen stehen.
  - Downloads, die länger als 30 s dauern, bricht der Ingress ab. Mit Range lässt sich der Download fortsetzen.
- **Backup:** `files/` liegt im selben Volume wie `chat.db`. Der Hinweis in der README: Beim Sichern erst die Datenbank, dann `files/` kopieren. Die Inhalte ändern sich nie, und überzählige Dateien räumt die Bereinigung auf.

## Bedienung
Kein Assistent. Alle Texte laufen über i18n (de und en). Die Knöpfe haben `aria-label`, der Fortschritt `role="progressbar"`, und die Bedienung per Tastatur bleibt erhalten.

## Vorbild
Vom Media-Repository von Matrix/Synapse übernehmen wir: Ablage nach Inhalt, `inline` nur für eine kleine Liste von Bildtypen, Sandbox-CSP und `nosniff` bei der Auslieferung. Von tus übernehmen wir den Upload in Stücken mit Offset und Fortsetzen nach `409`.

## Später
- Kern-Ingress: längere Zeit und mehr Größe für Up- und Downloads von Modulen.
- Export-ZIP im Kern.
- Grenzen in der Verwaltung einstellen.
- Bildvorschau vor dem Senden und Drag & Drop.
- EXIF im Browser entfernen.
- Kürzere Fristen je Gruppe.
- Dateien im Ruhezustand verschlüsseln.
