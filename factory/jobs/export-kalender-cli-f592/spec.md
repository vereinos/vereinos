# Export Teil b-ii: Vereinstermine und CLI `vos export`

## Ziel
Vorstände wollen den Jahresplan des Vereins weitergeben (Vereinszeitung, Webseite, eigener Kalender) und Exporte per Skript oder auf dem Server ohne Browser ziehen. Danach bietet der Export-Assistent die Vereinstermine als Datenart (auch als iCalendar), und `vos export` liefert alle Datenarten mit denselben Optionen und Schutzregeln wie die Oberfläche.

## Umfang
- **Keine Migration**, kein neues Recht. Erweitert werden `core/internal/clubexport`, `core/internal/calendar`, `core/cmd/vos`, `web/app` (Export-Seite), `docs/export.md`, `docs/datenschutz/export.md`, `docs/kalender.md` (Verweis).
- **Datenart `calendar`** (Pfad `/calendar`, Aktion `export.calendar`, Datei `calendar-YYYY-MM-DD.<ext>`):
  - Inhalt: nur Termine mit `audience = 'all'` aus Modulen, die das Konto sehen darf (`visibleSources`, wie Seite `/kalender`). Rollentermine und persönliche Termine (`audience = role|account`) nie – auch nicht die eigenen, damit ein Jahresplan keine internen Vorstandstermine mitnimmt. Alle gespeicherten Termine (Aufbewahrung begrenzt sie schon: 90 Tage zurück, max. 2 Jahre voraus), sortiert nach Beginn, dann ID; seitenweise gelesen.
  - **Recht:** keines außer aktiver, frisch bestätigter Anmeldung – genau diese Termine sieht jedes Konto schon im Kalender und im Abo-Link. Eine Fremd-Bindung an `core.members.read` wäre willkürlich; `core.data.export` hat weiterhin keine klare Begründung. `Kind.Rights` darf leer sein; `fresh()` identifiziert dann nur (`access.Identifier`) und verlangt `Fresh`. Deaktivierte Konten bekommen nichts (wie `visibleWhere`).
  - Spalten `start`, `end`, `all_day`, `title`, `location`, `description`, `url`, `source` (Modul-ID); Vorauswahl `start`, `end`, `title`, `location`. Kein Statusfilter.
  - Zeiten in CSV/XLSX in der Vereinszeitzone (`calendar.DefaultZone`): `2026-11-09 18:30`; ganztägig `2026-11-09`, `end` = letzter Tag (inklusiv). JSON (`vereinos.calendar-export.v1`, Schlüssel `events`): RFC 3339 mit Versatz bzw. Datum, `all_day` als bool.
  - Texte (`title`, `description`) in `lang` (`de`|`en`, Standard `de`; nur bei `calendar` erlaubt, sonst 400), Rückfall wie `inLang`. Relative `url` wird wie im Feed zur absoluten Adresse.
  - `calendar` liefert dafür eine schmale Lesemethode (z. B. `ClubEvents(ctx, accountID, limit, offset)` und `CountClubEvents`); `clubexport` spricht sie über ein Interface an wie `MemberSource`.
- **Format `ics`** (nur `calendar`): nutzt den bestehenden Schreiber aus `calendar/ics.go` (aufgeteilt in Kopf / Ereignis / Ende, damit seitenweise gestreamt wird; keine zweite Implementierung). `title`, `start`, `end` sind bei `ics` Pflichtspalten (sonst 400 `required`); `DESCRIPTION`, `LOCATION`, `URL` nur, wenn gewählt; `all_day`/`source` ohne Wirkung. `Content-Type: text/calendar; charset=utf-8`. Weitere Formate: `xlsx`, `csv`, `json`.
- **Neuer Endpunkt** `GET /api/v1/club-export/kinds` (angemeldet, nicht frisch): die Arten, die das Konto exportieren darf, mit `columns`, `preselected`, `formats`, `status`. Die CLI nutzt ihn für Vorauswahl und Prüfung; die Oberfläche darf weiter ihre Liste haben.
- **CLI** `core/cmd/vos/export.go`:
  `vos export members|roles|role-assignments|calendar [--format xlsx|csv|json|vcard|ics] [--columns a,b] [--status active|left|all] [--sep ',' | ';' | tab] [--lang de|en] [--out <datei>]`
  - `--format` Standard `csv`; ohne `--columns` die Vorauswahl aus `/kinds`. Unbekannte Werte → Exit 2 vor jeder Anfrage, soweit lokal prüfbar; 400 des Kerns → Exit 1 mit Feld und Code.
  - Frische Bestätigung über `withReauth` (Code aus der Authenticator-App), wie `vos roles assign`.
  - Ohne `--out` nach stdout; `xlsx` auf ein Terminal wird verweigert (Exit 2, Hinweis auf `--out`). `--out` legt die Datei mit `0600` und `O_EXCL` an (kein Überschreiben); bei Abbruch wird die Teildatei gelöscht. Neue Client-Methode, die den Antwortkörper streamt statt JSON zu dekodieren.
  - Usage-Text ergänzt.
- **Oberfläche:** Schritt 1 zeigt „Vereinstermine“ für jedes Konto, das den Assistenten öffnet (`WizardRights` unverändert); Schritt 3 bietet `ics` nur dort („für Kalender-Apps“), vCard weiter nur bei Mitgliedern; `lang` = aktuelle Oberflächensprache. Wizard-Stand akzeptiert `kind=calendar`.
- **Kleinkram:** `write.go count()`: Rollen werden je Download genau einmal gelesen (Liste aus dem Zählen an `write` weitergeben oder eigene Zählabfrage). `checkColumns`: Kommentar, warum `len(cols) > len(kind.Columns)` sicher ein Duplikat bedeutet.

## Nicht im Umfang
Persönliche und Rollentermine im Export; Zeitraumfilter (`--from/--to`); Moduldaten (Teil c); eigenes Recht `core.data.export`; Import von `.ics`; Abo-Link-Änderungen.

## Akzeptanzkriterien
1. `/calendar` liefert nur `audience=all`-Termine; ein Rollentermin (auch einer Rolle des Kontos) und ein persönlicher Termin des eigenen und eines fremden Kontos fehlen in allen Formaten (Test).
2. Termine eines Moduls mit `provides.rights`, das das Konto nicht hat, fehlen; mit dem Recht erscheinen sie (Test).
3. Ohne Anmeldung 401, deaktiviertes Konto nichts, nicht frisch `reauth_required` – für `/calendar` und `/calendar/check`; ein Konto ganz ohne Rechte darf exportieren (Test).
4. ICS-Test: Ausgabe beginnt mit `BEGIN:VCALENDAR`, CRLF, gefaltet ≤ 75 Oktette; Komma/Semikolon/Zeilenumbruch maskiert; ganztägig `VALUE=DATE`; ohne gewählte `location` kein `LOCATION`. Ohne `title` → 400.
5. CSV/XLSX: Zeitangaben in Europe/Berlin (Sommer-/Winterzeit-Test), ganztägiges Ende inklusiv; Titel `=HYPERLINK(...)` in CSV entschärft, in XLSX `inlineStr`.
6. Ungültig → 400, nie 500: `format=ics` bei `members`, `lang=` bei `roles`, `lang=fr`, `status=` bei `calendar`, Spalte `title` bei `/roles`.
7. Je Download genau ein Audit-Eintrag `export.calendar` mit `format`, `columns`, `count`; ohne Titel, Orte, IDs; Log-Puffer-Test ohne Titel.
8. `/kinds` zeigt einem Konto ohne Rechte nur `calendar`, einem mit `core.members.read` zusätzlich `members` (Test).
9. CLI-Tests (Fake-Kern wie `TestRolesAssignReauth`): je Art richtige Anfrage-URL; `reauth_required` → Code-Abfrage → Wiederholung; `--out` auf vorhandene Datei Exit 1 ohne Änderung; Abbruch löscht Teildatei; `xlsx` ohne `--out` auf Terminal Exit 2; Datei hat Modus `0600`.
10. `count()` liest die Rollenliste je Download einmal (Test mit zählender Fake-Quelle).
11. vitest: „Vereinstermine“ in Schritt 1 ohne weitere Rechte, `ics` nur bei Kalender; „Später“/„Jetzt nicht“ wie bisher.
12. Manuell: `calendar-….ics` lässt sich in Thunderbird oder Google Kalender importieren; `vos export members --format xlsx --out m.xlsx` öffnet sich in LibreOffice.
13. `./scripts/check` grün; `./scripts/browsercheck --core` für `/verwaltung/export` ohne Befund.

## Sicherheit & Datenschutz
- Der Export zeigt nie mehr, als das Konto schon im Kalender sieht; persönliche Termine (auch Dritter) bleiben draußen. Vereinstermine sind in der Regel nicht personenbezogen, Titel/Orte können aber Namen enthalten: Hinweis in Schritt 2 und in `docs/datenschutz/export.md`; `records`-Eintrag um `calendar` ergänzen.
- Jeder Download frisch bestätigt, `no-store`, `nosniff`, `sandbox`-CSP; ICS ohne Konto-, Mitglieds- oder Personendaten (UID = zufällige Termin-ID wie im Feed).
- CLI: Datei nur für den Besitzer lesbar, kein Überschreiben, keine Inhalte in Fehlermeldungen; Sitzungstoken wie bisher.
- Nichts auf dem Server abgelegt; Assistenten-Stand weiter nur Schlüssel, 90 Tage. Modulgrenzen: nur Kerndaten, `clubexport` importiert `calendar` nur über ein Interface.

## Bedienung
Assistent wie bisher mit „Zurück“, „Weiter“, „Später“, „Jetzt nicht“; Material-3-Tokens aus `web/ui`; neue Texte (Art, Spalten, Formaterklärung iCalendar, Hinweis) über i18n de + en.

## Vorbild
Nextcloud/Google: Kalender-Export als `.ics`; hitobito: Veranstaltungslisten als CSV/XLSX und iCal. Übernommen: iCalendar für Kalender-Apps, Tabelle für Planung.

## Später
- Zeitraumfilter (`from`/`to`) für Kalender in API, Assistent und CLI.
- Rollentermine je Rolle für Konten mit `core.roles.read`.
- Oberfläche liest Arten aus `/kinds` statt eigener Liste; Moduldaten (Teil c).
