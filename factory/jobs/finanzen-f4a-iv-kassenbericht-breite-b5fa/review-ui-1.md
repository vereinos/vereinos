# UI-Review Runde 1

Geprüft: Diff `modules/finanzen/internal/printout/` (report.css, report.go, overview.go), build.md und die Screenshots von Kassenbericht und Jahresübersicht (mobile-hell, mobile-dunkel, desktop-hell, desktop-dunkel, Druck). Der Zahlbericht wurde nur nach Dateiliste und Diff beurteilt. Er enthält keinen Rahmen.

Eigener Befund zum Bild: Die Druckseiten sind eigenständige helle Dokumente. In mobile-dunkel und desktop-dunkel sind sie hell, wie in mobile-hell und desktop-hell. Die feste Farbe #5f5f5f ist darauf konsistent. Der Kontrast liegt bei etwa 6,3:1 auf Weiß und damit über AA.

## Befunde
1. [niedrig] report.css (@media screen and (max-width: 40rem) .wide-hint) – Der Hinweis erscheint bei jeder Breite bis 640 px, auch wenn die Tabelle gar nicht überläuft (z. B. Kostenstellen bei 600 px, 3-Spalten-Tabellen). → Optional nur bei tatsächlichem Überlauf einblenden (kleines Skript wäre aber gegen die CSP). Alternativ die Grenze auf etwa 30rem senken. Kein Blocker.
2. [niedrig] report.go:281–304 – Der Hinweis steht nur einmal vor den vier Bereichstabellen (Schwelle). Auf dem Handy sind sie durch Überschriften getrennt. Die Schatten und die angeschnittene Spalte „Einnahmen 2024“ am rechten Rand sind bei jeder Tabelle sichtbar (Screenshot 03). → Das reicht. Der Hinweis einmal je Abschnitt ist ausreichend, ein Hinweis je Tabelle wäre Lärm.
3. [niedrig] report.css (.wide, Schatten) – Der Scroll-Schatten ist dezent (alpha 0,25, 0,75 rem). Er ist sichtbar, aber schwach. Er ist nicht die einzige Information, denn der Hinweis und die angeschnittene Spalte zeigen das Weiterscrollen ebenfalls. → Kann so bleiben. Optional alpha 0,35.
4. [niedrig] Screenshot 02 (Fokusring) – Im Rahmen bleibt unter der Tabelle eine leere Zeile (Tabellenrand unten). Der Fokusring ist schwarz, 2 px und gut sichtbar, passt in 360 px und wird nicht abgeschnitten. → Nur kosmetisch: margin-bottom der Tabelle im Rahmen auf 0 setzen.
5. [niedrig] Screenshot jahresubersicht 03 – Die Ampel-Tabelle hat eine unnötig hohe Kopfzeile (leere zweite Zeile durch die Kopfzellen der abgeschnittenen Spalten). Die erste Spalte bricht auf drei Zeilen. → Lesbar, kein Blocker.

## Beurteilung der Punkte
- Lesbarkeit bei 360 px: Die Beträge stehen einzeilig. Die Spaltenköpfe brechen an Wortgrenzen („Anfangsbestand / 1.1.“). Es gibt keine Buchstabe-für-Buchstabe-Umbrüche mehr. Die Seite selbst scrollt nicht horizontal. Die erste Spalte bricht an Wortgrenzen („B1 / Barkasse“). Die Breiten sind sinnvoll, die Tabellen sind nicht unnötig breit. Die Jahresübersicht-Bereichstabelle ist nur knapp breiter als der Schirm.
- Erkennbarkeit des Weiterscrollens: Hinweis, Schatten und angeschnittene Spalte zusammen genügen.
- Tastatur: Der Rahmen hat role=region, tabindex=0 und ein aria-label je Tabelle. Native Pfeiltasten-Scrolls sind möglich. Der Fokusring ist sichtbar.
- Kontrast: Der Hinweis (#5f5f5f auf Weiß) und die Vorjahresspalte (gleiche Farbe) erfüllen AA. Die Ampel zeigt Symbol plus Text, nicht nur Farbe.
- Desktop: unverändert gut. Die Tabellen nutzen die volle Breite, kein Hinweis, kein Rahmen sichtbar.
- Druck/A4: unverändert (02-kassenbericht-druck.png zeigt keinen Hinweis, keinen Rahmen, keinen Schatten). Der Vorjahresbereich ist schwarz. Der Test narrow_test.go sichert den Print-Block ab.
- Vereinsname-Zeile (K-S2) und Kopf: in allen Ansichten in Ordnung. Das Entwurf-Siegel bleibt sichtbar, es gibt keine Überlappung.
- PWA/Schriften: keine externen Ressourcen, nur CSS. i18n: Der Hinweis und die aria-labels stehen als deutscher Text in der Server-Druckseite, wie die bestehende Seite. Lange Wörter (Finnisch) laufen in den Rahmen und werden gescrollt statt umgebrochen. Das passt.

Urteil: OK
