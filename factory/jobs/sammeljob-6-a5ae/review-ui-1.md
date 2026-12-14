# UI-Review Runde 1

## Geprüft
- `git diff main...HEAD -- web/`: Neuladen nach Kern-Update (`admin-transport.tsx`, `transport.ts`), geänderte Hilfe-Links (`transport-core-update.tsx`, `admin-modules.tsx`, `help.ts`), zugehörige Tests (`admin-transport-core.test.tsx`, `admin-modules.test.tsx`, `kern-update.spec.ts`).
- Browsercheck-Bericht `WT/.cache/browsercheck/20261113T133441Z/report.md`: Exit 0, 68/68 Abläufe grün (alle vier Ansichten je Ablauf), darunter `core/kern-update` und `core/transport` vollständig grün; keine neuen Befunde, keine axe-Hinweise für Transport- oder Hilfeseiten.
- Alle `HelpLink`-Ziele (`helpHref('kern-update', 'ablauf'|'rueckweg')`, `helpHref('supervisor', 'pruefen')`) stimmen mit `HELP_PAGES` und `docs/hilfe/hilfe_test.go` überein; keine toten Verweise auf alte Anker (`transport#kern-update`, `transport#kern-rueckweg`, `module#verbinden`) mehr im Code.

## Befunde
1. [niedrig] `web/app/src/pages/admin-transport.tsx:565-566` – `setAnnounce(t('transport.core.reloading'))` und `browserPage.reload()` laufen im selben Tick; Screenreader bekommen die Live-Region-Ansage „Die Seite wird neu geladen …“ eventuell nicht mehr vollständig vorgelesen, bevor das Dokument entladen wird. Unkritisch, da nach dem Reload ohnehin wieder ein fokussierbarer Schritt-Titel erscheint (bestehendes Muster), aber ein kurzer `requestAnimationFrame`/`setTimeout(0)` vor `reload()` würde die Ansage zuverlässiger machen.

## Bewertung
- Fokus/Zustand nach Reload: Die Seite liest beim Mount sofort `takeReplan()` (löscht das Merkzeichen in jedem Fall) und rechnet bei gesetztem Merkzeichen + gespeicherter Datei den Plan sofort neu (Schritt 2) bzw. zeigt bei Fehlschlag Schritt 1 mit „Weiter mit …“ und Meldung – wie in Spec/Build beschrieben und durch Tests (`admin-transport-core.test.tsx`, Abschnitt „the start after the reload“) sowie den e2e-Ablauf „aktualisiert, Seite neu geladen“ (`page.waitForEvent('load')`) abgedeckt. Vorhandenes Fokus-Muster (neue Überschrift je Schritt nimmt den Fokus) bleibt dadurch unverändert gültig.
- Fehlerfall in Schritt 1: Der e2e-Ablauf `play()` simuliert `/api/v1/modules/jobs` und den Plan mit 503 (kein Supervisor); Vitest-Fälle prüfen Plan ohne Supervisor, scheiternden Plan (409 → Schritt 1 mit Fehlermeldung) und laufendes Kern-Update (bisheriges Verhalten, kein verfrühtes Neuplanen).
- Hilfe-Links: Alle geänderten `helpHref`-Aufrufe zeigen konsistent auf die neuen Seiten `kern-update` und `supervisor`; Tests und `hilfe_test.go` sind entsprechend angepasst, keine verwaisten Anker gefunden.
- Keine Layout-Regression erkennbar: keine neuen Inline-Styles/Festfarben, keine neu gebauten Komponenten (bestehende `HelpLink`, `Button`, Karten wiederverwendet), Browsercheck bestätigt 360 px/Desktop sowie hell/dunkel für `core/transport` und `core/kern-update` grün.

Urteil: OK
