# DSGVO: Verarbeitungsverzeichnis (Art. 30) aus Kern- und Modulbeiträgen (#25)

## Ziel
Der Vorstand muss ein Verzeichnis der Verarbeitungstätigkeiten führen und der Aufsichtsbehörde auf Anfrage vorlegen (Art. 30 DSGVO). Heute liegen die Beiträge verstreut in `docs/datenschutz/*.md`, in `coreRecords` und hinter `/vos/records` jedes Moduls. Danach sieht, wer `core.privacy.manage` hat, unter *Verwaltung → Verarbeitungsverzeichnis* ein vollständiges, druckbares Verzeichnis aus Kern und allen installierten Modulen mit Stand-Datum. Er kann es als Markdown oder JSON herunterladen.

## Umfang
- **Gemeinsame Records:** Die Typen `recordsDoc/record/text`, `coreRecords` und `days()` ziehen aus `core/internal/dataexport/records.go` in ein neues Paket `core/internal/records` um (exportiert: `Doc`, `Record`, `Text`, `Core`). Das ist ein reiner Umzug, `dataexport` nutzt das neue Paket und seine Tests bleiben inhaltlich gleich. Neu kommen die Kern-Records `backups` (docs/datenschutz/backup.md), `member_directory` (mitgliederverzeichnis.md), `data_exports` (auskunft.md) und `erasures` (loeschung.md) hinzu, mit de/en-Texten aus diesen Dateien. Sie gehören nur ins Verzeichnis, nicht in die Auskunft: `baseRecords`/`sectionRecords` bleiben unverändert. `verein.md` ist ein Vermerk ohne Personenbezug und bekommt keinen Record.
- **Paket `core/internal/ropa`** (record of processing activities):
  - `Build(ctx, lang)` liefert `Register{GeneratedAt, Controller{ClubName}, Core *records.Doc, Modules []ModulePart{ID, Name, Status, Records}, TOMs []Text}`.
  - Module wie in `exportModules` (OIDC-Clients plus Ingress-Upstream). Der Aufruf geht über `modcall` an `RecordsPath` mit `MaxRecordsBody`, höchstens 4 Module parallel, je Modul 10 s, insgesamt 30 s.
  - Status `ok | unreachable | invalid | too_large`. `invalid` heißt: `vosconform.Records` schlägt fehl oder `module` weicht von der Manifest-ID ab. Fehler gehen nur mit Modul-ID ins Log, nie mit dem Antworttext.
  - `classify` aus dataexport wird gemeinsam genutzt (nach `records` verschieben) oder schlank nachgebaut.
  - TOMs sind ein fester Kern-Abschnitt mit kurzen de/en-Absätzen: TLS, Passkey und zweiter Faktor, Rollen und Rechte, Prüfprotokoll, verschlüsselte Backups, Container-Härtung, Löschfristen. Am Ende steht ein Verweis auf die Hilfe.
- **Endpunkte** (neuer Handler, eingehängt in `core/cmd/vos-core/main.go` wie `dataexport.NewHandler`), beide nur mit `core.privacy.manage`, sonst 403:
  - `GET /api/v1/privacy/records?lang=de|en` liefert das Register als JSON für die Seite.
  - `GET /api/v1/privacy/records/download?format=md|json&lang=de|en` liefert eine Datei als Anhang mit dem Namen `verarbeitungsverzeichnis-YYYY-MM-DD.<ext>` bzw. `record-of-processing-…`. Markdown hat einen Kopf (Verein, Stand, Liste nicht erreichbarer Module), je Verarbeitung eine Tabelle mit Zweck, Betroffenen, Datenarten, Rechtsgrundlage, Empfängern, Frist und Speicherort, danach die TOMs. JSON ist das Register selbst.
  - Prüfprotokoll: Der Download schreibt `privacy.records_download` mit Detail `format`. Das Ansehen erzeugt keinen Eintrag.
- **Oberfläche:** `web/app/src/pages/admin-records.tsx`, Pfad `/verwaltung/verarbeitungsverzeichnis` hinter `RequireRight [RIGHT_PRIVACY_MANAGE]`, verlinkt auf der Verwaltungs-Startseite (`admin-home.tsx`, `ADMIN_RIGHTS` um `core.privacy.manage` ergänzen, falls es dort fehlt). Inhalt:
  - Kopf mit Verein, Stand und Hinweis „Angaben zum Verantwortlichen ergänzen“: Anschrift, Vertretung und Datenschutzbeauftragter erscheinen im Druck als leere Zeilen zum Ausfüllen.
  - Warnfeld, wenn Module nicht erreichbar oder ungültig sind (mit Namen und dem Hinweis, dass ihre Beiträge fehlen).
  - Je Abschnitt (Kern, dann Module alphabetisch) die Verarbeitungen als Karten.
  - Knöpfe „Drucken“ (`window.print`, Druck-CSS ohne Navigation), „Markdown herunterladen“ und „JSON herunterladen“.
  - Texte in der Seitensprache (de/en), alle UI-Texte in `locales/de.json` und `en.json`.
- **Doku:** `docs/datenschutz/verzeichnis.md` (Ablauf, Abbildung auf Art. 30 Abs. 1 lit. a–g, Lücken) und ein Eintrag in der Hilfe. In `factory/backlog.md` wird eine Prüfseite `/verwaltung/verarbeitungsverzeichnis` für die Kern-Browserprüfung vorgemerkt (Job browsercheck-kern-3788).
- Keine Migration, kein neues Recht (`core.privacy.manage` besteht), keine Vertragsänderung.

## Nicht im Umfang
- Gespeicherte Stände oder Versionsverlauf des Verzeichnisses, Signatur, PDF-Erzeugung im Kern.
- Einstellungen für Anschrift, Vertretung und Datenschutzbeauftragten (dafür wäre eine Migration nötig, siehe Später).
- Änderungen an `vos-records.v1`, `sdk/vosconform` und an Modulen.
- Alles unter `web/e2e`, `scripts/browsercheck` und dem Testkern (paralleler Job).

## Akzeptanzkriterien
1. Go-Test (`ropa`): Mit zwei Fake-Modulen (gültig, nicht erreichbar) und einem dritten mit falscher `module`-ID enthält das Register die Kern-Records, das gültige Modul mit `ok` sowie `unreachable` und `invalid` ohne Records. `GeneratedAt` ist gesetzt.
2. Go-Test: Ein Modul ohne Upstream ergibt `unreachable`, ohne dass ein Aufruf erfolgt. Eine Antwort über `MaxRecordsBody` ergibt `too_large`. Ein hängendes Modul hält den Aufbau höchstens 10 s plus Puffer auf (Test mit kurzem Zeitlimit).
3. Go-Test: `records.Core` besteht `vosconform.Records`, die IDs sind eindeutig und `backups`, `member_directory`, `data_exports` und `erasures` sind enthalten. Die Auskunft-Tests in `dataexport` bleiben grün und ihre ZIP-Inhalte unverändert.
4. HTTP-Test: Ohne Anmeldung kommt 401, ohne `core.privacy.manage` 403, mit dem Recht 200 für beide Endpunkte. `format=xml` ergibt 400. `Content-Disposition` hat den erwarteten Dateinamen mit Datum. Der Download schreibt genau einen Prüfprotokolleintrag `privacy.records_download`.
5. Go-Test: Markdown enthält Vereinsname, Stand, eine Zeile je nicht erreichbarem Modul, jede Record-ID und den TOM-Abschnitt. Bei `lang=en` sind die Texte englisch.
6. Datensparsamkeit (Go-Test): Register und Markdown enthalten außer dem Vereinsnamen keine Daten aus Mitglieder- oder Kontotabellen. Ein Testkonto mit eindeutigem Namen taucht nicht auf.
7. vitest: Die Seite zeigt Kern- und Modulabschnitte, die Warnung bei `unreachable` mit Modulnamen und die Download-Links mit der richtigen `lang`. Ohne Recht ist sie nicht erreichbar (Forbidden). Es gibt keine festen Farben, `no-fixed-colors.test.ts` bleibt grün.
8. i18n: Alle neuen Schlüssel stehen in de und en (bestehender i18n-Test).

## Sicherheit & Datenschutz
- Zugriff nur mit `core.privacy.manage`, serverseitig geprüft. Module erfahren nur, dass `/vos/records` aufgerufen wurde, und erhalten kein `subject`.
- Das Verzeichnis enthält keine personenbezogenen Daten. Der Vereinsname ist Organisationsdatum (verein.md). Es wird nichts gespeichert, also gibt es keine Löschfrist. Der Prüfprotokolleintrag folgt der Frist des Prüfprotokolls.
- Antworten der Module gelten als nicht vertrauenswürdig: Sie werden gegen den Vertrag geprüft, die Größe ist begrenzt, React escaped die Ausgabe, und in Markdown werden `|`, Zeilenumbrüche und führende `#` in Texten maskiert.
- Modulgrenzen: Module werden nur über `modcall` angesprochen, Kern-Pakete bleiben intern.

## Bedienung
Eine reine Ansicht ohne Assistenten, daher entfallen „Später“ und „Jetzt nicht“. Der Hinweis zu fehlenden Angaben zum Verantwortlichen ist ein Infotext, kein Pflichtschritt. Die Ladeanzeige läuft, solange Module abgefragt werden (bis 30 s). Alle Texte laufen über i18n.

## Vorbild
YunoHost/Home Assistant: Jedes Paket beschreibt sich selbst und die Plattform sammelt. Wir übernehmen das Muster „Beitrag je Modul, Kern fügt zusammen, Fehlendes wird sichtbar genannt“, wie bei der Auskunft (`dataexport.collectModule`).

## Später
- **Kern-Einstellungen Verantwortlicher** (Anschrift, Vertretung nach § 26 BGB, Kontakt, Datenschutzbeauftragter) für Art. 30 Abs. 1 lit. a. Das braucht eine Migration (Kern-Nummer 0030) und erweitert danach Seite und Markdown.
- **`vos-records.v2`** neben v1 (v1 bleibt gültig) mit diesen Feldern:
  - `third_countries`: Drittlandübermittlung mit Garantien, Art. 30 Abs. 1 lit. e. Heute steht das nur im Freitext `recipients`.
  - `recipient_categories`, strukturiert.
  - `toms`: modulspezifische TOMs, Art. 30 Abs. 1 lit. g.
  - `role`: eigene Verantwortung, Auftragsverarbeitung oder gemeinsame Verantwortung.
  - `source`: Herkunft der Daten.
  - `retention_trigger`: maschinenlesbares Ereignis statt `null`.
- Verzeichnis als Prozessor nach Art. 30 Abs. 2 (für Dachverbände), Stände archivieren und vergleichen, PDF.
- Prüfseite in der Kern-Browserprüfung, sobald browsercheck-kern-3788 gemergt ist.
