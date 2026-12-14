# UI-Review Runde 1

Angesehen (WT/.cache/browsercheck/20261129T203340Z/vorjahr/screenshots/finanzen-vorjahr/haushalt/): mobile-hell 01 (angeboten), mobile-dunkel 02 (übernommen), desktop-dunkel 01 (angeboten), desktop-hell 02 (übernommen). Nicht angesehen: mobile-dunkel 01, mobile-hell 02, desktop-hell 01, desktop-dunkel 02/03. Der Ordner liegt unter `vorjahr/`, nicht unter `screenshots/` des Hauptlaufs; `finanzen/haushalt` zeigt den Ablauf ohne Vorjahr und ist für die Änderung nicht relevant. Der Browserlauf war grün (axe, Konsole, 360 px).

Wichtig zur Einordnung: Die Fotos 02 zeigen nach der Übernahme eine spätere Statusmeldung („Die Position Spenden ist geändert“), nicht die Meldung „… übernommen – Beträge bitte prüfen“; das Kennzeichen „deaktiviert“ ist auf keinem der angesehenen Fotos zu sehen (der Ablauf hat keine deaktivierte Kategorie). Beides ist daher nur per Code geprüft, nicht per Foto.

## Befunde
1. [niedrig] web/finanzen/src/pages/budget.tsx:~357 (`copy`) – Nach der Übernahme verschwindet der Knopf; `focus.remember` wird gesetzt, aber `restore` nie aufgerufen, der Fokus fällt auf `body`. Die Meldung ist eine Live-Region (`role=status`, `aria-live=polite`), wird also angesagt; Tastaturnutzer beginnen aber oben. Das entspricht dem bestehenden Verhalten von „Haushaltsplan aufstellen“ → Fokus auf die Meldung (`<Message focus>`) oder auf „Position hinzufügen“ setzen, auch für `create`.
2. [niedrig] budget.tsx:`CopyOffer` – Zusammenfassung hängt per `aria-describedby` am Knopf (gut), liegt aber optisch eng unter dem Knopf (gap-1) und trennt ihn von „Leer aufstellen“. Hierarchie stimmt (gefüllt → Outline, Outline ≥ 48 px laut Foto, untereinander bei 360 px, Zeile bricht um via `break-words`); ein größerer Abstand nach dem Text wäre nur Feinschliff. Im mobilen Foto ist der Text durch die untere Navigation abgeschnitten, das ist Scrollposition, kein Fehler.
3. [niedrig] budget.tsx:~790 (`mark`) – Badge „deaktiviert“ (Text, Outline, `ms-2`) vermittelt den Zustand per Wort, nicht nur Farbe; Tokens über `Badge`, kein fester Wert. Im Mobil-Layout steht es im Fließtext hinter dem Namen und kann umbrechen (zulässig). Keine Änderung nötig; bitte im vitest/E2E prüfen, dass beide Layouts (Tabelle/Karte) es zeigen – ist per `data-inactive` vorbereitet.
4. [niedrig] Ladezustand `Skeleton` (`h-12 w-full max-w-80`) mit `sr-only`-Status: sinnvoll; beim Übergang Skeleton → Knopf springt das Layout leicht (Knopf plus Zusammenfassung höher). Hinnehmbar.

## Geprüft ohne Befund
- Tokens/Komponenten: nur `Button`, `Badge`, `Skeleton`, `Alert` aus `@vereinos/ui`, keine festen Farben, keine Inline-Styles.
- Hell/Dunkel: Primär- und Outline-Knopf, Zusammenfassung (on-surface-variant) in beiden Themen gut lesbar.
- Tippflächen: Knöpfe auf den Fotos ca. 48 px hoch, volle Breite bei 360 px.
- Sprachen: Texte mit `break-words`, Knopf umbricht bei langen Übersetzungen (Finnisch) in der Spalte; Zahlen/Datum per `Intl`-Formatierung der Sprache.
- Offline/PWA: keine neuen externen Ressourcen; Fehler im Vorjahresabruf gelten still als „kein Angebot“.
- Fehlermeldungen für 409 laufen über `ChangeError` (Alert), de + en vorhanden.

Urteil: OK
