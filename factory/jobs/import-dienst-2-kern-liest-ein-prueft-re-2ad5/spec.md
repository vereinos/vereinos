# Import-Dienst 2: Der Kern liest ein, prüft Rechte, ruft das Modul und protokolliert

Job 2 von 3 zu Issue 37. Grundlage: `dist/kurz-spec-paket-2-import-dienst.md` (die „Ergänzungen zur Freigabe“ gehen vor) und der Vertrag aus Job 1.

## Ziel
Ein Verein soll Hunde oder Nachweise aus seiner Tabelle in ein Modul einlesen. Dieser Job baut dafür den ganzen Weg im Kern: Datei lesen, Mitglieder finden, prüfen, speichern, protokollieren. Kein Modul bekommt dabei die Kennung eines Mitglieds, bevor eine berechtigte Person zugestimmt hat. Bedienbar wird es mit Job 3.

## Umfang
**1. API** (`core/internal/clubimport`, neue Dateien nach dem Muster `clubexport/modules.go`; Verdrahtung in `clubimport_wiring.go`). Alles unter `/api/v1/club-import`, `no-store`:
- `GET /lists`: die Listen aktiver Module, deren Recht die Person hat, mit Namen, Hilfetexten, Feldern, `after`. Dazu, was **vor dem Hochladen** im Weg steht (`blocked`): `members_read_missing` (es hilft, wer `core.roles.write` hat) oder `consent_missing` (es hilft, wer `core.modules.manage` hat; `can_consent` sagt, ob das die Person selbst ist). Genannt wird das helfende Recht, keine Personen. Bei Mitgliedsfeld auch: Mitgliedsnummern ausgeschaltet, noch keine Mitglieder sichtbar.
- `POST /lists/{module}/{kind}/preview` und `POST /lists/{module}/{kind}` (Speichern): Upload wie heute (`file`, `sep`, `sheet`, `mapping`; beim Speichern zusätzlich `digest`, `state`).
- `GET`, `PUT`, `DELETE /lists/{module}/{kind}/wizard`: „Später“-Stand je Konto und Liste.

**2. Rechte, bei jedem Aufruf neu:** das Recht der Liste; bei Mitgliedsfeld zusätzlich `core.members.read` und die Zustimmung (Punkt 4), alles geprüft, bevor die Datei gelesen wird. Speichern verlangt eine frisch bestätigte Sitzung. Gäste kommen nicht hinein. `rights` für das Modul enthält nur dessen eigene Rechte, die das Konto gerade hat.

**3. Lesen, Zuordnen, Mitglieder finden:**
- Spalten vorschlagen nach der Regel des Vertrags (Groß/klein und Rand egal), nicht mit `clubimport.normalize`. Ein Mitgliedsfeld hat zwei Ziele: `<key>.number` und `<key>.name`; ist es Pflicht, genügt eines.
- **Ohne `mapping` in der Anfrage wird das Modul nie gerufen.** Erst wenn die Person die Zuordnung bestätigt hat, gehen Daten hinaus, und nur die zugeordneten Spalten.
- Mitglied: Steht eine Nummer da, zählt nur sie (`members.NumberKey`). Sonst der Name als „Vorname Nachname“ oder „Nachname, Vorname“, ohne Rücksicht auf Groß/klein und doppelte Leerzeichen, nie ähnlich klingend. Ausgetretene zählen nicht. Gilt das Leserecht nur für Abteilungen, wird nur dort gesucht.
- Zeilenfehler des Kerns: `required`, `invalid_date`, `too_long` (Grenze des Felds, höchstens 1000 Zeichen), `member_not_found`, `member_ambiguous`, `duplicate_row` (gleiches `unique`-Merkmal weiter oben). Außerhalb der eigenen Abteilungen heißt es immer `member_not_found`, auch bei Namensgleichheit.
- Passt der Name in der Zeile nicht zur Nummer, gibt es den Hinweis `name_differs`; er sperrt nicht.
- Wird die Anfrage größer als 4 MiB, kommt `too_large_for_module`, bevor etwas gesendet wird.
- Die Vorschau prüft fehlerfreie Zeilen auch im Modul und zeigt alle Fehler zusammen: Anzahl neu, vorhanden, fehlerhaft, höchstens 500 Fehler, 5 Musterzeilen mit dem Namen des gefundenen Mitglieds. Ohne Fehler liefert sie `state` und `digest` (Datei, Zuordnung, Liste, gefundene Mitglieder, `state`).

**4. Zustimmung vor dem ersten Mitglieds-Pseudonym:**
- **Wer:** eine Person mit `core.modules.manage` und frischer Bestätigung, wie bei Anschriften und Fähigkeiten. Kein neues Recht.
- **Wie:** `PUT` und `DELETE /api/v1/modules/{id}/import-consents/{kind}` mit `publisher` und `shown_sha256`. `GET /api/v1/modules` zeigt je Liste mit Mitgliedsfeld `missing`, `given` oder `changed` samt Angaben für den Text. Weicht ab, was die Person gesehen hat: `409`. Nicht über CLI, Umzug oder Transport.
- **Gilt für:** genau eine Liste eines Moduls eines Anbieters. `shown_sha256` umfasst, was der Text nennt: Name und Recht der Liste, dazu Schlüssel, Name und Art aller Felder.
- **Bestehende Module:** Die Migration trägt nichts ein. Jede Liste beginnt mit `missing`, auch wenn das Modul schon installiert ist oder über ein anderes Recht Mitglieder kennt.
- **Updates:** Ändert sich, was der Text nennt, gilt die Zustimmung nicht mehr (`changed`), und der nächste Import wartet. Andere Updates lassen sie bestehen. Ein anderer Anbieter oder das Entfernen des Moduls löscht sie. Das Ja zum Update selbst ersetzt sie nicht.
- **Zurücknehmen** wirkt ab dem nächsten Aufruf. Was schon im Modul ist, bleibt dort.
- **Text** (de; en sinngleich; hier in die Doku, sichtbar in Job 3): „‚{Modul}‘ von {Anbieter} bekommt beim Einlesen der Liste ‚{Liste}‘ für jedes Mitglied in deiner Tabelle eine Kennung, dazu diese Angaben: {Felder}. Aus dem Feld {Mitgliedsfeld} gehen weder Name noch Mitgliedsnummer an das Modul. An der Kennung erkennt es das Mitglied wieder; andere Module bekommen eine andere. Löschst du ein Mitglied, meldet VereinOS das auch diesem Modul. Du kannst die Erlaubnis zurücknehmen; schon Eingelesenes bleibt im Modul.“ Häkchen: „Ich erlaube das für diese Liste.“
- **Kein Weg vorbei:** Nur eine Funktion bildet Pseudonyme für den Import und ruft `ImportCheck`/`ImportSave`. Sie liest die Zustimmung unmittelbar davor aus der Datenbank; ein Lesefehler heißt nein.

**5. Speichern:** Der Kern liest und prüft die Datei neu und vergleicht `digest`. Dann prüft **eine Transaktion** noch einmal Recht, Zustimmung, Manifest und ob alle gefundenen Mitglieder noch da sind, schreibt den Protokolleintrag und die Sperre (Punkt 6). Scheitert etwas davon, wird nichts gesendet. Der Aufruf läuft weiter, auch wenn der Browser abbricht; die Schreibfrist der Antwort wird verlängert, weil der Server sonst nach 30 Sekunden abbricht.

| Ergebnis | Antwort | Bedeutung |
|---|---|---|
| gespeichert | `200` mit `created`, `existing` | „Später“-Stand wird gelöscht |
| Datei, Mitglieder oder Modulstand geändert | `409 changed` | nichts gespeichert, neue Vorschau |
| Modul nicht erreicht | `502 module_unavailable` | nichts gespeichert |
| unklar | `504 unclear` | neue Vorschau zeigt, was da ist; der Kern sendet nie von selbst noch einmal |
| es speichert schon jemand in dieses Modul | `409 busy` | kurz warten |

**6. Löschung während des Speicherns:** Solange ein Speichern läuft, ruft der Kern `/vos/erase` dieses Moduls nicht auf; die Löschung wartet in der Warteschlange. Nach einem klaren Ergebnis endet die Sperre sofort, sonst 40 Sekunden nach dem Beginn. Weil sie in der Datenbank steht, hält sie auch nach einem Neustart. Das ersetzt das in Job 1 vorgesehene zweite Anstoßen, das bei einem Absturz verloren ginge.

**7. Protokoll:** `import.module_started` vor dem Senden, `import.module` danach (`outcome`, `count_created`, `count_existing`), beide mit Modul, Liste, Zeilenzahl. Ein Start ohne Ende heißt „unklar“. Dazu `module.import_members_allowed` und `module.import_members_revoked` (Modul, Liste, Anbieter, Grund), in derselben Transaktion wie die Änderung. Die Vorschau schreibt nichts.

**8. Migration `0059`:** `module_import_consents` (Modul, Liste, Anbieter, `shown_sha256`, wann, wer), `import_list_wizard` (Konto, Modul, Liste, Schritt, Trennzeichen, Blatt, Zuordnung; höchstens 8 KB), `module_import_saves` (Modul, Sperre bis). Alle drei gehen mit dem Modul, der Assistenten-Stand auch mit dem Konto.

**9. Doku:** `docs/import.md`, `docs/architektur.md` 4, `sdk/pflicht-endpunkte.md` („ruft noch niemand auf“ entfällt), `docs/supervisor-schnittstelle.md`, unter `docs/datenschutz/` `import.md`, `loeschung.md`, `auskunft.md`, `pruefprotokoll.md`; `records.Core`, Auskunft (`core/desk.json`), `CHANGELOG.md`.

## Nicht im Umfang
Änderungen am Vertrag, KI-Zuordnung, Kommandozeile, Ändern oder Löschen per Import, SDK-Etikett, Veröffentlichung, Release. **Job 3:** alle Oberflächen (auch Zustimmung und Zurücknehmen), Karte auf dem Schreibtisch, Vorlage, Beispielmodul, Hilfe. Bis dahin sind Importe mit Mitgliedsfeld gesperrt, weil noch niemand im Browser zustimmen kann.

## Akzeptanzkriterien
1. **Zustimmung:** Ohne sie, nach Zurücknehmen, nach geänderter Liste und bei Lesefehler sieht ein Testmodul weder bei Vorschau noch beim Speichern eine Anfrage. Dasselbe gilt für ein Modul, das vor Migration 0059 installiert war.
2. Ein Test stellt sicher, dass `ImportCheck`, `ImportSave` und die Pseudonyme des Imports nur an der einen Stelle benutzt werden.
3. Zustimmen: ohne Recht `403`, ohne frische Bestätigung `403`, falscher Anbieter oder alter `shown_sha256` `409`. Scheitert das Protokoll, gibt es keine Zustimmung. Ein Update ohne sichtbare Änderung behält sie; geänderter Feldname, neues Feld oder anderer Anbieter nicht.
4. Rechte-Tabelle: ohne Listenrecht, ohne `core.members.read`, Gast, gesperrtes Konto, nicht frisch. Zwischen Vorschau und Speichern entzogenes Recht: nichts gesendet.
5. Mitgliedersuche: Nummer, unbekannte Nummer trotz passendem Namen, beide Namensformen, zwei Treffer, Ausgetretene. Mit Abteilungsrecht sind die Antworten für „gibt es nicht“ und „andere Abteilung“ gleich.
6. Ohne `mapping` keine Anfrage ans Modul. Mit `mapping` enthält sie keine andere Spalte und weder Name noch Nummer aus dem Mitgliedsfeld.
7. Je ein Test für jede Zeile der Ergebnistabelle, dazu Browserabbruch und eine Modulantwort nach mehr als 30 Sekunden (verkürzte Zeiten). Nach `unclear` und neuer Vorschau ist jeder Eintrag genau einmal da.
8. Wird ein Mitglied vor dem Senden gelöscht, wird nichts gesendet. Während des Speicherns gelöscht, kommt `/vos/erase` erst danach, auch nach einem Neustart des Kerns.
9. „Später“: je Liste getrennt, nach 90 Tagen, nach Erfolg und mit Konto oder Modul gelöscht, in der Auskunft enthalten. Der Mitgliederimport verhält sich unverändert.
10. Log und Protokoll enthalten bei allen Fehlerwegen keine Zelle, keinen Namen, kein Pseudonym, kein Subject, keine Modulmeldung.
11. Migrationstest ab 0058; `./scripts/check` und `./scripts/browsercheck --core` sind grün.

## Sicherheit & Datenschutz
- Der Kern speichert weder Datei noch Zeilen; sie liegen nur im Speicher der Anfrage.
- Ausforschen: Wer das Register nicht lesen darf, kommt nicht bis zur Suche. Meldungen des Moduls gehen nur als Text an die importierende Person.
- Grenzen: Der Kern kann nicht prüfen, was in einem Feld steht (Einsätze und gesuchte Personen bleiben eine Regel der Doku) und ob ein Modul wirklich alles oder nichts speichert. Freitextspalten können Namen enthalten; sie gehen mit, wenn die Person sie zuordnet.

## Horst-Probe
Horst: erfundener Lehrer, ehrenamtlich Vorsitzender, ohne IT-Kenntnisse.

| Frage | Antwort |
|---|---|
| Was will er tun? | Die Hundeliste des Vereins einlesen, statt sie abzutippen. |
| Schafft er es ohne Hilfe? | Nach diesem Job noch nicht, es fehlt die Oberfläche. Danach ja, wenn er die Verwaltung hat: Er stimmt einmal je Liste selbst zu. Seine Ausbilderin mit nur dem Modulrecht braucht ihn für Leserecht und Zustimmung und erfährt das vor dem Hochladen. |
| Was nehmen wir ihm ab? | Mitglieder zuordnen, Doppelte erkennen, alle Fehler auf einmal zeigen, nach einem Abbruch klären, was gespeichert ist. |
| Wo bleibt er hängen? | Vor- und Nachname in zwei Spalten muss er zusammenführen. Aus „0012“ macht Excel „12“, dann wird die Nummer nicht gefunden; Job 3 erklärt das am Fehler. |

## Was sich ändert
- **Rechte:** kein neues. `core.modules.manage` darf zusätzlich diese Zustimmung geben und zurücknehmen. Wer das Recht einer Liste hat, darf sie einlesen; mit Mitgliedsfeld nur zusammen mit `core.members.read`.
- **Gespeichert:** Zustimmung je Liste (wer, wann), „Später“-Stand je Liste (90 Tage), kurze Sperre je Modul, vier neue Protokolleinträge mit Anzahlen.
- **Geht an Module:** erstmals zugeordnete Spalten, Zeilennummern, Kennung und Modulrechte der importierenden Person; mit Zustimmung die Kennung der Mitglieder.
- **Vertrag:** unverändert, Nummer bleibt 3. Keine neue Abhängigkeit. Ein älterer Kern startet nach der Migration nicht mehr mit dieser Datenbank.

## Vorbild
Home Assistant und YunoHost: Rechte einer Erweiterung werden sichtbar bestätigt. Im eigenen Code: `module_capability_grants` (Anbieter, Zurücknehmen) und `clubexport` (Listen der Module).

## Später
Vor- und Nachname aus zwei Spalten, führende Nullen bei Mitgliedsnummern, KI-Zuordnung, Kommandozeile.
