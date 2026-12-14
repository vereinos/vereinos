# UI-Review Runde 1

## Geprüft
- `git diff main...HEAD -- web/` (transport-core-update.tsx, core-update.ts, admin-transport.tsx, admin-home.tsx, locales/{de,en}.json, e2e-Flow)
- Berichte `WT/.cache/browsercheck/{kern-update,transport}/report.md` + `report.json` (jeweils 4/4 grün, CSP ok, Konsole ok, axe ok)
- Screenshots (u. a. `04-ruckweg-mit-protokoll.png` mobil hell/dunkel)

## Befunde
1. [niedrig] `web/app/src/pages/admin-home.tsx:72-86` – Die Fehlerkachel auf der Startseite zeigt Titel/Text/Knopf in `error-container`-Tokens, aber ohne das `TriangleAlert`-Symbol, das die gleichartigen Karten in `transport-core-update.tsx` (Zeile 201, 77) verwenden. Informationsgehalt ist durch den Text bereits vollständig (kein reiner Farbcode-Verstoß), aber zur Konsistenz könnte dasselbe Icon ergänzt werden.

## Einzelprüfungen
- **Material 3 / Tokens:** Durchweg `bg-error-container`/`text-on-error-container`, `bg-surface-container-low`, `text-title-medium` usw. aus `web/ui`; keine Hex-Werte, kein `style=`. `wrapButtonClass` (bestehende Komponente) statt Neubau für umbrechende Knopf-Texte wiederverwendet. `HelpLink` wiederverwendet statt neu gebaut.
- **Live-Region/Fortschritt:** `admin-transport.tsx:684` (`aria-live="polite"`, `sr-only`) wird bei jedem Schrittwechsel befüllt (`setAnnounce`, Zeilen 313, 329, 333, 346, 481); „Kern startet neu …“ wird bei Zeile 329 gesetzt, wenn der Kern nicht erreichbar ist. Die sichtbare Phase (`transport.core.restarting`) steht zusätzlich in `transport-core-update.tsx:121`. Der laufende Schritt im `<ol>` wird zusätzlich über `font-medium` hervorgehoben (nicht nur Farbe).
- **Rückweg-Karte in Fehlerfarbe:** `CoreUpdateResult` (Zeile 193-263) nutzt `bg-error-container`/`text-on-error-container` zusammen mit Warnsymbol (`TriangleAlert`, nicht nur Farbe) und vollständigem Text je Ergebnis/Code/Schritt.
- **Protokoll:** `<details>`/`<summary>` mit `<pre role="region" tabIndex={0} aria-label=…>` (Zeile 225-237) – fokussierbar, per Tastatur scrollbar (`overflow-auto`), `whitespace-pre` lässt lange Zeilen innerhalb des `<pre>` scrollen statt die Seite zu verbreitern (Screenshot `04-ruckweg-mit-protokoll.png`: keine horizontale Seitenrolle bei 360 px). Downloadknopf („Protokoll herunterladen“, Icon `Download`) baut einen Blob im Browser, kein CDN/Netz nötig – PWA-/Offline-tauglich im Rahmen der ohnehin laufenden Verbindung zum Kern.
- **Startseiten-Kachel:** `admin-home.tsx` zeigt die Karte nur mit `core.transport.apply`-Recht, mit Link zum Transport; deckt laut Build-Notiz auch `refused` ab (abweichend vom Spec-Wortlaut „bei Rückweg“, aber nachvollziehbar begründet: asynchrone Ablehnung könnte sonst unbemerkt bleiben). Das ist eine Erweiterung, keine Lücke gegenüber der Spezifikation.
- **Material-3/Hell-Dunkel:** `browsercheck` lief für `desktop-dunkel`, `desktop-hell`, `mobile-dunkel`, `mobile-hell` jeweils grün inkl. axe; keine Kontrast-/ARIA-Befunde in den Reports.
- **48-px-Ziele:** Beide Berichte melden mehrere Hinweise „< 48 px (mobil)“ (Sprunglink, Text-Links `HelpLink`, der Link „Zu Verwaltung → Löschungen“ und `<summary>Protokoll anzeigen</summary>`). Das ist nach Sammeljob 5 (`d9ec50b`, gemergt in `main`) das dokumentierte, akzeptierte Hinweis-Muster für Text-Links/Sprungmarken (kein Fehler, `Exit 0`) – dieser Job kollidiert nicht damit, sondern reiht sich ein (gleiche Klassen `rounded-small`/`underline`, gleiches Verhalten wie bei `HelpLink` überall sonst).
- **Sprachen:** de/en vollständig und parallel ergänzt (je 96 neue Zeilen); lange deutsche Sätze nutzen `wrap-anywhere`/`wrapButtonClass`; Hilfe-Anker `#kern-update` und `#kern-rueckweg` existieren in `docs/hilfe/{de,en}/transport.md`.

Urteil: OK
