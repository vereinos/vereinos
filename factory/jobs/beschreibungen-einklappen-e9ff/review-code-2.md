# Code-Review Runde 2
Prüfungen: ./scripts/check – grün
## Befunde
1. [niedrig] web/ui/src/components/expandable-text.tsx (aria-describedby) – Bei Rechte-Listen liest ein Screenreader beim Fokus auf den Knopf die ganze Liste als Beschreibung vor, auch wenn sie eingeklappt ist. Das ist bewusst gewählt und im Build dokumentiert. → Annehmen. Bei Rückmeldungen aus dem Test auf ein kurzes `aria-label` mit Textanfang wechseln.
2. [niedrig] web/app/src/components/module-ledger.tsx, module-guest-rights.tsx – Die Prop `fold` verdoppelt die Intro-Zeile (`Description` oder `p`). Das ist einfach und ausreichend, solange nur der Assistent sie setzt. → Keine Änderung nötig.

Die UX-Befunde 1 bis 6 sind umgesetzt. `collapsible` steht nur noch in `roles.tsx` und `who-may-what.tsx`. Das entspricht der Spec. Die Intros mit Folgen (`transport.config`, `devices`, `mcp`, `roleHints`) sind wieder `<p>`. Die Tests wurden angepasst. Der Hinweis zu `2lh` und `leading-6` im Kommentar stimmt.

Urteil: OK
