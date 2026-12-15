# UI-Review Runde 1
## Befunde
Keine sichtbare Änderung der Oberfläche (nur Abhängigkeiten, ein Typ-Refactor, eine Konfigurationsdatei).

1. [niedrig] web/imkerei/src/zod-config.ts:8 – `jitless: true` ist nötig, damit zod 4 keinen CSP-Verstoß (eval) auslöst. Aussage stimmt, keine Nebenwirkung auf Meldungen oder Fehlerdarstellung, nur etwas langsamere Validierung → kein Handlungsbedarf.
2. [niedrig] web/imkerei/src/pages/inspection-form.tsx:80 – Typänderung `flag()` / `ReturnType` ist laufzeitgleich (gleiche Enum-Werte) → keiner.

Geprüft:
- Fehlertexte: `components/field.tsx` zeigt `t(error.message)` mit `aria-invalid`, `aria-describedby` auf `<id>-error`. Diese Komponente ist unverändert. Alle Meldungen kommen weiter als i18n-Schlüssel (z. B. `validation.required`) aus den Schemas. Der neue Test belegt, dass zod 4 diese Schlüssel unverändert liefert.
- zod-3-Eigenheiten, die in v4 die Meldungen ändern würden (`required_error`, `invalid_type_error`, `errorMap`, `.email()`, `.nonempty`, `z.coerce`, `.flatten`, `.format`), kommen im Quelltext nicht vor. Es gibt nur String-Meldungen an `min`, `regex` und `refine`, dazu `z.boolean`, `z.number`, `z.enum`. Die Standardmeldung für `z.number` und `z.array` erscheint nirgends im UI (Typen kommen aus Formularzustand).
- `@hookform/resolvers` 5.9.1 unterstützt zod 4, der Typecheck ist laut Build grün.
- Tests: Die vorhandenen Formular-Tests prüfen die übersetzten Meldungen („Bitte ausfüllen.“) und laufen laut build.md grün (2280 Tests). Neu: `zod-config.test.ts`.
- Browsercheck Imkerei (124/124 grün laut Builder): von mir nicht erneut ausgeführt, ich habe nur Quelltext und Berichte gelesen. Nicht nachgeprüft.
- react-router 7.18.4 → 7.18.7: Patch-Versionen, kein Code für Routing, Fokus oder Scrollen in der Änderung. Bei Patch-Releases sind laut SemVer keine sichtbaren Änderungen zu erwarten. Release-Hinweise habe ich nicht online abgerufen. Das ist daher eine Einschätzung aus dem Versionssprung, nicht belegt. Für chat, beitraege, spenden und finanzen lief kein Browsercheck.
- Material 3, Responsivität, Hell/Dunkel, Sprachen, PWA: keine Änderung an HTML, CSS oder Komponenten, nicht betroffen.

Urteil: OK
