# Import-Dienst 3: Tabellen im Browser in ein Modul einlesen und zustimmen

Job 3 zu Issue 37. Grundlage: `dist/kurz-spec-paket-2-import-dienst.md` (Ergänzungen, „Für Job 3“, Nachträge) und die API aus Job 2.
**Schnitt:** Das Beispielmodul zum Abschauen wird ein eigener Job 3b. Es ändert weder Kern noch Oberfläche und macht diesen Job sonst zu groß.

## Ziel
Ein Verein liest seine Hunde- oder Nachweisliste unter **Verwaltung → Import** in ein Modul ein, statt sie abzutippen. Er sieht vorher, was an das Modul geht, und erlaubt es selbst, wenn Mitglieder darin vorkommen. Der Kern kann das seit Job 2, es fehlt die Oberfläche.

## Horst-Probe
- **Was will Horst tun?** „Ich habe eine Excel-Liste mit unseren Hunden und wem sie gehören. Die soll ins Programm, ohne dass ich alles abtippe.“
- **Schafft er es ohne Hilfe?** „Ja, wenn oben Überschriften stehen und jede Zeile ein Hund ist. Vorname und Nachname dürfen in zwei Spalten bleiben.“ Verbundene Zellen löst er vorher selbst auf. Fehlen führende Nullen bei der Mitgliedsnummer, sagt ihm der Fehler, was er tun kann. Hat jemand nur das Recht für die Liste, braucht diese Person für Leserecht und Erlaubnis jemanden aus der Verwaltung; das steht da, bevor sie eine Datei wählt.
- **Was nehmen wir ihm ab?** Abtippen, Spalten suchen, Mitglieder zuordnen, Doppelte finden und nach einem Abbruch klären, was gespeichert ist.

## Umfang
**1. Einstieg**
- `/verwaltung/import` fragt „Was willst du einlesen?“: Mitglieder (nur mit `core.members.write`) oder eine Liste eines Moduls. Gibt es nur eine Möglichkeit, entfällt die Frage. `?modul=…&liste=…` öffnet eine Liste direkt. Der Mitgliederimport bleibt unverändert.
- Seite, Kachel und Übersicht öffnen sich auch mit dem Recht einer Liste. Dafür neu `GET /api/v1/club-import/access` → `{"lists": true|false}`, ohne Supervisor und damit schnell (Muster: `ExportAccessProvider`). `GET /lists` darf 15 Sekunden dauern; die Seite sagt, dass sie wartet.
- Vor der Dateiauswahl steht, was fehlt und welches Recht hilft: Leserecht für Mitglieder, Erlaubnis, noch keine Mitglieder sichtbar („Lies zuerst die Mitglieder ein“). `after` ist nur ein Hinweis: „Lies am besten zuerst ‚Hunde‘ ein.“

**2. Vier Schritte je Liste:** Datei, Spalten, „Das geht hinaus“, Vorschau. `ListWizardSteps` wird 4 (`step` 0–3).
- **Datei:** wie bei Mitgliedern, dazu „Vorlage herunterladen“. Die erste Anfrage geht **immer ohne `mapping`**, auch nach „Später“. Die gemerkte Zuordnung setzt der Browser ein, soweit die Überschriften passen. (Der Mitgliederimport schickt sie gleich mit; hier gingen dadurch ungesehen Daten hinaus.)
- **Spalten:** Felder mit Hilfetext des Moduls und Muster aus der Datei, Blattauswahl, keine KI.
- **Das geht hinaus (Vorgabe 2):** jede zugeordnete Spalte mit ihrem Feld, darunter „Bleibt hier“ mit den übrigen.
  - Mitgliedsfeld: „Nur eine Kennung, weder Name noch Mitgliedsnummer.“
  - Jede Textspalte trägt eine Markierung, darüber einmal: „Diese Spalten gehen so hinaus, wie sie in der Tabelle stehen. Darin dürfen keine Angaben zu Einsätzen oder gesuchten Personen stehen.“
  - Dazu: Zeilennummern, die eigene Kennung und die eigenen Rechte in diesem Modul gehen mit.
  - Knopf: „An ‚{Modul}‘ schicken und prüfen“. Erst er löst die erste Anfrage mit `mapping` aus. Andere Datei, anderes Blatt oder andere Zuordnung führen wieder hierher.
- **Vorschau:** Anzahl neu, schon vorhanden, fehlerhaft; Fehler als „Zeile 7, Hundeführer: …“; Hinweise; 5 Musterzeilen mit gefundenem Mitglied. „Einlesen“ nur ohne Fehler und wenn etwas neu ist, nach frischer Bestätigung.

**3. Vorname und Nachname in zwei Spalten (Vorgabe 1), Vertrag unverändert** (`clubimport/lists.go`)
- Ein Mitgliedsfeld bekommt zusätzlich die Ziele `<feld>.given_name` und `<feld>.family_name`. An das Modul geht weiter nur die Kennung unter `<feld>`.
- Pflicht erfüllt: Nummer, ganzer Name oder **beide** Namensspalten. Ist nur eine der beiden zugeordnet, nennt `missing` die andere, auch bei freiwilligen Feldern. Ganzer Name und Namensspalten zugleich: `400 invalid`; die Oberfläche verhindert es vorher.
- Suche: beide Teile müssen genau passen (`FoldName`), nichts wird zusammengeklebt und neu geteilt. Die Nummer geht vor. Ist in einer Zeile ohne Nummer nur ein Teil gefüllt: `required` am leeren Teil. `name_differs` nur, wenn beide gefüllt sind.
- Vorschläge: Namen aus dem Manifest gehen vor. Danach gelten „{Feldname} Vorname“, „{Feldname} Nachname“, „{Feldname} Mitgliedsnummer“ (de und en). Hat die Liste genau ein Mitgliedsfeld, gelten auch „Vorname“, „Nachname“, „Mitgliedsnummer“, und „Name“ neben „Vorname“ gilt als Nachname, wenn kein anderes Feld „Name“ beansprucht. Werden beide Namensspalten vorgeschlagen, entfällt der Vorschlag für den ganzen Namen.

**4. Vorlage:** `GET /lists/{module}/{kind}/template?lang=de|en`, XLSX nur mit Überschriften; es genügt das Recht der Liste.
- Ein Mitgliedsfeld wird zu „{Feldname} Mitgliedsnummer“ (nur wenn eingeschaltet), „… Vorname“, „… Nachname“. Fällt ein Name mit einem anderen Feld oder dessen Spaltennamen zusammen, bekommt er einen Zusatz.
- Alle Spalten sind als Text formatiert, damit Excel führende Nullen behält. Der XLSX-Schreiber aus `clubexport` wird gemeinsam nutzbar; Export-Dateien bleiben gleich.

**5. Zustimmen und Zurücknehmen (Vorgabe 3)**
- Ein Dialog, an zwei Stellen: im Assistenten, wenn die Person selbst zustimmen darf, und auf der Seite des Moduls im neuen Abschnitt „Mitglieder beim Einlesen“ mit Stand je Liste. Daten aus `GET /api/v1/modules`; `PUT` schickt `publisher`, `origin`, `shown_sha256`.
- Text aus `docs/import.md`, mit Häkchen „Ich erlaube das für diese Liste“, ohne Vorauswahl. Nur der Anfang hängt von der Herkunft ab:
  - `project`, `publisher`: „‚{Modul}‘ von {Anbieter} bekommt …“
  - `manual`: „‚{Modul}‘ wurde von Hand am Server installiert. VereinOS kann nicht prüfen, woher es kommt. Es bekommt …“
  - `unknown`: „VereinOS kann nicht prüfen, woher ‚{Modul}‘ stammt. Es bekommt …“
  - Bei `manual` und `unknown` steht kein Anbietername, dazu: „Erlaube das nur, wenn du weißt, woher das Modul kommt.“
- `changed`: „Die Liste hat sich geändert, bitte lies den Text noch einmal.“ `409` beim Zustimmen: neu laden und neu zeigen, nie still wiederholen.
- `503`: „VereinOS kann gerade nicht prüfen, woher das Modul kommt. Versuch es in ein paar Minuten noch einmal.“ Bei `missing` steht dabei, dass das auch trotz früherer Erlaubnis vorkommt.
- „Erlaubnis zurücknehmen“ gibt es bei jedem Stand, auch `missing`, mit dem Satz, dass Eingelesenes im Modul bleibt.

**6. Schreibtisch**
- **Eigene Karte** je mit „Später“ verlassener Liste, mit „Weiter“ und „Jetzt nicht“ (löscht den Stand). Karten-ID als kurzer Hash, weil Modul und Liste zusammen nicht ins Muster der ID passen.
- Eine Karte für die Verwaltung gibt es nicht (siehe „Später“). Stände anderer Konten werden nicht verwendet. Die Quelle fragt den Supervisor nicht (Zeitlimit 500 ms).

**7. Verständliche Fehler:** jeder Zeilencode und jede Antwort aus Job 2 bekommt einen Satz in de und en, der sagt, was zu tun ist.
- Unbekannte Nummer nur aus Ziffern: „Mitgliedsnummer 12 nicht gefunden. Steht sie in eurer Mitgliederliste mit Nullen davor, etwa 0012? Excel lässt sie weg. Trage sie als Text ein oder ordne statt der Nummer den Namen zu.“
- `unclear`, auch wenn die Verbindung des Browsers beim Speichern abreißt: „Wir wissen nicht, ob alles gespeichert ist. Warte eine Minute und prüfe neu. Doppelt angelegt wird nichts.“ Knopf „Neu prüfen“. Danach: „Alles ist schon da“ oder „Es wurde nichts gespeichert, du kannst noch einmal einlesen“. Nie automatisch wiederholen.
- `changed`, `busy`, `module_unavailable`, `too_large_for_module`: je ein Satz und der nächste Schritt.

**8. Doku:** Hilfe `import` de/en (Listen, Vorlage, Erlaubnis, Nullen, unklares Ergebnis) und `module` (Zurücknehmen), `docs/import.md`, `docs/schreibtisch.md`, `docs/module-anbieten.md`, `docs/browserpruefung.md`, `docs/datenschutz/import.md`, `CHANGELOG.md`.

## Nicht im Umfang
Änderung am Vertrag oder an `sdk/`, Beispielmodul (Job 3b), KI-Zuordnung, Kommandozeile, automatisches Ergänzen von Nullen, Umzug der Bausteine nach `web/ui`, Listen für `rettungshunde`, SDK-Etikett, Veröffentlichung, Release.

## Akzeptanzkriterien
1. Vitest: Vor dem Klick auf „schicken und prüfen“ enthält keine Anfrage `mapping`, auch nicht nach „Später“, Blattwechsel oder neuer Datei. Die Anzeige nennt genau die zugeordneten Spalten; der Hinweis steht bei Textspalten und fehlt ohne sie.
2. Go: Beide Namensspalten finden das Mitglied; die Anfrage ans Modul ist bytegleich mit der bei ganzem Namen, bis auf zufällige Werte. Fälle: nur eine Spalte, ganzer Name zugleich, halb gefüllte Zeile, Nummer geht vor, zwei Treffer, Abteilungsrecht, „Anna Maria | Schmidt“ gegen „Anna | Maria Schmidt“.
3. Go: Vorschlagstabelle mit „Vorname, Nachname“, „Vorname, Name“, „Name“ als Hundename, zwei Mitgliedsfeldern. Manifeste ohne Namensspalten in der Datei bekommen dieselben Vorschläge wie bisher.
4. Go: Jede Vorlage (de, en, mit Namenskollision) wird wieder eingelesen und vollständig richtig vorgeschlagen; „0012“ bleibt „0012“. Ohne Recht der Liste `403`.
5. Zustimmungstext je Herkunft getestet: Bei `manual` und `unknown` kommt kein Anbietername vor. Ohne Häkchen keine Anfrage. `PUT` enthält die drei gezeigten Werte. `409` und `503` wie beschrieben. Zurücknehmen geht bei `missing`, `given`, `changed`.
6. Die Tests aus Job 2 zur Zustimmung, darunter `TestOneWayToModule`, bestehen unverändert.
7. Zugang: nur Listenrecht öffnet Seite und Kachel, sieht aber den Mitgliederimport nicht; ohne beides „kein Zugriff“; Gäste nicht. `GET /access` fragt den Supervisor nie.
8. Karten: eigene je Liste, nur aus dem Stand des eigenen Kontos.
9. Je Ergebnis aus Job 2 ein Test für Text und nächsten Schritt; nach `unclear` und nach Verbindungsabbruch genau eine Speicheranfrage.
10. Browsercheck `core/import-liste`: Auswahl, Erlaubnis, zwei Namensspalten, „Das geht hinaus“, Zeilenfehler, Einlesen, unklares Ergebnis, „Später“, bei 360 px und Desktop, hell und dunkel, ohne axe-Befund. Antworten per `page.route`, weil der Prüfkern keinen Supervisor hat.
11. `./scripts/check` und `./scripts/browsercheck --core` sind grün.

## Sicherheit & Datenschutz
- Die Oberfläche spart nur Umwege; jede Regel prüft weiter der Kern. Ohne Zustimmung bekommt kein Modul ein Pseudonym, `callModule` und `importgate` bleiben unverändert.
- Texte des Moduls erscheinen nur als Text, nie als HTML. Datei, Zellen und Fehler stehen nur im Speicher der Seite, nicht in `localStorage`, URL oder Logs.
- Grenze: VereinOS kann nicht prüfen, was in einer Textspalte steht. Der Hinweis erinnert, sperrt aber nicht.

## Bedienung
Jeder Schritt hat „Zurück“, „Weiter“, „Später“ und „Jetzt nicht“, auch wenn die Erlaubnis noch fehlt. „Später“ merkt keine Datei; der Assistent sagt das. Alle Texte über i18n (de, en), Farben nur aus `web/ui`, Fehler und Ergebnis mit Fokus und Live-Region.

## Vorbild
Home Assistant und YunoHost: Rechte einer Erweiterung sichtbar bestätigen. Im eigenen Code: `CapabilityConsentDialog` (Texte je Herkunft), `ExportAccessProvider`, der Mitgliederimport.

## Später
- **Job 3b, noch in Paket 2:** Beispielmodul in `templates/module` mit einer Liste samt Mitgliedsfeld, `conformtest.Import`, Auskunft und Löschung mit `subject_kind=member`. Bis dahin hilft Entwicklern nur `sdk/pflicht-endpunkte.md`.
- **Schreibtisch-Karte für die Verwaltung** („Die Liste ‚Hunde‘ wartet auf deine Erlaubnis“), die aus dem „Später“-Stand eines anderen Kontos entstünde: auf Weisung nicht gebaut, weil sie Daten eines anderen Kontos verwenden würde. Bis dahin spricht die wartende Person jemanden mit dem Recht, Module zu verwalten, selbst an; der Assistent sagt ihr, wen.
- Führende Nullen automatisch ergänzen, KI-Zuordnung, Kommandozeile.

## Was sich ändert (für die Frage vor dem Merge)
- **Rechte:** kein neues. Die Importseite öffnet sich auch für Personen, die nur das Recht einer Liste haben; einlesen durften sie laut Kern schon.
- **Gespeicherte Daten:** keine neuen, keine Migration. Auch keine neue Verwendung vorhandener Daten.
- **Ausgehende Daten:** dieselben Arten wie in Job 2 genehmigt. Mit diesem Job können sie erstmals aus dem Browser und mit Zustimmung wirklich hinausgehen.
- **Abhängigkeiten, Vertrag, `.claude/`:** unverändert.
