# UX-Review Runde 2
Geprüft: Commit 12e98b59 (web/, docs/, printout), build.md „Runde 2“. Fotos angesehen: mobile-hell/abrechnung/03-abrechnung-abteilung-tennis.png, mobile-hell/abrechnung-wenige-mitglieder/02-abrechnung-hinweis-wenige-mitglieder.png, desktop-hell/abrechnung/05-abrechnung-druck.png (alle unter WT/.cache/browsercheck/20261130T115315Z/screenshots/beitraege/abrechnung/).

## Prüfung der Runde-1-Befunde
1. Beitragszeitraum: behoben. Der Satz „Es zählen die Beiträge für diesen Zeitraum, egal wann das Geld eingegangen ist: Eine Zahlung im März für den Januar steht beim Januar.“ steht auf Seite (i18n de/en) und im Druck (Foto 05, unter dem Einleitungstext, klar lesbar). Auf Foto 03 liegt er oberhalb des Bildausschnitts, im Quelltext vorhanden.
2. Karte bei 360 px: behoben. Foto 03: Eine Beitragsart ergibt eine Karte „Tennis“ mit abgesetzter Zeile „Beitragsart: Tennis“, ohne doppelte Summe. Die Rechnung bleibt nachvollziehbar: Soll 40 − Ist 10 = Offen 30, Eingänge 10 = Ist; ausgeblendet werden nur Nullen bei Rücklastschriften, Erstattungen, Verrechnungen und Guthaben, Soll/Eingänge/Ist/Offen bleiben immer. Foto 02 (mehrere Zeilen): Beitragsart-Karten, Trennlinien, abgesetzte hervorgehobene „Summe“; Soll 1.683,50 = 1.680 + 3,50 stimmt. Der Druck zeigt dagegen alle Spalten vollständig (Foto 05), gut für Kassenprüfung.
3. Begriffe: behoben. Kurzerklärung „Soll: was fällig ist …“ mit Link „Was die Spalten bedeuten“ (Anker `#spalten`) steht direkt unter dem Zeitraum (Foto 03).

## Neu geprüft
- Hinweis „Wenige Mitglieder“ je Zeile (Foto 02): Zeile „Rücklastschriftgebühren“ trägt die kleine Marke, der Alert oberhalb sagt „… in markierten Zeilen …“ mit Link „Vor der Weitergabe“ (`#weitergabe`). Ist die ganze Abteilung klein, gibt es nur den einen Hinweis (keine Doppelung). Im Druck ebenfalls (Zeilenmarke plus Satz).
- Druck: Anrede „du“ („wählst du im Menü des Browsers“), Hinweis steht nur auf dem Bildschirm; Beschriftungen wie auf der Oberfläche.
- Hilfe-Weg zur Kassenprüfung: Knopf steht auf Sollliste und Seite Kassenprüfung (Menü Einzug), in de/en beschrieben.
- Zustände (leer, Fehler, ohne Recht, Unbekannte Abteilung) unverändert aus Runde 1, weiterhin in Ordnung.

## Befunde
1. [niedrig] Foto 03, Karte „Gesamt“ – Dort stehen Rücklastschriften, Erstattungen, Verrechnungen mit 0,00 €, während die Beitragsart-Karten Nullen weglassen. → Auch bei „Gesamt“ Nullbeträge ausblenden oder bewusst so lassen.
2. [niedrig] Foto 03, Seitenkopf – Der Link „Was die Spalten bedeuten“ rutscht mit großem Zeilenabstand hinter „wurde.“ in eine eigene Zeile. → Link in eigene Zeile oder Zeilenhöhe angleichen.
3. [niedrig] Seitentext – Einleitung und Kurzerklärung nennen Soll/Ist/Offen beide. → Bei Gelegenheit kürzen.
4. [niedrig] Foto 02, Marke „Wenige Mitglieder“ – klein (label-medium) und grau, leicht zu übersehen; der Alert darüber fängt das auf. → Optional kräftiger.

Urteil: OK
