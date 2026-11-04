# Verzeichnis von Verarbeitungstätigkeiten (Art. 30 DSGVO)

Der Verein muss ein Verzeichnis seiner Verarbeitungstätigkeiten führen und es der Aufsichtsbehörde auf Anfrage vorlegen. VereinOS stellt es aus den Beiträgen des Kerns und aller installierten Module zusammen. Wer `core.privacy.manage` hat („Datenschutzanfragen bearbeiten“, siehe [Rollen](../rollen.md)), sieht es unter *Verwaltung → Verarbeitungsverzeichnis* (`/verwaltung/verarbeitungsverzeichnis`), kann es drucken und als Markdown oder JSON herunterladen. Hilfe für den Vorstand: `/hilfe/verarbeitungsverzeichnis`.

## Ablauf

1. **Kern:** Die Verarbeitungen des Kerns stehen fest in `core/internal/records` (`records.Core`, Format `vos-records.v1`). Dazu gehören die Verarbeitungen der Auskunft (Mitglieder, Konten, externe Anbieter, Prüfprotokoll, Postfach, Benachrichtigungen, Push, Kalender, Schreibtisch und Kacheln, Zähler, E-Mail) und vier, die nur im Verzeichnis stehen: `backups` ([Backup](backup.md)), `member_directory` ([Mitgliederverzeichnis](mitgliederverzeichnis.md)), `data_exports` ([Auskunft](auskunft.md)) und `erasures` ([Löschung](loeschung.md)). Die Auskunft zeigt diese vier nicht, sie betreffen die Person dort nicht als eigene Daten. [Vereinsdaten](verein.md) sind ein Vermerk ohne Personenbezug und haben keinen Eintrag.
2. **Module:** Bei jedem Aufruf fragt der Kern jedes Modul, das er kennt (wie bei der Auskunft alle Anmelde-Clients mit ihrer Route; ohne Route erscheint ein Modul als nicht erreichbar), über `modcall` mit Aufruf-Token nach `GET /vos/records`, ohne `subject`. Höchstens 4 Module gleichzeitig, je Modul 10 Sekunden, alle zusammen 30 Sekunden; Aufrufe in derselben Sprache, die eintreffen, während eine Abfrage läuft, warten auf deren Ergebnis, statt die Module erneut zu fragen; die Antwort darf höchstens 1 MiB groß sein. Die Antwort prüft `sdk/vosconform` gegen `vos-records.v1`, `module` muss die Modul-ID sein.
3. **Zusammenfügen:** Kern zuerst, dann die Module alphabetisch nach Namen, danach die technischen und organisatorischen Maßnahmen des Kerns. Jedes Modul hat einen Status:

| Status | Bedeutung |
| --- | --- |
| `ok` | Beitrag vollständig |
| `unreachable` | keine Route (gestoppt, entfernt ohne Daten), Netzfehler oder Zeitlimit |
| `invalid` | Antwort verletzt den Vertrag, nennt ein anderes Modul oder die Modul-ID ist ungültig |
| `too_large` | Antwort über 1 MiB |

Ein Modul ohne `ok` steht mit Namen und Status oben im Warnfeld der Seite und im Kopf der Markdown-Datei; seine Verarbeitungen fehlen. Kein Modul wird still weggelassen.

Gespeichert wird nichts: Jeder Aufruf stellt das Verzeichnis neu zusammen. Wer einen Stand nachweisen will, hebt einen Ausdruck oder eine heruntergeladene Datei auf.

## Abbildung auf Art. 30 Abs. 1 DSGVO

| Art. 30 Abs. 1 | Wo im Verzeichnis | Lücke |
| --- | --- | --- |
| lit. a: Name und Kontaktdaten des Verantwortlichen, Vertreter, Datenschutzbeauftragter | Kopf: Vereinsname; Anschrift, Vertretung und Datenschutzbeauftragter als leere Zeilen im Druck und in Markdown | Der Kern hat dafür noch keine Einstellungen (braucht eine Migration, siehe unten) |
| lit. b: Zwecke | `purpose` je Verarbeitung | – |
| lit. c: Kategorien betroffener Personen und personenbezogener Daten | `data_subjects`, `data_categories` | – |
| lit. d: Kategorien von Empfängern | `recipients` (Freitext) | nicht strukturiert |
| lit. e: Übermittlungen an Drittländer | nur im Freitext `recipients` (etwa Push-Dienste) | kein eigenes Feld; erst `vos-records.v2` |
| lit. f: Löschfristen | `retention`, `retention_days` | ereignisabhängige Fristen nur als Text |
| lit. g: technische und organisatorische Maßnahmen | Abschnitt der Maßnahmen des Kerns (TLS, Passkey und zweiter Faktor, Rollen und Rechte, Prüfprotokoll, verschlüsselte Backups, Container-Härtung, Löschfristen) | modulspezifische Maßnahmen fehlen; Maßnahmen außerhalb von VereinOS ergänzt der Verein selbst |

Zusätzlich nennt jede Verarbeitung die Rechtsgrundlage (`legal_basis`) und den Speicherort (`storage`), beides verlangt Art. 30 nicht, hilft aber bei Auskunft und Löschung.

## API

| Aufruf | Antwort |
| --- | --- |
| `GET /api/v1/privacy/records?lang=de\|en` | `200` mit dem Verzeichnis als JSON (unten); ohne `lang` Deutsch, andere Sprachen `400 invalid_lang` |
| `GET /api/v1/privacy/records/download?format=md\|json&lang=de\|en` | die Datei als Anhang: `verarbeitungsverzeichnis-JJJJ-MM-TT.md` bzw. `.json`, auf Englisch `record-of-processing-JJJJ-MM-TT.…`; anderes `format` `400 invalid_format` |

Beide verlangen `core.privacy.manage` (`403 forbidden`), ohne Sitzung `401 unauthenticated`, und haben `Cache-Control: no-store`. Eine frische Bestätigung ist nicht nötig: Das Verzeichnis enthält keine personenbezogenen Daten.

JSON (auch die heruntergeladene Datei): `{"generated_at", "lang", "controller": {"club_name"}, "core": <vos-records.v1 des Kerns>, "modules": [{"id", "name", "status", "records": [...]}], "toms": [{"de", "en"}]}`. `name` ist der Modulname aus dem Manifest in der gewählten Sprache, `records` ist leer, wenn `status` nicht `ok` ist. Die Texte der Verarbeitungen stehen immer in beiden Sprachen; `lang` wählt die Sprache der Namen und der Markdown-Datei.

**Markdown:** Kopf mit Verein, leeren Zeilen für Anschrift, Vertretung und Datenschutzbeauftragten, Stand (UTC) und einer Zeile je Modul ohne gültigen Beitrag; je Verarbeitung eine Tabelle mit Zweck, Betroffenen, Datenarten, Rechtsgrundlage, Empfängern, Frist und Speicherort; am Ende die Maßnahmen und der Verweis auf die Hilfe.

## Datenschutz

**Inhalt:** keine personenbezogenen Daten. Außer dem Vereinsnamen (Organisationsdatum, siehe [Vereinsdaten](verein.md)) liest das Verzeichnis nichts aus Mitglieder- oder Kontotabellen. Module erfahren nur, dass `/vos/records` aufgerufen wurde, und erhalten kein `subject`.

**Speicherung:** keine; das Verzeichnis entsteht im Arbeitsspeicher und geht mit der Antwort. Es gibt daher keine Löschfrist.

**Antworten der Module** gelten als nicht vertrauenswürdig: Sie werden gegen den Vertrag geprüft und sind auf 1 MiB begrenzt. Die Oberfläche zeigt sie über React (escapt). In Markdown werden `\`, `|`, `<`, `[` und `` ` `` in Texten maskiert, Zeilenumbrüche durch Leerzeichen ersetzt und ein führendes `#` maskiert, damit ein Modul weder Tabellen sprengen noch Überschriften, Links oder HTML einschleusen kann.

**Prüfprotokoll:** Jeder Download schreibt vor der Auslieferung `privacy.records_download` (Auslöser `user/<konto-id>`, kein Ziel, Detail `format` = `md` oder `json`). Das Ansehen schreibt nichts. Die Einträge folgen der Frist des [Prüfprotokolls](pruefprotokoll.md).

**Logs:** Fehlt der Beitrag eines Moduls, loggt der Kern nur Modul-ID und Status, nie die Antwort.

**Technik:** Paket `core/internal/ropa` (Zusammenstellen, Maßnahmen, Markdown, API), gemeinsame Kern-Records in `core/internal/records` (auch von `dataexport` genutzt), Verdrahtung in `core/cmd/vos-core/records_wiring.go`, Oberfläche `web/app/src/pages/admin-records.tsx`. Keine Migration, kein neues Recht, `vos-records.v1` unverändert.

## Später

- **Angaben zum Verantwortlichen** (Anschrift, Vertretung nach § 26 BGB, Kontakt, Datenschutzbeauftragter) als Kern-Einstellungen für lit. a; braucht eine Migration.
- **`vos-records.v2`** neben v1 mit Drittlandübermittlung (lit. e), strukturierten Empfängerkategorien, modulspezifischen Maßnahmen (lit. g), Rolle (eigene Verantwortung, Auftragsverarbeitung, gemeinsame Verantwortung), Herkunft der Daten und maschinenlesbarem Fristereignis.
- Verzeichnis als Auftragsverarbeiter nach Art. 30 Abs. 2 (für Dachverbände), Stände archivieren und vergleichen, PDF.
