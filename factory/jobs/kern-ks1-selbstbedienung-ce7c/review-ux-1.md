# UX-Review Runde 1
## Befunde
1. [niedrig] Zustimmungstext beim Update (`modules.update.provides`) – "Seiten für alle Mitglieder" sagt der Administration nicht, was es bedeutet: Alle Mitglieder sehen danach, dass das Modul installiert ist, und den Seitennamen. Das steht nur in der Hilfe. → Optional beim Eintrag ergänzen, etwa "Seiten für alle Mitglieder (sichtbar für jedes Mitglied)". Der Zustimmungsfluss selbst ist in Ordnung.
2. [niedrig] docs/hilfe/{de,en}/module.md, Abschnitt "Für mich" – Ein langer Absatz mit sechs Aussagen (Fundort, Datenschutz, Gäste, Update-Zustimmung, Kachel). Er ist verständlich und fachjargonfrei, aber für Ehrenamtliche zäh. → In zwei Absätze teilen: "Was Mitglieder sehen" und "Was die Administration beim Update wissen muss".
3. [niedrig] Hilfe – Der Abschnitt steht auf der Administrationsseite "Module". Ein einfaches Mitglied, das "Für mich" nicht versteht, erreicht ihn kaum. → Später ein kurzer Satz in der Mitglieder-Hilfe. Ein Mitglied findet die Seite sonst über das Raster und die Kachel, und der Seitenname ("Meine Spenden") erklärt sich selbst.
4. [niedrig] Schreibtisch-Kachel – Es gibt höchstens fünf Zeilen und keinen Hinweis auf weitere. Weil jedes Modul nur eine Seite anmeldet, wird das selten spürbar. → Beobachten. Alle Seiten stehen weiter im Raster der Leiste.
5. [niedrig] Mobil-Raster (Screenshot 360 px) – Die Überschrift "Für mich" ist klein und grau, aber klar vom Abschnitt "Apps" getrennt. Kachel und Beschriftung sind gut lesbar. → Nichts zu tun.

## Bewertung
- Mitglied: Findet die Seite im Raster ("Für mich", Anfangsbuchstabe, Seitenname) und auf dem Schreibtisch. Die Schreibtisch-Kachel ist sinnvoll: Die Überschrift ist kein toter Link, die Zeilen sind Links, und die Kachel lässt sich ausblenden oder verschieben.
- Leerzustände: Ohne Seiten erscheinen weder Abschnitt noch Kachel, also keine leere Hülle und kein Fehler. Ist die Kachel die einzige, steht dort nicht "Noch keine Module". Ohne Mitglied oder als Gast bleibt alles ausgeblendet; das ist in der Hilfe erklärt.
- Texte: Alle laufen über i18n (de und en), ohne Fachjargon. Der Fallback bei fehlendem Namen in einer Sprache ist abgedeckt.
- Administration: Die Zustimmungspflicht bleibt unverändert, und der Text nennt die neue Kategorie. Die Hilfe erklärt die Folge.

Urteil: OK
