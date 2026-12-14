# UX-Review Runde 3

## Vorherige Befunde

1. Senden trotz gescheiterter Datei (mittel) – **behoben.** `blocked` in `composer.tsx` berücksichtigt jetzt `failed.length > 0`; `ChatStore.send()` lehnt zusätzlich mit `'failed_files'` ab, falls der Knopf doch umgangen würde (z. B. Enter), was in einem Test mit `dispatchEvent(new Event('submit', …))` geprüft ist. Unter dem Feld erscheint ein klarer Hinweis, der per `aria-describedby` mit dem Textfeld verknüpft ist und sagt, was zu tun ist: „Entferne sie, dann kannst du senden“ bzw., wenn mindestens ein Chip „Noch einmal hochladen“ anbietet, „Lade sie noch einmal hoch oder entferne sie, dann kannst du senden“ – richtig pluralisiert (`failed_one/_other`, `failedRetry_one/_other`, de/en). Damit fällt keine Datei mehr unbemerkt weg; die Entscheidung „vor dem Senden blockieren“ statt „nachträglich melden“ ist für die Zielgruppe (Kassierer mit drei Fotos, eines zu groß) die bessere Wahl, da sie verhindert, dass überhaupt etwas unvollständig verschickt wird. Durch Tests belegt (Hinweistext, Entfernen macht Senden wieder frei, Noch-einmal-hochladen sendet am Ende alle Dateien inklusive der zunächst gescheiterten).

2. EXIF-Hinweis nur über MIME-Typ (niedrig) – **behoben.** Neue Funktion `isImage()` in `lib/chat.ts` erkennt ein Bild zusätzlich über die Dateiendung (`.heic`, `.heif`, `.jpe?g`, `.png`, `.webp`, `.avif`, `.tiff?`), wenn der Browser keinen oder nur `application/octet-stream` meldet – genau der Fall, den Runde 2 für HEIC-Fotos aus der Galerie beschrieben hat. Ein konkreter, bekannter Nicht-Bild-Typ (z. B. `application/pdf`) gewinnt bewusst gegen die Endung, damit „Rechnung.jpg“ mit falschem Typ nicht fälschlich einen Bild-Hinweis bekommt. Tabellengetriebener Test deckt beide Richtungen ab (`IMG_0001.HEIC` ohne Typ → Bild, `heic.pdf` → kein Bild).

## Befunde

(keine hoch/mittel)

- [niedrig] `web/chat/src/components/composer.tsx` (`described`, Zeilen 91–99) – Sind gleichzeitig noch Dateien in Bearbeitung *und* bereits eine endgültig gescheitert (z. B. drei Fotos, eines sofort „zu groß“, die anderen noch beim Hochladen), erscheinen unter dem Feld zwei Hinweiszeilen gleichzeitig („Senden geht, sobald alle Dateien hochgeladen sind.“ und „Entferne sie, dann kannst du senden.“). Beide Aussagen sind für sich richtig und widersprechen sich nicht, wirken aber am Telefon als Doppelmeldung etwas unübersichtlich. Keine Blockade für dieses Urteil, aber als kleine Verbesserung für eine spätere Runde denkbar (z. B. nur den dringlicheren Hinweis zeigen, solange noch etwas lädt).

## Positiv

- Beide Befunde aus Runde 2 sind sachgerecht, mit passenden de/en-Texten und mit Tests belegt behoben.
- Die neuen Texte (`files.failed_one/_other`, `files.failedRetry_one/_other`) sind klar, ohne Fachjargon, sagen jeweils konkret, was zu tun ist, und liegen vollständig in de und en vor; die `_one`/`_other`-Konvention wird weiter konsequent genutzt.
- Die Verknüpfung des Hinweises mit dem Textfeld über `aria-describedby` ist für Screenreader-Nutzer sinnvoll mitgedacht.
- Die Entscheidung, die Vorschaubild-Kontingentprüfung ohne Ausnahme laufen zu lassen (Sicherheits-Punkt dieser Runde), ist nachvollziehbar begründet und im Datenschutzdokument als neues, kleines Restrisiko „Dubletten über das Kontingent“ dokumentiert.
- Datenschutzdokument und README konsistent um die EXIF-Erkennung über die Endung und die verschärfte Kontingentprüfung ergänzt; weiterhin für Menschen verständlich.
- CLI nicht betroffen.

Urteil: OK
