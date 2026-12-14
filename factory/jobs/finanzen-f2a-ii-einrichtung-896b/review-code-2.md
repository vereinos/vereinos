# Code-Review Runde 2
Prüfungen: ./scripts/check – grün

Geprüft: Commit c8b194b0 gegen review-ui-1, review-ux-1, review-code-1 und build.md „Runde 2“.

## Befunde
1. [niedrig] web/finanzen/src/components/category-dialog.tsx:127 – `if (!isArea(draft.area)) return;` kehrt ohne Meldung zurück. Praktisch unerreichbar, weil `validate` den Bereich vorher abweist → nur ein Hinweis, kein Handlungsbedarf.
2. [niedrig] web/finanzen/src/lib/money.ts – `formatSigned` ersetzt per `replace('-', …)` das erste Minus. Für `Intl` mit EUR und de/en korrekt und getestet. Sollte später eine Sprache ein anderes Minus liefern, fällt es durch den Test auf → kein Handlungsbedarf.

## Bewertung
- inputMode: `amountKeyboard` gibt BANK `text`, `autoCapitalize=off`, `spellCheck=false`, CASH `decimal`. Das entspricht dem Spec-Nachtrag und ist getestet. Der Parser ist unverändert.
- UI 1/2 behoben: U+2212 plus „überzogen“ in Liste und Meldung, mit Test.
- UX 1 behoben: Jahr zuerst, Karten mit „erledigt“ nur bei vorhandenem Inhalt, Test vorhanden.
- UX 3–11 behoben (Texte de/en gleich, Hilfelinks). Das Beibehalten von `/hilfe/finanzen#einrichten` im Kassenbuch ist wegen des i18n-Tests begründet.
- Code 1 behoben (`isArea` statt Cast).
- Offen gelassen (UI 3, UI 4, Sperre in der Liste, „weiß ich nicht“): vertretbar, jeweils nur niedrig oder in der Spec unter „Später“.
- Keine Regression an Go oder Modulgrenzen. Der Commit ändert nur Oberfläche, Texte, Doku und E2E-Ablauf.

Keine Befunde „hoch“ oder „mittel“.

Urteil: OK
