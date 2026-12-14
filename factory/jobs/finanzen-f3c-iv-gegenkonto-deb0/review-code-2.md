# Code-Review Runde 2
Prüfungen: ./scripts/check – grün
## Befunde
1. [niedrig] web/e2e/flows/finanzen/teilkasse-lesen.spec.ts:75 – `bankNumbers.find(startsWith(`${box.code}-`))` ist stabil, solange die Slots 0 bis 3 sind (`L0`…`L3`, kein Präfix-Konflikt). Bei mehr als 10 Slots könnte `L1-` und `L10-` verwechselt werden → kein Handlungsbedarf, optional Kommentar.
2. [niedrig] README `modules/finanzen/README.md` – der Absatz zur Teilkasse ist sehr lang; nur Wortlaut angepasst, korrekt → kein Handlungsbedarf.

Geprüft ohne Befund:
- Kein Go-Code in b39bfd60 geändert (Text, TSX, Tests, Doku).
- `HelpLink`: `aria-label` nur gesetzt, wenn `ariaLabel` übergeben wird; die übrigen Aufrufer bleiben unverändert. Der zugängliche Name „Warum? (Buchung <Nr>)“ enthält den sichtbaren Text „Warum?“ am Anfang (WCAG 2.5.3).
- Hinweis jetzt `text-body-medium`; Wortlaut de/en wie vom Maintainer vorgegeben; Schlüssel `reversePairWhyLabel` in beiden Locales vorhanden; keine verwaisten Schlüssel (`reversePairForeign`, `reversePairWhy`, `reversePairWhyLabel` werden alle benutzt, alte Wortlaute sind nirgends mehr zu finden).
- Hilfe `#umbuchung` de/en gleichwertig (Grund, Entlastung, nächster Schritt mit Belegnummer, Rollenwechsel/Meldung), je 45 Zeilen (Grenze 60).
- Test (vitest) prüft `aria-label` mit Belegnummer; Browserablauf nutzt `expectHelp(..., t('ledger.reversePairWhyLabel', {number}))` mit `exact: true`. Die Belegnummer stammt aus `bookIt` je Slot (L<slot>-Hälfte der Bank-Umbuchung) und ist damit in allen vier Projekten eindeutig; `scrollIntoViewIfNeeded` vor `vos.check` ist harmlos.

Urteil: OK
