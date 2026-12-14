# Prüfjob Kleinkram vor 2026.12.0: Imkerei, Chat, Oberfläche allgemein, Tests/Fabrik

Stand: main bei 322399f2, geprüft am 2026-12-07. Nur gelesen, nichts geändert.
Maßstab: (a) falsche Zahlen oder Aussagen, (b) Sicherheit/Datenschutz, (c) echte Bedienblockade; bei Tests/Fabrik nur, was ein Release-Problem verdecken kann.

## Release-relevant (besteht noch)

Aus den geprüften Listen-Einträgen bleibt **kein** Punkt, der den Maßstab erfüllt. Zwei Beifunde aus der Prüfung (sie stehen in keiner Liste) erfüllen (a):

1. **Imkerei, (a), Beifund:** Der README-Einleitungsabsatz sagt „Noch nicht für den Produktivbetrieb gedacht: Das Backup von SQLite-Modulen fehlt noch.“ Das stimmt nicht mehr: Der Supervisor sichert SQLite-Module (`core/internal/supervisor/backup_sqlite.go`, `docs/backup.md:6` und `:136`). Im selben Absatz steht außerdem, Diagramme und die Bestandsbuch-Tabelle in der Oberfläche „folgen“ noch; beides ist gemergt (`web/imkerei/src/charts.test.tsx`, `medicine-records.test.tsx`).
   - Fundstelle: `modules/imkerei/README.md:9` (Satzende)
   - Aufwand: unter 15 Minuten, nur Doku
   - Vorschlag: beide Sätze streichen oder auf den Stand bringen, bei der nächsten Imkerei-Änderung oder direkt vor dem Release
2. **Chat, (a), Beifund:** Unter „Grenzen“ steht „die Ungelesen-Summe in der oberen Leiste kommt mit Teil 3b-ii“. Die Summe wird aber schon gemeldet (`core.counters.write`, beschrieben in `docs/datenschutz/chat.md:46`).
   - Fundstelle: `modules/chat/README.md:305`
   - Aufwand: unter 5 Minuten, nur Doku
   - Vorschlag: den Halbsatz streichen

Beide Stellen stehen nur in der Entwickler-Doku (README), nicht in der Hilfe für Mitglieder. Deshalb liegen sie knapp über der Grenze.

## Release-relevant, aber schon erledigt

- **Imkerei (ideen.md Z. 122), (c):** „Konto nur mit imkerei.verkauf bekommt /api/me 403“. Erledigt: `GET /api/me` lässt Lesen, Helfen und Verkauf zu (`modules/imkerei/internal/api/server.go:307`).
- **Imkerei (ideen.md Z. 122), (c):** „clientId-Wiederholung vor der 14-Tage-Datumsprüfung (Offline-Retry bekommt 400)“. Erledigt: Der clientId-Abgleich läuft vor `checkSale`, eine späte Wiederholung findet den Verkauf (`modules/imkerei/internal/store/sales.go:531-549`).
- **Imkerei (Gruppe C, Z. 217), (a):** „Ende der Wartezeit als Datum + n·24 h (1 h Abweichung über die Zeitumstellung)“. Erledigt: Gerechnet wird in Kalendertagen der Vereinszone (`modules/imkerei/internal/store/withdrawal.go:36-50`, `AddDate` auf `civilDay`).
- **Imkerei (Gruppe C, Z. 225), (a):** „DATEV Spalte 121 Bezeichnung prüfen“. Die Kopfzeile heißt richtig „Abrechnungsreferenz“ (`modules/imkerei/internal/datev/datev.go:72`).
- **Imkerei (Gruppe C, Z. 228), (c):** „Oberfläche verlinkt die Hilfeseite imkerei-wanderung“. Die Seite gibt es, und sie ist registriert (`docs/hilfe/de/imkerei-wanderung.md`, `web/app/src/lib/help.ts:15`).
- **Imkerei (Gruppe C, Z. 218), (c)/Datenverlust:** „Abmelden mit wartenden Einträgen“. Der Hinweis auf der Startseite ist eingebaut, die Einträge bleiben erhalten (`modules/imkerei/README.md:316`). Offen ist nur die echte Rückfrage, und dafür fehlt im SDK das Abmelde-Ereignis.
- **Tests (ideen.md Z. 136):** „Reporter zählt test.fail auch, wenn der Test an einer Vorbedingung scheitert“. Entschärft: `knownBug` setzt `test.fail` erst direkt vor dem gemeinten expect (`web/e2e/flows/finanzen-vorjahr/known.ts:3-10`). Ein leerer Test gilt als rot (`web/e2e/src/report.ts:115`). Derzeit ruft kein Ablauf `knownBug` auf.
- **Browserprüfung (Gruppe C, Z. 255):** „Ab etwa 25 roten Abläufen schneidet `slice` Fuß, Summe und rote Zeilen ab“. Erledigt: Die kompakte Tabelle kürzt jetzt auf „… und N weitere nicht grüne Abläufe, siehe report.json“, und Kopfzeile und Exit-Code bleiben (`web/e2e/src/report.ts:540-555`).

## Grenzfälle (nicht release-relevant, kurz begründet)

- **Imkerei Gebinde (Z. 120): g↔kg wird beim Einheitenwechsel nicht umgerechnet** (`web/imkerei/src/pages/honey/jar-types.tsx:66,144`). Zahl und Einheit stehen sichtbar nebeneinander, und Werte außerhalb von 10 g bis 40 kg lehnt die Prüfung ab. Das ist Komfort, keine stille Falschzahl.
- **Imkerei W3 (Z. 227): „Aufgaben angelegt“ auch ohne neue Aufgaben** (`web/imkerei/src/pages/harvest/harvest-detail.tsx:563`). Die Aufgaben gibt es dann schon (`EnsureTask`), und der Satz „Du findest sie auf ‚Heute‘“ stimmt. Das ist Wortlaut.
- **Imkerei W2 (Z. 226): Fingerabdruck ändert sich bei neuen Feldern (altes Duplikat → 409).** Das tritt nur auf, wenn eine Antwort verloren geht und zwischen zwei Versuchen ein Modul-Update kommt. Die Warteschlange zeigt dann einen Konflikt. Ein doppelter Eintrag entsteht nur, wenn jemand „Neu erfassen“ wählt. Sehr selten, und es wird sichtbar.
- **Imkerei Belege/Verkauf (Z. 122): „Belege an Verkaufs-Lagerbewegungen erlauben oder sperren“.** Das ist eine Entscheidung, kein belegter Fehler.
- **Imkerei Preis-Assistent (Z. 123): „Später/Jetzt nicht“ verwirft ungespeicherte Preise ohne Warnung.** Getippte Eingaben gehen verloren, gespeicherte Daten nicht. Komfort.
- **Imkerei (Z. 221): `revertFrames` stellt die Verteilung auf die Zargen nicht wieder her.** Die Summe stimmt (`modules/imkerei/README.md:371`), nur die Aufteilung kann abweichen. Das braucht eine Migration und eine Entscheidung.
- **Imkerei rechtlich (Backlog Z. 607/608): Tierärztin/Tierarzt (Art. 108 Abs. 2 lit. g) wird nicht erfasst, § 8 TAMG ist ungeprüft.** Das ist offen dokumentiert, und Druck und CSV haben eine leere Spalte (`modules/imkerei/README.md:428,459`). Hilfe und Oberfläche behaupten nirgends Vollständigkeit. Die Prüfung muss ein Mensch machen; das ist kein Code-Fehler.
- **Chat (Gruppe C, Z. 208): Stream endet nach dem Abmelden erst beim nächsten Herzschlag (≤ 20 s).** Die Seite schließt den Stream beim Abmelden selbst. Die Restzeit ist dokumentiert (`modules/chat/README.md:78,305`, `modules/chat/internal/api/api.go:161`).
- **Chat (Gruppe C, Z. 210): EXIF wird nicht entfernt.** Das berührt (b), ist aber offengelegt: Im Eingabefeld steht ein Hinweis, sobald ein Bild dabei ist (`web/chat/src/components/file-chips.tsx:96-99`), und die Datenschutz-Doku nennt es (`docs/datenschutz/chat.md:69`). Der Ausbau ist ein Feature.
- **Chat (Backlog Z. 536): Löschfrist in der Verwaltung einstellen.** Die Frist ist fest (12 Monate, `VOS_CHAT_RETENTION_DAYS`) und richtig dokumentiert (`docs/datenschutz/chat.md:18`). Das ist ein Feature.
- **Imkerei (Gruppe C, Z. 216): 409 bei vergebener Durchsicht-ID verrät Existenz.** Bewusst hingenommen (UUIDv4).
- **Tests (ideen.md Z. 137): „Lint gegen frühes return“, „watchWindow erst ab popup-Ereignis“.** Theoretisch können diese Lücken etwas verdecken. Leere Tests fängt aber schon `empty` ab (`web/e2e/src/report.ts:115`). Ein Fall, in dem dadurch wirklich etwas verdeckt war, ist nicht bekannt.
- **Browserprüfung (Gruppe C, Z. 254, ideen.md Z. 139): Zeitlimits und 600-s-Grenze.** Das führt zu falschem Rot (Fehlalarm), nicht zu verdecktem Rot.

Alle übrigen Einträge sind Kosmetik, Komfort, Wortlaut, Ausbau oder Testschönheit, zum Beispiel: Wortlaut „Kern“ und „Verwaltung“, `<vos-nav>`-Beschriftungen, Push-Spalte, i18n-Folgen, prettier, axe-Hinweise, Zoom/Sprachen/Tastatur in der Browserprüfung, Imkerei-Etappen 3/4, Diagramme, Nominatim-Proxy und Lageplan.

## Zählung

58 Einträge gelesen. Aus ideen.md: Imkerei 4, Chat 0 (nur Verweis), Oberfläche allgemein 2, Tests und Fabrik 5; Gruppe C: i18n 4, Oberfläche allgemein 5, Chat 3, Imkerei 16, Tests und Browserprüfung 11. Aus backlog.md „Späteres Release“: Chat 4, Imkerei 2, Oberfläche und Hilfe 2.
Ergebnis: 0 offene Release-Punkte aus den Listen, 2 Beifunde (a) nur in der Doku, 8 schon erledigt, 13 Grenzfälle.
