# UX-Review Runde 1
Geprüft: Diff `main...HEAD` (web/finanzen de/en, Go-Texte der Kasse), gegen Kern-Texte in `web/app/src/locales`. Keine Browserchecks.

## Befunde
1. [niedrig] `web/finanzen/src/locales/de.json` (`...onConsequence`, ca. Zeile 524) – „in der Vereinsverwaltung“ steht neben „Verwaltung → Funktionen“ und „die Administration“; drei Wörter für denselben Ort. → „in VereinOS“ oder „unter Verwaltung“.
2. [niedrig] de, 7 × „Frag die Administration deines Vereins oder die Kasse.“ – „die Kasse“ kann ein Ort oder eine Person sein. → bei Gelegenheit „oder den Kassenwart“ (wie `askClose`/`noneText`). Wirkt schon vorher so, kein Blocker.
3. [niedrig] de, „etwa der Vorstand“ (3 Texte) und „Entlastung des Vorstands“ – bewusst als Beispiel bzw. echter Vorstand belassen und im Test begründet. Passt zum Kern (`ropa.representation` bleibt ebenso). Kein Änderungsbedarf.

## Bewertung
- Verständlichkeit: „Funktion“, „Zugang“, „Administration“ sind jetzt wie im Kern (nav „Funktionen“, „Personen“, „Verwaltung“; „Administration“ als Funktion). Menüwege „Verwaltung → Funktionen“ und „Verwaltung → Personen“ stimmen mit der Kern-Navigation überein. Die Texte verlangen nirgends mehr Fachwissen als vorher, die Anleitung „so bekommt eine zweite Person das Recht“ ist klarer als „zweites Konto“.
- Kassen-/Bankkonto: bleibt „Konto“ (Teilkasse „führt dieses Konto“, „Höchstens 8 Funktionen je Konto“, „Änderungen an Konten“, Kontospalte im Import). Keine Verwechslung mit dem Zugang; „Konto“ im Sinn von Zugang kommt in der Kasse nicht mehr vor.
- Englisch: „role“/„account“ bleiben wie im Kern (en-Kern sagt „Roles“, „accounts“); „board“ → „administration of your club“, Menüwege „Administration → People“ passen zur Kern-Navigation. Begründung im Build nachvollziehbar.
- Zustände/Fehlermeldungen: alle Fehlertexte nennen weiter, was zu tun ist (abwählen, neu beantragen, Administration fragen); Inhalte unverändert, nur Wortwahl. Leer-/Rechtezustände (`noRoles`, `noneText`, Rechte-Hinweise) bedacht.
- i18n: alle Änderungen in den Locale-Dateien, Go-Mitteilungen/Records als de-Texte; Vokabeltest hält die Regel fest.

Keine Befunde „hoch“ oder „mittel“.

Urteil: OK
