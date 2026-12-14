# Security-Review Runde 1

## Befunde
Keine.

## Ohne Befund geprüft
- **Zugriff serverseitig:** `modules/finanzen/internal/api/server.go:235-239`: Vorschau und POST verlangen `RightBook`, Liste, Einzelzählung und Bericht `RightRead`, alle mit `partialFiltered`. `ownAccount` antwortet mit 404 für Konten außerhalb des Scopes (IDOR). Die Oberfläche blendet nur aus: `CountPage` zeigt ohne `may.book` die Seite ohne Zugang, der Knopf im Kassenbuch erscheint nur mit `may.book` bei aktiver Barkasse. Am Go-Code des Moduls ändert sich außer der Version nichts.
- **Pfad und Query:** Konto-ID und Zähl-ID gehen durch `encodeURIComponent` (`id()` in `lib/api.ts`), der Tag ebenso, das Jahr ist eine Zahl. Links zu `/book` und `/` kodieren die Konto-ID. Es gibt kein `dangerouslySetInnerHTML`.
- **Druck:** `openPrintout` öffnet das Fenster im Klick und setzt `opener = null`. Die Seite kommt als Blob mit `text/html;charset=utf-8`, die Blob-URL wird nach dem Laden, nach dem Schließen oder spätestens nach 30 s widerrufen. Ein blockiertes Pop-up bricht vor dem Serveraufruf ab und hat eine eigene Meldung. Der Bericht (`printout/day.go`) läuft über `html/template`, `reason` wird also escaped. Er enthält kein Script, kein Formular und keine `style=`-Attribute. Die `<style>`-Blöcke nutzen dasselbe `css` wie die übrigen Druckseiten, der Hash `StyleSource` aus der Shell-CSP deckt die geerbte Blob-Seite deshalb ab. Laut build.md ist browsercheck mit CSP grün.
- **URL und Speicherung:** In der Adresse stehen nur `account` (und beim „Fertig“-Link das Jahr, wie bisher im Kassenbuch). Der Tag bleibt im Seitenzustand. Der Diff enthält kein `localStorage`/`sessionStorage` und keine `console.*`-Aufrufe. Die Stückelung und die Begründung liegen nur im React-Zustand.
- **Query-Cache:** Für `useCountPreview` gilt `staleTime: 0, gcTime: 0`, für `useCounts` `gcTime: 0`. Nach dem Speichern werden `accounts`, `entries`, `overview` und `counts` (Präfix, umfasst Liste und Vorschau) invalidiert. Bei `count_changed` wird nur die Vorschau neu geladen.
- **Service Worker:** `web/finanzen/public/sw.js` bleibt unverändert. `/api` steht in `SERVER` und wird nie gecacht, es landen also keine Zählungen oder Berichte auf dem Gerät.
- **Fehlertexte:** Die Oberfläche wählt die Texte selbst über Code und Status. `book_cents` aus dem Fehlerrumpf wird nur als sichere Ganzzahl übernommen.
- **Eingaben:** Stück erlaubt nur `^\d{1,7}$` bis 1.000.000. `countTotal` rechnet mit Ganzzahlen; selbst im Höchstfall (15 Stückelungen, je 10^6 Stück) bleibt die Summe weit unter `Number.MAX_SAFE_INTEGER`. Die Begründung hat höchstens 140 Zeichen und den Hinweis „Keine Namen nennen“. Die Länge prüft letztlich der Server (F3a).
- **Doppelter POST:** Das `sending`-Ref plus `busy` verhindert ihn. Bei Restore-Sperre, offline, ungültigem Tag oder Fehlbetrag in einer offenen Ladenkasse ist „Speichern“ gesperrt. Entscheiden tut ohnehin der Server.
- **Modulgrenzen und Lieferkette:** Es gibt keine neue Abhängigkeit, keine neue Kern-Berechtigung, keine neue Route und keine Migration. `web/ui`, `packaging/` und `core/` bleiben unverändert. Fake-Server und e2e sind nur Testcode.
- **DSGVO:** Außer dem Freitext `reason` (mit Hinweis am Feld) kommen keine personenbezogenen Daten hinzu. Löschung und Export bleiben bei F3a.

Urteil: OK
