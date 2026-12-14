# UI-Review Runde 1

## Befunde

Die Oberflächen-Änderung ist klein: `web/app/src/lib/club-export.ts` erweitert Arten/Formate/Spalten um `calendar`/`ics` (reine Daten, keine Darstellung), `web/app/src/pages/admin-export.tsx` ändert nur Logik (`chooseFormat`, `withRequiredColumns`, `fileColumns`, `goToStep`) und zwei Handler-Aufrufe; die bestehende JSX-Struktur (Radiobuttons, Labels, Layout) bleibt unverändert. Neue Texte in `de.json`/`en.json` sind vollständig und parallel gepflegt, inklusive Datenschutz-Hinweis in Schritt 2 (`clubExport.columns.hint.calendar`) wie im Spec gefordert.

- Material 3 / Tokens: keine neuen festen Farben oder Inline-Styles; die vorhandene Klasse `size-5 shrink-0 accent-primary` für Radiobuttons wird unverändert weiterverwendet (nicht neu eingeführt durch diesen Diff).
- i18n: `de`/`en` vollständig parallel für alle neuen Schlüssel (`clubExport.kind.calendar`, `calendarHint`, `columns.hint.calendar`, `columnTitle/columnShort.calendar.*`, `format.ics.*`, `forbidden.calendar`).
- `./scripts/browsercheck --core` (Bericht `.cache/browsercheck/20261109T110345Z`) läuft grün, 40/40, auch für `core/export` in allen vier Kombinationen (Desktop/Mobil × hell/dunkel), keine `findings`.
- Einziger Hinweis (`hint`, kein `finding`) im Bericht für `core/export` (mobil): `input.size-5.shrink-0: 20 × 20 px (< 48 px)` – betrifft die Radiobutton-Eingabeelemente. Das ist ein app-weites, bereits vor diesem Job bestehendes Muster (dieselbe Klasse war schon vorher im JSX vorhanden, nur der `onChange`-Handler wurde geändert) und taucht in gleicher Form auf praktisch allen geprüften Seiten auf (z. B. auch `core/anmelden`). Da `./scripts/browsercheck` dies konsistent nur als Hinweis und nicht als Befund einstuft und dieser Job keine neuen Bedienelemente dieser Art einführt, sehe ich hier keinen neuen, diesem Job zuzurechnenden Mangel.
- AK 12 (manueller Import in Thunderbird/Google Kalender, XLSX in LibreOffice) ist laut `build.md` nicht ausgeführt – das ist kein UI-Befund im engeren Sinn (keine visuelle Prüfung), aber zur Vollständigkeit erwähnt; ggf. vor Freigabe der Fabrik nachholen.

Keine Befunde mit Schweregrad hoch oder mittel gefunden.

Urteil: OK
