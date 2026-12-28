# Export von Mitgliederliste, Rollen, Rollenzuordnungen, Abteilungen, Gruppen, Vereinsterminen und Moduldaten

Vorstände und Admins brauchen Vereinsdaten auch außerhalb von VereinOS: in Excel oder LibreOffice, im Adressbuch, zur Übergabe an den Kassenwart, für eine Prüfung „wer hat welche Rolle“ oder den Jahresplan für Vereinszeitung, Webseite und eigenen Kalender. Der Export-Assistent unter **Verwaltung → Export** (`/verwaltung/export`) lädt sie als Datei herunter, mit möglichst wenigen Spalten; [`vos export`](#kommandozeile-vos-export) holt dieselben Dateien per Skript oder auf dem Server. Er ist getrennt von der [Auskunft](datenschutz/auskunft.md), die alle Daten einer einzelnen Person sammelt.

Datenschutz (Zweck, Daten, Löschfrist des Assistenten-Stands): [Verarbeitungsverzeichnis: Export](datenschutz/export.md).

## Datenarten und Rechte

Jede Datenart braucht das Recht, mit dem man dieselben Daten schon in der Oberfläche sieht. Rollenzuordnungen nennen Personen und brauchen deshalb beide Rechte, Gruppen und ihre Mitglieder ebenso (`core.groups.read` und `core.members.read`, wie die Seiten unter *Verwaltung → Gruppen*). Die Vereinstermine brauchen kein Recht: Genau diese Termine sieht jedes Konto schon im [Kalender](kalender.md) und in seinem Abo-Link.

| Datenart | Recht | Zeilen | Formate | Prüfprotokoll |
| --- | --- | --- | --- | --- |
| Mitgliederliste (`members`) | `core.members.read` | ein Mitglied je Zeile, nach Nachname, Vorname, ID; Filter `status` | XLSX, CSV, JSON, vCard | `export.members` |
| Rollen (`roles`) | `core.roles.read` | eine Rolle je Zeile, nach ID | XLSX, CSV, JSON | `export.roles` |
| Rollenzuordnungen (`role_assignments`) | `core.roles.read` **und** `core.members.read` | eine Zuordnung je Zeile, nach Rollen-ID, Nachname, Vorname, Konto-ID | XLSX, CSV, JSON | `export.role_assignments` |
| Abteilungen (`departments`) | `core.members.read` | eine Abteilung je Zeile, nach Pfad | XLSX, CSV, JSON | `export.departments` |
| Abteilungszugehörigkeiten (`department_memberships`, Pfad `department-memberships`) | `core.members.read` | eine Zugehörigkeit je Zeile, nach Nachname, Vorname, Kennung des Mitglieds, Beginn; Filter `status` | XLSX, CSV, JSON | `export.department_memberships` |
| Gruppen (`groups`) | `core.groups.read` **und** `core.members.read` | eine Gruppe je Zeile, nach Name; Stand heute | XLSX, CSV, JSON | `export.groups` |
| Gruppenmitglieder (`group_members`, Pfad `group-members`) | `core.groups.read` **und** `core.members.read` | ein Mitglied einer Gruppe je Zeile, Gruppen nach Name, darin nach Nachname, Vorname; Stand heute | XLSX, CSV, JSON | `export.group_members` |
| Vereinstermine (`calendar`) | keines (aktives Konto) | ein Termin für alle je Zeile, nach Beginn, dann ID | XLSX, CSV, JSON, iCalendar | `export.calendar` |

**Vereinstermine** sind nur Termine mit Zielgruppe „alle“ (`audience = 'all'`) aus den Modulen, die das Konto sehen darf (wie die Seite `/kalender`: ein Modul mit `provides.rights` nur mit einem dieser Rechte). Termine für eine Rolle oder ein Konto kommen **nie** in den Export, auch nicht die eigenen: Ein Jahresplan soll keine internen Vorstandstermine mitnehmen. Exportiert wird alles Gespeicherte; die Aufbewahrung des Kalenders begrenzt es schon (90 Tage zurück, höchstens 2 Jahre voraus). Ganztägige Termine stehen vor zeitgebundenen, die zur selben Zeit beginnen (Mitternacht in `Europe/Berlin`). Ein deaktiviertes Konto bekommt keine Termine.

## Moduldaten

Module können eigene Datenarten anbieten, etwa die Völkerliste der Imkerei. Sie melden sie im Manifest unter `provides.exports` an, mit Namen (de, en), Spalten, Vorauswahl und dem Recht, das ein Download braucht (Vertrag: [Moduldaten für den Export-Assistenten](../sdk/pflicht-endpunkte.md#moduldaten-für-den-export-assistenten-optional)).

| | Modulart |
| --- | --- |
| Schlüssel und Pfad | `<modul>.<art>`, etwa `imkerei.hives` (Kern-Arten haben keinen Punkt) |
| Recht | `right` aus dem Manifest, etwa `imkerei.staende.lesen` |
| Zeilen | was das exportierende Konto in der Oberfläche des Moduls sieht, in der Reihenfolge des Moduls |
| Formate | XLSX, CSV, JSON (kein vCard, kein iCalendar) |
| Prüfprotokoll | `export.module` |

Eine Modulart gibt es, solange das Modul registriert ist; `GET /kinds` listet sie nur, wenn das Modul **aktiv** ist (es hat eine Route zu seinem Container) und das Konto ihr Recht hat, nach den Kern-Arten, sortiert nach Modul-ID und dann in der Reihenfolge des Manifests. Jede Modulart hat zusätzlich `module`, `module_name` (Name des Moduls aus seinem Manifest, `{"de","en"}`, leer ohne Namen), `name` (`{"de","en"}`), `column_names` (`{"<spalte>":{"de","en"}}`) und `personal` (die Spalten mit Personenbezug).

### Völkerliste der Imkerei

Die [Imkerei](../modules/imkerei/README.md#export-für-den-verein) bietet die Völkerliste `imkerei.hives` an (Recht `imkerei.staende.lesen`). Sie enthält genau die Völker, die das Konto in der Imkerei sieht: die seiner eigenen Stände und die der Stände, die mit ihm geteilt sind (jede Rolle), Letztere nur, solange das Mitgliederverzeichnis der Imkerei frisch ist (sonst nur die eigenen, wie in der Oberfläche). Fremde Stände kommen nie vor, **archivierte** Völker (`ARCHIVED`) auch nicht, wie in der Standardliste der Oberfläche; alle anderen Status schon. Reihenfolge: Name des Stands, Stand-ID, Name des Volks, Volk-ID.

| Spalte | Inhalt |
| --- | --- |
| **`apiary`** | Name des Stands |
| **`name`** | Name des Volks |
| **`status`** | Code wie gespeichert: `ACTIVE`, `INACTIVE`, `DEAD`, `SOLD`, `UNKNOWN` (nicht übersetzt) |
| `installation_date` | Tag der Einweiselung (`YYYY-MM-DD` in der Zeitzone des Vereins), leer (JSON: `null`) ohne Datum |
| `notes` | Notizen zum Volk, leer ohne; **personenbezogen** möglich (etwa Namen), deshalb nie vorausgewählt. Notizen über 4096 Zeichen werden auf 4096 gekürzt und enden mit „…“ (Grenze einer Zelle im Vertrag). |

Das Modul liest nur die gewählten Spalten. Es liefert höchstens 500 Völker je Seite und höchstens etwa 3 MiB (lange Notizen machen Seiten kürzer); `total` ist die Zahl aller Völker der Liste.

### Bestandsbuch der Imkerei

Die Imkerei bietet außerdem das Bestandsbuch `imkerei.medicine_records` an („Bestandsbuch (Tierarzneimittel)“, Recht `imkerei.nachweise.drucken`). Es enthält dieselben Einträge wie Druckansicht und CSV des Moduls, aber **ohne Zeitraum**: das ganze vorhandene Buch der Halterin oder des Halters. Nach Datum filtert man in der Tabelle; das amtliche Jahresbuch bleiben Druckansicht und CSV des Moduls. Dazu gehören Erwerb und Korrekturen der eigenen Tierarzneimittel, Behandlungen an Völkern der **eigenen** Stände (wer auch immer sie eingetragen hat) und die eigenen aufbewahrten Einträge gelöschter Quellen (Art. 108 Abs. 4 VO (EU) 2019/6). Geteilte Stände zählen nicht: Eine Helferin mit Freigabe bekommt das Buch der Halterin nicht, sondern nur ihr eigenes. Notizen und Betriebsdaten (Name, Anschrift, Registriernummer) sind nie dabei. Reihenfolge: Zeitpunkt (UTC, wie gespeichert), bei gleichem Zeitpunkt Erwerb und Korrektur vor Behandlung, dann Kennung der Quelle; höchstens 500 Einträge je Seite, `total` ist die Zahl aller Einträge. Das Buch einer Person ist durch die Aufbewahrungsfrist begrenzt; das Modul liest es je Seite ganz.

| Spalte | Inhalt |
| --- | --- |
| **`entry_type`** | Code: `PURCHASE` (Erwerb), `ADJUSTMENT` (Korrektur) oder `TREATMENT` (Behandlung), nicht übersetzt |
| **`date`** | Tag des Eintrags (`YYYY-MM-DD` in der Zeitzone des Vereins) |
| **`product`** | Mittel |
| **`quantity`** | Menge als Zahl, ungerundet; `null` bei einer Behandlung ohne Menge |
| **`unit`** | Einheit |
| `supplier` | Lieferant (nur Erwerb); **personenbezogen** möglich |
| **`lot_number`** | Charge des Mittels |
| `expiry_date` | Ablaufdatum der Charge des Mittels (nur Erwerb), wie gespeichert, nicht umgerechnet |
| **`apiary`** | Stand (nur Behandlung) |
| **`hive`** | Volk (nur Behandlung) |
| `duration` | Dauer der Behandlung (freier Text) |
| `withdrawal_days` | Wartezeit in Tagen, wie bei der Behandlung übernommen |
| `withdrawal_until` | Ende der Wartezeit: Datum plus Tage; `null` ohne Wartezeit |
| `administered_by` | angewendet von: Anzeigename aus dem Mitgliederverzeichnis, solange es frisch ist, sonst `null`, nie eine Kennung; aufbewahrte Behandlungen haben keinen; **personenbezogen** |
| `held` | `true` für aufbewahrte Einträge, sonst `false` |

Felder ohne Bezug zur Zeile sind leer (JSON: `null`), etwa `supplier` bei einer Behandlung oder `apiary` beim Erwerb.

**Doppelte Rechteprüfung:** Der Kern prüft das Recht aus dem Manifest und die frische Bestätigung, bevor er das Modul fragt. Das Modul begrenzt dann über das paarweise Subject des Kontos auf das, was dieses Konto sieht, und liefert nur die gewählten Spalten. Vereinsweite Exporte über die Sicht eines Kontos hinaus gibt es nicht.

**Download:** Der Kern holt zuerst die erste Seite (mit einem eigenen Aufruf-Token), prüft ihr `total` (höchstens 100 000, nicht kleiner als die Zahl ihrer Zeilen und ohne `next` genau gleich), schreibt **dann** das Prüfprotokoll mit diesem `total` als `count` und streamt danach Seite für Seite in die Datei, ohne die ganze Liste im Speicher. Zellen schreibt er wie bei den Kern-Arten: in CSV mit Formelschutz (Zahlen bleiben ohne `'`, sie können keine Formel sein), in XLSX als Inline-Text, in JSON als `{"format":"vereinos.module-export.v1","exported_at":…,"columns":[…],"rows":[{…}]}` mit Zahlen, Wahrheitswerten und `null` wie vom Modul. Das Blatt der XLSX-Datei heißt wie der Schlüssel (höchstens 31 Zeichen), der Dateiname ist `<modul>.<art>-YYYY-MM-DD.<endung>`.

**Fehler:** Ist das Modul nicht aktiv, nicht erreichbar oder die erste Seite ungültig (Status nicht `200`, Vertrag, `module`, `kind` oder Zellen je Zeile passen nicht, über 4 MiB, `total` wie oben nicht stimmig), antwortet der Kern `502 {"error":"module_unavailable"}` und schreibt **kein** Prüfprotokoll. Geht danach etwas schief (Fehler oder ungültige Seite, insgesamt mehr Zeilen als `total` der ersten Seite, mehr als 200 Seiten, ein Cursor zum zweiten Mal), bricht der Kern die Verbindung ab wie bei den Kern-Arten. So ist `count` im Prüfprotokoll immer eine Obergrenze der gelieferten Zeilen.

**Zeitlimits:** Jede Seite hat 30 Sekunden. Einen Circuit-Breaker für Aufrufe des Kerns an ein Modul gibt es nicht (der Breaker des Ingress-Proxys gilt nur für Anfragen von außen); ein hängendes Modul bindet je Download-Versuch also höchstens diese 30 Sekunden. Der Server beendet eine Antwort sonst nach 30 Sekunden (`WriteTimeout`); bei Moduldaten schiebt der Kern diese Frist nach jeder geholten Seite auf 30 Sekunden ab dann hinaus, aber nie über 10 Minuten nach Beginn des Downloads. Ein Export, der länger braucht, bricht ab.

## Bedienung

Der Eintrag „Export“ in der Verwaltung ist sichtbar, wenn das Konto **alle Rechte mindestens einer Art mit Recht** hat: `core.members.read`, `core.roles.read` oder das Recht einer Modulart eines aktiven Moduls. Ein Konto nur mit einem Modulrecht (etwa eine Halterin mit `imkerei.nachweise.drucken`, aber ohne Kern-Rechte) erreicht so die Verwaltung, sieht dort aber nur die Übersicht und die Kachel „Export“; der Eintrag „Verwaltung“ im Kontomenü erscheint dann ebenso. Die Oberfläche fragt dafür nur bei Konten mit einem Recht außerhalb von `core.*` einmal `GET /kinds` (Feld `wizard`); schlägt das fehl, bleibt alles zu. Die Vereinstermine allein (kein Recht) öffnen den Assistenten nicht. Wer ihn öffnet, sieht in Schritt 1 immer auch „Vereinstermine“. Der Assistent hat drei Schritte, jeder mit „Zurück“, „Weiter“, „Später“ und „Jetzt nicht“:

1. **Datenart:** die Arten, die der Kern unter `GET /kinds` für das Konto listet (Tabelle oben): zuerst die des Kerns, danach die Modularten aktiver Module mit ihrem Namen aus dem Manifest und dem Modulnamen als Untertitel („Aus dem Modul Imkerei“). Wer die Art wechselt, bekommt deren Vorauswahl an Spalten; ein Format, das die neue Art nicht hat (vCard), wird zu XLSX. Lässt sich die Liste nicht laden, zeigt die Seite den Fehler mit „Erneut versuchen“.
2. **Spalten und Filter:** ein Kontrollkästchen je Spalte der Art (mindestens eine). Vorausgewählt ist nur das Nötigste, nie eine ID. Bei der Mitgliederliste steht darüber „Wofür brauchst du die Datei?“: „Liste zum Ansehen“ (die Vorauswahl), „Zum Bearbeiten und erneuten Einlesen“ (Kennung, Namen, Eintritt und die eingeschalteten Kontaktdaten) oder „Eigene Auswahl“. Der Wert ergibt sich aus den angekreuzten Spalten und wird nicht gespeichert; `?auswahl=kontaktdaten` öffnet den Assistenten mit der zweiten Auswahl. Wer damit JSON oder vCard wählt, liest im nächsten Schritt, dass sich nur XLSX und CSV wieder einlesen lassen. Bei der Mitgliederliste gibt es den Status „Nur aktive Mitglieder“ (Standard), „Nur ausgetretene Mitglieder“ oder „Alle Mitglieder“, bei den Abteilungszugehörigkeiten „Nur heute wirksame“ (Standard), „Nur beendete“ oder „Alle, auch künftige“ (dieselben Werte `active`, `left`, `all`); bei Abteilungszugehörigkeiten und Gruppenmitgliedern nennt der Hinweis, dass sie Gesundheit andeuten können, bei Gruppen, dass Namen Schlüsse zulassen; Gruppen und Gruppenmitglieder haben keinen Filter (Stand heute); die Spalte „Gruppen“ der Mitgliederliste erscheint nur mit `core.groups.read`; Modularten haben keinen Filter. Ein Hinweis nennt, was personenbezogen ist: bei Mitgliedern jede Spalte, bei Rollenzuordnungen die Zuordnung selbst (sie zeigt, wer welche Funktion hat); Rollen nennen keine Personen; bei Vereinsterminen, dass nur Termine für alle kommen und Titel, Orte und Beschreibungen Namen enthalten können; bei Modularten, dass nur kommt, was man im Modul sieht. Die Namen der Spalten einer Modulart kommen aus dem Manifest in der Sprache der Oberfläche (sonst Englisch, dann Deutsch, sonst der Schlüssel); Spalten mit `personal` tragen den Zusatz „personenbezogen“, und ist eine davon gewählt, erscheint der Hinweis „Die Spalte „Notizen“ kann Angaben zu Personen enthalten. Nimm sie nur, wenn du sie brauchst.“
3. **Format:** XLSX („für Excel und LibreOffice“, an erster Stelle und vorgewählt), CSV, JSON, nur bei Mitgliedern vCard und nur bei Vereinsterminen iCalendar („für Kalender-Apps“; wählt man es, kommen Titel, Beginn und Ende zu den Spalten dazu, falls sie fehlen); Texte der Termine und die Regel der Gruppen in der Sprache der Oberfläche (Deutsch, sonst Englisch); bei CSV das Trennzeichen (Semikolon ist in deutscher Oberfläche vorgewählt, sonst Komma). Davor steht eine Zusammenfassung wie „Spalten: Rolle, Vorname und Nachname. Format XLSX“.

**Herunterladen** fragt zuerst den Kern (`/<art>/check`). Antwortet er `502 module_unavailable`, sagt der Assistent „Das Modul ist gerade nicht erreichbar. Versuche es später noch einmal.“ Ist die letzte Bestätigung zu alt, öffnet sich der Dialog „Bitte bestätigen“ (Passkey oder Code); wer abbricht, bleibt im Assistenten, nichts wird heruntergeladen. Danach lädt der Browser die Datei, und ein gespeicherter Stand des Assistenten wird gelöscht.

**Später** speichert Datenart, Schritt und Auswahl für das eigene Konto. Der [Schreibtisch](schreibtisch.md#coreexport) zeigt dann unter „Offene Assistenten“ die Karte „Export fortsetzen“, solange das Konto die Rechte der gespeicherten Art hat; „Weiter“ öffnet Schritt und Auswahl wieder. Darf das Konto die gespeicherte Art nicht mehr exportieren oder listet `/kinds` die Modulart nicht mehr (Modul entfernt oder nicht aktiv), beginnt der Assistent von vorn. **Jetzt nicht** löscht den Stand: im Assistenten führt es zurück zur Verwaltung, auf der Karte des Schreibtischs verschwindet die Karte mit dem Hinweis, dass der Export jederzeit unter „Verwaltung → Export“ zu finden ist.

## Spalten

Vorausgewählte Spalten sind **fett**.

**Mitgliederliste** – mit `lang=de` (im Browser bei deutscher Oberfläche) tragen CSV und XLSX deutsche Überschriften, die der [Import](import.md#felder-und-prüfung) kennt: Vorname, Nachname, Eintritt, Austritt, Status, Mitgliedsnummer, E-Mail, Telefon, Straße, Postleitzahl, Ort, Land, Abteilungen, Gruppen und **VereinOS-Kennung**. Mit `lang=en` oder ohne `lang` stehen dort die Schlüssel der Tabelle, damit Skripte weiterlaufen. Die Überschriften sind Teil des Dateiformats (feste Tabelle in `clubexport`), keine Übersetzung. Zellen, JSON, vCard und Prüfprotokoll sind in jeder Sprache gleich.

| Spalte | Inhalt |
| --- | --- |
| **`given_name`** | Vorname |
| **`family_name`** | Nachname |
| `joined_on` | Eintrittsdatum (`YYYY-MM-DD`) |
| `left_on` | Austrittsdatum, leer (JSON: `null`) ohne Austritt |
| **`status`** | `active` oder `left` am Tag des Exports (ein Austritt in der Zukunft zählt noch als aktiv) |
| `member_number`, `email`, `phone`, `street`, `postal_code`, `city`, `country` | Mitgliedsnummer und Kontaktdaten, leer (JSON: `null`) ohne Wert, Land als Kürzel. Nur, solange der Verein die Angabe [eingeschaltet](mitglieder.md) hat: Sonst nennt `GET /kinds` die Spalte nicht, und ein Download mit ihr antwortet `400` mit `columns: disabled`. Nie vorausgewählt. Der Assistent sagt vor dem Herunterladen, dass die Datei Kontaktdaten enthält und sicher aufbewahrt werden muss. Es genügt `core.members.read` für den ganzen Verein, das dieselben Angaben in der Mitgliederliste zeigt; das Geburtsdatum ist keine Spalte |
| `departments` | Pfade der Abteilungen, in denen das Mitglied heute ist (`Fußball / Jugend`); in XLSX und CSV mit `; ` getrennt, in JSON als Array |
| `groups` | Namen der Gruppen, in denen das Mitglied heute ist (von Hand und aus Regel, nach Name); in XLSX und CSV mit `; ` getrennt, in JSON als Array. Braucht zusätzlich `core.groups.read`: ohne das Recht nennt `GET /kinds` die Spalte nicht, und ein Download mit ihr antwortet `403` mit `rights`. Der Kern rechnet je Seite der Liste einmal (`groups.Service.GroupNamesOf`), nicht je Mitglied |
| `id` | Kennung (UUID), für den erneuten Import; Überschrift „VereinOS-Kennung“ (in älteren Dateien „id“) |

**Abteilungen** – der Baum aus [Abteilungen](abteilungen.md), ohne Personen. Manche Namen lassen dennoch Schlüsse zu (etwa „Rehasport“); der Hinweis im Assistenten sagt das.

| Spalte | Inhalt |
| --- | --- |
| `id` | Abteilungs-ID |
| `key` | Kurzschlüssel |
| `name` | Name |
| `parent_id` | ID der übergeordneten Abteilung, leer (JSON: `null`) oben |
| **`path`** | Pfad von oben, mit ` / ` getrennt |
| **`fee_types`** | Namen der Beitragsarten; in XLSX und CSV mit `; ` getrennt, in JSON als Array |

**Abteilungszugehörigkeiten** – personenbezogen und unter Umständen eine besondere Kategorie (Art. 9 DSGVO). Der Filter `status` wählt nach dem Status der Zugehörigkeit: `active` (Standard) nur heute wirksame, `left` nur beendete (Ende vorbei oder Mitglied ausgetreten), `all` alle, auch künftige.

| Spalte | Inhalt |
| --- | --- |
| `member_id` | Kennung des Mitglieds |
| **`given_name`**, **`family_name`** | Name des Mitglieds |
| `department` | Name der Abteilung |
| **`path`** | Pfad der Abteilung |
| **`fee_type`** | Name der Beitragsart, leer (JSON: `null`) ohne |
| **`started_on`**, **`ended_on`** | Beginn, Ende (leer bzw. `null` ohne Ende) |
| `status` | `current`, `future` oder `past` am Tag des Exports |

**Gruppen** – die [Gruppen](hilfe/de/gruppen.md) mit ihrer Regel und der Zahl ihrer Mitglieder heute. Wie bei Abteilungen können Namen Schlüsse zulassen (etwa „Rehasport“); der Hinweis im Assistenten sagt das. Die Regel kommt in der Sprache `lang` (`de` Standard, `en`; im Browser die Sprache der Oberfläche).

| Spalte | Inhalt |
| --- | --- |
| `id` | Gruppen-ID |
| `key` | Kurzschlüssel |
| **`name`** | Name |
| **`kind`** | `manual` (von Hand) oder `rule` (nach Regel) |
| `rule` | Zeilen der Regel als Text aus Abteilungspfaden: `Fußball (mit Unterabteilungen)`, `Fußball › Kinder` (mit Beitragsart) oder nur der Pfad; in XLSX und CSV mit `; ` getrennt (` / ` trennt schon die Abteilungen eines Pfads), in JSON als Array; leer (JSON: `null`) bei einer Gruppe von Hand |
| **`count`** | Zahl der Mitglieder heute (JSON: Zahl) |

**Gruppenmitglieder** – personenbezogen und über den Gruppennamen unter Umständen eine besondere Kategorie (Art. 9 DSGVO). Eine Zeile je Gruppe und Mitglied, Stand heute, wie die Detailseite einer Gruppe. Ausgetretene sind ab dem Austrittstag in keiner Gruppe; deshalb gibt es keinen Filter `status` (schon `status=` ist ein Fehler).

| Spalte | Inhalt |
| --- | --- |
| `group_id` | Gruppen-ID |
| `group_key` | Kurzschlüssel der Gruppe |
| **`group`** | Name der Gruppe |
| **`source`** | `manual` (von Hand) oder `rule` (aus Regel) |
| `member_id` | Kennung des Mitglieds |
| **`given_name`**, **`family_name`** | Name des Mitglieds |
| `added_at` | Zeitpunkt der Aufnahme in eine Gruppe von Hand (RFC 3339), leer (JSON: `null`) aus Regel |

**Rollen** – wie die Rollen-API: nur die gespeicherten Rechte. Die eingebaute Rolle `admin` hat alle Rechte, ohne sie zu speichern; sie steht mit `builtin` = `true` und leeren `rights` in der Liste.

| Spalte | Inhalt |
| --- | --- |
| `id` | Rollen-ID |
| **`name`** | Name der Rolle |
| `builtin` | `true` für eingebaute Rollen, sonst `false` |
| **`rights`** | gespeicherte Rechte, sortiert; in XLSX und CSV mit Leerzeichen getrennt in einer Zelle, in JSON als Array |

**Rollenzuordnungen** – die Namen kommen über das Konto (`accounts.member_id` → Mitglied). Ein Konto ohne Mitglied (etwa ein Admin-Konto) hat leere Namen und eine leere Kennung des Mitglieds.

| Spalte | Inhalt |
| --- | --- |
| `role_id` | Rollen-ID |
| **`role_name`** | Name der Rolle |
| **`given_name`** | Vorname des Mitglieds hinter dem Konto |
| **`family_name`** | Nachname des Mitglieds hinter dem Konto |
| `member_id` | Kennung des Mitglieds |
| `account_id` | Konto-ID |

**Vereinstermine** – Zeiten in CSV und XLSX in der Vereinszeitzone `Europe/Berlin` als `2026-11-09 18:30`, ganztägig als Datum; `end` ist bei ganztägigen Terminen der **letzte Tag** (inklusiv), nicht der Tag danach wie im Kalender und in iCalendar.

| Spalte | Inhalt |
| --- | --- |
| **`start`** | Beginn (`YYYY-MM-DD HH:MM`, ganztägig `YYYY-MM-DD`) |
| **`end`** | Ende, ganztägig der letzte Tag |
| `all_day` | `true` oder `false` |
| **`title`** | Titel in der gewählten Sprache (`lang`), sonst Englisch, Deutsch oder eine andere |
| **`location`** | Ort, leer ohne Ort |
| `description` | Beschreibung in der gewählten Sprache, leer ohne |
| `url` | Link; ein Pfad des Kerns wird wie im Abo-Link zur absoluten Adresse (`public_url`) |
| `source` | Modul-ID, von dem der Termin kommt |

Nicht gewählte Spalten erscheinen in keinem Format.

## Formate

Alle Formate werden mit der Go-Standardbibliothek geschrieben, seitenweise gelesen (höchstens 500 Mitglieder, Zuordnungen bzw. Termine je Abfrage; Rollen auf einmal, es sind wenige, und je Download nur einmal, auch für die Zahl im Prüfprotokoll) und direkt in die Antwort geschrieben; die ganze Liste liegt nie im Speicher, und auf dem Server bleibt keine Datei. Der Dateiname ist `<art>-YYYY-MM-DD.<endung>` mit `members`, `roles`, `role-assignments` oder `calendar`.

- **XLSX** (`.xlsx`, `application/vnd.openxmlformats-officedocument.spreadsheetml.sheet`): minimales SpreadsheetML (ECMA-376) mit genau fünf Einträgen in fester Reihenfolge: `[Content_Types].xml`, `_rels/.rels`, `xl/workbook.xml`, `xl/_rels/workbook.xml.rels`, `xl/worksheets/sheet1.xml`. Ein Blatt, benannt nach der Datenart; erste Zeile die Spaltenschlüssel in der gewählten Reihenfolge. Geschrieben nur mit `archive/zip` und `encoding/xml`; das Blatt geht Zeile für Zeile in den Zip-Eintrag.
  - **Schutz vor Formeln:** Jede Zelle ist ein Inline-Text (`t="inlineStr"`, `<is><t xml:space="preserve">…</t></is>`), nie eine Formel (`<f>`), Zahl oder ein Datum. `=HYPERLINK(…)`, `-1+1` oder `@SUM(A1)` stehen deshalb als Text in der Zelle, ohne vorangestelltes `'`. Zeichen, die XML nicht erlaubt (etwa U+0001), werden zu U+FFFD.
  - **Reproduzierbar:** Deflate, Änderungszeit aller Einträge 1980-01-01 00:00, kein Zeitstempel, keine Programmversion, keine Dokumenteigenschaften (`docProps`), keine Formatvorlagen, Makros oder externen Bezüge: Gleiche Daten ergeben byte-gleiche Dateien.
- **CSV** (`.csv`, `text/csv; charset=utf-8`): UTF-8 mit Byte Order Mark, damit Excel die Umlaute erkennt; Zeilenende CRLF; Kopfzeile mit den Spaltenschlüsseln in der gewählten Reihenfolge, bei der Mitgliederliste mit `lang=de` mit deutschen Überschriften; Trennzeichen `,` oder `;` (über die Kommandozeile auch Tab). Felder mit Trennzeichen, Anführungszeichen oder Zeilenumbruch werden nach RFC 4180 gequotet. **Schutz vor Formel-Injektion:** Beginnt eine Zelle mit `=`, `+`, `-`, `@`, Tab oder Wagenrücklauf, steht ein `'` davor (aus `=HYPERLINK(…)` wird `'=HYPERLINK(…)`). `builtin` als `true`/`false`.
- **JSON** (`.json`): `{"format":"<name>","exported_at":"<RFC 3339, UTC>","columns":[…],"<liste>":[{…}]}` mit `vereinos.members-export.v1` und `members`, `vereinos.roles-export.v1` und `roles`, `vereinos.role-assignments-export.v1` und `assignments` oder `vereinos.calendar-export.v1` und `events`. Jede Zeile hat genau die gewählten Schlüssel in der Reihenfolge von `columns`; `builtin` und `all_day` sind Wahrheitswerte, `rights` ein Array. Bei Terminen sind `start` und `end` RFC 3339 mit dem Versatz der Vereinszeitzone (`2026-11-09T18:30:00+01:00`), ganztägig Daten wie in CSV (Ende inklusiv); leere `location`, `description` und `url` sind `null`.
- **vCard** (nur Mitglieder, `.vcf`, `text/vcard; charset=utf-8`): vCard 4.0 nach RFC 6350, je Mitglied `BEGIN`, `VERSION:4.0`, `KIND:individual`, `FN`, `N`, `END`; Zeilenende CRLF, `\`, `,`, `;` und Zeilenumbrüche escapt, Zeilen über 75 Oktette gefaltet (ohne ein Zeichen zu teilen). Die Spaltenauswahl gilt hier nicht, die Karte enthält nur den Namen, auch wenn Kontaktdaten gewählt sind. `UID:urn:uuid:<id>` nur, wenn die Spalte `id` gewählt ist.
- **iCalendar** (nur Vereinstermine, `.ics`, `text/calendar; charset=utf-8`): derselbe Schreiber wie der [Abo-Link](kalender.md#kalender-abo) (`calendar/ics.go`, Kopf, Termin und Ende einzeln, damit seitenweise gestreamt wird): RFC 5545, CRLF, gefaltet bei 75 Oktetten, Text escapt, ganztägig `VALUE=DATE` mit exklusivem Ende, sonst UTC. `title`, `start` und `end` sind Pflicht (sonst `400` mit `"columns":"required"`); `DESCRIPTION`, `LOCATION` und `URL` nur, wenn `description`, `location` bzw. `url` gewählt sind; `all_day` und `source` ändern nichts. `UID` ist die zufällige Termin-ID am Host des Kerns wie im Abo; keine Konto-, Mitglieds- oder Personendaten.

## API

Präfix `/api/v1/club-export`, jede Antwort `Cache-Control: no-store`. Ohne Anmeldung `401 unauthenticated`, ohne Recht `403 forbidden`.

| Endpunkt | Recht | Antwort |
| --- | --- | --- |
| `GET /members?format=&columns=&status=&lang=&sep=` | `core.members.read` | Die Datei mit `Content-Disposition: attachment; filename="members-YYYY-MM-DD.<xlsx\|csv\|json\|vcf>"`, `X-Content-Type-Options: nosniff` und `Content-Security-Policy: sandbox`. Braucht eine frisch bestätigte Sitzung, sonst `403 reauth_required`. |
| `GET /roles?format=&columns=&sep=` | `core.roles.read` | Ebenso, `roles-YYYY-MM-DD.<xlsx\|csv\|json>` |
| `GET /role-assignments?format=&columns=&sep=` | `core.roles.read` und `core.members.read` | Ebenso, `role-assignments-YYYY-MM-DD.<xlsx\|csv\|json>` |
| `GET /calendar?format=&columns=&lang=&sep=` | keines | Ebenso, `calendar-YYYY-MM-DD.<xlsx\|csv\|json\|ics>` |
| `GET /<modul>.<art>?format=&columns=&sep=` | `right` aus dem Manifest | Ebenso, `<modul>.<art>-YYYY-MM-DD.<xlsx\|csv\|json>`; `502 module_unavailable`, wenn das Modul die erste Seite nicht liefert ([Moduldaten](#moduldaten)). Eine unbekannte Modulart ist `404 not_found`. |
| `GET /kinds` | angemeldet (nicht frisch) | Die Arten, die das Konto exportieren darf: `{"kinds":[{"key","path","columns","preselected","formats","status","lang"}],"wizard":true\|false}` in der Reihenfolge oben, danach die Modularten aktiver Module mit zusätzlich `module`, `module_name`, `name`, `column_names` und `personal`. `wizard` sagt, ob das Konto den Assistenten öffnen darf (Regel wie bei `/wizard`). Der Assistent und die Kommandozeile nehmen daraus Arten, Vorauswahl und Prüfung. |
| `GET /<art>/check?…` | wie die Art | Dieselbe Prüfung ohne Daten: `204`. Die Seite fragt hier zuerst, damit der Bestätigungsdialog vor dem Download kommt. Ebenfalls nur in frischer Sitzung. |
| `GET /wizard` | alle Rechte mindestens einer Art mit Recht: einer Kern-Art (`core.members.read` oder `core.roles.read`) oder einer Modulart eines aktiven Moduls; die Vereinstermine allein genügen nicht | Der gespeicherte Stand des eigenen Kontos oder `null` (`200`) |
| `PUT /wizard` | ebenso | Stand speichern: `{"kind":"members\|roles\|role_assignments\|calendar\|<modul>.<art>","step":0–2,"columns":[…],"status":"active\|left\|all","format":"xlsx\|csv\|json\|vcard\|ics","sep":",\|;"}`, `200` mit dem Gespeicherten. `columns` und `format` müssen zur Art passen; `status` und `sep` bleiben bei jeder Art gespeichert. Nur `application/json` (sonst `415`), höchstens 2 KB (sonst `400 too_large`), unbekannte Felder `400 invalid_body`, ungültige Werte `400 invalid` mit Feldcodes. `columns` darf leer sein. Stände aus der Zeit vor Rollen und XLSX bleiben gültig. |
| `DELETE /wizard` | ebenso | Stand löschen, `204` (auch ohne Stand) |

Parameter des Downloads: `format` (Pflicht, eines der Formate der Art), `columns` (Pflicht, mit Komma getrennt, jede Spalte der Art und nur einmal), `status` (nur bei `/members`: `active` Standard, `left`, `all`; bei den anderen Arten ist schon `status=` ein Fehler), `lang` (nur bei `/calendar` und `/groups`: `de` Standard, `en`; bei `/members` für die Überschriften in CSV und XLSX: `de` oder `en`, ohne Angabe die Schlüssel; sonst ist schon `lang=` ein Fehler), `sep` (`,` Standard, `;` als `%3B`, Tab als `%09`). Jeder Parameter höchstens einmal. Fehler antworten `400 {"error":"invalid","fields":{"<parameter>":"required\|unknown\|empty\|duplicate\|repeated"}}`, nie mit den abgelehnten Werten und nie mit `500`; eine Query, die sich nicht lesen lässt (etwa ein unkodiertes `;`), mit `"query":"invalid"`, damit kein Parameter stillschweigend wegfällt.

## Prüfprotokoll und Logs

Jeder Download schreibt **vor** dem ersten Byte genau einen Eintrag mit der Aktion der Art (Auslöser `user/<konto-id>`, kein Ziel, Details `format`, `columns` und `count` = Zahl der Zeilen zu diesem Zeitpunkt; bei Mitgliedern und Abteilungszugehörigkeiten zusätzlich `status`, bei Modularten `export.module` mit zusätzlich `module` und `kind` und `count` = `total` der ersten Seite). Zellwerte und das Subject stehen nie darin. Ohne Eintrag kein Export. Namen, Mitglieds- und Konto-IDs, Titel und Orte von Terminen stehen nie in den Details; `check` schreibt nichts. Siehe [Prüfprotokoll](datenschutz/pruefprotokoll.md).

Logs nennen bei einem abgebrochenen Download nur Art, Format, Stufe (`read` oder `write`), bei Modularten einen Grund (`status`, `invalid`, `too_many_rows`, `too_many_pages`, `repeated_cursor` …) und ob die Verbindung abbrach, nie Namen, IDs, Termintitel oder Dateiinhalte. Bricht das Lesen mitten im Export ab, bricht der Kern die Verbindung ab, damit der Browser einen Fehler zeigt statt einer scheinbar vollständigen Liste.

## Kommandozeile: `vos export`

```sh
vos export members|roles|role-assignments|departments|department-memberships|groups|group-members|calendar|<modul>.<art> [--format xlsx|csv|json|vcard|ics] [--columns a,b] \
  [--status active|left|all] [--sep ',' | ';' | tab] [--lang de|en] [--out <datei>]
vos export members --format xlsx --out mitglieder.xlsx
vos export calendar --format ics --lang de --out jahresplan.ics
vos export members --lang de --columns id,given_name,family_name,joined_on,email --out mitglieder.csv   # deutsche Überschriften
vos export group-members --format xlsx --out gruppen.xlsx
vos export imkerei.hives --format csv --columns apiary,name --out voelker.csv
```

Dieselben Arten, Formate, Spalten und Schutzregeln wie im Browser; der Kern entscheidet. `--format` ist ohne Angabe `csv`, ohne `--columns` gilt die Vorauswahl der Art aus `GET /kinds`. Die Arten selbst kommen aus `GET /kinds`, also auch die der Module (`imkerei.hives`); eine Art, die dort fehlt (unbekannt oder ohne Recht), beendet `vos` mit Exit 2 und nennt die verfügbaren. Unbekannte Werte (Format, Status, Sprache, Trennzeichen) beendet `vos` mit Exit 2, bevor es den Kern fragt; was erst die Liste der Arten sagt (Format, Spalte, `--status` oder `--lang` passt nicht zur Art), ebenfalls mit Exit 2 vor dem Download. Lehnt der Kern ab (`400`), endet `vos` mit Exit 1 und nennt Feld und Code, etwa `invalid input (columns: required)`. Braucht der Kern eine frische Bestätigung, fragt `vos` nach einem Code der Authenticator-App wie bei `vos roles assign`.

Ohne `--out` geht die Datei nach stdout; XLSX auf ein Terminal verweigert `vos` (Exit 2, Hinweis auf `--out`). `--out` legt die Datei neu an, nur für den Besitzer lesbar (`0600`), und überschreibt nie (eine vorhandene Datei: Exit 1, ohne den Kern zu fragen). Bricht der Download ab (Netz, Kern, Strg+C), löscht `vos` die angefangene Datei. Die Antwort wird gestreamt, nicht im Speicher gesammelt; Fehlermeldungen nennen keine Inhalte. Siehe auch [Kommandozeile](cli.md).

## Technik

Paket `core/internal/clubexport` (Datenarten, Prüfung, Schreiber mit `xlsx.go`, Assistenten-Stand, API, Schreibtisch-Quelle). Rollen und Zuordnungen liest es über ein schmales Interface aus `roles.Service`: `ListRoles`, `ListAssignments(limit, offset)` (eine Abfrage mit Join auf Konten und Mitglieder, ohne `auth` oder `members` zu importieren) und `CountAssignments`. Die Vereinstermine liest es ebenso über ein Interface aus `calendar.Service`: `ClubEvents(konto, seitengröße, fn)` (zeitgebundene und ganztägige Termine je seitenweise gelesen und nach Beginn zusammengeführt), `CountClubEvents`, `NewICS` (der Schreiber des Abo-Links) und `Location` (Vereinszeitzone). Gruppen liest es über `groups.Service` (`List`, `Counts`, `Members`, `GroupNamesOf`, `Today`); ohne diese Quelle fehlen die Gruppenarten und die Spalte `groups` bleibt leer. Die Modularten kommen aus den Manifesten der registrierten Module (`clubExportModules` in der Verdrahtung), die Seiten holt `modcall.ClubExportTarget` mit Aufruf-Token (`modules.go`), geprüft mit `vosconform.ValidateClubExport`. Die Kommandozeile steht in `core/cmd/vos/export.go`. Verdrahtung in `core/cmd/vos-core/clubexport_wiring.go`, Tabelle `export_wizard` (Migration `0032_export_wizard.sql`; der Stand ist JSON, die neuen Arten und die Modularten brauchen keine Migration; ein Stand mit einer Modulart, deren Modul entfernt wurde, gilt als ungültig und wird beim Lesen gelöscht, der Assistent beginnt von vorn und die Karte auf dem Schreibtisch verschwindet), Oberfläche `web/app/src/pages/admin-export.tsx` mit `lib/club-export.ts`; den Zugang (Route, Kontomenü, Kachel) bestimmt `components/export-access.tsx` (`useExportAccess`). Kein neues Recht und keine neue Abhängigkeit.

## Später

Zeitraumfilter (`from`/`to`) für Termine in API, Assistent und Kommandozeile, Rollentermine je Rolle für Konten mit `core.roles.read`, der Assistent für Konten, die nur das Recht einer Modulart haben (heute öffnen ihn nur `core.members.read` und `core.roles.read`; `vos export imkerei.hives` geht auch ohne), das Bestandsbuch der Imkerei als zweite Modulart, übersetzte Statuswerte der Völkerliste, Filter je Modulart, vereinsweite Exporte von Moduldaten mit eigenem Admin-Recht, ein eigenes Recht zum Exportieren, XLSX-Formatierung (fette, fixierte Kopfzeile, Spaltenbreiten), Kontaktfelder in der vCard.
