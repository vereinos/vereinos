# UX-Review Runde 2
## Prüfung der Runde-1-Befunde (Commit bcff6e4)
1. Weiter verwirft Preise (mittel) – behoben. „Weiter“ speichert alle geänderten Zeilen, bleibt bei Fehler oder ohne Netz stehen und sagt, was zu tun ist; die Eingabe bleibt erhalten (Tests vorhanden). Der Knopf ist während des Speicherns gesperrt.
2. Fertig = Später (mittel) – behoben. „Fertig“ erscheint nur mit gespeichertem Preis; sonst erklärt Schritt 2 „Ohne Preis kannst du nichts verkaufen“ und verweist auf Zurück und das Menü „Preise“.
3. Verkauft am / Zahlart (niedrig) – Oberfläche behoben („Verkaufsweg“, „Bezahlung“ in Schnellverkauf, Liste, Beleg, de und en).
4. Hobby/privat (niedrig) – behoben („Hobby oder gewerblich“).
5. „bitte prüfen“ (niedrig) – behoben: ein gemeinsamer Hinweis über den Kacheln mit Link „Zu den Preisen“, Kachel bleibt klein.
6. Storno-Hinweis Auswertung (niedrig) – behoben, jetzt in Worten.
7. Storno auf dem Bon (niedrig) – behoben: „Falsch verkauft? Stornieren“ mit gleicher Rückfrage; bei wartendem Bon (offline) steht, wann und wo Stornieren geht.

## Befunde
1. [niedrig] setup-wizard.tsx – „Später“ und „Jetzt nicht“ verwerfen ungespeicherte Preise bei Netz ohne Hinweis (nur der Offline-Text sagt es). Der Assistent ist ein Hilfsangebot, die Eingabe geht nicht still in Schritt 1→2 verloren, und beim Wiederöffnen beginnt man neu; das ist vertretbar. → Optional später: bei geänderten Zeilen „Später“ speichert vorher oder fragt kurz; kein Blocker.
2. [niedrig] CSV-Spaltenköpfe „Kanal“/„Zahlart“ (3e-i, salescsv.go) und Datenschutztext bleiben bei alter Wortwahl. Begründung (Dateiformat der Vorstufe, eigener Umfang) ist nachvollziehbar; die Begriffe weichen aber von der Oberfläche ab. → Als Backlog-Punkt „CSV-Köpfe an Oberflächenbegriffe angleichen“ (Formatänderung bewusst, mit Hinweis im Changelog) vermerken.

## Positiv
- Neue Texte laufen über i18n (de und en), sind freundlich und nennen die nächste Handlung.
- Zustände Offline, Fehler, leer bleiben bedacht; Eingaben bleiben bei Fehlern erhalten.
- Browsercheck 360 px/Desktop/hell/dunkel grün; Summenhinweis aus der festen Leiste genommen (mehr Platz am Handy).

Urteil: OK
