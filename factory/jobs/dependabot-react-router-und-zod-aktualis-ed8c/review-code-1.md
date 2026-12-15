# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (inkl. Oberfläche, pins_test, epoch_test, Manifeste). Lockfile enthält weder react-router@7.18.4 noch zod@3.; alle sechs package.json auf 7.18.7, imkerei zod 4.6.7.

## Befunde
1. [niedrig] web/imkerei/src/zod-config.test.ts:10 – Der Import-Reihenfolge-Test liest `main.tsx` als Text und sucht die erste `import `-Zeile; das ist an die Schreibweise gebunden (z. B. `import type` oder Umformatierung). Er ist aber ausreichend aussagekräftig und der zweite Test sichert das Verhalten (kein `Function`-Aufruf, gleiche Meldung) → so lassen.
2. [niedrig] web/imkerei/src/zod-config.ts – Abweichung vom Umfang (jitless) ist gerechtfertigt: Sie ist klein (8 Zeilen), das Warum ist kommentiert, die Alternative `'unsafe-eval'` in der CSP wäre schlechter, und Akzeptanzkriterium 7 (Browsercheck grün) braucht sie. ES-Importe werden in Reihenfolge ausgewertet, `./zod-config` steht vorn, also vor allen Schemas auf Modulebene → korrekt. Nur Performance-Einbuße bei Objekt-Schemas, hier irrelevant.
3. [niedrig] docs/installation.md:617 – Anpassung der Beispielausgabe auf 2026.12.0 ist richtig und nötig (Text sagt „mit den Modulversionen aus module.json“), kleine, sinnvolle Abweichung vom Umfang. Weitere veraltete Versionsangaben in docs/READMEs sind historische „Seit …“-Angaben, keine Fehler.

Weitere Prüfung:
- inspection-form.tsx: `flag()` mit `ReturnType<typeof flag>` ist versionsunabhängig, Laufzeit unverändert, Typecheck grün.
- module.json aller fünf Module 2026.12.0, mcptool_test.go entsprechend angepasst; `packaging/module-images.json` ist `{}` (Form, die pins_test kennt), Pins entstehen beim Release.
- READMEs und docs/finanzen-verfahren.md (Versionstabelle) angepasst.
- Keine Tests gelöscht oder abgeschwächt (nur ein Test ergänzt, eine erwartete Version angehoben).
- Browsercheck laut build.md grün (Imkerei, 124/124); nicht von mir wiederholt.

Urteil: OK
