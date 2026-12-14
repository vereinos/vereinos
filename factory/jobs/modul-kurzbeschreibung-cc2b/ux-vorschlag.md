# Modulverwaltung übersichtlicher – Vorschlag

Stand: 2026-12-07, main 73f669e6. Grundlage: `web/app/src/pages/admin-modules.tsx`, `components/module-*.tsx`, `locales/de.json` (`modules.*`), `docs/hilfe/de/module.md`, Tests `admin-modules*.test.tsx` und ein Lauf `./scripts/browsercheck --core --flow core/module-aktionen` (Screenshots in `.cache/browsercheck/20261207T093509Z/screenshots/core/module-aktionen/`, Übersicht, Fortschritt, Ergebnis je 360 px und Desktop).

## 1. Ist-Zustand

### Reihenfolge auf der Seite „Verwaltung → Module“

1. Überschrift „Module“, Einleitung: „Welche Module laufen und wie viel Speicher und Rechenzeit sie brauchen.“ Die Seite stellt sich also als Technikanzeige vor.
2. Auf dem Handy: Hinweis „nur am Computer“. Alle Knöpfe zum Ändern fehlen, man sieht nur die Übersicht.
3. „Aktualisieren“ mit „Stand: 10:35 Uhr“.
4. Kasten „Supervisor nicht verbunden“ oder „Zustand gerade nicht abrufbar“, wenn nötig.
5. Knopfleiste „Modul hinzufügen“ und „Alle Module sichern“. Während ein Auftrag läuft, verschwindet „Modul hinzufügen“ ganz, und „Alle Module sichern“ ist gesperrt mit dem Satz „Der Supervisor arbeitet gerade an einem Auftrag.“
6. Fortschritt des laufenden Auftrags: „Imkerei wird installiert …“, Balken ohne Prozentangabe, „Du kannst die Seite verlassen, der Supervisor arbeitet weiter.“
7. Ergebnis des Auftrags (lässt sich ausblenden), darunter das Ergebnis der vorgeschlagenen Rollen.
8. Raster der installierten Module, alphabetisch. Jede Karte enthält:
   - Name, Zustand („läuft“, „angehalten“, „gestört“ …), Menü ⋮ (Entfernen, zurückgestelltes Update)
   - „Version 2026.10.0 · seit 23. Oktober 2026“
   - „Herausgeber: VereinOS“ bzw. „Herausgeber: acme“ mit „Nicht von VereinOS“
   - Speicher als Balken „120 MB von 384 MB“, Rechenzeit „3 % von 1 Kern“
   - gegebenenfalls „Nicht über den Supervisor installiert …“, „Anmeldung nicht eingerichtet“ mit „Einrichten“
   - Update-Angebot „Version X verfügbar“ und „Auf X aktualisieren“
   - „Starten“ oder „Anhalten“, „Sichern“, mit Sperrgründen und Hilfe-Link
   - „Einstellungen vornehmen“, „Einstellungen fortsetzen“ oder „Eingerichtet“
   - „Öffnen“, und zwar als letzter Knopf auf der Karte
9. „Hilfe: Was die Zustände bedeuten“.

Verfügbare Module gibt es nur im Dialog „Modul hinzufügen“. Dort stehen alle Module untereinander in einer langen Liste, jedes mit Name, Herausgeber, gegebenenfalls Fremdanbieter-Warnung, Version, „Speicher bis … MB · Rechenzeit bis … Kerne“, Datenbankart („Eigene Datenbank (PostgreSQL)“), „Braucht Internet“, Rechte-Liste (unbekannte Rechte als Code), Anschriften-Häkchen, Gast-Rechte, Buchungsvorschläge, vorgeschlagene Rollen (mit Rollen-Kennung als Code) und „Installieren“. **Was das Modul fachlich tut, steht nirgends.** Das Manifest hat dafür kein Feld, nur `name`.

### Was davon Technik ist

- Für Ehrenamtliche ohne Nutzen auf der Karte: Speicher- und Rechenzeitbalken, Kerne, Version, Installationsdatum, Datenbankart (SQLite/PostgreSQL), „Supervisor“ (in zehn Texten), „Nicht über den Supervisor installiert“, die Knöpfe Starten/Anhalten/Sichern als Hauptknöpfe.
- In Fehler- und Update-Texten: Docker, rootless, Image, Digest („stimmt nicht mit der geprüften Version überein“), Pfade (`/etc/vereinos/backup-recipients.txt`), Befehle (`sudo vos-core backup keygen`), Ingress-Pfad, „Das Programm kommt aus einer anderen Quelle: <Image>“.
- Rollen- und Rechte-Kennungen als Code unter den Namen, und beim Löschen muss man die Modul-ID eintippen.
- Der Herausgeber ist wichtig, aber nur als Vertrauenssignal: „von VereinOS“ oder „Nicht von VereinOS“. Den Namen braucht man vor allem bei fremden Modulen.

### Was nach „Installieren“ zu sehen ist

1. Passkey-Bestätigung (Reauth).
2. Der Dialog schließt sich. Oben erscheint „Imkerei wird installiert …“ mit einem Balken, der sich nicht bewegt, und dem Hinweis zum Supervisor. Es gibt keine Dauer (nur im Dialog stand „meist ein bis zwei Minuten“), keine verstrichene Zeit und keine Schritte. „Modul hinzufügen“ ist weg, ohne Begründung.
3. Lädt man die Seite neu, während der Auftrag läuft, zeigt der Fortschritt bei einem neuen Modul die **technische ID** („imkerei wird installiert …“), weil der Name nur aus der Liste der installierten Module kommt (`nameOf`, `name: {}`).
4. Bei Erfolg kommt die Meldung „Imkerei ist installiert.“, bei Modulen mit Assistent zusätzlich „… hat einen Assistenten … kann ein paar Sekunden dauern“ und „Einstellungen jetzt vornehmen“. Danach folgt eine zweite Meldung: „2 vorgeschlagene Rollen sind übernommen.“
5. Was danach zu tun ist, sagt die Seite nicht. Die Rollen sind angelegt, aber **niemandem zugewiesen**. Das steht nur in der Hilfe, und bei Erfolg gibt es keinen Link zu Konten oder Rollen (nur im Fehlerfall „Zu den Rollen“). Die neue Karte wird irgendwo alphabetisch einsortiert und nicht hervorgehoben. Beide Meldungen sind nach dem Neuladen verschwunden.
6. Bei einem Fehler steht in der Meldung der Grund, teils mit Server-Befehlen.

## 2. Neugestaltung

### Gliederung

Die Seite bekommt drei Reiter (Material 3 „primary tabs“, Tokens aus `web/ui`). Auf dem Handy bleiben es Reiter, nur schmaler:

```
Module
Hier fügst du Funktionen für euren Verein hinzu und hältst sie aktuell.

[ Installiert (5) ] [ Hinzufügen (3) ] [ Updates • 2 ]
──────────────────────────────────────────────────────
(Leiste nur, wenn ein Vorgang läuft – über allen Reitern)
⏳ Imkerei wird hinzugefügt · seit 0:42 · meist 1–2 Minuten   [Ansehen]
```

- **Installiert** ist der Standard-Reiter.
- **Hinzufügen** zeigt den Katalog auf der Seite statt im Dialog, auch auf dem Handy lesbar.
- **Updates** erscheint mit Punkt und Zahl, sobald es Updates gibt. Ohne Updates steht dort „Alles ist aktuell.“
- **Aufträge bekommen keinen eigenen Reiter.** Ein laufender Vorgang steht als schmale Leiste über den Reitern und zusätzlich auf der betroffenen Karte. „Alle Module sichern“ wandert ins Menü ⋮ neben der Überschrift (oder auf die Seite „Datensicherung“, siehe Frage 4).
- „Aktualisieren“ und „Stand: …“ werden zu einem kleinen Symbolknopf im Seitenkopf. Bei laufendem Vorgang aktualisiert sich die Seite ohnehin selbst.

### Karte „Installiert“: nur, was man zum Arbeiten braucht

```
┌───────────────────────────────────────────┐
│ Imkerei                         ● läuft  ⋮ │
│ Bienenstände, Völker und Bestandsbuch.     │  ← Kurzbeschreibung (neu, Job 3)
│                                            │
│ ⚠ Noch nicht fertig eingerichtet           │  ← nur wenn etwas zu tun ist
│                                            │
│ [ Öffnen ]   [ Einstellungen vornehmen ]   │
└───────────────────────────────────────────┘
```

- Eine Hinweiszeile erscheint nur, wenn jemand handeln muss. Es gibt sie nach Vorrang höchstens einmal: gestört → Anmeldung fehlt („Einrichten“) → Update verfügbar („Zum Update“) → Einstellungen offen → nächste Schritte nach dem Hinzufügen.
- Der Herausgeber steht auf der Karte nur bei Fremdmodulen, als Chip „Nicht von VereinOS“.
- Menü ⋮ enthält: Details, Sichern, Anhalten/Starten, Aktualisieren, Entfernen.
- Die Zustände heißen weiter „läuft“, „angehalten“ und „gestört“. „unbekannt“ wird zu „Zustand unbekannt“ mit Hilfe-Link.

**Details** werden eine eigene Seite `/verwaltung/module/<id>` (am Handy besser als Ausklappen, mit Zurück-Pfeil, verlinkbar):

```
← Module
Imkerei                                   ● läuft
Bienenstände, Völker und Bestandsbuch.
[ Öffnen ]  [ Einstellungen ]

Was das Modul darf
  • Mitglieder lesen  • Termine eintragen  • …
  Gäste · Buchungsvorschläge für die Kasse (falls vorhanden)

Rollen
  „Imker“, „Imkerei ansehen“ – [ Personen zuweisen ]   ← Link zu Konten/Rollen

Pflege
  [ Sichern ]  [ Anhalten ]  [ Entfernen … ]

▸ Technische Angaben                                  ← zugeklappt
  Version 2026.10.0, installiert am 23.10.2026
  Herausgeber VereinOS
  Speicher 120 MB von 384 MB ▓▓▓░░░  ·  Rechenzeit 3 % von 1 Kern
  Datenbank: PostgreSQL  ·  Internet: ja
```

### Reiter „Hinzufügen“

```
┌───────────────────────────────────────────┐
│ Spenden                     von VereinOS ✓ │
│ Spenden erfassen, Zuwendungsbestätigungen. │
│ Sieht: Namen der Mitglieder, Anschriften*  │  ← höchstens 2 Zeilen, Alltagssprache
│ [ Hinzufügen ]                  Details ▸  │
└───────────────────────────────────────────┘
* nur mit deiner Zustimmung
```

Rechte im Einzelnen, Internet, Speicher und Datenbank stehen unter „Details ▸“ (ausklappbar), die Datenbankart nur unter „Technische Angaben“. Am Handy ist „Hinzufügen“ gesperrt wie heute, mit dem kurzen Hinweis „Hinzufügen geht am Computer“ statt des großen Kastens (siehe Frage 2).

### Installations-Assistent

„Hinzufügen“ öffnet einen Assistenten (am Handy als Vollbild-Dialog) mit Schrittanzeige „Schritt 1 von 3“:

```
Schritt 1 – Was Spenden darf
  Alltagssprachliche Liste der Rechte
  [Kasten] Anschriften lesen  ☐ Ich erlaube das      (nur wenn nötig)
  [Warnkasten] Nicht von VereinOS                     (nur Fremdmodule)
                                      [Abbrechen]  [Weiter]

Schritt 2 – Rollen
  „Damit jemand mit Spenden arbeiten kann, braucht er eine Rolle.“
  ☑ Spenden verwalten (neu)   ☑ Spenden ansehen (neu)
  ☐ „Kasse“ ergänzen – wirkt für 2 Personen
  Kennungen nur unter „Details“
                                      [Zurück]  [Weiter]

Schritt 3 – Zusammenfassung
  Spenden wird hinzugefügt. Das dauert meist 1–2 Minuten,
  du kannst die Seite dabei verlassen.
  Danach: Einstellungen vornehmen, Rollen an Personen vergeben.
                                      [Zurück]  [Hinzufügen]  → Passkey
```

Ohne Rollenvorschläge entfällt Schritt 2 („Schritt 2 von 2“).

**Fortschritt**, im Assistenten und in der Leiste:

```
Spenden wird hinzugefügt …                     seit 0:42
▓▓▓▓▓▓░░░░░░  (läuft, ohne Prozent)
Meist 1–2 Minuten. Du kannst die Seite verlassen.
✓ Bestätigt   ⏳ Herunterladen und starten   ○ Rollen anlegen   ○ Fertig
```

Die verstrichene Zeit kommt aus `startedAt`, das gibt es schon. Feinere Schritte („Herunterladen“, „Starten“, „Anmeldung einrichten“) bräuchten eine neue Angabe des Supervisors (siehe Job 3 und Frage 3). Ohne sie bleibt es bei den drei Schritten oben, die die Oberfläche selbst kennt. Dauert es länger als 5 Minuten, kommt der Hinweis: „Das dauert länger als üblich. Du musst nichts tun; meldet sich nichts, sieh in der Hilfe nach.“

**Abschluss**, der wichtigste neue Teil:

```
✓ Spenden ist bereit.
2 Rollen sind angelegt – noch hat sie niemand.

Nächste Schritte
  1. Einstellungen vornehmen              [Jetzt einstellen]   (nur mit Assistent)
  2. Rollen an Personen vergeben          [Personen zuweisen]  → Konten/Rollen
  3. Ausprobieren                         [Öffnen]

[ Später ]  [ Jetzt nicht ]
```

- **Später:** Der Abschluss schließt sich. Die Karte zeigt die Hinweiszeile „Nächste Schritte (1 von 3 erledigt)“, die den Abschluss wieder öffnet. Erledigtes wird abgehakt: Einstellungen über `setup.state`, Rollen, sobald die Rolle mindestens eine Person hat.
- **Jetzt nicht:** kein Hinweis mehr. Die nächsten Schritte bleiben über ⋮ → „Details“ erreichbar.
- Die neue Karte steht bis zum Neuladen oben in „Installiert“ und ist kurz hervorgehoben.
- Bei einem Fehler: Klartext oben, Server-Befehle unter „Für die Person, die den Server betreut ▸“, darunter „Nochmal versuchen“.

### Reiter „Updates“

```
Imkerei                Neue Version            [ Ansehen ]
Vereinskasse           Neue Version · Nicht von VereinOS   [ Ansehen ]
Zurückgestellt (1) ▸   (mit „Jetzt nicht“ zurückgestellte Updates)
```

„Ansehen“ öffnet den vorhandenen Update-Dialog (der hat schon „Später“ und „Jetzt nicht“). Versionsnummern stehen dort nur in der Zeile „Version … → …“. Ein Knopf „Alle aktualisieren“ ist nicht Teil dieses Vorschlags.

### Handy (360 px)

- Reiter oben, darunter Karten einspaltig, je Karte höchstens etwa 6 Zeilen. Heute füllt eine Karte mit Speicher und Rechenzeit einen ganzen Bildschirm.
- Lesen geht am Handy überall: Installiert, Hinzufügen, Updates, Details. Ändern bleibt hinter der bestehenden Regel „nur am Computer“ (`useDesktopOnly('modules')`). Gesperrte Knöpfe werden durch einen Satz am Ort ersetzt, nicht durch einen großen Kasten oben.
- „Öffnen“ und „Einstellungen vornehmen“ gehen auch am Handy, wie heute.

## 3. Aufteilung in Fabrik-Jobs

Reihenfolge: **Job 1 → Job 2**. Job 3 kann parallel zu Job 1 laufen, seine Oberflächen-AK greifen aber auf die Karte aus Job 1.

### Job 1 – Modulseite gliedern (nur Oberfläche)

1. Drei Reiter „Installiert“, „Hinzufügen“, „Updates“ (Zahl bzw. Punkt). Der gewählte Reiter steht in der Adresse (`?reiter=`), Zurück funktioniert.
2. Der Katalog zieht aus dem Dialog in den Reiter „Hinzufügen“ und ist am Handy lesbar. „Hinzufügen“ öffnet vorerst den bisherigen Bestätigungsinhalt für dieses eine Modul.
3. Die kompakte Karte zeigt Name, Zustand, Fremdanbieter-Chip, höchstens eine Hinweiszeile nach Vorrang, „Öffnen“/„Einstellungen“ und ⋮ mit Details, Sichern, Anhalten/Starten, Aktualisieren, Entfernen.
4. Neue Detailseite `/verwaltung/module/<id>`, darauf „Technische Angaben“ zugeklappt (Version, Datum, Herausgeber, Speicher, Rechenzeit, Datenbank, Internet).
5. Ein laufender Vorgang erscheint als Leiste über den Reitern und auf der Karte, mit verstrichener Zeit aus `startedAt`. Der Modulname kommt auch nach dem Neuladen aus dem Katalog, nie die ID.
6. „Alle Module sichern“ und „Aktualisieren“ wandern in den Seitenkopf bzw. sein Menü. Die Einleitung erklärt den Nutzen statt Speicher und Rechenzeit.
7. Texte ohne „Supervisor“, Docker, Pfade und Befehle im Vordergrund. Diese Teile stehen nur noch unter „Für die Person, die den Server betreut ▸“. de und en, keine fehlenden Schlüssel.
8. Bestehende Tests und browsercheck `core/module-*` angepasst und grün, 360 px ohne waagrechtes Scrollen, axe ohne Befund. Hilfe `docs/hilfe/de/module.md` angepasst.

### Job 2 – Installations-Assistent mit Abschluss (nur Oberfläche)

1. „Hinzufügen“ startet einen Assistenten mit Schrittanzeige: Was das Modul darf → Rollen (entfällt ohne Vorschläge) → Zusammenfassung → Passkey.
2. Rechte stehen in Alltagssprache. Kennungen von Rollen und Rechten erscheinen nur unter „Details“. Anschriften-Häkchen und Fremdanbieter-Warnung bleiben unverändert verpflichtend.
3. Der Fortschritt zeigt verstrichene Zeit, „meist 1–2 Minuten“, die Schritte „Bestätigt / Hinzufügen / Rollen anlegen / Fertig“ und nach 5 Minuten einen ruhigen Hinweis mit Hilfe-Link.
4. Der Abschluss nennt die nächsten Schritte: Einstellungen (nur mit `provides.setup`), „Rollen an Personen vergeben“ mit Link zu Konten bzw. Rollen (Rolle vorgewählt) und „Öffnen“. Er sagt deutlich, dass die Rollen noch niemand hat.
5. „Später“ merkt den Stand: Die Karte zeigt „Nächste Schritte (n von m erledigt)“, Erledigtes wird abgehakt. „Jetzt nicht“ blendet den Hinweis aus, die Schritte bleiben über Details erreichbar. Der Stand bleibt nach dem Neuladen erhalten.
6. Die neue Karte steht oben und ist hervorgehoben. Der Fokus geht nach dem Abschluss auf die Überschrift des Abschlusses (Bildschirmleser).
7. Bei einem Fehler: Klartext mit „Nochmal versuchen“, technische Ursache aufklappbar. Das Modul bleibt ohne Zwischenstand.
8. Tests für alle Zustände (läuft, Erfolg mit/ohne Assistent, mit/ohne Rollen, Fehler, Neuladen mitten im Vorgang, Handy gesperrt), dazu browsercheck-Ablauf „Modul hinzufügen“ mit Screenshots und Hilfe aktualisiert.

Merkpunkt für den Build: Für „Später“ reicht vermutlich `localStorage` wie bei `dismissedUpdate`. Soll der Stand geräteübergreifend gelten, braucht es eine Kern-Ablage. Dann würde ich das als offene Wizard-Karte auf dem Schreibtisch lösen; den Mechanismus „Offene Assistenten“ gibt es schon.

### Job 3 – Kurzbeschreibung im Katalog (Kern + SDK + Oberfläche)

1. Das Manifest bekommt ein optionales Feld `summary` (`{de, en}`, je höchstens 120 Zeichen, ohne Format- und Steuerzeichen), geprüft von `vos module validate` und dokumentiert in `sdk/module.schema.json`.
2. Katalog-API und Modulübersicht geben `summary` weiter. Ohne das Feld bleibt alles wie heute.
3. Kurzbeschreibungen für imkerei, spenden, beitraege, chat und finanzen in de und en.
4. Karten in „Installiert“ und „Hinzufügen“ zeigen die Kurzbeschreibung. Fehlt sie, entfällt die Zeile ohne Platzhalter.
5. Die Zeile „Sieht: …“ auf der Katalogkarte entsteht aus den vorhandenen Rechten (Mitglieder, Anschriften, Kasse, Internet) in Alltagssprache, höchstens zwei Zeilen.
6. Go-Tests (tabellengetrieben) für Validierung und API, vitest für die Anzeige, `./scripts/check` grün. Doku `docs/` (Modulvertrag) aktualisiert.

**Neue Kern-Schnittstellen:** nur Job 3 (Manifestfeld, Katalog-/Übersichts-API). Jobs 1 und 2 kommen mit den vorhandenen Endpunkten aus (`getModules`, `getCatalog`, `getJobs` mit `startedAt`, `applyRoleHints`, `setup`). Nicht vorgeschlagen, aber möglich: Fortschrittsschritte vom Supervisor (`job.phase`: herunterladen, starten, Anmeldung). Das berührt Supervisor, Kern und API und wäre ein vierter, größerer Job (siehe Frage 3).

## 4. Offene Fragen

1. **Details als eigene Seite oder ausklappbar auf der Karte?** Empfehlung: eigene Seite `/verwaltung/module/<id>`. Am Handy ist das übersichtlicher, Zurück funktioniert, und Benachrichtigungen können direkt dorthin verlinken.
2. **Modul am Handy hinzufügen erlauben?** Empfehlung: nein, die Regel „nur am Computer“ bleibt (Passkey, Rechte-Entscheidung). Den Katalog und die Details aber am Handy lesbar machen, mit dem kurzen Satz „Hinzufügen geht am Computer“.
3. **Echte Fortschrittsschritte vom Supervisor (neue Schnittstelle)?** Empfehlung: vorerst nicht. Verstrichene Zeit, „meist 1–2 Minuten“ und die Schritte, die die Oberfläche kennt, beheben das Hauptproblem „wie lange noch?“. Phasen erst, wenn Rückmeldungen zeigen, dass das nicht reicht.
4. **Wohin mit „Alle Module sichern“?** Empfehlung: auf die Seite „Datensicherung“, mit einem Verweis im Menü ⋮ der Modulseite. Sichern ist Pflege und kein Teil der Modulauswahl.
