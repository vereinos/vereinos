# Entwurf: Personen und Funktionen

Stand 2026-12-09. Vom Maintainer nach einem klickbaren Modell freigegeben („Ja, so etwas habe ich mir vorgestellt“). Anlass: Das Rechte- und Zugriffssystem war für Vereinsleitungen nicht benutzbar. Grundlagen: [`inventar.md`](inventar.md) (Ist-Zustand mit Klickzählung), [`recherche-admin-konsolen.md`](recherche-admin-konsolen.md), [`recherche-vereinssoftware.md`](recherche-vereinssoftware.md). Plan und Reihenfolge: Abschnitt „Stapel 0“ in [`../backlog.md`](../backlog.md).

Leitsatz des Maintainers: Es sind keine ITler, die das System nutzen. Benutzerfreundlichkeit und Intuition haben absolute Priorität. Das schönste und sicherste System nützt nichts, wenn es niemand benutzen will.

## Entscheidungen

1. **Wortschatz in der Oberfläche (de und en).** „Rolle“ heißt **Funktion** (en: *role* bleibt „Role“, de: „Funktion“; die Hilfe erklärt es einmal: „Eine Funktion ist eine Aufgabe im Verein, zum Beispiel Kassenwart.“). „Konto“, „Anmeldung“ und „Zugang zur Verwaltung“ heißen **Zugang**. „Administration“ bleibt für die eingebaute Funktion `admin`; die Namen „Rolle admin“ und „Vorstand“ als Synonym verschwinden. CLI, API, Datenbank, Entwicklerdoku (`docs/rollen.md` usw.) und Code-Bezeichner behalten „Rolle“/„Konto“; wo die Doku für Anwender spricht (`docs/hilfe/`), gelten die neuen Wörter.
2. **Technische Kennungen** (`core.calendar.write`, `finanzen.lesen`, Funktionskennung) stehen nur noch unter „Details“, nie als Haupttext. Fehlt ein Klartext, ist das ein Fehler (Test).
3. **Eine Seite pro Person** (Personenseite) ist der Ort für Zugehörigkeit, Funktion und Zugang. Die Konten-Seite geht in einer **Personen-Liste** auf (Spalten Funktion und Zugang); sie bleibt nur für Gäste und Zugänge ohne Mitglied.
4. **Fertige Funktionen im Kern** statt leerer Rollenverwaltung; Module ergänzen sie über `role_hints`.
5. **Assistent „Person einrichten“ und „Funktion und Zugang ändern“** (Welle 2), eine Passkey-Bestätigung am Ende.
6. **Alle drei Wellen vor der Veröffentlichung**, Release 2026.12.4.
7. Rechte werden **nur addiert, nie verboten** (keine Vorrangregeln). Bestehende Sicherungen bleiben: letzte Administration nicht entfernbar, „niemand vergibt mehr, als er selbst hat“, Vier-Augen-Prinzip der Finanzen.
8. Assistenten haben „Später“ und „Jetzt nicht“. Vergeben und Entziehen von Funktionen bleibt auf dem Handy gesperrt („Bitte am Computer erledigen“).

## Fertige Funktionen (Vorlagen im Kern)

Jede hat einen Namen, einen Satz „für wen“ und eine Liste „Kann: …“ in Alltagssprache. Welche Rechte dahinterstehen, entscheidet die Spec anhand von `docs/rollen.md`, `access.CoreRights()` und der `role_hints` der Module; installierte Module ergänzen die Funktion automatisch (heute: `kassenwart`, `kassenpruefer`, `vorstand` in Finanzen, Beiträge, Spenden). Vorbild für die Aufgabenverteilung: [`recherche-vereinssoftware.md`](recherche-vereinssoftware.md), Tabelle „Standardrollen im Verein“.

| Funktion | Für wen | Kann (Kern, ohne Module) |
|---|---|---|
| Vorsitz | Vorsitzende und Stellvertretung | alle Mitglieder sehen und ändern; Funktionen und Zugänge vergeben; Kassenbuch nur lesen (wenn Finanzen installiert) |
| Kassenwart | Kasse, Beiträge, Spenden | Kassenbuch sehen und buchen, Beiträge einziehen, Spenden bestätigen; Freigaben nur als zweite Person bestätigen; Mitglieder nur Name und Beitrag |
| Schriftführung | Ein- und Austritte, Listen, Rundmails | Mitglieder anlegen und ändern, Austritte erfassen, Rundmails |
| Abteilungsleitung | eine einzelne Abteilung | Mitglieder und Rundmails nur dieser Abteilung (Geltungsbereich) |
| Abteilungskassierer | Kasse einer Abteilung | nur zugeordnete Teilkassen (Finanzen) |
| Kassenprüfung | prüft die Kasse | Kassenbuch und Belege sehen, Prüfvermerk unterschreiben, sonst nichts |
| (Keine besondere Funktion) | normales Mitglied mit Zugang | nur eigene Daten und Termine |

## Bildschirme (Modell vom 2026-12-09)

**Personen-Liste.** Je Person eine Zeile: Name, Abteilung, Chip der Funktion(en), Chip „Zugang: Ja / Eingeladen / Kein Zugang / Gesperrt“. Oben „Person einrichten“. Klick auf die Zeile öffnet die Personenseite. Filter nach Abteilung, Gruppe, Funktion, Zugang; Suche nach Namen.

**Personenseite.** Kopf (Name, „Mitglied seit …“). Vier Bereiche untereinander:
1. *Zugehörigkeit*: Abteilungen und Gruppen mit „Ändern“.
2. *Funktion und Zugang*: Chips der Funktionen (mit Hinweis, woher sie kommen: direkt, über Gruppe, nur für Abteilung X), Zugangszustand, Knopf „Funktion und Zugang ändern“ (Welle 2), darunter „Weitere Aktionen“ (Einladen, Link neu erzeugen, Sperren, Entsperren, Löschen).
3. *Was darf <Name>?*: Alltagssätze mit Häkchen, je Zeile ein Chip mit dem Grund („Funktion Kassenwart“, „Gruppe Vorstandsrunde“), danach eine Zeile „Nicht: …“ mit dem Wichtigsten, was die Person nicht darf. Sätze kommen aus den vorhandenen Klartextnamen der Rechte (`roles.right.*`, `right_names` der Module), nach Modul gruppiert; dahinter ein Absprung „Technische Rechte ansehen“ und „Wer hat noch diese Funktion?“.
4. Angaben (Stammdaten) wie bisher, Austritt, Auskunft, Löschen.

**Assistent „Person einrichten“** (Welle 2), fünf Schritte mit sichtbarem Fortschritt, „Zurück“, „Später“:
1. *Wer?* Name, Eintritt; oder bestehende Person wählen.
2. *Wohin?* Abteilung, Gruppen (mit Hinweis, was eine Gruppe automatisch mitbringt).
3. *Welche Funktion?* Karten mit Name und „für wen“; vorbelegt „Keine besondere Funktion“; bei Abteilungsleitung „Für welche Abteilung?“ vorbelegt aus Schritt 2; Link „Wie bei einer anderen Person einrichten“ (Welle 3).
4. *Zugang?* „Einladung per E-Mail senden“, „Link erzeugen“, „Jetzt nicht“ (mit Erklärung, dass Funktionen erst mit Zugang wirken).
5. *Prüfen:* Sätze („Anna darf dann: …“), Hinweis bei Funktionen mit Geld; **einmal** „Mit Passkey bestätigen“. Danach Seite „… ist eingerichtet“ mit nächsten Schritten.
„Funktion und Zugang ändern“ startet bei Schritt 2 mit dem heutigen Stand und zeigt in Schritt 5 „Vorher / Nachher“.

## Wellen

- **Welle 1 (Fundament):** Begriffe vereinheitlichen; Funktionsvorlagen im Kern; Personenseite mit „Was darf <Name>?“; Personen-Liste (Konten und Mitglieder zusammen); Links zwischen Person, Abteilung, Gruppe, Funktion, Modul.
- **Welle 2:** Assistent „Person einrichten“ und „Funktion und Zugang ändern“.
- **Welle 3:** Übersicht „Wer darf was?“ (Personen × Funktionen, nur lesen), „Wie bei einer anderen Person einrichten“, „Abteilungsleitung ernennen“ an der Abteilung, „Funktion verbinden“ an der Gruppe, „Wer arbeitet damit?“ am Modul.

## Nicht im Umfang

Ablaufdatum für Funktionen (Amtszeit), Rechte, die einer einzelnen Person abweichend gegeben werden (bleibt bewusst unmöglich: dafür gibt es Funktionen), Rechte verbieten, Änderungen am Handy-Sperrverhalten, neue Vertragsfelder in `module.json`.
