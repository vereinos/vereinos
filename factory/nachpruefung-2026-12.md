# Nachprüfung der automatisch gemergten Jobs (Dezember 2026)

Stand: 2026-12-08. Quelle: Abschnitt „Nachträglich prüfen“ in `factory/backlog.md`, die 19 offenen Zeilen (Merges vom 2026-12-02 bis 2026-12-08).

So ist die Datei gedacht, wie bei `factory/nachpruefung.md`:

- Die Pakete sind nach Risiko sortiert, das höchste zuerst. Jede Zeile steht in genau einem Paket.
- Der Maintainer entscheidet je Paket: **pauschal abhaken**, **kurz ansehen** oder **genau prüfen**. Die Empfehlung ist ein Vorschlag.
- Die Prüffragen lassen sich mit Ja oder Nein beantworten. Ein „Nein“ wird eine neue Zeile im Backlog.
- Anders als am 2026-12-02 stützt sich diese Datei nicht nur auf die Backlog-Zeilen. Gelesen wurden je Merge-Commit `git diff --stat`, alle neuen Migrationen und die Security-Reviews; bei Rechten und Deployment auch Teile von Diff, Spezifikation und Build-Bericht.
- Alle 19 Jobs hatten am Ende ein Security- und ein Code-Review mit „OK“. Zwei Jobs brauchten dafür eine zweite Runde wegen eines Befunds „mittel“ (Import alter Kassenbücher; Katalog-Signatur im Kern-Sammeljob). Beide Befunde sind behoben.

## Was für alle Pakete gilt

- **Migrationen:** Es gibt 7 neue Migrationen: Finanzen 0028–0031, Beiträge 0010, Kern 0054 und 0055. Alle legen nur Tabellen, Spalten oder Trigger an oder ersetzen einen Trigger durch eine strengere Fassung. Keine Migration löscht oder ändert vorhandene Daten. Rückgängig machen lassen sie sich nicht, wie alle Migrationen in VereinOS. Bei diesen sieben gehen dabei aber keine Daten verloren.
- **Neue Personenangaben:** Nur zwei Jobs speichern eine neue Kennung einer Person (`disconnected_by_sub` in Finanzen 0029, `created_by_sub` in Finanzen 0031). Beide stehen in Export, Löschung und Verarbeitungsverzeichnis.

## Übersicht

| Nr. | Paket | Zeilen | Empfehlung |
|---|---|---|---|
| 1 | Community Store und Rückbau von Modul-Updates (Kern, Supervisor) | 2 | genau prüfen |
| 2 | Finanzen: wer darf was, und was ändert sich beim Update | 4 | kurz ansehen, eine Probe auf der VM |
| 3 | Finanzen: Prüfbericht, Prüfhinweise und Import alter Kassenbücher | 5 | kurz ansehen (Hinweistext R16 lesen) |
| 4 | Release-Vorbereitung: Sammeljobs, Paket, Katalog-Signatur, Backup | 6 | pauschal abhaken, 2 Punkte zur Kenntnis |
| 5 | Oberfläche der Modulseite | 2 | pauschal abhaken, beim VM-Test mit ansehen |
| | **Summe** | **19** | |

## Paket 1: Community Store und Rückbau von Modul-Updates (2 Zeilen)

**Was sich geändert hat.** Die Verwaltung kann jetzt im Browser fremde Modul-Anbieter eintragen: Kurzname, Adresse des Katalogs und öffentlicher Schlüssel. Der Kern holt deren signierte Kataloge regelmäßig ab, der Supervisor prüft die Signatur und merkt sich den Schlüssel. Außerdem lässt sich ein Modul-Update im Browser zurücknehmen („Rückbau“), wahlweise mit den Daten von vor dem Update. Damit das geht, bleibt der Schnappschuss vor einem Update jetzt 7 Tage liegen statt nur wenige Minuten.

**Warum es wichtig ist.** Ein eingetragener Anbieter ist ein neuer Vertrauensanker. Wer Anbieter eintragen darf, darf fremden Code in den Verein holen. Die Entscheidung vom 2026-12-07 nimmt bewusst in Kauf, dass ein übernommener Kern einen Anbieter eintragen kann. Schutz bieten: Passkey-Bestätigung, kein Eintrag aus dem Web-Terminal, Prüfprotokoll vor dem Supervisor-Aufruf und eine Mitteilung an alle mit `core.modules.manage`. Ein Anbieter darf nicht `vereinos…` heißen. Sein Modul mit gleicher Kennung verdrängt das Modul von VereinOS nicht. Kataloge kommen nur über https und nie aus privaten oder lokalen Netzen; ein Katalog im eigenen Vereinsnetz geht also nicht.

Beim Rückbau mit Daten gehen alle Eingaben im Modul seit dem Update verloren. Löschungen von Mitgliedern und Konten seit dem Update holt der Kern danach im Hintergrund nach. Läuft der Rückbau über die Kommandozeile (`update --rollback --yes`), muss die Administration diese Löschungen selbst nachholen, wie nach einem Restore. Der Schnappschuss enthält personenbezogene Daten und liegt jetzt 7 Tage (höchstens 8) auf dem Server. Das steht im Verarbeitungsverzeichnis.

Migrationen: Kern 0054 (`module_publishers`, ohne Personenbezug) und 0055 (`module_update_consents.erase_since`). Beide nur hinzufügend.

**Prüffragen**

1. Bleibt es bei der Entscheidung vom 2026-12-07, dass ein übernommener Kern einen Anbieter eintragen kann, solange Prüfprotokoll und Mitteilung das sichtbar machen? (Ja/Nein)
2. Auf der VM ausprobieren: Ein Modul aktualisieren, darin etwas eingeben, dann im Browser „Rückbau mit Daten“ wählen. Sagt der Dialog deutlich, dass die Eingabe seit dem Update verloren geht, und ist sie danach wirklich weg? (Ja/Nein)
3. Sind 7 Tage Aufbewahrung des Schnappschusses vor dem Update für den Verein in Ordnung? (Ja/Nein)

**Empfehlung: genau prüfen.** Es sind nur 2 Zeilen, aber sie berühren die Lieferkette, die Rechte der Verwaltung und personenbezogene Daten zugleich. Die Reviews fanden 4 Befunde „niedrig“, alle behoben. Die Grundsatzfrage in Prüffrage 1 kann aber nur der Maintainer beantworten.

### Alle Zeilen des Pakets

- Kern Community Store Stufe 1 – `7b97d261`
- Community Store Rückbau im Browser – `b11c9d3c`

## Paket 2: Finanzen: wer darf was, und was ändert sich beim Update (4 Zeilen)

**Was sich geändert hat.** Wer eine Vier-Augen-Freigabe bestätigt oder ablehnt, braucht jetzt zusätzlich das Leserecht der Kasse. Vorher konnte eine Teilkasse mit „Bestätigen“ über die Schnittstelle jede Freigabe bestätigen. Die Freigabe-Kennung im Eingangskorb sieht nur noch, wer freigeben dürfte. Eine geschlossene Barkasse nimmt kein Storno mehr an, auch nicht für alte Buchungen; man muss sie erst wieder aktivieren. Eine Quelle im Eingangskorb (z. B. Beiträge) lässt sich trennen, solange nichts davon gebucht oder verknüpft ist.

**Was beim Update passiert.**

- **Leserecht (`33bf06fd`):** Rollen mit „Bestätigen“ ohne „Lesen“ können nach dem Update nicht mehr bestätigen. Das Modul repariert das nicht selbst. Die betroffene Person sieht eine Erklärseite, wer die Kasse einrichtet, sieht eine Hinweiskarte. Repariert wird im Rollen-Editor des Kerns. In einem kleinen Verein kann das Vier-Augen-Verfahren stehen bleiben, bis jemand die Rolle anpasst.
- **Storno bei geschlossener Kasse (`ec8a1000`, Migration 0030):** Der Trigger gilt nur für neue Buchungen, alte Stornos bleiben. Die Regel ist breiter als im Titel: Der Orchestrator hat sie auf jedes Storno einer Buchung dieser Kasse erweitert. Unter Vier-Augen braucht man dann zwei Freigaben (Aktivieren und Storno).
- **Quelle trennen (`e40d8ca5`, Migration 0029):** Offene Vorschläge der Quelle werden beim Trennen auf „ignoriert“ gesetzt. Neu gespeichert wird, wer getrennt hat (`disconnected_by_sub`), nur solange die Quelle getrennt bleibt. Trennen braucht „Lesen“ und „Buchen“, aber keine zweite Person. Das Abstimmungsurteil zeigt dann nie „passt“, sondern „unvollständig“.
- `f7b26dac` ändert nur, wer ein Feld sieht. Ohne Migration.

**Prüffragen**

1. Auf der VM ausprobieren: Gibt es eine Rolle mit „Bestätigen“ ohne „Lesen“, und erscheinen nach dem Update Erklärseite und Hinweiskarte? Lässt sich die Rolle im Rollen-Editor in einem Schritt reparieren? (Ja/Nein)
2. Ist es gewollt, dass eine geschlossene Kasse auch kein Storno einer alten Buchung annimmt, also die vom Orchestrator erweiterte Regel? (Ja/Nein)
3. Ist es in Ordnung, dass eine Person allein eine Quelle trennen kann? Sichtbar bleibt das über Prüfprotokoll, die Karte „Getrennt seit …“ und das Urteil „unvollständig“. (Ja/Nein)

**Empfehlung: kurz ansehen, Prüffrage 1 auf der VM.** Die Technik ist unauffällig: Alle vier Security-Reviews haben keinen Befund. Aber `33bf06fd` ändert das Verhalten bestehender Installationen, und zwei Regeln hat nicht der Maintainer selbst getroffen.

### Alle Zeilen des Pakets

- Finanzen Vier-Augen: Bestätigen nur mit Leserecht – `33bf06fd`
- Finanzen: Freigabe-Kennung im Eingangskorb nur mit Freigabe-Recht – `f7b26dac`
- Finanzen F3a-v: Storno bei geschlossener Kasse sperren – `ec8a1000`
- Finanzen F8-ii-d: Eingangskorb Quelle trennen – `e40d8ca5`

## Paket 3: Finanzen: Prüfbericht, Prüfhinweise und Import alter Kassenbücher (5 Zeilen)

**Was sich geändert hat.** Ein altes Excel-Kassenbuch lässt sich als CSV einlesen. Erst kommt eine Vorschau, dann wird alles oder nichts übernommen, und nur wenn der Endbestand je Konto aufgeht. Die Kassenprüfung kann den Stand der Abstimmung mit dem Eingangskorb im Prüfbericht festhalten (Aufbewahrung 10 Jahre). Außerdem zeigt sie „Zur Durchsicht“-Hinweise für auffällige Differenzen. Die Hinweise werden nur berechnet und erscheinen nicht im gedruckten Bericht. Der fünfte Job repariert vor allem Tests, dazu die Fokusführung nach Dialogen.

**Worauf es ankommt.**

- **Import (`c4ada459`, `c4660c12`, Migration 0031):** Gespeichert werden nur die Prüfsumme der Datei, Zahlen und wer importiert hat, nie die Datei selbst. Ein Import mit bis zu 5 000 Zeilen braucht keine zweite Person, auch nicht unter Vier-Augen; das gilt genauso für Buchungen von Hand. Ein falscher Import lässt sich nur mit einem Storno je Buchung zurücknehmen, unter Vier-Augen jedes mit eigener Freigabe. Ein Sammelstorno gibt es nicht.
- Der Hinweistext R16 („Der Import ist eine Abschrift … Excel bleibt Grundaufzeichnung … 10 Jahre aufbewahren“) ist ausdrücklich vorläufig und soll vom Menschen geprüft werden. Vorschlag in `docs/finanzen-verfahren.md` §18. Das Muster-Kassenbuch in den Tests hat die Fabrik erfunden.
- Der Entwurf der Zuordnung bleibt nach dem Abmelden im selben Browser-Tab (`sessionStorage`). Er enthält alte Konto- und Kategorietexte, aber keine Buchungstexte oder Beträge. An einem geteilten Vereinsrechner könnte die nächste Person diese Texte sehen.
- **Abstimmung im Prüfbericht (`2c123e2c`, Migration 0028):** Gespeichert wird ohne Personenkennung; wer festgehalten hat, steht nur im Prüfprotokoll. Ab dem Prüfentwurf lässt sich der Stand nicht mehr ändern.

**Prüffragen**

1. Ist der Hinweistext R16 so richtig, oder soll ihn jemand mit Steuer- oder Vereinsrecht-Wissen umformulieren? (Ja = so lassen)
2. Ist es in Ordnung, dass ein falscher Import nur über viele Einzel-Stornos zurückgeht, oder soll der Sammelstorno vor dem nächsten Release kommen? (Ja = so lassen)
3. Auf der VM ausprobieren: Eine kleine CSV mit falschem Endbestand importieren. Lehnt die Übernahme ab und sagt verständlich, welches Konto nicht aufgeht? (Ja/Nein)

**Empfehlung: kurz ansehen.** Die Migrationen fügen nur hinzu, Vier-Augen wird nicht umgangen. Den Befund „mittel“ zur Last bei parallelen Vorschauen hat Runde 2 behoben (ein Import zur Zeit, sonst sofort `429`). Offen ist vor allem der Wortlaut R16, und den kann nur ein Mensch freigeben. Den Entwurf im `sessionStorage` könnte ein kleiner Folgejob beim Abmelden löschen; das hat das Security-Review vorgeschlagen.

### Alle Zeilen des Pakets

- Finanzen F8-iv-b: Stand der Abstimmung im Prüfbericht festhalten – `2c123e2c`
- Finanzen Kassenprüfung: Prüfhinweis „Zur Durchsicht“ – `65c0933c`
- Finanzen F1c: Import Altbestand aus CSV – `c4ada459`
- Finanzen F2b-ii Oberfläche Import – `c4660c12`
- Wacklige Tests (Sammeljob 2) – `eabe3498`

## Paket 4: Release-Vorbereitung: Sammeljobs, Paket, Katalog-Signatur, Backup (6 Zeilen)

**Was sich geändert hat.** Kleine Korrekturen vor dem Release in Beiträge, Spenden und Kern. Dazu kommen die Freigabe von Finanzen für das Paket, ein strengeres Skript zum Signieren des Katalogs und ein robusterer Stopp eines Moduls vor dem nächtlichen Backup.

**Worauf es ankommt.**

- **Beiträge (`d4dccf4b`, Migration 0010):** Bisher konnte nach mehrfachem Wechsel der Gläubiger-ID die falsche alte ID in die nächste Lastschriftdatei kommen. Das ist behoben. Alte Einzugsläufe bekommen `NULL` und laufen wie bisher. Der Rücklastschrift-Dialog zeigt jetzt weniger Daten als vorher (nur die Mitglieder des Postens). Der Banktest vor dem ersten echten Einzug bleibt Pflicht.
- **Spenden (`4df74716`):** Der Jahreslauf hat ein Zeitbudget von 20 s. Das Verarbeitungsverzeichnis nennt jetzt bei 7 Datenarten, wer sie liest. Keine Migration.
- **Kern (`8db0cb47`):** Der Wiederholschutz für Benachrichtigungen gilt jetzt je Empfänger und wird nur als Hash gespeichert. **Beim Update kann eine Benachrichtigung einmalig doppelt ankommen.** Das Signier-Skript bricht bei einem teilweisen Git-Klon ab. Das schützt den Release-Schlüssel und war der Befund „mittel“, behoben in Runde 2.
- **Release (`9f4666cc`, `53feb290`):** Finanzen ist jetzt im Paket. **Kerne der Version 2026.11.14 bekommen Beiträge, Finanzen und Spenden nicht über den signierten Katalog**, weil die Manifeste das neue Feld `group` nutzen. Wer so einen Kern hat, muss erst den Kern aktualisieren. Ein doppelt gepinntes Modul lässt das Signieren jetzt abbrechen.
- **Backup (`543ef2d4`):** Der Supervisor wartet bis zu 30 s, bis das Modul wirklich steht, schickt nach 15 s den Stopp noch einmal und meldet sonst einen klaren Fehler. Er sichert also kein laufendes Modul mehr.

**Prüffragen**

1. Ist bekannt und in den Release-Notizen erwähnt, dass Installationen mit Kern 2026.11.14 die drei Finanzmodule erst nach dem Kern-Update sehen? (Ja/Nein)
2. Ist eine einmalig doppelte Benachrichtigung beim Update hinnehmbar? (Ja/Nein)

**Empfehlung: pauschal abhaken, nachdem die zwei Punkte zur Kenntnis genommen sind.** Es sind Fehlerbehebungen mit kleinen, hinzufügenden Änderungen. Die Reviews sind sauber, und ein Teil davon fällt beim VM-Test des Releases ohnehin auf.

### Alle Zeilen des Pakets

- Beiträge Sammeljob vor dem Release – `d4dccf4b`
- Spenden Sammeljob vor dem Release – `4df74716`
- Kern Sammeljob vor dem Release – `8db0cb47`
- Release vorbereiten – `9f4666cc`
- Kern Test reparieren: catalogsign floor_tag – `53feb290`
- Supervisor: Backup-Stopp robust – `543ef2d4`

## Paket 5: Oberfläche der Modulseite (2 Zeilen)

**Was sich geändert hat.** Die Modulseite hat jetzt Reiter (Installiert, Hinzufügen, Updates) und eine Detailseite je Modul. Ein Assistent führt durch die Installation, mit Schritten und nächsten Aufgaben am Ende. „Alle Module sichern“ liegt jetzt auf der Seite Datensicherung. Rechte und Passkey-Abfrage sind unverändert. Neu sind nur Daten im Browser: der Stand des Assistenten im `sessionStorage`, an das Konto gebunden und beim Abmelden gelöscht, und Modulkennungen im `localStorage`. Keine Server-Änderung, keine Migration.

**Prüffrage**

1. Auf der VM ausprobieren: Ein Modul mit dem Assistenten installieren. Kommt man ohne Hilfe durch, und nennt der Rückfragetext bei „Alle Module sichern“ nicht mehr „SQLite/PostgreSQL“? (Laut Backlog-Zeile steht das dort noch.) (Ja/Nein)

**Empfehlung: pauschal abhaken.** Es geht nur um die Oberfläche, ohne neue Rechte und ohne Serverdaten. Die Prüffrage lässt sich beim nächsten VM-Test nebenbei klären.

### Alle Zeilen des Pakets

- Kern Modulseite gliedern – `420420ae`
- Kern Installations-Assistent – `67577a38`
