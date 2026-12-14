# UI-Review Runde 1
## Befunde
Geprüft: web/app (admin-records.tsx, records.ts, de/en.json), web/e2e (gaeste-modul, modul-einrichten), Berichte k5e-full1, k5e-full2, k5e-einrichten3.

1. [niedrig] web/app/src/pages/admin-records.tsx:348 – Die Aufzählung (`ul.list-disc ps-6`, `mt-1`, `wrap-anywhere`) nutzt nur Tokens und Utility-Klassen, keine festen Farben und keine Inline-Styles. Die Liste liegt semantisch richtig in der `dd`. `ps-6` ist logisch (RTL), `wrap-anywhere` verhindert Seitenrolle bei langen Wörtern (Finnisch). Kein Mangel → keine Änderung nötig. Optional: `key={i}` ist bei fester Liste unkritisch.
2. [niedrig] web/e2e/flows/core/modul-einrichten.spec.ts – Deckt alle Punkte aus AK 3 ab: Karte „Testmodul einrichten“ mit Fortschritt (1/3) und `href`, Knopf in der Modulübersicht (`modules.setup.start`) mit `href` = Modul-Adresse + `/einrichten`, „Jetzt einrichten“ nach Installation mit `href`, und `allowed:false` (weder `data-setup-now` noch `data-setup` noch Link). `vos.check` läuft an vier Stellen (Axe, Konsole, CSP, 360 px/Desktop, hell/dunkel über die Projekte). Texte kommen über `texts('app')`; nur der Testmodul-Name ist fest, was für ein Testmodul passt. Hinweis: Die Karte stammt aus einer ergänzten Kernantwort (Stub), der Cache selbst bleibt im Go-Test (so in der Spec unter „Später“ vermerkt).
3. [niedrig] web/app/src/locales/{de,en}.json – Neue Texte zu `address_refused` sind länger. Sie stehen in Fließtext-Absätzen, brechen um; kein Layoutrisiko. Einrückung von `next` ist reine Whitespace-Änderung.

Browserläufe: k5e-full1 und k5e-full2 haben Exit 0, je 152/152 Tests (38 Abläufe × 4 Projekte) grün, darunter `core/gaeste-modul` und `core/modul-einrichten`. k5e-einrichten3 hat Exit 0. `allow.ts` ist unverändert. Die Ursachenbehebung in gaeste-modul (Warten auf die Wizard-Antwort, `about:blank` vor dem Cookie-Wechsel) ist plausibel und verdeckt nichts. Die Zahl „236/236“ in build.md weicht von der „152/152“ im Bericht ab. Das ist nur ein Zahlendreher in der Beschreibung (der Bericht weist 4 × 38 aus).
Nicht geprüft: PWA/offline und externe Schriften sind von der Änderung nicht berührt.

Urteil: OK
