# UI-Review Runde 1
## Befunde
1. [niedrig] modules/finanzen/internal/printout/report.css:54-55 – Im gescrollten Zustand (mobile-*/02-kassenbericht-breite-tabelle-gescrollt.png) liegt unter der letzten Zeile die Tabellenlinie knapp über dem Rahmen-Unterrand; der Fokusrahmen und die Zeilenlinie wirken dort doppelt. Kein Leerraum mehr, Rahmen schließt bündig ab → kein Handlungsbedarf, nur beobachtet.
2. [niedrig] modules/finanzen/internal/printout/report.css:63 – `.kind { display: none; }` entfernt Kopf und alle Zellen gemeinsam (Test `kindColumn` sichert das). Kein versetzter Kopf, keine Lücke; die Leerzeile `colspan="6"` bei „Keine Konten.“ bleibt harmlos. Die Art (Kasse/Bankkonto) fehlt am Handy, ist aber aus dem Kontonamen ableitbar (Maintainer-Entscheidung) → in Ordnung.
3. [niedrig] Abschlussnachweis (abschluss/mobile-hell/druckansicht-mit-unterschriftszeile/01-druckansicht-unterschriftszeile.png) – Der Ausschnitt beginnt unterhalb des Vereinsnamens; die Gewichtsänderung (600) ist daher am Screenshot nicht prüfbar. Der Text liegt randlos am Bildrand, weil das Bild die Druckansicht ohne Seitenrand zeigt (@page-Rand greift nur im Druckdialog) → nur Hinweis; Blattkopf bitte einmal im Browsercheck als Ausschnitt mit Vereinsnamen belegen.

## Beurteilung
- Tabelle bei 360 px (hell; die Seite ist bewusst immer hell, `color-scheme: light`, daher sehen hell/dunkel gleich aus): Konto, Anfangsbestand, Zugänge lesbar, ohne Umbruchzwang außer „Anfangsbestand 1.1.“ und Kontoname (zwei Zeilen, ok). Kopf und Zellen fluchten. Scroll-Schatten rechts zeigt, dass es weitergeht; gescrollt sind Abgänge und Endbestand vollständig sichtbar.
- Hinweis „zum Weiterlesen seitlich scrollen oder wischen“ steht direkt über der Tabelle, grau #5f5f5f auf Weiß (ca. 6,4:1, AA erfüllt), verständlich, nur am Schmalbildschirm; „scrollen“ deckt Tastatur/Maus ab. Rahmen ist fokussierbar mit Rolle und Label, Fokus sichtbar (2 px).
- Desktop: unverändert, Spalte „Art“ vorhanden, Tabellen bündig, kein Layoutunterschied.
- Druck unverändert (Test `outsideScreen` hält die Regeln außerhalb @media screen fest).
- Blattkopf: Vereinsname Gewicht 600 entspricht `.club` der Server-Druckseiten → stimmig (Code-seitig; siehe Befund 3).

## Empfehlung für Folgezeile: Endbestand bei 360 px ganz im Bild
Wichtigste Zahl ist der Endbestand; er sollte nicht hinter einer Wischgeste liegen. Reihenfolge nach Eignung:
1. Karten je Konto am Schmalbildschirm (`@media screen and (max-width: 40rem)`: `tr` als Block, `td::before` mit Beschriftung per `data-label`, Endbestand fett zuerst oder zuletzt, kein Scrollrahmen, kein Hinweistext nötig). Beste Lesbarkeit, keine verlorene Information; Preis: Beschriftungen müssen in der Vorlage stehen (Server rendert Deutsch, daher ohne i18n-Problem), `th`-Semantik für Screenreader mit `role` beibehalten bzw. Tabelle nicht auf `display:block` umstellen, ohne Rollen zu retten.
2. Spalte „Zugänge“/„Abgänge“ zusätzlich ausblenden und stattdessen eine Zeile „Saldo“ – verfälscht aber den Bericht (Zahlen fehlen), nur mit Maintainer-Entscheid.
3. Endbestand als erste Zahlenspalte (nach Konto) – ändert Reihenfolge nur am Handy, bricht die Lesart Anfang → Zu → Ab → Ende; nicht empfohlen. Sticky letzte Spalte (`position: sticky; right: 0`) hält den Endbestand sichtbar, überdeckt aber beim Scrollen andere Zahlen und braucht Hintergrundfarbe; als Notlösung möglich.
Meine Empfehlung: Variante 1, gleiche Technik dann auch für Kostenstellen/Bereiche prüfen (deren Tabellen scrollen weiterhin).

Urteil: OK
