# UI-Review Runde 1

## Umfang der Prüfung
Oberflächenanteil des Diffs: `web/app/src/components/data-export-panel.tsx` (429-Anzeige, Problemliste "Kern: …"), `web/app/src/lib/data-export.ts` (nur Kommentar/Typen, keine Darstellung), `web/app/src/locales/{de,en}.json` (neue Schlüssel `dataExport.core`, `dataExport.coreStatus.*`, `dataExport.error.rateLimited(Later)`), `web/app/src/pages/my-data.test.tsx` (Vitest). Die HTML-Bericht-Vorlage (`core/internal/dataexport/report.go`) ist serverseitig gerendertes HTML für die ZIP, kein Teil der React-Oberfläche, aber zur Vollständigkeit mitgeprüft.

## Befunde
1. [niedrig] `web/app/src/components/data-export-panel.tsx:84` – Die Verschiebung von `time` (vorher nach `problems`, jetzt vor `run`) ist eine reine Umordnung ohne Verhaltensänderung; kein Befund, nur zur Nachvollziehbarkeit erwähnt.
2. [niedrig] `web/app/src/components/data-export-panel.tsx:197-201` – Bei Kern-Problemen wird der Status über `t([...])` mit zwei Fallback-Schlüsseln (`coreStatus.*` dann `status.*`) aufgelöst. Das ist ein etwas verschachtelter Mechanismus, aber korrekt: `coreStatus` deckt genau die drei Kern-Statuswerte ab (`error`, `too_large`, `files_incomplete`), die übrigen (`unreachable`, `invalid`) sind laut `data-export.ts`-Typ ohnehin nur für Module möglich und fallen auf den generischen Text zurück. Keine Änderung nötig, nur dokumentiert.

## Prüfung gegen die Vorgaben
- **Material 3 / Tokens:** Keine neuen Farbwerte oder Inline-Styles; die neue Fehlermeldung nutzt den bestehenden `aria-live="assertive"`-Container mit `text-error` (Token). Keine neuen Komponenten, bestehende Struktur wiederverwendet.
- **Responsiv:** Keine neuen Layout-Elemente, nur zusätzlicher Text im bestehenden Fehler-/Listen-Bereich; Zeilenumbruch über vorhandenes `wrap-anywhere`/Flex-Layout, wie bei den übrigen (teils längeren) Fehlertexten.
- **Hell/Dunkel & Barrierefreiheit:** Keine neuen interaktiven Elemente, Fokus/Rollen unverändert; die Problemliste nutzt weiterhin `<li>` mit Text statt Farbcodierung; die Statusinformation steht als Text, nicht nur farblich.
- **i18n:** Alle neuen Texte ausschließlich über `t()` mit Schlüsseln in `de.json`/`en.json`, keine festen Strings im Code. Vitest prüft ausdrücklich `expect(error).not.toMatch(/dataExport\./)`, also dass kein roher Schlüssel durchrutscht, für beide Sprachen.
- **PWA/Netz:** Keine externen Schriften/CDNs hinzugefügt; `Intl.DateTimeFormat` ist eingebaut.
- **Bericht-HTML (serverseitig):** `report.go` nutzt weiterhin `html/template` (nicht `text/template`), wodurch `<script>` in Titeln/Kachel-Inhalten/Dokumenttiteln automatisch als Text escaped wird (passend zu Akzeptanzkriterium 6). Neue Abschnitte folgen demselben Tabellen-/Absatz-Muster wie die bestehenden Modul-Abschnitte, keine neuen festen Farben oder Layouts.
- **Vitest:** Die neuen Tests prüfen den 429-Text mit Uhrzeit in de und en sowie die Namensgebung des Kern-Bereichs in der Problemliste; beide laut Bericht grün (14/14).

Keine Befunde der Schwere „hoch“ oder „mittel“.

Urteil: OK
