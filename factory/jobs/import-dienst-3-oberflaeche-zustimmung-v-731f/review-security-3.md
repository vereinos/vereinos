# Security-Review Runde 3
Geprüft: 45037ef2b bis 82f02eaa7, dazu der Kern-Teil von `main...HEAD`.

## Befunde
Keine.

## Ohne Befund geprüft
- **Befund 1 aus Runde 2:** behoben. Scheitert das Lesen in Schritt 1 an Erlaubnis, Recht oder Änderung, bleibt der Assistent dort. In Schritt 3 gibt es Knopf und Absenden nur mit der Übersicht. Ein Vitest-Fall deckt den Dateiwechsel ab.
- **Befund 2 aus Runde 2:** behoben. Haben sich die Felder beim Erlauben geändert, geht es zu Schritt 1, die alte Übersicht ist weg, gesendet wird nichts. Vitest-Fall vorhanden.
- **Sperrenprüfung, verrät sie etwas?** Sie kommt erst nach Konto, Recht, Lesebereich, Zustimmung und Mitgliedern (`modulecall.go:73-97`). Wer die Liste nicht benutzen darf, erfährt nichts. Berechtigte sehen nur `busy`: In dieses Modul wird gerade gespeichert. Das kann eine andere Liste desselben Moduls sein; Person, Liste und Inhalt werden nicht genannt. Beim Speichern war das schon in `main` so.
- **Sperrenprüfung, blockiert sie unbegrenzt?** Nein. Die Vorschau setzt keine Sperre und wartet nicht, sie antwortet sofort. Eine Sperre endet nach klarem Ergebnis sofort, sonst nach 40 Sekunden, auch nach einem Neustart (`locks.go`). Neue Sperren entstehen nur durch ein Speichern mit Recht, frischer Bestätigung und Eintrag im Prüfprotokoll. Wer das immer wieder tut, hält auch Vorschauen auf; das Speichern anderer konnte er schon vorher aufhalten.
- **Verklemmung:** `Locked` hält den Mutex nur für das Nachsehen, `LockTx` gibt ihn vor dem Datenbankzugriff frei.
- **Keine gelockerte Grenze:** Die Prüfung verhindert nur Aufrufe an das Modul. Das Lesen der Kopfzeile ohne Zuordnung geht weiter und erreicht das Modul nicht.
- **Neue Endpunkte des Jobs:** `/access` liefert nur ja oder nein für das eigene Konto, `/template` nur Überschriften und verlangt das Recht der Liste.
- **Logs und Texte:** keine neuen Logs; `busy` und die neuen Hinweise enthalten keine Personendaten.
- **Tests selbst ausgeführt:** Go `clubimport`, `importgate`, `vos-core` (Auswahl List, Lock, Import, OneWay, Consent; ohne Cache) grün; Vitest `import.test.tsx` und `consent.test.tsx` 86 von 86 grün. `check` und Browsercheck nicht wiederholt, dafür gilt `build.md`. Kein Lauf mit `-race`.

## Was sich gegenüber main ändert
- **Rechte:** kein neues Recht, keine geänderte Rechteprüfung.
- **Gespeicherte Datenarten:** keine neue, keine Migration. Der vorhandene Stand für „Später“ kann jetzt auch die Überschriften für Vorname und Nachname enthalten.
- **Ausgehende Datenarten:** keine neue. Vorname und Nachname dienen nur der Suche im Kern; hinaus geht wie bisher die Kennung.
- **Abhängigkeiten, `sdk/`, `.claude/`, `importgate`:** unverändert.

**Für den Maintainer in einfachen Worten:**
- Den Import in Listen von Modulen gibt es jetzt als Assistent im Browser. Bisher war nur die Technik dahinter da. Damit können Zustimmungen und Importe im Alltag wirklich vorkommen, nach den Regeln aus Job 2.
- Zustimmen und zurücknehmen geht im Browser, weiter nur für Personen, die Module verwalten dürfen.
- Vorname und Nachname dürfen in zwei Spalten stehen.
- Vor dem ersten Absenden zeigt der Assistent, welche Spalten hinausgehen, und warnt bei Textspalten.
- Wer einen Listenimport mit „Später“ verlässt, sieht dazu eine Karte auf dem eigenen Schreibtisch.
- Während in ein Modul gespeichert wird, wartet dort auch die Vorschau. Bleibt ein Ergebnis unklar, dauert das höchstens 40 Sekunden, auch für andere Personen.

Urteil: OK
