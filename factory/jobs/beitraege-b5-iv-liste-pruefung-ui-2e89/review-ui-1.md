# UI-Review Runde 1
Geprüft: Diff `main...HEAD` gegen spec.md und build.md (neue Seite `/audit`, Abschnitt Vorabankündigung, Rücklastschrift-Dialog). Nur statisch gelesen, kein Browserlauf (build.md meldet `browsercheck --module beitraege` mit 40/40 grün).

## Befunde
1. [niedrig] web/beitraege/src/pages/audit.tsx:221 – Auf dem Handy ist jede Karte ein `<h2>` (Zeitpunkt). Bei vielen Einträgen bläht das die Überschriftennavigation auf, und der Abschnitt „CSV“ (Zeile 101) steht auf derselben Ebene. → Karten als `<li>` mit `<p class="text-title-medium">` oder `<time>` darstellen. Die Überschrift bleibt dem CSV-Abschnitt.
2. [niedrig] web/beitraege/src/pages/audit.tsx:228,232 – In den Karten steht `detail` roh (unbekannter Wert) in einer `dd` mit `text-end`, aber ohne `break-words`/`min-w-0`. Ein langes Wort kann bei 360 px die Grid-Spalte sprengen. Gleiches gilt für Tabellenzellen (Zeile 202), die aber in `overflow-x-auto` liegen. → `break-words` an `dd` und Zelle setzen.
3. [niedrig] web/beitraege/src/pages/audit.tsx:151 – Der Referenz-Link hat `justify-end`. In der Tabelle sind die Spalten `text-start`, also sitzt der Link rechtsbündig und die Referenz springt gegenüber „gelöscht“ und „–“. → `justify-end` nur in den Karten verwenden, z. B. über eine Prop oder `sm:justify-start`.
4. [niedrig] web/beitraege/src/pages/audit.tsx:95 – „Zurücksetzen“ ist ohne Datum gesperrt, nennt den Grund aber nicht per `aria-describedby`. Die Spec fordert das für gesperrte Knöpfe. → Hinweis `audit.sinceHint` verknüpfen oder den Knopf nicht sperren.
5. [niedrig] web/beitraege/src/pages/audit.tsx:60 – Wenn die Anfrage nach einem Datumswechsel fehlschlägt, bleibt der CSV-Knopf aktiv und lädt für ein Datum, dessen Bericht nicht angezeigt wird. Das ist funktional in Ordnung, nur ein Hinweis.
6. [niedrig] web/beitraege/src/pages/collection-new.tsx:355 – Eine Erfolgsmeldung („Liste erzeugt“) und der Knopfzustand wechseln, während die Vorschau neu lädt. Die `PageMessage` liegt im selben Abschnitt, daher bleibt die Meldung sichtbar. Das ist positiv, ich nenne es nur zur Kenntnis.

## Zusammenfassung nach Kriterien
- **Material 3:** Nur Token-Klassen (`text-title-medium`, `bg-surface-container-low`, `border-outline-variant`, `rounded-medium`), keine festen Farben, keine Inline-Styles. `Button`, `Input`, `Select`, `Field`, `PageHeader`, `Empty`, `ErrorView` und `Loading` werden wiederverwendet.
- **Responsiv:** Die Knöpfe sind am Handy `w-full` mit der Standardhöhe, und die Links haben `min-h-12 min-w-12`. Die Tabelle wird auf schmalen Bildschirmen zur Kartenliste und liegt sonst in `overflow-x-auto`. Die Aktionsleiste in `collections.tsx` bricht per `flex-wrap` um. Browsercheck 360 px/Desktop ist grün.
- **Hell/Dunkel und Kontrast:** Es gibt nur Rollen-Tokens. Der Fehler- und Warnhinweis nutzt `error-container`/`on-error-container`.
- **Barrierefreiheit:** Die Tabelle hat `caption` (sr-only) und `th scope` für Spalten und Zeilen. Die Zählung steht in `role="status"`. Gesperrte Knöpfe nennen den Grund per `aria-describedby` (Vorabankündigung, CSV offline). Der Dialog hat `role="alert"` am Fehler und das sr-only-Präfix „Warnung:“. Bei Art und Referenz steht keine Information nur über Farbe. Offene Punkte sind nur 1 und 4.
- **PWA/offline:** Die Knöpfe sind offline gesperrt und erklärt (`collect.offline`). Es gibt keine externen Schriften oder CDNs. Liste und CSV landen nicht im Query-Cache, nur der Bericht ohne Namen und IBAN.
- **Sprachen:** Die Knöpfe und Felder sind `w-full` bzw. `sm:max-w-xs` mit Umbruch. Lange de- und fi-Texte brechen das Layout nicht. Nur der rohe `detail` (Befund 2) ist ungeschützt.
- **Spec-Abdeckung:** Abschnitt nur mit `beitraege.einziehen`, nicht bei leerer Vorschau. Sprachauswahl, Fenster vor dem `await`, `sending`-Ref und Häkchen-Reset sind umgesetzt. `/audit` hat Link, Hilfe-Anker, „Seit“, „Zurücksetzen“ und CSV mit Sprache. Der Dialog hat Unumkehrbarkeit, Laden und Fehler mit Wiederholen, und „Buchen“ ist gesperrt.

Keine Befunde der Schwere hoch oder mittel.

Urteil: OK
