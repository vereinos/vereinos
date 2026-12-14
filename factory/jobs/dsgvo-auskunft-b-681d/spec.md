# DSGVO-Auskunft (Art. 15): übrige Kerndaten und Grenze je Person (Teil b)
## Ziel
Die Auskunft aus Teil a enthält vom Kern nur Mitgliedschaft, Konto, Rollen und Prüfprotokoll. Postfach, Benachrichtigungen, Push-Geräte, Kalender, Schreibtisch/Kacheln und Zähler muss der Vorstand heute noch von Hand herausgeben. Nach diesem Job steht alles, was der Kern über die Person speichert, in der ZIP-Datei, ohne Daten Dritter. Außerdem kann niemand mehr in einer Schleife Auskünfte anfordern und so die Plätze belegen. Danach ist #23 inhaltlich erfüllt.

## Umfang
- **Lesefunktionen je Kernpaket** (jeweils neue Datei `export.go`, nur lesen, keine Seiteneffekte, kein Prüfprotokoll; tabellengetriebene Tests daneben):
  - `inbox`: `(*Service).ExportOf(ctx, memberID, accountID)` liest **alle** Zustellungen an `member_id` (ohne `MaxList`-Grenze): Dokument-ID, Absender, Art, Titel de/en, Dateiname, Größe, Weg, Grund, `delivered_at`/`hint_at`/`opened_at`/`print_listed_at`/`postal_at`, Frist (`retain_until`). Je Zustellung die Schritte aus `inbox_events` (`at`, `event`, aus `details` nur die Schlüssel `way`, `reason`, `by`). Dazu die Einwilligung (`since`, `recorded_by`) mit ihren Ereignissen `consent_given/withdrawn` und die Wahl im Assistenten aus `inbox_prompts` (nur mit Konto). Dazu `(*Service).OpenForExport(ctx, deliveryID)` mit derselben Prüfung wie `openVerified` (SHA-256, Größe). Das Lesen setzt **kein** `opened_at` und schreibt kein Ereignis, sonst würde der Zustellnachweis verfälscht.
  - `notify.ExportOf(ctx, st, accountID)`: alle Benachrichtigungen (`source`, `kind`, `importance`, `title`, `text`, `url`, `created_at`, `read_at`) und Stummschaltungen (`source`, `kind`). `notification_keys` bleiben weg, sie hängen an keinem Konto.
  - `push.ExportOf(ctx, st, accountID)`: Geräte mit `label`, `lang`, `created_at`, `last_seen_at`, `last_success_at` und **nur dem Host** des Endpunkts. Endpunkt-URL, `p256dh` und `auth` bleiben weg: Sie sind Zustellschlüssel, mit denen jeder, der die ZIP hat, an das Gerät senden könnte. Die Warteschlange `push_queue` ist kurzlebig und bleibt weg; der Bericht nennt die Anzahl.
  - `calendar.ExportOf(ctx, st, accountID)`: nur Termine mit `audience='account'` und eigener `account_id` (alle Felder außer `id`). Dazu, ob ein Abo-Link besteht, mit `created_at`, nie den Token-Hash. Termine für Rollen oder alle sind keine Daten über die Person und bleiben weg.
  - `desk.ExportOf(ctx, st, accountID)`: `desk_tiles` (Kachel, Position, ausgeblendet). `tiles.ExportOf(ctx, st, accountID)`: `module_tiles` (Modul, Typ, Inhalt, `updated_at`, `expires_at`). `counters.ExportOf(ctx, st, accountID)`: `module_counters` (Modul, Zähler, ungelesen, Zeiten).
- **E-Mail:** Der Kern führt kein Versandprotokoll je Person (`mail_settings` ist die Einrichtung des Vereins, Test-Empfänger werden nicht gespeichert). Es gibt deshalb keine Datei. `core/records.json` und der Bericht sagen das ausdrücklich; die Einträge `mail.*` stehen schon im Prüfprotokoll-Teil.
- **`core/internal/dataexport`:** neue `Options.Sections []Section` mit `Section{Name string; Collect func(ctx, Person) (any, []SectionFile, error)}` und `SectionFile{ID, Name string; Size int64; Open func(ctx) (io.ReadCloser, error)}`. Namen und IDs folgen festen Mustern (`[a-z]+`, Datei-ID = Zustell-UUID). ZIP-Einträge: `core/inbox.json`, `core/notifications.json`, `core/push.json`, `core/calendar.json`, `core/desk.json` (Schreibtisch + Kacheln), `core/counters.json`, PDFs unter `core/inbox/files/<zustell-id>.pdf`. Sie zählen zur Grenze von 1 GiB. Bereiche, die nur ein Konto betreffen, entfallen ohne Konto; das Postfach gilt auch für ein Mitglied ohne Konto.
- **Status:** Jeder Bereich hat in `manifest.json` und im Bericht einen eigenen Status (`ok`, `error`, `too_large`, `files_incomplete`). Scheitert ein Bereich, wird der Auftrag trotzdem `ready`. Der Kern-Teil der API (`parts`, part `core`) bekommt den schlechtesten Status seiner Bereiche, die API-Form bleibt gleich. Nur wenn die Kerndaten aus Teil a scheitern, bleibt es wie bisher bei `failed`.
- **Bericht** (`report.go`, Go-Tabelle de/en): je Bereich ein Abschnitt mit Anzahl, Zweck und Frist und die PDF-Liste (Titel escapt → Pfad). `records.go` bekommt Einträge im Format `vos-records.v1` für Postfach, Benachrichtigungen, Push, Kalender, Kacheln/Schreibtisch, Zähler und E-Mail. Die Texte stammen aus `docs/datenschutz/{postfach,benachrichtigungen,push,kalender,kacheln,zaehler,e-mail}.md`.
- **Grenze je Person und Zeitraum:** Je Auftragsschlüssel (Auslöser + Person, wie in Teil a) höchstens **3 Starts in 24 Stunden** (gleitendes Fenster, nur im Speicher). Starts, die mit `failed` enden, zählen nicht. Darüber antwortet der Kern mit `429 rate_limited` und `Retry-After` (Sekunden bis der älteste Start herausfällt). Die Grenze vereinsweit (höchstens 8 offene Aufträge über `MaxStorage`, sonst `503 storage_full`) bleibt. Annahme: Ein Neustart setzt die Zähler zurück; das ist hinnehmbar (Art. 12 Abs. 5 DSGVO verlangt Schutz vor exzessiven Anträgen, keine Buchführung).
- **Verdrahtung:** `core/cmd/vos-core/dataexport_wiring.go` baut die Bereiche; `main.go` reicht nur den `inbox.Service` zusätzlich durch.
- **Oberfläche:** `web/app/src/components/data-export-panel.tsx` zeigt bei `429` „Du kannst die nächste Auskunft ab <Uhrzeit> anfordern“ (aus `ApiError.retryAfter`), Texte in `locales/de.json` + `en.json`.
- **Doku:** `docs/datenschutz/auskunft.md`: Hinweis „Teil a“ entfernen, Inhalt der Bereiche, ZIP-Tabelle, Grenze und `429` ergänzen. In `benachrichtigungen.md` und `kalender.md` den Satz „(noch) nicht Teil der DSGVO-Auskunft“ ersetzen, in den übrigen Verzeichnissen einen Verweis auf die Auskunft setzen. Keine Migration.

## Nicht im Umfang
- Browserprüfung für Kern-Seiten: Der Testkern zeigt heute nur Module. Für Kern-Seiten bräuchte er die eingebaute Oberfläche, eine angemeldete Sitzung und Testdaten; das ist ein eigener Job (siehe „Später“).
- Offene Löschaufträge (`erasures`, `erasure_parts`) und alles in `core/internal/erasure`/`members`: Das gehört dem parallelen Job dsgvo-loeschung-b-5e2d, die Bereiche überschneiden sich nicht.
- Auskunft ins Postfach zustellen, Benachrichtigung „Auskunft bereit“, CLI.

## Akzeptanzkriterien
1. Tabellentests je `ExportOf` mit zwei Konten bzw. Mitgliedern: Es kommen nur Zeilen der Person zurück. Kalender ohne Termine für Rollen oder alle; Push ohne Endpunkt-Pfad, `p256dh` und `auth`; Postfach vollständig, auch bei mehr als 500 Zustellungen.
2. `inbox.OpenForExport` liefert das PDF. Danach sind `opened_at` und die Zahl der `inbox_events` unverändert, das Prüfprotokoll hat keinen neuen Eintrag. Eine Datei mit falscher Prüfsumme ergibt einen Fehler, der Bereich steht im Bericht als `files_incomplete`, das PDF fehlt in der ZIP.
3. Ende-zu-Ende-Test in `dataexport` (Fakes der Bereiche): Die ZIP enthält alle sieben neuen Einträge plus PDFs, `manifest.json` nennt Status und SHA-256 je Eintrag. Kein Eintrag beginnt mit `/` oder enthält `..`, auch wenn der Dateiname `../x.pdf` lautet.
4. Ein Bereich gibt einen Fehler zurück: Der Auftrag wird `ready`, der Bereich steht im Bericht de/en als `error`, `parts` meldet für `core` den Status `error`.
5. Mitglied ohne Konto: nur `core/inbox.json` (mit Einwilligung) und keine Konto-Bereiche. Konto ohne Mitglied: kein Postfach-Eintrag, die übrigen Bereiche sind vorhanden.
6. Bericht: `<script>` in Benachrichtigungs-Titel, Kachel-Inhalt oder Dokument-Titel erscheint als Text. Der Abschnitt E-Mail sagt „kein Versandprotokoll“. `core/records.json` besteht `vosconform`.
7. Grenze (Testuhr): Der 4. `POST` desselben Schlüssels innerhalb von 24 h ergibt `429 rate_limited` mit `Retry-After`; nach Ablauf des Fensters geht `202` durch. Ein mit `failed` beendeter Start zählt nicht. Admin und Person haben getrennte Zähler.
8. `slog`-Ausgabe und Prüfprotokoll enthalten bei allen Abläufen keine Konto-/Mitglieds-ID außerhalb des Audit-Ziels, keine Titel, Dateinamen, Endpunkte oder Inhalte.
9. Vitest: Bei `429` zeigt das Panel den Text mit Uhrzeit (de und en); kein fester Text außerhalb der i18n-Dateien.

## Sicherheit & Datenschutz
- Datensparsamkeit: keine Daten Dritter (kein fremder Termin, keine Ziel-IDs oder freien Details im Ereignisprotokoll, nur die Schlüssel `way`, `reason`, `by`), keine Geheimnisse (Token-Hash, Push-Schlüssel, Endpunkt-URL, Prüfwerte `mac`).
- Die Auskunft für ein Mitglied gibt dem Admin mit `core.privacy.manage` auch die Postfach-PDFs. Das ist Teil der Auskunft und mit `dataexport.downloaded` protokolliert, ein extra `inbox.document_read` gibt es nicht. So steht es auch in `auskunft.md`.
- Modulgrenzen: Module sehen nichts davon. Die Kernpakete exportieren nur reine Lesefunktionen und `dataexport` importiert keine Kernpakete außer über die Verdrahtung in `cmd/vos-core`.
- Fristen unverändert: ZIP 24 h, Zähler der Grenze nur im Speicher und höchstens 24 h.

## Bedienung
Kein neuer Assistent. Nur der Fehlertext bei `429` im bestehenden Panel, Material-3-Tokens, de + en.

## Vorbild
Google Takeout bzw. Mastodon-Archiv (wie Teil a): ein Ordner je Bereich. Takeout begrenzt Exporte je Zeitraum; wir übernehmen das als „3 je Tag“.

## Später
- **Eigener Backlog-Eintrag:** „Browserprüfung für Kern-Seiten: `vos-testcore` (oder ein echter Kern mit Testdaten) liefert die eingebaute Oberfläche mit angemeldeter Testperson; Abläufe `/konto/meine-daten`, Mitglied bearbeiten → Datenauskunft, Postfach (360 px/Desktop, hell/dunkel, CSP, axe)“.
- **#23 kann nach diesem Job geschlossen werden:** Das Auskunftsrecht ist inhaltlich vollständig erfüllt, die Browserprüfung ist Qualitätssicherung für alle Kern-Seiten und hängt nicht an Art. 15.
- Auskunft ins Postfach der Person zustellen, Benachrichtigung „Auskunft bereit“, `vos dataexport` in der CLI.
