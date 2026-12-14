# UX-Review Runde 2
Geprüft: de.json (`people.*`), Hilfe de, build.md „Runde 2“. Browsertests sind nicht gelaufen und nicht Gegenstand.

## Prüfung der Runde-1-Befunde
1. „Verein einstellen“: behoben, jetzt „Vereinsdaten ändern“.
2. „Sicherung und System“: behoben, jetzt „Datensicherung ansehen“.
3. „Zugänge verwalten“: behoben, jetzt „Zugänge sperren und löschen“. Das nennt das Tun und passt zum Rechtekatalog.
4. Zugangs-Chips: behoben. Die vier Chips folgen jetzt einem Muster („Zugang: ja / eingeladen bis … / keiner / gesperrt seit …“). Der Satz „Zugang heißt: Die Person kann sich anmelden.“ steht immer unter der Überschrift.
5. Hilfe de/en: behoben. Die Hilfe nennt jetzt die sichtbaren Wörter („Wer hat noch diese Funktion?“, Chip-Texte, „Zugang heißt …“).
6. Gruppen-Wirkungssatz: behoben. Ohne Zugang steht „Die Funktion wirkt erst, wenn Erika einen Zugang hat.“ Er erscheint nur, wenn sicher ist, dass kein Zugang besteht. Das ist richtig.
7. Ladefehler im Gruppen-Dialog: behoben, mit neutralem Satz und „Erneut versuchen“.
8. `holdersNone`: behoben, „Außer dieser Person hat sie niemand.“
9. „Kennung“: behoben („technischer Name des Rechts“).
10. `rights.none`: behoben, „darf noch nichts Besonderes“.

## Beurteilung der Abweichungen
- „Zugänge sperren und löschen“ statt „einladen und sperren“: einverstanden. Einladen ist ein eigenes Recht. Die Zeile stimmt so mit dem Rechtekatalog überein, und die Nicht-Zeile bleibt wahr.
- „Zugang: keiner“ statt „Zugang: kein Zugang“: einverstanden. Vermeidet die Doppelung.
- „Zugang: ja“ ohne Zusatz „kann sich anmelden“: vertretbar. Der Erklärsatz steht direkt darunter.
- „Weitere Aktionen“ ohne Untertitel: einverstanden. Der Inhalt wechselt je nach Zustand, die Spec verlangt den Namen. Die Hilfe zählt die Inhalte auf.
- Abteilungs-Link ohne Anker: einverstanden, gehört zu W1d.
- Neue Zustände (gesperrt: „Mit gesperrtem Zugang darf Erika nichts.“; ausgetreten: „wirkt nicht mehr (ausgetreten)“) sind klar und ehrlich. Sie zeigen keine falschen Häkchen.

## Befunde
1. [niedrig] Hilfe Einleitung – „aus jeder Liste **Wer hat noch diese Funktion?**“ ist der Abschnittstitel. Am Knopf steht „Wer hat noch „Kassenwart“?“. → Optional: „Wer hat noch …?“ schreiben, wie weiter unten in der Hilfe.
2. [niedrig] Chip „Zugang: gesperrt seit …“ – ohne Hinweis, dass die Person sich nicht anmelden kann. → Reicht mit dem Satz „Zugang heißt …“. Kein Handlungsbedarf.

Urteil: OK
