# Kern K-F1 Korrektur: Browserprüfung sdk/group mit Modul finanzen

## Problem
Seit K-F1 (Merge a80fe34a) endet `./scripts/browsercheck --module finanzen` mit Exit 1: Der Ablauf `web/e2e/flows/sdk/group.spec.ts` ist in allen vier Projekten rot (28/32). Die Fixture `sdk/testdata/group/finanzen.json` hat dieselbe Modul-ID wie das geprüfte Modul `finanzen`. Dadurch landet `/group/bericht` beim echten Modul (401 auf `/api/me`), die Überschrift „Kassenbericht“ fehlt. Beobachtet im Job finanzen-f3c-oberflaeche-e01b, Bericht `.cache/browsercheck/20261126T135205Z` dort. Der K-F1-Build hatte `--module finanzen --flow sdk/group` als grün gemeldet; seitdem hat sich etwas geändert oder der damalige Lauf deckte den Fall nicht ab – Ursache klären.

## Umfang
- Ursache finden und so beheben, dass `./scripts/browsercheck --module <m>` für jedes Modul grün ist, auch für `finanzen` (und künftig für ein Modul, das selbst `provides.group` meldet, siehe F9).
- Nur Testkern (`core/cmd/vos-testcore`), Fixtures (`sdk/testdata/group`), `scripts/browsercheck` und der Ablauf `web/e2e/flows/sdk/group.spec.ts`. Kein Produktivcode des Kerns, kein Modul, nichts unter `packaging/`.
- Die feste Gruppe `finanzen` mit Anker-Modul `finanzen` im Kern bleibt, wie sie ist.

## Akzeptanzkriterien
1. `./scripts/browsercheck --module finanzen` ist grün (Exit 0), inklusive `sdk/group` in allen vier Projekten.
2. `./scripts/browsercheck` (Standardmodul) und `./scripts/browsercheck --module spenden` bleiben grün.
3. `./scripts/browsercheck --core` bleibt grün.
4. `./scripts/check` ist grün (`# skipped 0`).
5. `docs/browserpruefung.md` beschreibt, wie sich die Gruppen-Fixture verhält, wenn das geprüfte Modul `finanzen` ist.
