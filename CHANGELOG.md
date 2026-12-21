# Änderungsprotokoll

Was sich an Kern (`core/`, `web/`), Paket (`packaging/`) und SDK (`sdk/`) für Vereine, Administration und Modul-Anbieter ändert, neueste Version oben. Die Module haben je ein eigenes Protokoll in `modules/<id>/CHANGELOG.md`. Nicht hinein gehören Arbeit an Fabrik und Backlog und Änderungen nur an Tests. Gruppen: Neu, Geändert, Behoben, Sicherheit (nach [Keep a Changelog](https://keepachangelog.com/de/1.1.0/)). Sicherheitseinträge nennen keine Einzelheiten zur Ausnutzung.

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
- Modul hinzufügen: Vor dem Hinzufügen steht der Hinweis „Bitte nach dem Hinzufügen kurz Geduld“ (die Adresse eines neuen Moduls braucht bis zu 5 Minuten für ihr Zertifikat). Das Fenster danach sagt „Das Modul läuft“, und „Einstellungen jetzt vornehmen“ und „Öffnen“ sind gesperrt, bis die Adresse bereit ist. Bekannt: „Öffnen“ in der Modulliste und im Anwendungsmenü ist noch nicht gesperrt; bis zu 5 Minuten nach dem Hinzufügen zeigt der Browser dort eine Fehlermeldung ([Installation, Fehlersuche](docs/installation.md#fehlersuche)).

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
- Service Worker sind nur noch für Beiträge, Finanzen, Imkerei und Spenden erlaubt; bei allen anderen Modulen meldet der Kern einen vorhandenen Worker ab. Zwischenantworten von Modulen (1xx) erreichen den Browser nicht mehr.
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
