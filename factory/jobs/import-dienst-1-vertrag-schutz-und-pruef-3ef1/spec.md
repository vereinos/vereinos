# Import-Dienst 1: Vertrag, Schutz des Anfrageinhalts und Prüfwerkzeug

Job 1 von 3 zu Issue 37. Grundlage: `dist/kurz-spec-paket-2-import-dienst.md`, die „Ergänzungen zur Freigabe“ gehen vor.

## Ziel
Ein Verein soll Hunde oder Nachweise aus einer Tabelle einlesen statt sie abzutippen, ohne dass jedes Modul einen eigenen Assistenten baut. Dieser Job legt fest, wie Kern und Modul dabei sprechen, sichert die mitgeschickten Zeilen gegen Veränderung und gibt Entwicklern ein Prüfwerkzeug. Für Vereine ist danach noch nichts sichtbar; Job 2 und 3 bauen darauf auf, ohne den Vertrag zu ändern.

## Umfang
**1. Manifest, Vertrag 3** (`core/internal/manifest/imports.go`, `sdk/module.schema.json`): `MaxContract = 3`, neues Feld `provides.imports`, nur mit `"contract": 3`. Höchstens 10 Listen, je Liste:
- `kind`, `name` (de/en, 1–60), `right` (aus `provides.rights`), optional `description` (de/en, höchstens 200), optional `after` (eigene Listen, die vorher eingelesen sein sollten; ohne Kreis).
- `fields` (1–30): `key`, `name`, `type`, optional `required`, `headers` (höchstens 10 übliche Spaltennamen je 100 Zeichen, je Liste eindeutig ohne Groß/klein), bei `text` `max_length` (1–1000, Vorgabe 200). `kind` und `key` nach `ExportKeyPattern`.
- `type`: `text`, `date`, `member`. Weitere Arten brauchen eine neue Vertragsnummer. Bei `member` gelten `headers` für den Namen, `number_headers` für die Mitgliedsnummer; nur dort erlaubt.
- `unique` (Pflicht): 1–3 Felder, alle `required`. Das ist das eindeutige Merkmal der Liste, etwa Chipnummer oder Name und Hundeführer.
- Hilfsfunktionen für Job 2: `Manifest.ImportKind(kind)`, `Manifest.HasMemberImport()`.

**2. Zwei Adressen im Modul:** `POST /vos/import/{kind}/check?subject=…` und `POST /vos/import/{kind}/save?subject=…`. `subject` ist die Kennung des importierenden Kontos für dieses Modul. Drei neue Schemas in `sdk/contracts/`, Prüffunktionen in `sdk/vosconform/import.go`:
- **Anfrage `vos-import-rows.v1`** (höchstens 4 MiB): `contract`, `kind`, `rights` (Rechte dieses Moduls, die das Konto gerade hat), `columns` (zugeordnete Feldschlüssel), `rows` (1–5000, je `row` = Zeilennummer der Datei und `cells`), `state` (nur bei `save`, dort Pflicht). Zellen sind Text oder `null`; `date` ist immer `JJJJ-MM-TT`; `member` ist das Pseudonym des Mitglieds für dieses Modul, dasselbe wie bei `subject_kind=member`. `check` darf nur die fehlerfreien Zeilen enthalten, `save` enthält immer alle.
- **Antwort `vos-import-check.v1`** (höchstens 1 MiB): `new` (Anzahl), `existing` (Zeilennummern „schon vorhanden“), `failed` (Anzahl), `errors` (höchstens 500: `row`, `column` oder `null`, `message` in de/en mit 1–200 Zeichen), `state`. Jede Zeile zählt genau einmal: `new` + `existing` + `failed` = Zeilen. `state` ist ein undurchsichtiger Fingerabdruck (`^[A-Za-z0-9_-]{16,128}$`) von Zeilen und Modulstand, `null` genau bei `failed > 0`.
- **Antwort `vos-import-save.v1`:** `status` `saved` mit `created` und `existing` (zusammen alle Zeilen) oder `changed` mit zweimal 0. `changed` heißt: Der Stand passt nicht mehr, nichts wurde gespeichert.
- **Fehler:** fehlt das Recht der Liste in `rights`, `403 forbidden` (neuer Wert in `vos-error.v1`); unbekannte Liste `404`; falscher Inhalt, unbekannte oder doppelte Spalte, doppelte Zeilennummer, fehlendes Pflichtfeld in `columns` `400 invalid`; andere Methode `405`.

**3. Pflichten des Moduls:** nur neu anlegen, nie ändern. „Schon vorhanden“ richtet sich allein nach `unique`, auch wenn andere Zellen abweichen. Dasselbe Merkmal zweimal in der Anfrage ist ein Fehler der späteren Zeile. `save` prüft Recht, Zeilen und `state` in derselben Transaktion erneut; ein eindeutiger Index sichert das Merkmal. Nach 30 Sekunden bricht das Modul ab und rollt zurück.

**4. Schutz des Inhalts:** Das Aufruf-Token bekommt bei Aufrufen mit Inhalt den Claim `vos_body_sha256` (SHA-256 der rohen Bytes, base64url ohne Auffüllung). Token ohne Inhalt bleiben unverändert.
- Kern: `oidc.CallSigner`, `modcall.Verify` und `modcall.Request` (neu `Body`, `Timeout`). Gesendet werden genau die Bytes, über die gehasht wurde, unkomprimiert als `application/json`.
- SDK: `vosauth.VerifyCall` prüft den Inhalt erst, wenn Signatur, Ziel und Zeit stimmen, liest höchstens 4 MiB und gibt dem Handler genau die geprüften Bytes. Falscher, kaputter oder zu großer Inhalt ergibt das übliche `401`. **Ohne Claim sieht der Handler keinen Inhalt** (`http.NoBody`). So bleiben die heutigen Aufrufe gleich, und ungeschützter Inhalt kommt nie an.
- Eigene Testvektoren `sdk/testdata/vos-call/body-cases.json` und `body-jwks.json`; `cases.json` bleibt unverändert. `vosauthtest` bekommt einen Helfer für Token mit Inhalt.

**5. Aufruf im Kern** (`core/internal/modcall/import.go`, noch von niemandem benutzt): `ImportCheck` und `ImportSave`, je mit eigener Grenze von 35 Sekunden, auch für die Antwort-Header (die üblichen 15 Sekunden wären zu kurz). `ImportSave` liefert genau eines: `saved`, `changed`, `not_sent` (Verbindung kam nie zustande) oder `unclear`. `unclear` gilt für alles andere nach dem Absenden: Zeitüberschreitung, Abbruch, jeder Status außer `200`, ungültige Antwort. Der Kern wiederholt nie von selbst.

**6. Löschung und Auskunft, mit Datenbankmigration:** Migration `0058` (nächste freie Nummer) erweitert die zwei Trigger auf `erasure_member_modules`: Auch ein Manifest mit einem Feld `type: member` nimmt ab dem Speichern an Löschung und Auskunft von Mitgliedern teil. Keine neue Tabelle, kein Nachtragen, weil bisher kein Kern solche Manifeste annahm.

**7. Prüfwerkzeug:** `vos module validate` kennt `provides.imports`. `conformtest.Import(t, call, conformtest.ImportOptions{…})` prüft ein Modul im Go-Test. Es bekommt Manifest, Liste, Subject, Rechte, einen Erzeuger für neue gültige Zeilen, eine ungültige Zeile, `Count()` (Einträge im Modul) und `Raw`; `call` nimmt zusätzlich Kontext und Inhalt.

**8. Doku:** `sdk/pflicht-endpunkte.md` (Token, Import, Mitglieder ohne Konto, Fehler, Prüfwerkzeug), `docs/architektur.md` 4, `docs/module-anbieten.md`, `docs/datenschutz/loeschung.md`, `auskunft.md`, `rueckweg-mitglieder.md`. Darin auch die Regel: keine Liste für Einsätze oder Daten der gesuchten Person; der Kern kann das bei fremden Modulen nicht prüfen.

**9. Modulversion:** `sdk/vosauth` ist Bau-Eingabe aller Module. Nur `chat` 2026.12.0 ist in `packaging/module-images.json` eingetragen: Version auf 2026.12.1, Changelog, Eintrag bis zur Veröffentlichung entfernen. Die übrigen vier stehen schon auf der noch nicht eingetragenen 2026.12.1.

## Nicht im Umfang
Kein Aufruf aus dem laufenden Kern, keine Oberfläche, kein Modul mit echter Liste, keine KI-Zuordnung, kein Ändern oder Löschen per Import. Kein neues SDK-Etikett, keine Veröffentlichung, kein Release.

**Job 2 übernimmt (Kern):** Datei lesen und zuordnen; Mitglied suchen (Nummer, nur ohne Nummer der Name; Ausgetretene zählen nicht; Abteilungsrechte); Recht der Liste und bei Mitgliedsfeld zusätzlich das Leserecht für Mitglieder schon vor der Vorschau; neutrale Zeilenfehler gegen Ausforschen; gleiche Merkmale in der Datei; Neubestätigung, Protokoll, „Später“-Stand (eigene Migration). `state` reicht der Kern vom Prüfen zum Speichern durch und bindet Datei, Zuordnung und gefundene Mitglieder mit einem eigenen Fingerabdruck. Nach `unclear` prüft er neu, statt blind zu senden. Wird ein Mitglied während des Speicherns gelöscht, stößt er dessen Löschung im Modul danach noch einmal an. Die Zustimmung zum Modul nennt, dass es Kennungen von Mitgliedern erhält.

**Job 3 übernimmt (Oberfläche):** Auswahl der Liste, Hinweis auf fehlende Rechte und wer hilft, Reihenfolge aus `after`, Vorlage aus `name` der Felder (Mitgliedsfeld: je eine Spalte für Nummer und Name), Text zum unklaren Ergebnis, Beispielmodul, Hilfe, Browsercheck.

## Akzeptanzkriterien
1. Tabellentest: gültige Manifeste mit `provides.imports` gehen durch; jede Regel aus Umfang 1 hat einen abgelehnten Fall, auch Vertrag 2 mit `imports`. Schema und `manifest.Parse` entscheiden gleich, bekannte Ausnahmen stehen im Test.
2. Alle Manifeste in `modules/` bleiben gültig; Vertrag 4 ergibt `ErrContractTooNew`.
3. Token ohne Inhalt haben dieselben Claims wie bisher; `cases.json` und `jwks.json` sind unverändert und bestehen in Kern und SDK.
4. `body-cases.json` besteht in Kern und SDK: richtig; ein Byte geändert, gekürzt, verlängert; Claim kein Text oder falsche Länge; leerer Inhalt; über 4 MiB; Token eines anderen Ziels.
5. Hinter `CallGuard` liest ein Handler ohne Claim null Bytes, mit Claim genau die gesendeten. Bei falscher Signatur wird der Inhalt nicht gelesen (Test mit zählendem Reader).
6. Schemas und Prüffunktionen: je ein gültiges Beispiel und je Regel ein ungültiges, darunter falsche Summe, fremde Zeilennummer, `state` trotz Fehlern. Fehlertexte enthalten nie Zellen, Subject oder Pseudonym.
7. `ImportSave`: je ein Test für `saved`, `changed`, `not_sent` und für jeden Weg zu `unclear`. Eine Antwort nach 16 Sekunden Header-Wartezeit gilt noch (mit verkürzten Zeiten getestet). Das Modul sieht je Aufruf genau eine Anfrage.
8. `conformtest.Import` prüft: `check` speichert nichts; `save` legt genau die neuen Zeilen an; eine ungültige Zeile oder ein alter `state` speichert nichts; vorhandene Einträge bleiben; ohne Recht `403`; ohne oder mit falsch gesichertem Inhalt wird abgelehnt und nichts gespeichert; kein Pseudonym in Meldungen.
9. **Unklares Ergebnis:** Das Werkzeug verwirft die Antwort eines `save`, bricht andere zu verschiedenen Zeitpunkten ab und schickt dieselbe Anfrage zweimal gleichzeitig. Danach sind jeweils alle oder keine Zeilen da; nach erneutem Prüfen und Speichern ist jede genau einmal da.
10. Selbsttest: Ein richtiges Testmodul besteht. Je ein Testmodul mit eingebautem Fehler (speichert halb, legt doppelt an, ignoriert `state`, Recht oder Claim, ändert Vorhandenes) fällt durch.
11. Migrationstest ab 0057: Mitgliedsfeld bei neuem und geändertem Manifest trägt das Modul ein; `imports` ohne Mitgliedsfeld nicht; `core.memberships.read` und `core.register.read` wirken weiter; ohne Mitgliedsfeld nach einem Update bleibt der Eintrag. Je ein Test zeigt, dass Löschung und Auskunft das Modul mit `subject_kind=member` aufrufen.
12. `./scripts/check` ist grün; `sdk/` nutzt weiter nur die Standardbibliothek.

## Sicherheit & Datenschutz
- Das Pseudonym kommt nur in Zellen vor. Das Modul erfährt nicht, welche Zeilen kein Mitglied trafen, und braucht kein Recht aufs Register. Namen anzeigen braucht wie bisher ein eigenes Recht.
- `rights` schickt der Kern mit, weil ein Modul die Rechte sonst nur aus einer Anmeldung kennt und die importierende Person es vielleicht nie geöffnet hat. Es sind dieselben Angaben wie bei der Anmeldung, durch das Token gesichert.
- Weder Kern noch SDK loggen Inhalt, Subject, Token, `state` oder Meldungen. Der Kern speichert davon nichts; Fristen der importierten Daten nennt das Modul unter `/vos/records`.
- Grenze: Ob ein Modul wirklich alles oder nichts speichert, kann das Werkzeug testen, der Kern aber nicht erzwingen.

## Was sich ändert: Rechte, Daten, Vertrag, Abhängigkeiten
- **Rechte:** Niemand bekommt ein neues Recht. Neu ist nur die Regel, dass ein Modul je Liste eines seiner Rechte nennt.
- **Daten:** Noch fließen keine. Festgelegt wird, was später ans Modul geht: die zugeordneten Spalten, die Kennung und die Modulrechte der importierenden Person und statt Mitgliedsnamen eine Kennung nur für dieses Modul.
- **Datenbank:** Ja, eine kleine Migration. Module mit Mitgliedsfeld werden bei Löschung und Auskunft mit gefragt. Bestehende Daten ändern sich nicht. Wie nach jeder Migration startet ein älterer Kern nicht mit dieser Datenbank.
- **Vertrag:** Die Nummer steigt auf 3. Module mit Vertrag 1 und 2 laufen unverändert. Ältere Kerne zeigen bei Vertrag 3 „Braucht eine neuere Version“. Das Token bekommt eine Angabe dazu, nur bei Aufrufen mit Inhalt.
- **Module:** `chat` bekommt eine neue Versionsnummer, weil sich ein gemeinsamer Baustein ändert. Sein Verhalten bleibt gleich.
- **Abhängigkeiten:** keine neuen. Kein SDK-Etikett, keine Veröffentlichung.

## Vorbild
YunoHost: ein gemeinsamer Prüflauf für alle Pakete. Im eigenen Code: `provides.exports` und `conformtest.ClubExport`. Der Aufbau des Hash-Claims folgt `htm` und `vos_path` im heutigen Token.

## Später
Weitere Feldarten (Auswahl, Zahl), Prüfwerkzeug für Module in anderen Sprachen, KI-Zuordnung.
