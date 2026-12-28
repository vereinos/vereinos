# Kurz-Spec: Mitgliederimport mit Kontaktdaten (Issue 36, Release „Umsteigen“)

Fassung 3, am 23.12.2026 zum Bau freigegeben (Fassung 2 mit den Ergänzungen f bis i).

## Ergänzungen zur Freigabe
**f) Führende Nullen bei Telefon und Mitgliedsnummer**
- Beginnt eine Telefonnummer weder mit 0 noch mit +, fragt der Assistent **einmal für alle**: „Führende Null ergänzen?“, mit Beispielen. Ohne Ja wird die Nummer übernommen, wie sie in der Datei steht.
- Nummern, die mit 49 beginnen, werden nicht ergänzt, sondern in der Vorschau zum Prüfen gezeigt.
- Kommen Mitgliedsnummern aus Zahlenzellen, weist die Vorschau einmal darauf hin, dass Nullen am Anfang fehlen können. Dort wird nichts ergänzt.

**g) Doppelte Zeilen in der Datei** (zu Ablauf, Schritt 4): Neben dem eigenen Datum gibt es die Wahl „Ist dieselbe Person, Zeile weglassen“. Die Vorschau nennt, wie viele Zeilen weggelassen werden.

**h) Export:** Vor dem Herunterladen steht der Hinweis, dass die Datei jetzt Kontaktdaten enthält und sicher aufbewahrt werden muss. Kontaktdaten exportieren darf nur, wer sie auch in der Mitgliederliste sehen darf.

**i) Tests** für f bis h, nur mit erfundenen Daten. Dazu ein Test, dass Nummern mit + am Anfang Export und erneuten Import unverändert überstehen.

**Grenzen:** Der Datei-Leser darf nach `sdk/` umziehen. Kein neues SDK-Etikett (Tag) und keine Veröffentlichung ohne eigenes Ja des Maintainers.

## Ziel
Horst lädt seine alte Mitgliedertabelle hoch, und E-Mail, Telefon, Anschrift und Mitgliedsnummer kommen mit. Heute fallen sie weg, obwohl das Register die Felder kennt.

## Ablauf
1. Datei wählen (CSV, XLSX, ODS wie heute), Spalten zuordnen.
2. Sind passende Angaben noch ausgeschaltet: „Jetzt einschalten?“ mit Zweck und Löschfrist je Angabe. Ohne Ja werden diese Spalten übersprungen, und der Hinweis aus „Wer schon im Register steht“ erscheint. Einschalten darf nur, wer den Verein verwalten darf.
3. Fehlt das Eintrittsdatum: ein Datum für alle wählen.
4. Haben dadurch zwei Personen denselben Namen und dasselbe Datum, zeigt der Assistent diese Zeilen. Für sie lässt sich ein eigenes Datum eintragen, sonst gelten sie als doppelt.
5. Gibt es vierstellige Postleitzahlen und ist das Land Deutschland oder leer, fragt der Assistent **einmal für alle**: „Führende Null ergänzen?“, mit Beispielen (1067 → 01067). Ohne Ja bleibt es ein Zeilenfehler. Bei anderen Ländern wird nichts ergänzt.
6. Vorschau, dann alles oder nichts.

**Warnung in der Vorschau:** Steht der Name schon mit einem anderen Eintrittsdatum im Register, warnt die Vorschau deutlich, bevor jemand doppelt angelegt wird.

**Wer schon im Register steht,** bekommt keine Kontaktdaten. Die Vorschau nennt die Anzahl und erklärt den Weg: Verein exportieren, Angaben in der Export-Datei ergänzen, wieder einlesen.

Dazu: Der Vereins-Export enthält die neuen Angaben, damit er sich wieder einlesen lässt.

## Entschieden (23.12.)
1. Eine leere Zelle ändert bei einer vorhandenen Person nichts. Der Import löscht nie.
2. Vorhandene Personen werden nur über die Kennung aus dem Export ergänzt, nicht über die Mitgliedsnummer.
3. Gängige Ländernamen wie „Deutschland“ werden erkannt.
4. Straße, PLZ und Ort in einer Spalte werden nicht zerlegt, der Import sagt es.
5. Eine vierstellige Postleitzahl blockiert den Import nicht: Der Assistent fragt einmal für alle (Ablauf, Schritt 5).

## Nicht dabei
Geburtsdatum, Bankdaten, Suche und Filter in der Mitgliederliste, Import für Module.

## Tests (nur erfundene Daten)
| Fall | Erwartet |
|---|---|
| Vierstellige PLZ, Land leer oder Deutschland | eine Frage für alle; mit Ja ergänzt, ohne Ja Zeilenfehler |
| Vierstellige PLZ, anderes Land | keine Frage, nichts ergänzt |
| Gleicher Name durch das gemeinsame Datum | Zeilen werden gezeigt, eigenes Datum löst es |
| Name schon mit anderem Eintrittsdatum im Register | deutliche Warnung in der Vorschau |
| Person schon im Register, oder Einschalten übersprungen | keine Kontaktdaten, Anzahl und Weg über den Export genannt |

## Beim Bau zuerst prüfen
- Vermuteter Fehler (nur gelesen, nicht ausgeführt): Eintritt vor dem Geburtsdatum bricht den Import ohne verständliche Meldung ab. Die Meldung darf das Geburtsdatum nicht verraten.
- Eine importierte E-Mail muss im Prüfprotokoll stehen wie eine von Hand gesetzte (wichtig für Einladungen).
- Doppelte Mitgliedsnummern ergeben einen Zeilenfehler, keinen Serverfehler.
- An die KI gehen weiter nur Überschriften und die Form der Werte, keine Namen, Adressen oder Nummern. Mit Test belegen.

## Beim Bau mit anpassen
`docs/datenschutz/import.md`, `docs/import.md` und die Hilfe.

## Was der Import-Dienst für Module (Issue 37) später nutzt
| Teil | Jetzt | Später für Module |
|---|---|---|
| Datei lesen (CSV, XLSX, ODS, Grenzen, Schutz vor Zip-Bomben) | aus dem Kern in ein eigenes Paket unter `sdk/` ziehen | direkt nutzbar, die Datei bleibt im Modul |
| Spaltenzuordnung | Feldliste wird Parameter statt fest für Mitglieder | jedes Modul gibt seine Felder an |
| Vorschau und „alles oder nichts“ | unverändert | als Muster mit Vorlage und Doku |
| Oberfläche (Datei, Zuordnung, Vorschau) | als getrennte Bausteine schneiden | wandert nach `web/ui` |
| Regeln für Mitglieder, KI-Zuordnung | bleiben im Kern | Module nutzen sie nicht; KI erst mit Bedarf |

So wird nichts doppelt gebaut. Spenden und Finanzen haben eigene CSV-Leser; sie können später umsteigen.

## Horst-Probe
| Frage | Antwort |
|---|---|
| Weniger Arbeit? | Ja, niemand tippt Adressen ab. |
| Ohne Hilfe? | Ja, der Assistent fragt nach, was fehlt. |
| Von allein? | Teils: Spalten werden vorgeschlagen, Horst bestätigt. |
| Abgebbar? | Ja, an jede Person, die Mitglieder pflegen darf. Einschalten bleibt bei der Verwaltung. |
| Für das Mitglied? | Ja, Einladungen und Post kommen an; nur eingeschaltete Angaben mit Löschfrist. |

## Abnahme
Eine erfundene Tabelle mit 200 Zeilen aus Excel, darunter Postleitzahlen ohne führende Null, läuft am Stück durch. Export und erneuter Import ändern nichts. Sicherheitsprüfung zuerst.
