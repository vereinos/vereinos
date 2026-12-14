# Kalender: Vereinstermine pflegen und Monatsansicht (Teil a)

## Ziel
Bisher sehen Vereine im Kalender nur Termine, die Module melden. Wer im Vorstand eine Versammlung, ein Training oder ein Gespräch eintragen will, braucht dafür ein Fachmodul. Danach legt eine Person mit dem neuen Recht „Termine pflegen“ Termine für eine Person, eine Rolle oder alle direkt im Kalender an, ändert und löscht sie. Zusätzlich zeigt der Kalender einen Monat als Raster.

## Umfang
**Entscheidung: im Kern, kein eigenes Modul.** Gründe: Der Kalender ist laut Maintainer-Entscheidung 2026-10-24 ein Kern-Dienst, und Speicher, Zielgruppen, Abo, Export und Auskunft gibt es dort schon (`calendar_events`). Ein Modul „Termine“ bräuchte einen eigenen Container, eine eigene Datenbank, einen OIDC-Client und die Pflicht-Endpunkte, nur um dieselben Zeilen noch einmal zu speichern. Das widerspricht den Leitplanken Ressourcen und Datensparsamkeit, und es gäbe zwei Quellen derselben Wahrheit. Das Vorbild im eigenen Haus ist das Postfach: Module stellen zu, und der Vorstand kann unter *Verwaltung → Postfach* selbst zustellen. Fachliche Termine (Imkerei, später Sport) melden weiter die Module.

- **Recht** `core.calendar.manage` („Termine pflegen“ / „Manage events“) in `core/internal/access`: im Katalog, implizit bei `admin`, nicht für Gäste, Name de und en für den Rollen-Editor.
- **Quelle `core`** in `core/internal/calendar`: Vereinstermine haben `source = 'core'` und einen vom Kern erzeugten zufälligen `key`. `visibleSources` liefert `core` für jedes aktive Nicht-Gast-Konto mit dem Namen aus i18n „Verein“/„Club“. `Purge` löscht `core` nie wegen eines fehlenden OIDC-Clients, die 90-Tage-Frist gilt aber weiter. Für Titel, Text, Ort, Zeit, Dauer, Zukunft und Kontingent gelten dieselben Prüfungen wie für Module (`check`, `MaxPerSource`). Ein Link (`url`) ist bei Vereinsterminen leer.
- **Keine Migration nötig.** `source`, `audience`, `account_id` und `role_id` reichen aus. Die reservierte Nummer 0047 bleibt frei, außer die Umsetzung braucht doch einen Index; dann bekommt die Migration diese Nummer.
- **API** (Sitzung, nur eigener Ursprung, `no-store`, Recht `core.calendar.manage`, sonst `403`):
  - `POST /api/v1/calendar/events` legt einen Termin an und liefert `201 {"id"}`.
  - `GET|PUT|DELETE /api/v1/calendar/events/{id}`: lesen (mit Zielgruppe), ganz ersetzen (die ID bleibt), löschen (`204`). Fremde Quellen und unbekannte IDs liefern `404`.
  - Body wie `calendar-event.v1`, aber `to` ist `{"account": "<konto-id>"}`, `{"role": "<rolle>"}` oder `{"all": true}`. Fehler `400 invalid` mit `fields` wie beim Modul-Endpunkt.
  - Die Zielgruppe `account` braucht zusätzlich `core.accounts.read`, sonst `403`. Die Zielgruppe `role` muss eine bestehende Rolle sein.
  - In `GET /api/v1/calendar` steht bei Vereinsterminen `"editable": true`, wenn das Konto das Recht hat.
- **Prüfprotokoll:** `calendar.event.create|update|delete` mit Termin-ID und Art der Zielgruppe, ohne Titel, Text, Ort und Konto-ID.
- **Oberfläche** `web/app/src/pages/calendar.tsx` mit `lib/calendar`:
  - Umschalter „Woche“/„Monat“ (`?ansicht=monat`, sonst Woche wie bisher). Der Monat lädt die sichtbaren 5–6 Wochen in einem Aufruf (höchstens 42 Tage, also unter 92).
  - Knopf „Termin anlegen“ und bei `editable` „Ändern“/„Löschen“. Beides öffnet einen Dialog mit Titel (de, en optional), Text, Ort, ganztägig oder von/bis, Zielgruppe (Alle, Rolle, Person). Löschen fragt vorher nach.
- **i18n** de und en in `web/app/src/locales`. **Hilfe** `docs/hilfe/{de,en}/kalender.md`. **Doku** `docs/kalender.md`, `docs/rollen.md`, `docs/datenschutz/kalender.md`.
- **Browserprüfung:** `./scripts/browsercheck --core` deckt `/kalender` in Woche und Monat und den geöffneten Dialog ab.

## Nicht im Umfang
Zielgruppe Gruppe, Wiederholungen, Einladungen und Zusagen, Erinnerungen und Benachrichtigungen beim Anlegen, eigene private Termine von Mitgliedern, CalDAV, Termine per CLI.

## Akzeptanzkriterien
1. Tabellengetriebene Go-Tests: Mit `core.calendar.manage` gehen Anlegen, Lesen, Ersetzen (gleiche ID) und Löschen. Ohne das Recht kommt `403`. Ein fremder Ursprung wird abgewiesen. Ohne Sitzung kommt `401`.
2. `PUT`, `GET` und `DELETE` auf die ID eines Modultermins liefern `404`. Der Modultermin bleibt unverändert.
3. Die Zielgruppe `account` ohne `core.accounts.read` liefert `403`. Eine unbekannte Rolle oder ein unbekanntes Konto liefern `400 invalid` mit `fields.to`.
4. Für Vereinstermine gelten dieselben Fehler-Codes wie beim Modul-Endpunkt (`before_start`, `too_long`, `too_late`, Länge der Texte). Das Kontingent liefert `409 too_many`.
5. Sichtbarkeit: Ein Termin für eine Rolle sieht nur, wer die Rolle jetzt hat. Ein Termin für eine Person sieht nur dieses Konto. Gesperrte Konten und Gäste sehen keine Vereinstermine. Der Filter-Chip „Verein“ erscheint.
6. `Purge` lässt Vereinstermine trotz fehlendem OIDC-Client `core` stehen und löscht sie 90 Tage nach dem Ende. Wird das Konto gelöscht, verschwinden seine persönlichen Vereinstermine sofort.
7. Vereinstermine erscheinen ohne weitere Änderung im iCal-Abo, auf dem Schreibtisch („Heute“), in `my_events` und in der Auskunft (nur Zielgruppe `account`). Termine für alle erscheinen auch im Export (Test je Weg).
8. Jede Änderung schreibt einen Eintrag ins Prüfprotokoll ohne Titel, Text, Ort oder Konto-ID (Test).
9. Die Monatsansicht zeigt die Termine des Monats im Raster, auch mehrtägige an jedem Tag. „Vorheriger Monat“, „Heute“ und „Nächster Monat“ blättern. `?datum=` wählt den Monat. Vitest prüft Raster und Umschalter.
10. Der Dialog legt einen Termin an, ändert ihn und löscht ihn nach einer Rückfrage. Feldfehler stehen am Feld. Ohne das Recht sind die Knöpfe nicht da. Vitest prüft das.
11. `./scripts/browsercheck --core` ist für `/kalender` (Woche, Monat, Dialog) bei 360 px und Desktop, hell und dunkel, ohne axe-Befunde und Konsolenfehler grün.
12. `./scripts/check` ist grün (i18n de und en vollständig). Die Hilfe-Seite ist von `/kalender` aus erreichbar.

## Sicherheit & Datenschutz
- Das Recht prüft der Server bei jedem Schreibaufruf. Personen auswählen geht nur mit `core.accounts.read`, damit „Termine pflegen“ keine Kontenliste öffnet.
- Termine für eine Person sind personenbezogen. Sie gehen mit dem Konto (`ON DELETE CASCADE`) und erscheinen in der Auskunft. Frist für alle Vereinstermine: 90 Tage nach dem Ende. Das kommt so ins Verzeichnis (Herkunft „Verwaltung des Vereins“).
- Logs und das Prüfprotokoll enthalten keine Titel, Texte, Orte oder Konto-IDs. Der Kern erzeugt den Schlüssel zufällig, er enthält also keine Personendaten.
- Modulgrenze: Module können `core`-Termine weder lesen noch ändern. `core` ist als Modul-ID ohnehin reserviert.

## Bedienung
Kein Assistent, denn es ist ein einzelner Dialog. Der Leerzustand im Monat lautet „In diesem Monat steht nichts an.“, mit dem Recht steht dort zusätzlich „Termin anlegen“. Alle Texte laufen über i18n. Es gelten Material-3-Tokens, Ziele mindestens 48 px und Fokus-Rückgabe nach dem Schließen des Dialogs. Auf 360 px zeigt der Monat ein kompaktes Raster mit Punkten, und darunter stehen die Termine des gewählten Tages.

## Vorbild
Für den Monat und den Termin-Dialog dienen Nextcloud Calendar und Google Kalender (Monatsraster, Tagesliste auf dem Handy) als Vorbild. Für die Zielgruppen nach Rolle dient hitobito (Anlässe je Gruppe/Rolle) als Vorbild.

## Später
- **Teil b:** Zielgruppe `group` nach Vereinsstruktur Teil 5, mit Tabellenumbau wegen des `CHECK` auf `audience` (Kopie mit Triggern). Dabei auch klären, ob Rollen aus Gruppen zählen.
- Benachrichtigung und Push beim Anlegen oder Ändern, CLI `vos calendar event …`, Wiederholungen, Zusagen.
- Das iCal-Abo besteht bereits. Später kommen eigene Abo-Links je Quelle oder Rolle dazu.
