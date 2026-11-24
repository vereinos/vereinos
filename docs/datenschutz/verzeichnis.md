# Verzeichnis von Verarbeitungstätigkeiten (Art. 30 DSGVO)

Der Verein muss ein Verzeichnis seiner Verarbeitungstätigkeiten führen und es der Aufsichtsbehörde auf Anfrage vorlegen. VereinOS stellt es aus den Beiträgen des Kerns und aller installierten Module zusammen. Wer `core.privacy.manage` hat („Datenschutzanfragen bearbeiten“, siehe [Rollen](../rollen.md)), sieht es unter *Verwaltung → Verarbeitungsverzeichnis* (`/verwaltung/verarbeitungsverzeichnis`), kann es drucken und als Markdown oder JSON herunterladen. Hilfe für den Vorstand: `/hilfe/verarbeitungsverzeichnis`.

## Ablauf

1. **Kern:** Die Verarbeitungen des Kerns stehen fest in `core/internal/records` (`records.Core`, Format `vos-records.v2`, ohne eigene `toms`: Es gelten die Maßnahmen des Kerns). Empfängerkategorien und Drittlandübermittlungen leitet der Kern aus dem Freitext `recipients` ab: „Keine“ oder „nur das Konto selbst“ ergibt keine Kategorie; Einsicht durch berechtigte Personen oder installierte Module ergibt `internal` (Module gehören zum selben Verantwortlichen; der Vertrag kennt keine eigene Kategorie für sie, der Freitext nennt sie); `controller` hat zusätzlich `authority`, `mail` `processor` (SMTP-Server), Kalender-Abos und -Termine `third_party` (die Kalender-App wählt die Person selbst, deshalb ohne Übermittlungseintrag). Übermittlungen in die USA nennen `push_subscriptions` und `external_identities`. Push hat zwei Einträge ([Push](push.md)): Google LLC und Microsoft Corp. mit Angemessenheitsbeschluss (EU-US Data Privacy Framework, beide zertifiziert), Apple Inc. und Mozilla Corporation mit der Ausnahme nach Art. 49 Abs. 1 lit. a DSGVO (`derogation`: nicht zertifiziert, keine Standardvertragsklauseln mit dem Verein, ausdrückliche Einwilligung im Zustimmungsdialog, Stand 2026-11). Die Anmeldung mit Google LLC bzw. Microsoft Corp. ([Anmeldung](anmeldung.md)) stützt sich auf den Angemessenheitsbeschluss, sonst auf Standardvertragsklauseln. Den genauen Wortlaut haben die beiden Seiten; ändert sich eine davon, müssen die Angaben in `records.Core` mit. Dazu gehören die Verarbeitungen der Auskunft (Mitglieder, Konten, externe Anbieter, Prüfprotokoll, Postfach, Benachrichtigungen, Push, Kalender, Schreibtisch und Kacheln, Zähler, E-Mail, Export-Assistent, siehe [Export](export.md), Import-Assistent, siehe [Import](import.md)) und zwölf, die nur im Verzeichnis stehen: `backups` ([Backup](backup.md)), `core_update_snapshots` (die Kopie von `core.db` während eines [Kern-Updates](../stand.md#kern-update), die der Kern nach 7 Tagen löscht, falls sie nach einem gescheiterten Rückweg oder einem Stromausfall liegen bleibt, und nach einem Rückweg die Datenbank der neueren Version in `before-rollback-<zeit>/`, die der Kern nach 7 Tagen löscht; siehe [Backup, Kopie vor einem Kern-Update](../backup.md#kopie-vor-einem-kern-update)), `member_directory` ([Mitgliederverzeichnis](mitgliederverzeichnis.md)), `member_register` ([Rückweg der Mitgliederdaten](rueckweg-mitglieder.md)), `module_member_address` und `module_address_consents` (Anschrift einzelner Mitglieder für Belege über Module und die Zustimmung der Administration dazu, Tabelle `module_address_consents`, Migration 0053; siehe [Anschrift für Belege](rueckweg-mitglieder.md#anschrift-für-belege)), `role_directory` ([Rollenverzeichnis](rollenverzeichnis.md)), `data_exports` ([Auskunft](auskunft.md)), `erasures` ([Löschung](loeschung.md)), `controller` (Angaben zum Verantwortlichen, unten), `ai_requests` ([KI-Gateway](ki.md)) und `module_update_consents` (Tabelle `module_update_consents`, Migration 0038: das Konto, das einem Modul-Update zugestimmt hat, bis zum Abgleich nach dem Update, höchstens 7 Tage; siehe [Supervisor – Update mit Zustimmung](../supervisor-schnittstelle.md#update-mit-zustimmung)). Die Auskunft zeigt diese zwölf nicht, sie betreffen die Person dort nicht als eigene Daten; bei `module_update_consents` und `module_address_consents` nennt das Prüfprotokoll, das die Auskunft zeigt, dasselbe Konto für dasselbe Update bzw. dieselbe Zustimmung. `ai_requests` ist der einzige Record, dessen Empfänger aus einer Einrichtung kommen: In `records.Core` steht „nicht eingerichtet“ ohne Kategorie und Übermittlung; ist ein Anbieter eingerichtet (Oberfläche oder `vos-core ai set`), setzt das Verzeichnis beim Zusammenstellen eine Kopie von `records.Core` mit Empfänger, Kategorie (`processor`, bei `local` `internal`) und gegebenenfalls einer Übermittlung in das angegebene Land mit der angegebenen Garantie (`adequacy` oder `scc`) zusammen (`ropa.Options.AI`); `records.Core` selbst bleibt unverändert. [Vereinsdaten](verein.md) sind ein Vermerk ohne Personenbezug und haben keinen Eintrag. Die [Angaben zu Mitgliedern](mitglieder-angaben.md) (Mitgliedsnummer, E-Mail, Telefon, Anschrift, Geburtsdatum) stehen nicht in `records.Core`: Für jedes eingeschaltete Feld bzw. jede Feldgruppe setzt das Verzeichnis beim Zusammenstellen die Verarbeitung aus `records.MemberFields` direkt nach „Mitglieder“ ein (`ropa.Options.MemberFields`); ausgeschaltete erscheinen nicht. Die Auskunft nennt sie, wenn die Person dort einen Wert hat.
2. **Module:** Bei jedem Aufruf fragt der Kern jedes Modul, das er kennt (wie bei der Auskunft alle Anmelde-Clients mit ihrer Route; ohne Route erscheint ein Modul als nicht erreichbar), über `modcall` mit Aufruf-Token nach `GET /vos/records`, ohne `subject`. Höchstens 4 Module gleichzeitig, je Modul 10 Sekunden, alle zusammen 30 Sekunden; Aufrufe in derselben Sprache, die eintreffen, während eine Abfrage läuft, warten auf deren Ergebnis, statt die Module erneut zu fragen; die Antwort darf höchstens 1 MiB groß sein. Der Kern liest `contract` der Antwort (`vosconform.RecordsContract`) und prüft sie mit `sdk/vosconform` gegen das passende Schema, `vos-records.v1` oder `vos-records.v2` ([Formen der Antworten](../../sdk/pflicht-endpunkte.md#formen-der-antworten)); jeder andere Vertrag ist ungültig. `module` muss die Modul-ID sein. Imkerei und Chat antworten in v2.
3. **Zusammenfügen:** Kern zuerst, dann die Module alphabetisch nach Namen, danach die technischen und organisatorischen Maßnahmen des Kerns. Jedes Modul hat einen Status:

| Status | Bedeutung |
| --- | --- |
| `ok` | Beitrag vollständig |
| `unreachable` | keine Route (gestoppt, entfernt ohne Daten), Netzfehler oder Zeitlimit |
| `invalid` | Antwort verletzt den Vertrag, nennt ein anderes Modul oder die Modul-ID ist ungültig |
| `too_large` | Antwort über 1 MiB |

Ein Modul ohne `ok` steht mit Namen und Status oben im Warnfeld der Seite und im Kopf der Markdown-Datei; seine Verarbeitungen fehlen. Kein Modul wird still weggelassen.

Gespeichert werden nur die Angaben zum Verantwortlichen (unten); alles andere stellt jeder Aufruf neu zusammen. Wer einen Stand nachweisen will, hebt einen Ausdruck oder eine heruntergeladene Datei auf.

## Angaben zum Verantwortlichen

Art. 30 Abs. 1 lit. a verlangt Name und Kontaktdaten des Verantwortlichen, seines Vertreters und gegebenenfalls des Datenschutzbeauftragten. Der Vereinsname kommt aus den [Vereinsdaten](../verein.md) (`club.name`) und wird nicht doppelt gespeichert; die übrigen Angaben pflegt, wer `core.privacy.manage` hat, auf der Seite des Verzeichnisses über „Angaben ergänzen“ bzw. „Angaben bearbeiten“ (Formular im Dialog, „Abbrechen“ schließt ohne Speichern). Sie stehen in der Seite, im Ausdruck, in Markdown und JSON.

| Feld | Inhalt | Grenze |
| --- | --- | --- |
| `address` | Anschrift des Vereins, mehrzeilig | 300 Zeichen |
| `representation` | Vertretung (Vorstand nach § 26 BGB), Freitext, mehrzeilig | 300 Zeichen |
| `contact` | E-Mail-Adresse oder Telefon, eine Zeile | 200 Zeichen |
| `dpo_appointed` | `null` = noch nicht angegeben, `false` = kein Datenschutzbeauftragter benannt, `true` = benannt | – |
| `dpo_contact` | Name und Kontakt des Datenschutzbeauftragten, mehrzeilig; Pflicht bei `true`, sonst immer leer | 300 Zeichen |

Leerer Text heißt „nicht angegeben“. Der Kern schneidet Leerraum am Rand ab, speichert Zeilenumbrüche als `\n` und lehnt ungültiges UTF-8, Steuerzeichen (außer dem Zeilenumbruch in den mehrzeiligen Feldern), Zeilen- und Absatztrenner sowie unsichtbare Formatzeichen ab. Gespeichert in der Tabelle `privacy_controller` (Migration 0030, genau eine Zeile, nicht löschbar). Eigene Tabelle statt Spalten in `club`, weil `GET /api/v1/club` ohne Anmeldung lesbar ist und diese Angaben Personen nennen.

`missing` im JSON nennt, was fehlt, in dieser Reihenfolge: `club_name`, `address`, `representation`, `contact`, `dpo` (`dpo` nur, solange `dpo_appointed` `null` ist). Fehlt etwas, zeigt die Seite einen Hinweis mit der Liste und dem Knopf „Angaben ergänzen“; fehlende Angaben erscheinen im Druck und in Markdown als leere Zeile. Bei `dpo_appointed = false` steht dort „Kein Datenschutzbeauftragter benannt“ bzw. „No data protection officer designated“.

## Abbildung auf Art. 30 Abs. 1 DSGVO

| Art. 30 Abs. 1 | Wo im Verzeichnis | Lücke |
| --- | --- | --- |
| lit. a: Name und Kontaktdaten des Verantwortlichen, Vertreter, Datenschutzbeauftragter | Kopf: Vereinsname, Anschrift, Vertretung, Kontakt, Datenschutzbeauftragter (siehe [Angaben zum Verantwortlichen](#angaben-zum-verantwortlichen)); fehlende als leere Zeilen im Druck und in Markdown | Vertretung nur als Freitext, nicht aus den Rollen |
| lit. b: Zwecke | `purpose` je Verarbeitung | – |
| lit. c: Kategorien betroffener Personen und personenbezogener Daten | `data_subjects`, `data_categories` | – |
| lit. d: Kategorien von Empfängern | `recipients` (Freitext), bei Modulen mit `vos-records.v2` dazu `recipient_categories` (`internal`, `core`, `processor`, `third_party`, `authority`) | Module mit v1 nur im Freitext |
| lit. e: Übermittlungen an Drittländer | beim Kern und bei Modulen mit `vos-records.v2` `third_country_transfers` (Land, Empfänger, Garantie nach Art. 45–49, Details; leer = keine) | Module mit v1 ohne Angabe; Drittlandangaben aus der Konfiguration (eigener SMTP-Server, Kalender-Cloud) fehlen |
| lit. f: Löschfristen | `retention`, `retention_days` | ereignisabhängige Fristen nur als Text |
| lit. g: technische und organisatorische Maßnahmen | Abschnitt der Maßnahmen des Kerns (TLS, Passkey und zweiter Faktor, Rollen und Rechte, Prüfprotokoll, verschlüsselte Backups, Container-Härtung, Löschfristen); bei Modulen mit `vos-records.v2` dazu `toms` des Moduls | Module mit v1 ohne eigene Maßnahmen; Maßnahmen außerhalb von VereinOS ergänzt der Verein selbst |

Zusätzlich nennt jede Verarbeitung die Rechtsgrundlage (`legal_basis`) und den Speicherort (`storage`), beides verlangt Art. 30 nicht, hilft aber bei Auskunft und Löschung.

Die Angaben der Module sind Selbstauskünfte für ihre Standard-Einstellungen. Das Verzeichnis zeigt sie, ohne sie zu bewerten. Weicht der Verein durch eigene Einstellungen ab, etwa mit einem anderen Kachel-Host der Imkerei, ist er für die Angaben dazu selbst verantwortlich; die Imkerei sagt das in `details` ihrer Übermittlungen.

## API

| Aufruf | Antwort |
| --- | --- |
| `GET /api/v1/privacy/records?lang=de\|en` | `200` mit dem Verzeichnis als JSON (unten); ohne `lang` Deutsch, andere Sprachen `400 invalid_lang` |
| `GET /api/v1/privacy/records/download?format=md\|json&lang=de\|en` | die Datei als Anhang: `verarbeitungsverzeichnis-JJJJ-MM-TT.md` bzw. `.json`, auf Englisch `record-of-processing-JJJJ-MM-TT.…`; anderes `format` `400 invalid_format` |

| `GET /api/v1/privacy/controller` | `200` mit `{"address", "representation", "contact", "dpo_appointed", "dpo_contact"}` |
| `PUT /api/v1/privacy/controller` | Body in derselben Form (fehlende Felder gelten als leer, unbekannte Felder `400 invalid_body`, höchstens 16 KiB, sonst `413 too_large`, nur `application/json`, sonst `415`); `200` mit dem Gespeicherten; ungültige Felder `400 {"error":"invalid","fields":{"<feld>":"too_long"\|"invalid_chars"\|"required"}}` ohne die eingegebenen Werte |

Alle verlangen `core.privacy.manage` (`403 forbidden`, beim `PUT` vor dem Lesen des Bodys), ohne Sitzung `401 unauthenticated`, und haben `Cache-Control: no-store`. Eine frische Bestätigung ist nicht nötig: Das Verzeichnis nennt außer den Angaben zum Verantwortlichen niemanden, und diese pflegt ohnehin, wer es sehen darf.

JSON (auch die heruntergeladene Datei): `{"generated_at", "lang", "controller": {"club_name", "address", "representation", "contact", "dpo_appointed", "dpo_contact", "missing"}, "core": <vos-records.v2 des Kerns>, "modules": [{"id", "name", "status", "contract", "toms": [{"de", "en"}], "records": [...]}], "toms": [{"de", "en"}]}`. `name` ist der Modulname aus dem Manifest in der gewählten Sprache, `records` ist leer, wenn `status` nicht `ok` ist. `contract` (`vos-records.v1` oder `vos-records.v2`) steht nur bei `ok`. `toms` des Moduls ist immer eine Liste, leer bei v1 und ohne `ok`; das `toms` oben sind die Maßnahmen des Kerns. Die Einträge in `records` haben die Felder ihres Vertrags: bei v2 zusätzlich `recipient_categories` und `third_country_transfers` (auch als `[]`), bei v1 fehlen beide. Der Kern selbst antwortet in v2 mit leerem `toms`. Die Texte der Verarbeitungen stehen immer in beiden Sprachen; `lang` wählt die Sprache der Namen und der Markdown-Datei.

**Seite:** Wie die Markdown-Datei, mit denselben Bezeichnungen. Jede Verarbeitung in v2 (Kern und Module) zeigt nach „Empfänger“ die Zeilen „Empfängerkategorien“ (Liste, sonst „Keine“) und „Drittlandübermittlung“ („Keine“ oder je Übermittlung Land, Empfänger, Garantie und Details). Das Land steht als Name in der Sprache der Seite (`Intl.DisplayNames`), kennt der Browser den Code nicht, als Code. Unbekannte Kategorien und Garantien eines Moduls erscheinen als Text, wie sie kamen. Ein Modul in v2 hat nach seinen Verarbeitungen „Maßnahmen des Moduls“; unter der Überschrift eines Moduls in v1 steht ein Hinweis, dass diese Angaben fehlen (eine Information, keine Warnung). Hinweis und Zeilen erscheinen auch im Ausdruck.

**Markdown:** Kopf mit Verein, Anschrift, Vertretung, Kontakt und Datenschutzbeauftragtem (mehrzeilige Angaben mit harten Zeilenumbrüchen; fehlende als leere Zeile und darunter ein Satz, dass Angaben fehlen), Stand (UTC) und einer Zeile je Modul ohne gültigen Beitrag; je Verarbeitung eine Tabelle mit Zweck, Betroffenen, Datenarten, Rechtsgrundlage, Empfängern, Frist und Speicherort. Beim Kern und bei Modulen mit `vos-records.v2` hat die Tabelle zusätzlich die Zeilen „Empfängerkategorien“ (Bezeichnungen wie „Berechtigte Personen im Verein“, „Kern von VereinOS“) und „Drittlandübermittlung“ (je Übermittlung Land, Empfänger, Garantie und Details, bei mehreren nummeriert); bei leerer Liste steht dort „Keine“ bzw. „None“. Nach den Verarbeitungen eines Moduls in v2 (nicht beim Kern) folgen „Maßnahmen des Moduls“ als Liste, ohne eigene der Satz, dass die Maßnahmen des Kerns gelten. Unter der Überschrift eines Moduls mit v1 steht: „Angaben zu Empfängerkategorien, Drittlandübermittlung und Maßnahmen fehlen (Modul nutzt vos-records.v1).“ Am Ende die Maßnahmen des Kerns und der Verweis auf die Hilfe.

## Datenschutz

**Inhalt:** außer den Angaben zum Verantwortlichen keine personenbezogenen Daten. Außer dem Vereinsnamen (Organisationsdatum, siehe [Vereinsdaten](verein.md)) und den Angaben zum Verantwortlichen (`privacy_controller`) liest das Verzeichnis nichts aus den Tabellen des Kerns, insbesondere nichts aus Mitglieder- oder Kontotabellen. Module erfahren nur, dass `/vos/records` aufgerufen wurde, und erhalten kein `subject`.

**Speicherung:** Das Verzeichnis selbst entsteht im Arbeitsspeicher und geht mit der Antwort; dafür gibt es keine Löschfrist.

**Angaben zum Verantwortlichen** nennen Personen (Vorstand, Datenschutzbeauftragter): Zweck Art. 30 Abs. 1 lit. a, Rechtsgrundlage Art. 6 Abs. 1 lit. c DSGVO, Kern-Eintrag `controller` in `records.Core`. Frist: bis zur nächsten Änderung, die die alten Werte überschreibt; sie bleiben nur in den [Backups](backup.md), bis diese wegfallen. Kein Teil von Auskunft und Löschung eines Mitglieds (`dataexport`, `erasure`), weil nicht mit einem Mitglied oder Konto verknüpft (Freitext). Lesen und Schreiben nur mit `core.privacy.manage`, nicht über die öffentliche Club-API; Module sehen die Angaben nicht. Nie in Logs.

**Antworten der Module** gelten als nicht vertrauenswürdig: Sie werden gegen den Vertrag geprüft, den sie nennen (nur v1 oder v2), und sind auf 1 MiB begrenzt. Die Oberfläche zeigt sie über React als Text (escapt, kein HTML). In Markdown werden `\`, `|`, `<`, `[` und `` ` `` in Texten maskiert, Zeilenumbrüche durch Leerzeichen ersetzt und ein führendes `#` maskiert, damit ein Modul weder Tabellen sprengen noch Überschriften, Links oder HTML einschleusen kann. Das gilt auch für Empfänger und Details der Übermittlungen und die Maßnahmen des Moduls; Kategorien und Garantien erscheinen nur als feste Bezeichnungen aus dem Kern.

**Prüfprotokoll:** Jeder Download schreibt vor der Auslieferung `privacy.records_download` (Auslöser `user/<konto-id>`, kein Ziel, Detail `format` = `md` oder `json`). Das Ansehen schreibt nichts. Eine echte Änderung der Angaben zum Verantwortlichen schreibt in derselben Transaktion `privacy.controller_update` (Ziel `privacy_controller/privacy_controller`, Detail `fields` = Namen der geänderten Felder, etwa `address,contact`, nie die Werte); unverändertes Speichern schreibt nichts. Die Einträge folgen der Frist des [Prüfprotokolls](pruefprotokoll.md).

**Logs:** Fehlt der Beitrag eines Moduls, loggt der Kern nur Modul-ID und Status, nie die Antwort.

**Technik:** Paket `core/internal/ropa` (Zusammenstellen, Maßnahmen, Markdown, API; `controller.go` und `controller_http.go` für die Angaben zum Verantwortlichen), gemeinsame Kern-Records in `core/internal/records` (auch von `dataexport` genutzt), Verdrahtung in `core/cmd/vos-core/records_wiring.go` und `main.go`, Oberfläche `web/app/src/pages/admin-records.tsx` mit `components/controller-dialog.tsx`. Migration 0030, kein neues Recht. `vos-records.v2` kam ohne Migration dazu; `vos-records.v1` blieb unverändert, `records.Core` antwortet seitdem in v2.

## Später

- Angaben zum Verantwortlichen auch in Datenschutzhinweisen, Auskunfts- und Löschbestätigungen und im Impressum; als optionaler Schritt im Einrichtungsassistenten; Vertretung aus den Rollen vorschlagen.
- Im Vertrag: Rolle (eigene Verantwortung, Auftragsverarbeitung, gemeinsame Verantwortung), Herkunft der Daten und maschinenlesbares Fristereignis.
- Drittlandangaben aus der Konfiguration ableiten: SMTP-Host des Kerns, Kachel-Host der Imkerei.
- Frist, ab der `vos-records.v1` als veraltet gilt, und eine Warnung auf der Seite, sobald sie überschritten ist.
- Verzeichnis als Auftragsverarbeiter nach Art. 30 Abs. 2 (für Dachverbände), Stände archivieren und vergleichen, PDF.
