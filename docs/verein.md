# Verein

Der Kern kennt den Verein selbst mit zwei Angaben: seinem **Namen** und seiner **Farbe**. Aus der Farbe leitet die Oberfläche alle Material-3-Farben ab, sie färbt also die ganze Oberfläche für alle Mitglieder. Dazu merkt sich der Kern, wie weit der Einrichtungsassistent gekommen ist.

## Daten

Eine Tabelle `club` mit genau einer Zeile (Migration `0011_club.sql`, legt die Zeile gleich an; `0018_club_domain_step.sql` baut sie für den vierten Schritt neu auf):

| Feld | Inhalt | Zweck |
|------|--------|-------|
| `name` | Vereinsname, 1–100 Zeichen nach Trim, ohne Steuer- und unsichtbare Formatzeichen; leer, bis er gesetzt ist | Startseite („Willkommen bei …“) |
| `color` | `#rrggbb` in Kleinbuchstaben oder leer (dann die Standardfarbe `#1e6b52`) | Quellfarbe der Oberfläche |
| `wizard` | `open`, `later`, `dismissed` oder `done` | ob die Startseite an den Assistenten erinnert |
| `wizard_step` | 0–3 (Sprache, Verein, Domain, Sicherheit) | wo der Assistent weitermacht; die API zählt den Schritt „Du im Verein“ mit (0–4, siehe unten) |
| `updated_at` | Zeitpunkt der letzten Änderung (UTC) | Betrieb und Support |

Name und Farbe sind **Organisationsdaten ohne Personenbezug** (siehe [Verarbeitungsverzeichnis](datenschutz/verein.md)). Sie bleiben gespeichert, solange die Installation besteht. Eine Löschfrist gibt es nicht: Ohne Namen und Farbe kann die Oberfläche den Verein nicht zeigen, und sie betreffen keine Person, deren Rechte eine Frist verlangten. Löschen heißt hier zurücksetzen (Farbe `null`); den Namen ersetzt man durch einen anderen. Logs enthalten den Namen nie, das Prüfprotokoll nur, *welches* Feld sich geändert hat.

Bestehende Installationen bekommen mit der Migration ebenfalls `open`, sehen also nach dem Update die Erinnerung auf der Startseite. Mit Migration 0018 kam der Schritt „Domain“ dazu: Ein gespeicherter Schritt 2 (bisher Sicherheit) steht danach auf 3, damit der Assistent dort weitermacht, wo er war.

Der Schritt „Du im Verein“ (API-Schritt 2) kam ohne Migration dazu: Die Spalte behält 0–3, der Kern rechnet um (`club.storedStep`/`apiStep`). API-Schritte 3 und 4 (Domain, Sicherheit) stehen als 2 und 3 in der Spalte, also genau wie vorher; gespeicherte Stände älterer Versionen behalten ihre Bedeutung. Der Schritt „Du im Verein“ selbst wird als Schritt „Verein“ gespeichert: Wer dort „Später“ wählt, macht einen Schritt früher weiter.

## Recht

`core.club.write` (siehe [Rollen und Rechte](rollen.md)) erlaubt, Name und Farbe zu ändern und den Stand des Assistenten zu lesen und zu setzen. Die Rolle `admin` hat es wie jedes Recht automatisch. Name und Farbe zu **lesen** braucht kein Recht und keine Anmeldung: Die Farbe gilt auch auf der Anmelde- und der Einrichtungsseite, und der Vereinsname ist kein Geheimnis. Module sehen davon nur den Namen (siehe [Vereinsname für Module](#vereinsname-für-module)), Farbe und Assistent nicht.

## Vereinsname für Module

Module holen den Namen über den Rückweg mit `GET /api/v1/module/club` (Vertrag `vos-club.v1`, nur `{"name": "…"}`, `""` solange keiner gesetzt ist; [Den Kern erreichen](../sdk/kern-erreichen.md#vereinsname)). Die erste Nutzerin ist die Vereinskasse: Sie druckt den Namen über Kassenbericht, Jahresübersicht, Prüfbericht, Zählprotokoll und Abschlussnachweis.

- **Keine Berechtigung**, weil der Name ohnehin öffentlich ist (`GET /api/v1/club` ohne Anmeldung, Anmeldeseite, Einladungs- und Modul-Mails). Jedes installierte Modul mit gültigem Client bekommt ihn, ohne Zustimmungsdialog und ohne Mindest-Kernversion.
- **Nur der Name.** Farbe, Gäste-Schalter und Stand des Assistenten gibt die Route nicht heraus. Eine Anschrift des Vereins führt der Kern nicht; die Anschrift der verantwortlichen Stelle im [Verarbeitungsverzeichnis](datenschutz/verzeichnis.md) bleibt im Datenschutz-Werkzeug.
- **Datenschutz.** Der Name eines e. V. ist kein personenbezogenes Datum. Trägt ein Verein den Namen einer Person, ist er trotzdem schon heute ohne Anmeldung öffentlich; eine neue Offenlegung entsteht nicht. Der Kern speichert nichts Neues, protokolliert einzelne Abrufe nicht und schreibt den Namen nie ins Log. Module halten ihn nur im Speicher (die Kasse höchstens eine Minute) und in der erzeugten Seite, nicht in ihrer Datenbank.
- **Rückwärtsverträglich.** Ein älteres Modul ändert nichts. Ein neues Modul an einem älteren Kern bekommt `404` und zeigt dann keinen Namen. Keine Migration.

## API

Alle Antworten tragen `Cache-Control: no-store`, damit eine neue Farbe sofort ankommt. Bodies sind höchstens 4 KiB groß (`413 too_large`), müssen `Content-Type: application/json` haben (`415`) und dürfen keine unbekannten Felder enthalten (`400 invalid_body`). Ohne Sitzung kommt `401 unauthenticated`, ohne Recht `403 forbidden`.

| Aufruf | Recht | Antwort |
|--------|-------|---------|
| `GET /api/v1/club` | keins | `200 {"name": "…", "color": "#rrggbb" \| null}` |
| `PUT /api/v1/club` mit `{"name": "…", "color": "#rrggbb" \| null}` | `core.club.write` | `200` mit dem gespeicherten Stand (Name getrimmt, Farbe klein) |
| `GET /api/v1/club/wizard` | `core.club.write` | `200 {"state": "open", "step": 0}` |
| `PUT /api/v1/club/wizard` mit `{"state": "…", "step": 0–4}` | `core.club.write` | `200` mit dem gespeicherten Stand (Schritt 2 kommt als 1 zurück, siehe [Daten](#daten)) |

Fehler kommen feldweise wie bei den anderen APIs: `400 {"error": "invalid", "fields": {...}}` mit `name`: `required`, `too_long` oder `invalid_chars`, `color`: `invalid` (alles außer genau `#` und sechs Hex-Ziffern, auch `""`), `state`/`step`: `required` oder `invalid`. Die Farbe wird streng geprüft, weil sie in der Oberfläche als CSS-Wert landet; die Datenbank prüft das Muster noch einmal.

Die Pfade liegen unter `/api/v1/` wie alle Kern-APIs; `/vos/` ist den Pflicht-Endpunkten jedes Dienstes vorbehalten (`/vos/health` usw.).

## Version von VereinOS

Die Seite Verein (`/verwaltung/verein`) zeigt unter den Kacheln die Zeile „Version: VereinOS <Version>“ als markierbaren Text, auch am Handy; ab 600 px steht dieselbe Angabe in der Verwaltung unten in der Seitenleiste über dem Knopf zum Ein- und Ausklappen (ohne Beschriftung als Info-Symbol mit Tooltip). Quelle ist `GET /vos/health` (ohne Anmeldung), einmal je Seitenaufruf abgefragt; eine Entwicklungsversion wie `dev+abc1234.dirty` steht unverändert da. Lässt sich die Version nicht abfragen, sagt die Seite Verein das, die Seitenleiste lässt die Angabe weg.

## Prüfprotokoll

Jede Änderung von Name oder Farbe schreibt in derselben Transaktion genau einen Eintrag `club.update` (Auslöser: das handelnde Konto, Ziel `club/club`, Detail `fields` = `name`, `color` oder `name,color`). Ein `PUT` ohne Änderung schreibt keinen. Der Stand des Assistenten wird nicht protokolliert: Er sagt nichts über den Verein, nur über die Bedienung.

## Einrichtungsassistent

Nach der Ersteinrichtung (`/einrichten`: Einmal-Code, Anzeigename, Passkey) landet der erste Admin direkt im Assistenten unter `/verwaltung/verein/einrichten`:

1. **Sprache** – Deutsch oder Englisch, persönlich für diesen Browser wie im Einstellungsmenü. Eine Vereins-Standardsprache gibt es (noch) nicht.
2. **Verein** – Name (Pflicht für „Weiter“) und Farbe: sechs Vorschläge oder ein freier Farbwähler. Die Oberfläche zeigt die Farbe sofort als Vorschau; gespeichert wird zusammen mit dem Namen bei „Weiter“, „Später“ oder „Jetzt nicht“. Lässt sich das beim Verlassen nicht speichern (Name fehlt oder ist ungültig, Kern nicht erreichbar), sagt der Assistent das und bleibt; erst ein zweiter Klick geht ohne Speichern, dann gilt wieder die gespeicherte Farbe.
3. **Du im Verein** – für die erste Person, die ein Konto, aber kein Mitglied hat. Der Schalter „Ich bin selbst Mitglied des Vereins“ ist aus; „Weiter“ geht dann ohne Anlegen weiter. Ist er an, kommen Vorname und Nachname (vorbelegt aus dem Anzeigenamen, an der letzten Leerstelle geteilt) und das Eintrittsdatum (Pflicht, leer); „Weiter“ legt das Mitglied mit `POST /api/v1/members/self` an und bindet das eigene Konto daran (siehe [Mitglieder](mitglieder.md#api)). „Später“ und „Jetzt nicht“ legen nichts an. Der Hinweis im Schritt nennt die Folgen: Für das Mitglied gilt dann, was für alle gilt; solange das Konto die letzte Administration ist, sind Austritt und Löschung gesperrt ([Immer ein Admin](rollen.md#immer-ein-admin)), und löscht man das Mitglied, wird das Konto gekennzeichnet wie bei Einladungen. Gehört das Konto schon zu einem Mitglied (`account.member` in `GET /api/v1/auth/status`), zeigt der Schritt nur das. Ohne `core.members.write` wird er übersprungen. Erst mit einem Mitglied funktioniert das [Postfach](postfach.md) der Person.
4. **Domain** – die DNS-Einträge, die die Domain aus `public_url` beim Anbieter braucht (A und ggf. AAAA für `<host>` und `*.<host>`, mit den öffentlichen Adressen des Servers zum Kopieren), eine Prüfung der Einträge beim Öffnen und auf Knopfdruck, der Stand der Zertifikate und kurze Anleitungen für IONOS, STRATO, Hetzner und netcup. Der Schritt ändert nichts an der Konfiguration. Er braucht das Recht `core.system.read` (Standard: `admin`); wer nur `core.club.write` hat, sieht den Hinweis, dass das nur Administratoren sehen, und geht mit „Weiter“, „Später“ oder „Jetzt nicht“ weiter. Später erreichbar über Verwaltung → Verein → „Domain und Zertifikate“ (`/verwaltung/verein/domain`). Details: [TLS](tls.md#in-der-oberfläche).
5. **Sicherheit** – zwei Empfehlungen, kein Zwang: eine zweite Anmeldemöglichkeit (zweiter Passkey oder Code aus einer Authenticator-App) und ein zweites Konto mit `admin`, damit sich der Verein nicht aussperrt. „Fertig“ setzt `done`. Die Links „Zur Sicherheit“ und „Zu den Konten“ speichern vorher `later` mit Schritt 5 (nach `done` bleibt es bei `done`), die Karte auf der Startseite führt dann zurück zu Schritt 5.

In jedem Schritt gibt es „Zurück“, „Weiter“ bzw. „Fertig“, **„Später“** (merkt sich den Schritt, die Startseite zeigt die Karte „Verein fertig einrichten“ mit „Einrichtung fortsetzen“) und **„Jetzt nicht“** (keine Erinnerung mehr). Die Karte hat selbst ein „Jetzt nicht“; danach steht an ihrer Stelle, wo der Assistent zu finden ist (Verwaltung → Verein). Über „Verein einrichten“ unter Verwaltung → Verein (`/verwaltung/verein`) – nur sichtbar mit `core.club.write` – startet der Assistent jederzeit neu bei Schritt 1, mit den aktuellen Werten. Ist er abgeschlossen (`done`), heißt die Kachel „Angaben zum Verein ändern“; das Ziel bleibt dasselbe. Solange er `open` oder `later` ist, zeigt auch die Startseite der Verwaltung (`/verwaltung`) einen Hinweis mit „Weiter“. Schreibtisch und Verwaltung teilen sich eine Abfrage von `GET /api/v1/club/wizard` (Kontext in der App-Hülle); ohne Recht ist das genau eine Antwort `403`. Die alten Adressen `/verein/einrichten` und `/einstellungen/domain` leiten auf die neuen um.

Die Oberfläche merkt sich die zuletzt bekannte Farbe im Browser (`localStorage`, Schlüssel `vereinos.club`, nur die Farbe), damit die Seite beim Laden nicht erst in der Standardfarbe aufblitzt.
