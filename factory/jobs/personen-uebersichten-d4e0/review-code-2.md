# Code-Review Runde 2
Prüfungen: kein volles ./scripts/check (laut Auftrag). Gezielt gelaufen: vitest who-may-what, module-people und module-detail (21 Tests grün), `tsc --noEmit` in web/app grün, `go test ./docs/...` grün (Hilfe je 29 Zeilen, Limit 60 eingehalten). Browsercheck, E2E und Druckansicht nicht gelaufen (Docker).

## Befunde
1. [niedrig] web/app/src/index.css (`body:has([data-print-overview]) { page: wide }`) – Die benannte Seite ist nur durch Lesen geprüft. Chromium und Firefox unterstützen `page:`, aber ob keine leere erste Seite entsteht, zeigt nur der Druck. → Einmal im Browser-Druck ansehen (steht schon in build.md).
2. [niedrig] web/app/src/pages/who-may-what.tsx (`toggle`) – Das Zuklappen per Spaltenkopf gibt den Fokus nicht zurück. Das ist unkritisch, denn der Fokus liegt dann noch auf dem Kopf. Nur „Schließen“ setzt ihn zurück. → Keine Änderung nötig.
3. [niedrig] web/app/src/pages/who-may-what.tsx (`openers`) – Steht dieselbe Funktion bei mehreren Personen in der Handy-Liste, merkt sich die Map nur den zuletzt angetippten Knopf. Das ist gewollt und genügt. → Keine Änderung nötig.

## Bewertung der Behebung
- Code 3 (Importreihenfolge) und Code 4 (Anker): Der Anker liegt jetzt auf der Überschrift (`tabIndex=-1`, `focus-visible`-Ring). `aria-labelledby` verweist auf dieselbe ID. Das ist sauber, ein Test prüft es.
- UI 1: Der Tabellencontainer hat `role="region"`, `aria-label`, `tabIndex=0` und einen Fokusring. Behoben.
- UI 2 und UX 1: Die Bereiche stehen über der Tabelle und der Liste. Beim Öffnen bekommt ihre Überschrift den Fokus über einen Effekt, der den Zustand sofort zurücksetzt. Das ist ohne Schleife und ohne Polling. „Schließen“ gibt den Fokus an den Auslöser zurück. Ist der Auslöser nicht mehr im DOM, bleibt es folgenlos. Es gibt keine Regression im Panel-Fokus. Mehrere offene Bereiche sind möglich und bleiben unabhängig.
- UI 3 und UX 2: Die Handy-Liste hat eigene Knöpfe (`aria-expanded`, `aria-controls` nur geöffnet, `min-h-12`, `min-w-12`). Die Bereiche haben immer einen Schließen-Knopf. Die Einleitung stimmt wieder auf allen Größen. Der Schlüssel `whoMayWhat.listItem` ist entfernt und nirgends mehr benutzt.
- UI 4 und UX 5: Die Summenzeile im Druck enthält nur Zahlen, keine Namen, und steht nur ohne Abteilungsfilter. `@page wide` steht im Druckblock. Der bestehende Rand `@page { margin }` gilt auch für die benannte Seite. `page` liegt auf dem body und löst deshalb keinen Umbruch vor der Übersicht aus. Die Aussage, `@page` je Ansicht gehe nicht, war im Review 1 zu pauschal. Die Umsetzung ist plausibel. `print:wrap-break-word` ersetzt `wrap-anywhere`.
- UI 5: `min-w-12` ist gesetzt (`toggleClass`).
- UX 3 und UX 4: Leertext und Kürzung nach 3 Sätzen mit Plural `rightsMore_one/_other` in de und en. Die Tests decken „und 2 weitere Rechte“ ab.
- UX 6: Die Zeilentönung per Token (`even:`), im Druck transparent. Ein Hinweis zum seitlichen Verschieben steht in der Hilfe. Das genügt.
- UX 7: Hilfe de und en angeglichen und gleich lang (29 Zeilen).
- Security 1: `departmentsRead` ist `grantsHaveSomewhere(members.read) || grantsHaveSomewhere(departments.write)`. Es steht als Effektabhängigkeit, auf Seite und Modulabschnitt. Während die Rechte laden, gilt `true` (wie bei den Gruppen). Der Effekt startet aber erst bei `ready`, es geht also keine verbotene Anfrage raus. Die Tests „kein /departments ohne Recht“ gibt es in beiden Testdateien. Die Rechteprüfung für departments ist damit sauber. Ohne das Recht fehlt der Abteilungsfilter, die Seite funktioniert aber weiter.
- Die Ressourcen sind unverändert sparsam: Abort bleibt, es gibt keine neuen Abfragen.
- Konventionen: Kommentare erklären das Warum, Token-Klassen ohne feste Farben, i18n in beiden Sprachen.

Es gibt keine Befunde „hoch“ oder „mittel“. Offen bleiben nur Browsercheck, E2E und die Druckansicht, die Docker brauchen.

Urteil: OK
