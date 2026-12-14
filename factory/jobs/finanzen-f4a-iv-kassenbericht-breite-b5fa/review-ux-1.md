# UX-Review Runde 1
Geprüft: Diff (report.css, report.go, overview.go) und die Screenshots bei 360 px (Kassenbericht, Jahresübersicht, Zählprotokoll).

## Befunde
1. [niedrig] Kassenbericht, „Bestände der Konten“ – Der Endbestand, die wichtigste Zahl, liegt in der letzten Spalte und ist bei 360 px erst nach seitlichem Scrollen sichtbar (Screenshot 01: sichtbar sind nur Konto, Art, Anfangsbestand, Zugänge angeschnitten). Auf Papier ist die Reihenfolge fachlich vorgegeben. → Folgezeile: am schmalen Bildschirm eine kompakte Kartenansicht je Konto (Konto, Endbestand groß, Details darunter) oder die Spalte „Art“ ausblenden, damit Endbestand näher rückt. Kein Blocker, weil der Hinweis und der Schattenrand das Weiterwischen klar zeigen.
2. [niedrig] Hinweistext – „wischen“ passt für Touch. Maus- und Tastaturnutzer am schmalen Fenster haben einen fokussierbaren Bereich (tabindex, role=region, aria-label, Fokusrahmen) und eine Bildlaufleiste; das ist gut. → Neutraler formulieren, z. B. „Breite Tabelle: zum Weiterlesen seitlich scrollen oder wischen.“
3. [niedrig] Hinweis erscheint auch, wenn die Tabelle nur knapp überläuft oder passt (z. B. Kostenstellen, leere Bereichs-Tabellen). Unschädlich, einmal je Abschnitt hält das Rauschen klein. → Optional später per Skript nur bei echtem Überlauf zeigen.
4. [niedrig] Hinweis ist klein (0,85 rem) und grau (#5f5f5f, Kontrast auf Weiß ca. 6:1, ausreichend). Für ältere Mitglieder knapp, aber lesbar. → Optional 0,9–1 rem.
5. [niedrig] Texte im Druckmodul sind fest deutsch (kein i18n). Das entspricht dem bestehenden Stand der Druckseiten, keine Verschlechterung durch diese Änderung.

## Beantwortung der Fragen
- Rechts-weiter-Signal: ja. Hinweis direkt über der Tabelle, angeschnittene Spalte „Zugän…“, Schattenrand rechts. Nach dem Scrollen (Screenshot 02) sind der linke Schatten und der Rahmen zu sehen; Endbestand 80,00 € und 1.040,00 € lesbar.
- Verschlechterung: nein. Die Buchstabe-für-Buchstabe-Umbrüche sind weg; Zahlbericht und Zählprotokoll unverändert und gut lesbar; Druck (A4) laut Test unverändert; die kleinen Tabellen (Übertragskorrektur, Gesamt) bleiben ohne Rahmen und ohne Hinweis.
- Spaltenreihenfolge: siehe Befund 1, nur als Folgezeile.

Urteil: OK
