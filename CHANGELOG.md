# Änderungsprotokoll

Was sich an Kern (`core/`, `web/`), Paket (`packaging/`) und SDK (`sdk/`) für Vereine, Administration und Modul-Anbieter ändert, neueste Version oben. Die Module haben je ein eigenes Protokoll in `modules/<id>/CHANGELOG.md`. Nicht hinein gehören Arbeit an Fabrik und Backlog und Änderungen nur an Tests. Gruppen: Neu, Geändert, Behoben, Sicherheit (nach [Keep a Changelog](https://keepachangelog.com/de/1.1.0/)). Sicherheitseinträge nennen keine Einzelheiten zur Ausnutzung.

## Unveröffentlicht (Umsteige-Release, Nummer beim Erscheinen)

### Bitte beachten

- Offline-Betrieb von Beiträge, Vereinskasse, Imkerei und Spenden bleibt beim Update ohne Rückfrage erhalten, wenn die Module aus dem Katalog des Projekts stammen ([Was ein Modul darf](docs/modul-faehigkeiten.md#übernahme)).
- Die Module erst aktualisieren, wenn der Kern ein paar Tage stabil läuft: Mit den neuen Modulversionen (je 2026.12.1, Vertrag 2) geht ein Zurück auf 2026.12.6 nur, wenn die Module vorher zurückgesetzt werden ([Installation](docs/installation.md), „Zurück auf 2026.12.6 nach dem Modul-Update“).
- Dieses Release darf übersprungen werden: Ein Verein auf 2026.12.5 oder 2026.12.6 kann direkt auf das Schnittstellen-Release gehen.

### Kern und Paket

#### Neu

- Fähigkeiten im Manifest (Modul-Vertrag 2): Ein Modul fordert `offline` (Service Worker) oder `wasm` (WebAssembly) unter `capabilities` an; die Verwaltung stimmt beim Installieren und Aktualisieren zu, bei Modulen, die nicht aus dem Katalog von VereinOS stammen, mit Warnung und Häkchen, und schaltet jede Fähigkeit in der Modulansicht aus oder erlaubt sie nachträglich. Prüfprotokoll `module.capability_granted`, `module.capability_revoked`, `module.capability_grandfathered` ([Was ein Modul darf](docs/modul-faehigkeiten.md)).
- Import in Module (Modul-Vertrag 3): Ein Modul kann unter `provides.imports` Listen anmelden, die der Verein aus einer Tabelle übernimmt. Der Kern liest die Datei, findet die Mitglieder, prüft alle Zeilen und ruft das Modul (`/api/v1/club-import/lists`). Eine Kennung von Mitgliedern bekommt ein Modul dabei erst, wenn die Verwaltung für genau diese Liste zugestimmt hat, auch wenn es schon installiert war. Die Erlaubnis lässt sich auf der Seite des Moduls zurücknehmen (Migration 0059, [Import in Module](docs/import.md#import-in-module)). Ein Modul mit einem Mitgliedsfeld in so einer Liste ist bei Löschung und Auskunft von Mitgliedern dabei (Migration 0058, [Löschung](docs/datenschutz/loeschung.md)).
- Unter Verwaltung → Import lassen sich solche Listen im Browser einlesen: mit Vorlage zum Herunterladen, Vorname und Nachname in einer oder zwei Spalten, dem Schritt „Das geht hinaus“, bevor das Modul etwas bekommt, und Fehlern, die sagen, was in der Tabelle zu ändern ist. Seite und Kachel öffnen sich auch für Personen, die nur das Recht einer Liste haben ([Der Assistent für Listen](docs/import.md#der-assistent-für-listen)).
- Mitgliederimport mit Kontaktdaten: Mitgliedsnummer, E-Mail, Telefon, Anschrift und Land kommen aus der Tabelle mit, soweit der Verein sie eingeschaltet hat. Der Assistent fragt einmal für alle, was die Datei offen lässt: Angaben einschalten (erst mit dem Import, nicht vorher), ein Eintrittsdatum, doppelte Zeilen, fehlende Nullen bei Postleitzahl und Telefon. Die Vorschau warnt, wenn ein Name schon mit anderem Eintritt in der Mitgliederliste steht ([Import](docs/import.md#rückfragen)). `vos import members` kennt dafür `--enable`, `--joined-on`, `--fill-postal`, `--fill-phone`, `--row-date` und `--omit`.
- Der Export der Mitgliederliste bietet dieselben Angaben als Spalten an, nie vorausgewählt und mit Hinweis vor dem Herunterladen. Wer sie in der Datei ergänzt und wieder importiert, trägt sie bei vorhandenen Mitgliedern nach ([Export](docs/export.md#spalten)).
- Hilfeseite „Mitglieder importieren“.
- Die Modulliste nennt ein installiertes Modul, das eine neuere Version von VereinOS braucht, auf Deutsch mit Link zur Anleitung.
- Hilfeseiten „Helfer in der Imkerei, Schritt für Schritt“ und „Terminal“; neue Abschnitte zum Update eines einzelnen Servers und dazu, wie Mitglieder Gäste einladen dürfen.
- Der Reiter „Updates“ unter Verwaltung → Module nennt auch neuere Versionen, für die VereinOS zuerst ein Update braucht.

#### Geändert

- Der Supervisor speichert, woher eine Modul-Version stammt (Katalog, von Hand, nicht geprüft). Ein von Hand installiertes Modul gilt damit bei keiner Kennung mehr als Modul des Projekts ([Herkunft](docs/supervisor.md#herkunft)). Was für ein Modul aus dem Katalog erlaubt war, nimmt der Kern zurück, wenn es von Hand ersetzt wird ([Wechsel der Herkunft](docs/modul-faehigkeiten.md#wechsel-der-herkunft)).
- Module dürfen Web Worker ihrer eigenen Adresse nutzen. Service Worker und WebAssembly gibt es nur noch als erlaubte Fähigkeit; die feste Liste von vier Modulen entfällt. Ein von Hand installiertes Modul mit einer dieser Kennungen bekommt den Offline-Betrieb nicht mehr ohne Zustimmung.
- Import der Mitgliederliste: Eine leere Zelle ändert bei einem vorhandenen Mitglied nichts mehr, auch nicht beim Austritt. Das Eintrittsdatum ist keine Pflichtspalte mehr.
- `get.sh` und `install.sh` enden bei einem Update kurz mit „Aktualisiert auf …“ und der Adresse, statt die Hinweise der ersten Installation zu wiederholen; einen schon verbrauchten Einmal-Code zeigen sie nicht mehr ([Update](docs/installation.md#update)).
- Nach der Einrichtung heißt die Kachel „Verein einrichten“ „Angaben zum Verein ändern“.
- Das Zurücksetzen eines Moduls auf die Vorversion heißt jetzt Notausgang und sagt deutlicher, dass alle Einträge seit dem Update verloren gehen.

#### Behoben

- Die Monatsansicht des Kalenders zeigt unter dem heutigen Tag auch die Termine, die schon vorbei sind.
- Ein Import, der den Eintritt eines Mitglieds vor sein Geburtsdatum legt, endet nicht mehr mit einem Serverfehler, sondern mit einem Fehler in der Zeile.

#### Sicherheit

- Ein ausgeschalteter Service Worker meldet sich auch dann ab, wenn der Browser sein Skript zwischengespeichert hat. Stammt die Kopie noch von einem älteren Kern, kann das noch rund einen Tag dauern, bis zum nächsten Öffnen des Moduls danach ([Grenze beim Update](docs/ingress.md#service-worker)).

### SDK

- `sdk/module.schema.json`: `contract` bis 3, Felder `capabilities` (Vertrag 2) und `provides.imports` (Vertrag 3) ([Module anbieten](docs/module-anbieten.md)).
- Neue optionale Endpunkte `POST /vos/import/{kind}/check` und `/save` mit den Verträgen `vos-import-rows.v1`, `vos-import-check.v1` und `vos-import-save.v1`; `vos-error.v1` kennt `forbidden` ([Import von Listen](sdk/pflicht-endpunkte.md#import-von-listen-optional)). `vosconform` prüft Anfragen und Antworten, `conformtest.Import` ein ganzes Modul.
- Aufrufe mit Inhalt: Das Aufruf-Token trägt dann `vos_body_sha256`. `vosauth.VerifyCall` und `CallGuard` geben dem Handler nur noch einen so geschützten Inhalt; ohne den Claim ist `Body` leer. Tokens ohne Inhalt sind unverändert, neue Testvektoren `body-cases.json` und `body-jwks.json`. `vosauthtest.Key.CallTokenBody` macht Tokens für Tests.
- Neues Paket `sdk/vostable`: liest CSV, XLSX und ODS mit festen Grenzen und Schutz vor Zip-Bomben, nur mit der Standardbibliothek.
- Die [Modul-Vorlage](templates/module/README.md) zeigt eine Import-Liste mit Mitgliedsfeld, eigenen Zeilenfehlern sowie Auskunft und Löschung für Mitglieder ohne Konto. Eine Kopie braucht dafür bis zum nächsten SDK-Etikett `@main`.

## 2026.12.6

Einmalige Ausnahme vom Halbjahres-Zyklus: Umbau vor der Verbreitung ([Versionen](docs/versionen.md#wunschliste-und-zyklus)).

### Bitte beachten

- Bitte die Imkerei aktualisieren, sonst bleiben Karte und Adresssuche leer: unter Verwaltung → Module, mit Zustimmung zu den neuen Browser-Zielen ([Protokoll der Imkerei](modules/imkerei/CHANGELOG.md)).
- Modulversionen dieses Releases: [Beiträge](modules/beitraege/CHANGELOG.md), [Chat](modules/chat/CHANGELOG.md), [Finanzen (Vereinskasse)](modules/finanzen/CHANGELOG.md), [Imkerei](modules/imkerei/CHANGELOG.md) und [Spenden](modules/spenden/CHANGELOG.md) je 2026.12.0.
- 2026.12.5 ist überholt; ein Update auf 2026.12.6 wird empfohlen.

### Kern und Paket

#### Neu

- Modulvertrag mit Nummer: Ein Manifest kann `"contract": 1` tragen. Ein Modul, das einen neueren Vertrag braucht, fällt in Katalogen einzeln weg und erscheint als „Braucht eine neuere Version von VereinOS“, statt den ganzen Katalog ungültig zu machen.
- Katalogformat 2 für Anbieter: Unbekannte Felder werden übergangen, und ein Anbieter kann einen Ersatzschlüssel ankündigen. Signiert er später damit, übernimmt der Kern den neuen Schlüssel, schreibt das ins Prüfprotokoll und benachrichtigt die Modulverwaltung, auch wenn der Wechsel über die Kommandozeile kam.
- Manifest-Feld `browser_origins`: fremde Adressen, die die Oberfläche eines Moduls im Browser laden darf (etwa Kartenkacheln). Jede Änderung braucht beim Update eine Zustimmung.
- Der Installationsassistent nennt Netzzugang und Browser-Ziele eines Moduls vor der Zustimmung.
- Der Assistent „Anbieter hinzufügen“ weist auf den Datenschutz hin: Der Verein bleibt verantwortlich und braucht meist einen Vertrag zur Auftragsverarbeitung, wenn der Anbieter Daten von Mitgliedern bekommt ([Module anderer Anbieter, Datenschutz](docs/hilfe/de/module-anbieter.md#datenschutz)).
- Ersatzschlüssel für Releases: `allowed_signers` enthält einen zweiten, offline aufbewahrten Schlüssel ([Ersatzschlüssel](SECURITY.md#ersatzschlüssel)).
- Wiki mit kurzen Seiten für Vereinsleitungen (Quellen in `docs/wiki`).

#### Geändert

- Der Hinweis „Braucht Internet“ sagt jetzt, dass ein solches Modul auch das eigene Netz des Servers erreicht.
- Katalogformat 2 ist strenger: doppelte Feldnamen und Schreibvarianten bekannter Felder werden abgelehnt.
- Der Go-Modulpfad heißt `vereinos.org/vereinos`.
- Die Oberflächen der Module liegen in `modules/<id>/web`.
- Aktualisiert: Bau-Werkzeug vite 8.3.7.
- Nach Modul-Updates unter 2026.12.6 nicht von Hand auf den Kern 2026.12.5 zurückgehen: Er liest die Manifeste mit `contract` nicht mehr. Der automatische Rückweg des Kern-Updates ist nicht betroffen ([Supervisor-Schnittstelle, Einzeln überspringen](docs/supervisor-schnittstelle.md#signierter-katalog)).

#### Sicherheit

- Der Kern setzt auf jede Antwort eines Moduls eine Obergrenze der Content-Security-Policy. Ein Modul kann sie nur enger machen; stilles Laden und Senden im Hintergrund an nicht erlaubte Adressen sperrt der Browser. Eine absichtlich böse Seite hält das nicht vollständig auf ([Ingress, CSP der Modul-Seiten](docs/ingress.md#csp-der-modul-seiten)).
- Wer die Imkerei nutzt: Nach dem Update von VereinOS bleiben Karte und Adresssuche leer, bis auch die Imkerei aktualisiert ist. Ihr Update kommt nicht von selbst, die Verwaltung muss den neuen Browser-Zielen zustimmen.
- Service Worker sind nur noch für Beiträge, Finanzen, Imkerei und Spenden erlaubt; bei allen anderen Modulen meldet der Kern einen vorhandenen Worker ab, sobald der Browser dessen Skript wieder beim Kern abholt; das kann noch rund einen Tag dauern, bis zum nächsten Öffnen des Moduls danach ([Grenze beim Update](docs/ingress.md#service-worker)). Zwischenantworten von Modulen (1xx) erreichen den Browser nicht mehr.
- Aktualisiert: react-router 7.18.7 in allen Oberflächen.

### SDK

#### Neu

- Das SDK ist ein eigenes Go-Modul `vereinos.org/vereinos/sdk` ohne Abhängigkeiten außer der Standardbibliothek. Erster Tag: `sdk/v1.202612.0`; Module außerhalb des Repositorys beziehen es mit `go get vereinos.org/vereinos/sdk@v1.202612.0`.
- Modul-Vorlage `templates/module`: kleinstes lauffähiges Modul mit Pflicht-Endpunkten und Konformitätstest, nur mit Standardbibliothek und SDK.

#### Geändert

- Das Manifest-Schema kennt `contract` und `browser_origins`.
- Die Kennungen (`$id`) der Schemas zeigen auf `https://vereinos.org/vereinos/sdk/`.

## 2026.12.5

Erste veröffentlichte Version. Überholt durch 2026.12.6. Tag und Dateien bleiben unverändert.
