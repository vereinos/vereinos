# UI-Review Runde 1

## Befunde
1. [niedrig] `web/imkerei/src/components/hive-layout.tsx:84` – Die scrollbare Region (`role="region"`, `tabIndex=0`) hat kein `aria-label`/keine sichtbare Beschriftung, die auf die Pfeiltasten-/Tastaturbedienung hinweist; nur `aria-label={t('layout.title')}` ("Lageplan"). Das reicht für den Namen der Region, Screenreader-Nutzende erfahren aber nicht, dass sie horizontal scrollbar ist. Kein Pflichtbefund laut WCAG (Scrollcontainer mit `tabIndex=0` ist hinreichend bedienbar), nur eine Anregung für spätere Runden.

## Prüfung
- **Material 3:** Nur Tokens (`bg-surface-container-high`, `text-on-surface-variant`, `border-outline-variant`, `rounded-medium`, `text-title-small` usw.), keine festen Farben oder Inline-Styles außer `style={{gridRow, gridColumn, gridTemplateColumns}}` für die CSSOM-Platzierung, was die Spezifikation ausdrücklich so vorsieht (CSP-verträglich). Der Umschalter folgt sichtbar dem bestehenden Liste/Karte-Muster.
- **Responsiv:** Browserbericht (`WT/.cache/browsercheck/20261103T191029Z`) zeigt den Ablauf `imkerei/lageplan` grün in allen vier Projekten (desktop-hell/-dunkel, mobile-hell/-dunkel), axe ohne Befund, keine Seiten-Scrollleiste bei 360 px. Screenshots (`12-lageplan.png`, `13-lageplan-zwei-volker-auf-einem-platz.png`) bestätigen lesbare Kacheln bei 360 px, Zellen und Umschalter ≥48 px (Spaltenbreite `minmax(7rem, 1fr)`, `min-h-12`/`min-w-12`). Die drei Hinweise im Bericht (`Zum Inhalt springen`, Stände-Breadcrumb-Link, Checkbox 20×20 px) betreffen unveränderten Bestandscode, nicht diesen Diff.
- **Hell/Dunkel:** Beide Themen in den Screenshots erfolgreich geprüft, Kontraste wirken ausreichend (M3-Tokens tragen das Theming automatisch).
- **Barrierefreiheit:** Dubletten-Hinweis „N Völker auf diesem Platz“ steht als Text, nicht nur als Farbe. Leere Plätze sind `aria-hidden`. Jede Kachel ist ein fokussierbarer `Link` mit sichtbarem `outline-ring`-Fokusrahmen. Platzeingabe im Formular ist rein über zwei Zahlenfelder lösbar (kein Drag&Drop, erfüllt 2.5.7), mit `aria-describedby` am Fieldset für den Hilfetext und Fehlermeldungen je Feld.
- **PWA:** Offline-Pfad bedacht: `saveHives`/`StoredHive` übernehmen `positionRow`/`positionCol` auch als `null`; alte Schnappschüsse ohne diese Felder zeigen den Hinweistext statt eines Fehlers. Keine externen Schriften/CDNs im Diff.
- **Sprachen:** de/en-Schlüssel vollständig inkl. Pluralform `layout.shared_one/_other`; Kacheltexte nutzen `break-words`/`min-w-0`, damit lange Namen/Übersetzungen das Raster nicht sprengen.

Urteil: OK
