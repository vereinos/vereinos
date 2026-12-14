# Review 1: Konzept Paket Finanzen (`finanzen`, K-F1…K-F3)

Geprüft am 2026-11-24 gegen: `CLAUDE.md`, `docs/architektur.md`, `docs/konzept-beitraege.md`, `docs/konzept-spenden.md`, `modules/beitraege` und `modules/spenden` (README, `module.json`, `internal/sepa/ids.go`), `sdk/module.schema.json`, `sdk/nav.md`, `sdk/topbar.md`, `sdk/kern-erreichen.md`, `sdk/pflicht-endpunkte.md`, `docs/supervisor-schnittstelle.md` (Katalog, signierter Katalog), `core/internal/topbar`, `core/internal/modcall`, `core/internal/manifest`, `core/internal/access`, `core/internal/ingress/breaker.go`, `factory/backlog.md`. Rechtliche Eckwerte per Websuche geprüft (Quellen am Ende). **Keine Steuerberatung**: Die Punkte unten betreffen nur die Frage, ob das Konzept die richtigen Annahmen und Prüfpunkte enthält.

Gesamtbild: Das Konzept ist gründlich, hält die Leitplanken (Kern ohne neue Datenhaltung, Module isoliert, Mensch bestätigt jede Buchung) und übernimmt die bewährten Muster aus `beitraege`/`spenden` (Restore-Sperre, Datenschlüssel, Trigger, Fristlauf). Die Pull-Empfehlung E1 trägt. Die zentralen Zahlen für 2026 stimmen. Änderungsbedarf gibt es vor allem in fünf Punkten: (1) die Additivitätsannahme für Manifest und signierten Katalog ist im Code falsch, (2) Doppelzählung zwischen Altbestand/Handbuchungen und dem Feed, (3) „kein Personenbezug“ ist für Einzelposten nicht haltbar, (4) Theke/offene Ladenkasse ist fachlich falsch modelliert, (5) der Zeitplan bis Januar passt nicht zur Regel „Release erst nach F4c“, und mehrere Jobs sind zu groß.

---

## 1. Architektur

### A1 (hoch) – Neue Felder im Manifest und im signierten Katalog sind **nicht** additiv
Abschnitt 3.2 sagt: „Manifest-Felder optional, ältere Module und Leisten ignorieren sie.“ Im Code stimmt das nicht:
- `core/internal/manifest/manifest.go:427` liest mit `DisallowUnknownFields()`, `sdk/module.schema.json` hat `provides.additionalProperties: false`. Ein Manifest mit `provides.group` oder `provides.ledger` ist für einen älteren Kern/Supervisor **ungültig** (Katalogeintrag fällt weg).
- Der signierte Katalog wird strikt gelesen: „Unbekannte Felder … Dann ist der **ganze** Katalog ungültig“ (`docs/supervisor-schnittstelle.md`, Abschnitt Signierter Katalog). Ein zusätzliches Feld `packages` auf oberster Ebene macht den Katalog für jeden älteren Supervisor komplett unbrauchbar – auch für alle anderen Module. Gleiches gilt, wenn der signierte Katalog ein `finanzen`-Manifest mit `provides.group` an einen älteren Supervisor liefert.

**Vorschlag:** „Additiv“ präzisieren: additiv für *Antworten* (`/api/v1/topbar`, `GET /v1/catalog`), nicht für Manifest und signierten Katalog. Pakete in eine **eigene Datei** legen (`/usr/share/vereinos/packages.json` aus dem `.deb`, im signierten Weg eine eigene signierte Datei `vereinos-packages.json` mit eigenem Namensraum oder `format: 2` des Katalogs mit dokumentierter Mindestversion). Nicht unter `/usr/share/vereinos/catalog/` ablegen: Dort erwartet der Supervisor nur Unterordner je Modul-ID. Im Konzept festhalten, dass `finanzen` mit `provides.group`/`provides.ledger` eine Mindest-Kernversion braucht und erst mit dem `.deb` nach K-F1/K-F3 ausgeliefert wird (nicht über einen signierten Katalog an ältere Installationen). Zusätzlich: Jobs F1a… dürfen `provides.group` erst nach K-F1 ins Manifest schreiben (Schema lehnt es sonst ab) – eigener kleiner Job „finanzen meldet Gruppe und Ledger an“ fehlt in Tabelle 10.

### A2 (hoch) – Doppelzählung zwischen Altbestand/Handbuchungen und dem Feed
„Kasse später installiert: liest den Feed ab Anfang“ (3.3) und F1c (Import 2026) bzw. die Monate, in denen der Kassenwart Beitragseinzüge und Spenden **von Hand** bucht (F1–F4 laufen vor F8), führen dazu, dass beim ersten Abruf in F8 alle Einzugsläufe und Spendensummen seit Beginn als Vorschläge erscheinen – für 2026 sogar als „Korrektur im offenen Jahr“ (5.5). Ein müder Klick auf „alle eindeutigen übernehmen“ verdoppelt die Einnahmen. Die Zusicherung „jede Geldbewegung zählt genau einmal“ gilt nur ab dem Tag, an dem der Feed angeschlossen wird.

**Vorschlag:** Je Quelle ein Pflicht-**Stichtag** beim Anschließen im Eingangskorb („Einträge vor dem TT.MM.JJJJ sind schon von Hand gebucht“) mit Vorgabe „Beginn des offenen Jahres“; ältere Einträge landen automatisch als `IGNORED` mit Grund `before_cutoff` (sichtbar in der Abstimmung der Kassenprüfung). Vorschläge mit Datum in einem `CLOSED`-Jahr nie in der Sammelübernahme. Abgleich-Vorschlag (a) „gleiche `bank_ref`“ auch gegen schon vorhandene Handbuchungen prüfen (Warnung „mögliche Doppelbuchung: gleiche Summe ±3 Tage“).

### A3 (mittel) – Wiederherstellung der **Quelle** bricht Cursor und Idempotenz
Idempotenz über `(source, id, rev)` schützt bei einem Restore der Kasse. Wird aber `beitraege` aus einem Backup zurückgespielt, (a) steht der Cursor der Kasse hinter dem Ende des Feeds (es kommt lange nichts), (b) kann dieselbe `id` mit `rev 1` später mit **anderem Inhalt** neu entstehen (neuer Lauf mit wiederverwendeter Kennung) und wird still als Dublette verworfen.

**Vorschlag:** Feed-Antwort trägt `epoch` (zufällig bei Anlage der Feed-Tabelle, neu nach bestätigtem Restore der Quelle) und `head`. Ändert sich `epoch` oder ist `cursor > head`, setzt die Kasse den Cursor zurück, vergleicht Inhalte gleicher `(id, rev)` per Hash des Eintrags und zeigt Abweichungen als Konflikt statt sie zu verwerfen. Im Vertrag festschreiben: Feed-Sequenz `INTEGER PRIMARY KEY AUTOINCREMENT` (keine Wiederverwendung), Einträge nie ändern, IDs zufällig (UUID), nicht fortlaufend.

### A4 (mittel) – K-F1: Seiten-Filter nach Recht verrät Modul-Rechte an jedes Modul
`sdk/topbar.md` sichert zu: „Welche Rechte das sind, erfährt es nicht.“ Heute leitet ein Modul aus der Leiste nur ab, *dass* das Konto irgendein Recht eines Moduls hat (`access.ModuleVisible`). `groups[].pages` gefiltert nach `right` verrät jedem Modul (auch einem kompromittierten) feiner, wer z. B. `finanzen.pruefen` (Kassenprüfer) oder `finanzen.abschliessen` hat.
Außerdem ändert `nav.v1` sein Grundversprechen („liest keine Daten und schickt nichts an den Kern“, `sdk/nav.md` Datenschutz) und lockert die Regel „nur Links derselben Origin“.

**Vorschlag:** (1) Die Leiste lädt `groups` ohnehin; `<vos-nav group="finanzen">` holt nichts selbst, sondern übernimmt die Seiten aus einem Ereignis der Leiste (`vos-topbar-groups`) – kein zweiter Abruf, kein neuer CORS-Weg, `nav.md` muss nur den neuen Fall beschreiben. (2) Entweder je Seite nur nach *Modul sichtbar* filtern (das verrät nichts Neues; die Seite prüft ihr Recht ohnehin selbst) oder das Leck in `topbar.md` ausdrücklich als neuen Restrisiko-Punkt aufnehmen. Empfehlung: nach Modul filtern. (3) Gruppen-Kachel-URL nicht fest auf das Leitmodul, sondern auf die erste Seite, die das Konto sehen darf (ein Kassenprüfer nur mit `beitraege.lesen` landet sonst auf einer 403-Seite).

### A5 (mittel) – Rollenvorschlag `kassenpruefer` über Modulgrenzen ist so nicht baubar
`role_hints` dürfen nur Rechte aus den eigenen `provides.rights` enthalten (`manifest.ValidRoleHints`). `finanzen` kann also nicht `beitraege.lesen` vorschlagen. Das „Zusammenführen“ in K-F2 funktioniert nur, wenn **jedes** Modul selbst eine Rolle `kassenpruefer` (und ggf. `vorstand`) mit seinen Leserechten vorschlägt. Heute schlägt `beitraege` `kassenwart` und `beitraege-lesen` vor, `spenden` `kassenwart`, `vorstand`, `spenden-lesen` – kein `kassenpruefer`.

**Vorschlag:** In 3.2/6 klarstellen; in B9/S7/EA7 (oder eigenen Mini-Jobs) `role_hints` `kassenpruefer` ergänzen. Hinweis: Das ist eine Änderung an `provides` → beim Update `consent_required`, also bewusst mit der Ledger-Änderung zusammenlegen (eine Zustimmung statt zwei).

### A6 (niedrig) – Push vs. Pull: Empfehlung B trägt
Bestätigt: Der Kern hat mit `modcall` (Aufruf-Token je Anfrage, `aud` = Modul, `vos_path` bindet die Query) und dem Circuit-Breaker im Ingress alles für einen zustandslosen Weiterleiter; `vos-club-export.v1` mit Cursor ist das passende Vorbild. Ergänzen:
- Der Rückweg Modul → Kern ist begrenzt (20 Anfragen/s, 16 Verbindungen, `sdk/kern-erreichen.md`). Ein Abruf hält eine Rückweg-Verbindung bis zu 8 s offen; die Kasse holt Quellen **nacheinander**, höchstens eine Abfrage je Quelle zur Zeit, und blättert mit Pause.
- 256 KiB bei `limit ≤ 500` reichen knapp (500 × ~400 Byte ≈ 200 KiB); `limit` auf 200 senken oder Grenze 512 KiB.
- `summary?year=` zählt nach `date` der Quelle; die Kasse bucht nach `booked_on` und ggf. als Korrektur im Folgejahr. Abstimmung in 5.11 daher über Eintrags-IDs (welche IDs gebucht/verknüpft/ignoriert sind), nicht über Jahressummen allein.
- Fehlerbild festlegen: `502 invalid_source_response` setzt den Cursor nicht weiter; nach n Fehlschlägen „Quelle liefert ungültige Daten“ an `notify_role` (nicht still endlos wiederholen).

### A7 (niedrig) – Kleinere Unstimmigkeiten
- 3.2: „es darf auch nicht wissen, welche anderen Module installiert sind“ – die Leiste liefert jedem Modul schon heute die Modulliste des Kontos. Formulierung anpassen.
- Datenmodell: `bank_lines` hat `UNIQUE(account_id, acct_svcr_ref)`, aber keine Spalte `account_id` (nur `import_id`). Spalte ergänzen.
- 5.6 „Vorgabe der Bereich der Kasse“ – `accounts` hat kein Feld `default_area`. Ergänzen (hilft auch bei A-Einfachheit, siehe E2).
- `ledger_inbox.payload` hat keine Frist; wie Buchungen bzw. nach 1 Jahr für `IGNORED`.
- `permissions` von `finanzen` nirgends vollständig aufgezählt (`core.departments.read`, `core.members.read`, `core.notifications.send`, `core.roles.read` für `notify_role` wie `spenden`, `core.ledger.read`). Für den Zustimmungsdialog in F1a festlegen.

---

## 2. Fachlich/rechtlich (Annahmen, keine Steuerberatung)

Verifiziert (Websuche 2026-11-24): Steueränderungsgesetz 2025, Bundestag 4.12.2025, Bundesrat 19.12.2025, BGBl. I 2025 Nr. 363.
- § 64 Abs. 3 Satz 1 AO: Besteuerungsgrenze **50.000 €** ab VZ 2026 – **stimmt** (R6).
- § 64 Abs. 3 Satz 2 AO: Unterhalb der Grenze keine Sphärenzuordnung WGB/Zweckbetrieb nötig, erstmals VZ 2026 – **stimmt** (R5); Maintainer-Entscheidung E8 bleibt davon unberührt.
- § 55 Abs. 1 Nr. 5 Satz 4 AO: Freigrenze zeitnahe Mittelverwendung **100.000 €** ab 1.1.2026 – **stimmt** (R7).
- § 19 UStG: 25.000 € Vorjahr / 100.000 € laufendes Jahr, Überschreiten wirkt sofort – **stimmt** (R10).
- § 147 AO: Bücher/Aufzeichnungen 10 Jahre, Buchungsbelege 8 Jahre seit BEG IV (ab 2025) – **stimmt** (R2).
- § 62 AO: keine Gesetzesänderung 2026 gefunden; die genannte Höchstgrenze der freien Rücklage (⅓ Überschuss VV + 10 % der übrigen zeitnah zu verwendenden Mittel) **stimmt**; es fehlt die Nachholung nicht ausgeschöpfter Beträge in den zwei Folgejahren.

### R-A (hoch) – Theke/offene Ladenkasse falsch modelliert; Gefahr „Registrierkasse“
5.2 wirbt mit „Buchen am Handy, auch an der Theke“, 5.6 bucht Zählabweichungen als „Kassendifferenz“. Bei einer **offenen Ladenkasse** (Theke ohne Registrierkasse) wird die Tageseinnahme **retrograd aus der Zählung** ermittelt (Kassenbericht: Endbestand − Anfangsbestand + Ausgaben/Entnahmen − Einlagen = Tageslosung). Die „Differenz“ ist dort die Einnahme, keine Kassendifferenz. Werden Einzelverkäufe dagegen am Handy erfasst, wird das Modul zum **elektronischen Aufzeichnungssystem mit Kassenfunktion** (§ 146a AO, KassenSichV: TSE-Pflicht, Belegausgabe, Mitteilungspflicht) – genau das, was R3 ausschließen will.

**Vorschlag:** Kontoart `CASH` mit Modus „offene Ladenkasse (Tageslosung aus Zählung)“: Tagesabschluss mit Zählprotokoll erzeugt **eine** Einnahme „Tageslosung Theke“ (Kategorie/Bereich aus dem Konto, z. B. WGB) samt Kassenbericht-Druck; Ausgaben aus der Kasse vorher einzeln. Einzelverkäufe ausdrücklich ausschließen (Text in Oberfläche und Verfahrensdoku: „kein Kassensystem; keine Einzelverkäufe erfassen“). R3 um „Kassenbericht bei offener Ladenkasse, Aufbewahrung der Zählprotokolle“ ergänzen.

### R-B (mittel) – Fehlende Prüfpunkte
- **§ 67a Abs. 1 AO** (sportliche Veranstaltungen als Zweckbetrieb): Grenze ebenfalls auf **50.000 €** angehoben. Für einen Sportverein bestimmt sie, ob Startgelder/Eintritt in ZB oder WGB gehören (Kategorie-Vorlage „Startgelder Turnier (ZB)“). Als R15 und als zweite Ampel aufnehmen, wenn die Vorlage „Sport“ gewählt ist.
- **§ 23a UStG** Durchschnittssatz: Grenze 50.000 € ab 2026 (R11 aktualisieren).
- **Übungsleiter-/Ehrenamtspauschale 3.300 €/960 €** ab 2026 (betrifft EA7/Kategorien „Aufwandsentschädigung“; im Konzept Spenden prüfen, nicht hier).
- **Zeitgerechtigkeit (GoBD Rz. 45 ff., § 146 Abs. 1 AO):** Kasseneinnahmen/-ausgaben täglich, unbare Vorgänge innerhalb von 10 Tagen, periodenweise spätestens bis Ablauf des Folgemonats. Das Konzept erlaubt Entwürfe ohne Nummer **90 Tage** und beliebig rückdatierte Buchungen. **Vorschlag:** Entwürfe für `CASH` am selben Tag, sonst Hinweis ab 10 Tagen, Sperre der Sammelübernahme/Warnung nach Ablauf des Folgemonats; jede Buchung mit `created_at − booked_on > 10 Tage` (bar: > 1 Tag) erscheint auf der Prüfseite als „Nachbuchung“. R4 um „Entwurfsfrist“ präzisieren.
- **Altbestand und Grundaufzeichnung:** Für 2026 bleibt das Excel-Kassenbuch die Grundaufzeichnung; der Import ist eine Abschrift. Hinweis im Import und in der Verfahrensdoku: Original (Datei + Papierbelege) 10 Jahre aufbewahren; Prüfvermerk 2026 bezieht sich auf das Original. Als R16 aufnehmen.
- **E-Rechnungen** (Empfang seit 1.1.2025 für den unternehmerischen Bereich): elektronisch empfangene Belege müssen im Ursprungsformat aufbewahrt werden. Da Belege als Datei „Später“ sind, braucht R14 einen Hinweis „E-Rechnungen außerhalb von VereinOS revisionssicher ablegen“.
- **R8:** Nachholung der freien Rücklage (zwei Folgejahre) ergänzen; außerdem Hinweis: unter 100.000 € Jahreseinnahmen entfällt die zeitnahe Mittelverwendung, Rücklagen sind dann weitgehend nur Vereinsplanung – F6 kann deshalb niedrig priorisiert werden.

### R-C (niedrig) – Fristen differenzieren
Kassenzählungen sind eher Buchungsbelege (8 Jahre), das Kassenbuch Aufzeichnung (10 Jahre). 10 Jahre für alles ist sicher, aber für Zählungen mit `counted_by_sub`/`witness_sub` mehr als nötig. In R2 ausdrücklich fragen; bis dahin 10 Jahre ist vertretbar. Prüfvermerk/Kassenbericht sind keine Steuerunterlagen; Frist dort aus der Vereinsdokumentation begründen, nicht aus § 147.

### R-D (niedrig) – Ampeln
- Kleinunternehmer-Ampel: Gesamtumsatz ist netto; bei `vat_liable = true` die Brutto-Beträge um den erfassten USt-Satz bereinigen, sonst überzeichnet die Ampel.
- WGB-Ampel: maßgeblich sind Einnahmen **einschließlich USt** aus allen WGB – passt zu Brutto-Buchung; Stornos mindern, Umbuchungen zählen nicht – so festschreiben.

---

## 3. Einfachheit (Pilotverein mit einfachem Kassenbuch)

### E1 (hoch) – Zeitplan bis Januar widerspricht „Release erst nach F4c“
Bis Ende Januar sollen 10 Modul-Jobs (F1a–F4c) fertig sein; „nutzbar ab Januar 2027“ setzt aber ein **Release im Dezember** voraus, das Konzept will erst nach F4c releasen. Zudem muss der Kassenwart dafür alle Buchungen 2026 nachträglich je Bereich zuordnen, bevor überhaupt geprüft werden kann; die Form des Altbestands ist offen (Frage 6).

**Vorschlag:** Zwei klar benannte Etappen:
- **Etappe 1 „Jahresbericht 2026“ (Release Mitte/Ende Januar):** F1a, F1b-i, F1c, F1d, F2a (minimal), F2b. Ergebnis: Altbestand 2026 importiert, Jahresübersicht und Kassenbericht als Druck. Kassenprüfung 2026 auf Papier mit dem Druck + Excel-Original. 2027 läuft bis zum Release weiter in Excel und wird mit F1c **in das offene Jahr 2027 importiert** (F1c darf nicht auf 2026 festgelegt sein).
- **Etappe 2 (vor MV 2028 bzw. Abschluss 2027):** Abschluss, Prüfvermerk, Barkasse/Theke, Teilkassen, Vier-Augen.
So bleibt „wenige Releases“ gewahrt, und das Risiko, im Januar ein halbfertiges Abschluss-/Prüfverfahren für ein importiertes Jahr zu benutzen, entfällt. Frage 6 (Spalten des Excel) **vor** F1c beantworten lassen.

### E2 (mittel) – Bereichs-Pflicht bedienbar machen
Vorbelegung über `default_area` je Kategorie ist richtig. Ergänzen:
- `accounts.default_area` (Theke → WGB) und `accounts.default_category`; Reihenfolge Kategorie → Konto → leer.
- Das Feld nicht als leeres Pflicht-Select, sondern als vorbelegter Chip („Bereich: ideell ▾“), der nur beim Antippen aufgeht; Pflicht bleibt serverseitig.
- Import F1c: Das bisherige Kassenbuch hat sehr wahrscheinlich **keine** Spalte „Bereich“ und oft keine sauberen Kategorien. „Pflicht: Bereich je Zeile“ so formulieren, dass der Bereich aus der Kategorie-Zuordnung (Tabelle alt→neu inkl. Bereich) kommt; zusätzlich Sammelzuordnung in der Vorschau (markierte Zeilen → Kategorie/Bereich) und Zuordnung über Textmuster (deterministisch, wie `match_rules`). Ohne das ist F1c für den Pilotverein nicht bedienbar.
- Kategorie-Vorlage „Sport“ für den Pilotverein klein halten (≤ 20 Kategorien), mit Beispielen je Bereich im Assistenten.

### E3 (niedrig) – Einrichtung kürzen
Vier-Augen, Benachrichtigungsrolle und USt-Frage in den Einstellungen lassen und im Assistenten nur „Später“ anbieten; Pflichtschritte: Jahr, Konten mit Anfangsbestand, Vorlage. Hinweis „Anfangsbestand 1.1.“ ist gut.

---

## 4. Datenschutz und Sicherheit

### D1 (hoch) – „Kein Personenbezug“ in `vos-ledger.v1` stimmt für Einzelposten nicht
Rücklastschrift „eine Ausgabe je Einzugsposten“ mit `end_to_end_id` (in `beitraege` ein MAC über Lauf und Mandat, `internal/sepa/ids.go` – also je Mandat zuordenbar), Ehrenamt-Auszahlung „eine Ausgabe je Abrechnung (eine Überweisung je Person)“ mit `EA-…`-Nummer, Spendensumme eines Tages mit nur einer Spende: Das sind **pseudonyme personenbezogene Daten** (Art. 4 Nr. 5 DSGVO). Derselbe Verantwortliche hält die Zuordnung im Nebenbuch, der Kontoauszug in der Kasse nennt sogar den Namen. Wer Kasse und Ehrenamt lesen darf, sieht Höhe der Aufwandsentschädigung je Person.

**Vorschlag:** E3 umformulieren: „keine direkten Identifikatoren; Einzelposten sind pseudonym“. Im Vertrag `personal: true` je `kind` (wie bei `provides.tools`), Zustimmungsdialog entsprechend; `/vos/records` der Kasse und der Quellen führen die Datenart „Einzelposten aus Nebenbüchern (pseudonym)“ mit Zweck, Rechtsgrundlage lit. c und Frist 10 Jahre; `/vos/erase` meldet sie als `retained` (Art. 17 Abs. 3 lit. b). Wo fachlich möglich aggregieren (Rücklastschriften je Tag statt je Posten, wenn die Bank sie gesammelt belastet). Mindestmenge für Tagessummen bei Spenden braucht es nicht, aber die Doku darf nicht „ohne Personenbezug“ behaupten.

### D2 (mittel) – Vier-Augen und Mehrfach-Prüfer ohne Datenmodell
Storno, Kassendifferenz, Abschluss, Wiederöffnen und Kontoänderung sollen „nach Bestätigung durch eine zweite Person“ wirken, Prüfvermerke brauchen 1–3 Prüfer, „jeder bestätigt selbst“. Das Datenmodell kennt keinen schwebenden Zustand: `audits` ist per Trigger unveränderlich und wird in einem Schritt angelegt, `entries` ebenso.

**Vorschlag:** Tabelle `approvals` (id, action, payload_hash, payload JSON, requested_by_sub, requested_at, approved_by_sub?, approved_at?, expires_at, state) – die eigentliche Buchung/der Vermerk entsteht erst bei der zweiten Bestätigung, in derselben Transaktion; `payload_hash` verhindert, dass die zweite Person etwas anderes bestätigt als gezeigt; Ablauf nach 7 Tagen. Für Prüfvermerke `audit_signatures` (audit_draft_id, sub, signed_at), Vermerk entsteht nach der letzten Unterschrift.

### D3 (mittel) – Wiederöffnen „immer zwei Personen“ kann den Pilotverein blockieren
Kleine Vereine haben oft nur einen Kassenwart mit `finanzen.abschliessen`. Dann ist ein versehentlicher Abschluss vor der Prüfung nicht korrigierbar, und Korrekturen landen im Folgejahr – der Kassenbericht für die MV ist dann falsch.
**Vorschlag:** Zweite Person = beliebiges Konto mit `finanzen.abschliessen` **oder** ein Vorstandskonto mit `finanzen.lesen` + ausdrücklicher Bestätigung; im Rollenvorschlag `vorstand` ein eigenes Recht `finanzen.bestaetigen` (nur Zweitbestätigung) anbieten. Abschluss selbst vorher mit Vorschau „was danach nicht mehr geht“.

### D4 (niedrig) – Hash-Kette ehrlich einordnen
Richtig beschrieben (schützt nicht gegen Dateischreibzugriff). Ergänzen: Kettenkopf zusätzlich bei jedem Abschluss **und monatlich** in eine Benachrichtigung an `notify_role` bzw. auf den Druck „Monatsabschluss“ – so liegt ein Anker außerhalb der Datei, ohne neue Kern-Datenhaltung. Fristlauf löscht ganze Jahre; die Kette ist je Jahr, das passt.

### D5 (niedrig) – Kontoauszugszeilen
Verschlüsselte Felder werden 90 Tage nach `BOOKED`/`IGNORED` geleert; Zeilen, die `OPEN` bleiben, nie. Ergänzen: spätestens beim Jahresabschluss bzw. 12 Monate nach Import leeren. Rechte: Gegenüber-Namen nur mit `finanzen.buchen` anzeigen, nicht mit `finanzen.lesen` (Vorstand) und nicht `finanzen.teilkasse`.

### D6 (niedrig) – Rechte
- `finanzen.teilkasse` ohne `finanzen.lesen` sieht „nur diese Konten“ – dann auch keine Jahresübersicht/Kassenbericht (die enthalten alle Konten). Tabellentest dafür ergänzen.
- `auditor_is_bookkeeper` auch für Importe (`source = IMPORT`) und Kontoänderungen (`ACCOUNT_CHANGED`) im Jahr; Kassenzähler als Zeuge (`witness_sub`) darf Prüfer sein – festlegen.
- Kassenprüfer brauchen zweiten Faktor (ist Kernpflicht) und sollten keine Rolle mit Verwaltungsrechten haben; Hinweis im Prüfbericht, wenn ein Prüfer `finanzen.buchen` *besitzt* (nicht nur genutzt hat).

---

## 5. Jobaufteilung

### J1 (hoch) – Mehrere Jobs sind deutlich über 12 AK
- **F1b** (Einnahme/Ausgabe/Umbuchung, Positionen, Nummern, Entwürfe, Storno, Trigger, Hash-Kette, `cash_negative` inkl. Rückdatierung, `year_closed`, Restore-Sperre, Fristlauf) ≈ 20 AK. Teilen: **F1b-i** Buchen, Positionen, Nummern, Trigger, Kette, Storno, `year_closed`; **F1b-ii** Entwürfe mit Fristen, `cash_negative`, Restore-Sperre, Fristlauf.
- **K-F2** (Paketdatei + signierter Weg + Supervisor + zusammengeführter Dialog + sequentielle Aufträge mit Fortschritt/„Rest erneut“ + Schreibtisch-Karte) ≈ 3 Jobs: **K-F2a** Pakete im Katalog (Datei, Supervisor, `GET /v1/catalog`), **K-F2b** Dialog und Aufträge nacheinander, **K-F2c** Karte „Finanzen einrichten“ und Benachrichtigungs-Überschrift.
- **K-F1** (Schema, validate, Gruppenliste, Topbar-Antwort, Raster-Kachel, nav-Gruppe, Browserprüfung) – grenzwertig; mit A4-Vorschlag (nav übernimmt Daten der Leiste) machbar, sonst teilen in Kern/Leiste und nav.
- **F3** (Zählung, Differenz/Tageslosung, Festkasse, Erinnerung, Teilkassen, Backend + Oberfläche) – teilen in **F3a** Zählung/Tageslosung/Festkasse und **F3b** Teilkassen.
- **F1a** (Gerüst mit allen Pflicht-Endpunkten, `vos-records.v2`, Datenschlüssel + Fachtabellen + Vorlagen) – Vorlagen nach F1a-ii auslagern oder Kostenstellen später.

### J2 (mittel) – Abhängigkeiten
- Vier-Augen hat keinen eigenen Job, steckt implizit in F1b/F3/F4a; eigenen Job **F4d „Vier-Augen und Freigaben“** (D2) nach F4a, Vorgabe ohnehin aus.
- F3 hängt an F2a, das Backend der Zählung nicht – Backend vor F2a möglich.
- F4a hängt an F3 nur wegen „alle Barkassen gezählt“; für Etappe 1 entbehrlich (E1).
- Verfahrensdokumentation (`docs/finanzen-verfahren.md`) erst in F4a – sie ist Voraussetzung der GoBD-Konformität ab dem ersten produktiven Einsatz; Grundfassung in F1b-i, Ergänzungen je Job.
- Fehlende Jobs: „finanzen meldet Gruppe/Ledger an“ (nach K-F1/K-F3, A1), `kassenpruefer`-Rollenvorschläge in `beitraege`/`spenden` (A5), Stichtag je Quelle (A2) in F8.
- F7a hängt an F8 nur für Vorschlag (a); (b) und (c) gehen ohne Feed – F7a vor F8 möglich, falls der Kontoabgleich dem Pilotverein wichtiger ist als der Eingangskorb.
- B8 ruhen zu lassen (E2) ist schlüssig und vermeidet Namen/IBAN in zwei Modulen.

### J3 (niedrig) – Reihenfolge K-Jobs
K-F3 vor K-F1/K-F2 priorisieren: Es ist der einzige Kern-Job mit fachlichem Nutzen (Ende der Doppelerfassung); Menügruppe und Paket sind Komfort und für einen Verein mit einem Kassenwart zunächst verzichtbar.

---

## Zusammenfassung der Befunde

| # | Schwere | Kurz |
|---|---|---|
| A1 | hoch | Manifest und signierter Katalog sind strikt; `packages`/`group`/`ledger` nicht additiv – eigene Paketdatei, Mindest-Kernversion |
| A2 | hoch | Doppelzählung Feed vs. Altbestand/Handbuchung – Stichtag je Quelle |
| D1 | hoch | Einzelposten im Feed sind pseudonym personenbezogen – Vertrag, Verzeichnis, Erase anpassen |
| R-A | hoch | Theke als offene Ladenkasse: Tageslosung aus Zählung; keine Einzelverkäufe (§ 146a AO) |
| E1 | hoch | Zeitplan vs. „Release erst nach F4c“ – Etappe 1 „Jahresbericht 2026“ |
| J1 | hoch | F1b, K-F2, F3 (und knapp K-F1, F1a) über 12 AK – teilen |
| A3 | mittel | Restore der Quelle: `epoch`/`head` im Feed |
| A4 | mittel | Seiten-Filter verrät Rechte; nav ohne eigenen Abruf über Ereignis der Leiste |
| A5 | mittel | `kassenpruefer` nur über Rollenvorschläge jedes Moduls |
| R-B | mittel | § 67a AO 50.000 €, § 23a UStG, GoBD-Zeitgerechtigkeit/Entwurfsfrist, Excel-Original, E-Rechnung, Rücklagen-Nachholung |
| E2 | mittel | Bereich: Kontovorgabe, Chip, Import ohne Bereichsspalte |
| D2 | mittel | Vier-Augen/Prüfer-Signaturen brauchen `approvals` |
| D3 | mittel | Wiederöffnen mit einem Kassenwart |
| J2 | mittel | fehlende Jobs, Verfahrensdoku früher |
| A6, A7, R-C, R-D, E3, D4–D6, J3 | niedrig | siehe oben |

## Quellen (abgerufen 2026-11-24)

- KPMG, StÄndG 2025 – Zustimmung Bundesrat (§ 64 Abs. 3, § 55 Abs. 1 Nr. 5, § 67a, § 23a UStG, Pauschalen, BGBl. I 2025 Nr. 363): https://kpmg.com/de/de/themen/2025/12/staendg2025-zustimmung-br.html
- CMS, Vereinfachungen im Gemeinnützigkeitsrecht zum Jahr 2026: https://cms.law/de/deu/legal-updates/vereinfachungen-im-gemeinnuetzigkeitsrecht-zum-jahr-2026
- EY Steuernachrichten KW 49/2025 (Gesetzesbeschluss): https://www.ey.com/content/dam/ey-unified-site/ey-com/de-de/technical/steuernachrichten/documents/ey-steuernachrichten-kw49-staendg2025-gesetzesbeschluss-04-12-2025.pdf
- § 62 AO, Rücklagen (Höchstbetrag, Nachholung): https://lxgesetze.de/ao/62 und https://www.iww.de/vb/gemeinnuetzigkeitsrecht/ruecklagen-im-verein-diese-aenderungen-bei-freien-ruecklagen-und-vermoegenszufuehrungen-sollten-sie-kennen-f65468
- GoBD-Zeitgerechtigkeit (Kasse täglich, unbar 10 Tage, Folgemonat): https://www.ihk-muenchen.de/ratgeber/steuern/finanzverwaltung/grundsaetze-elektronische-buchfuehrung-gobd und https://www.lfst.bayern.de/fileadmin/RESSOURCEN/INFORMATIONEN/Steuerinfos/Weitere_Themen/Aussenpruefung/2019-11-28-GoBD-1.pdf
- § 19 UStG und § 147 AO: wie im Konzept (Abschnitt 14) zitiert; Eckwerte bestätigt.

Urteil: ÄNDERUNGEN
