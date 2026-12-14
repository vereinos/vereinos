# UX-Review Runde 1

Anlass (Maintainer, VM-Test): „Das Update ist schlecht zu sehen, auch wäre es schön, wenn man die Version sehen könnte, in der Übersicht und bei dem Update.“

Geprüft: Diff `main...HEAD` (module-card.tsx, admin-modules.tsx, de/en.json, Tests, e2e) und die Browsercheck-Bilder 360 px dunkel (`01-ubersicht-mit-update.png`, `03-vergleich-alt-und-neu.png`).

Ergebnis zum Anlass:
- **Version in der Übersicht:** gelöst. Jede installierte Karte zeigt dezent „Version 2026.10.0“ unter der Beschreibung, ohne die Karte zu überladen.
- **Version beim Update:** gelöst. Die Karte sagt „Update auf 2026.11.0 verfügbar“. Zusammen mit der Versionszeile darüber sieht man alt und neu auf einen Blick, und der Dialog zeigt groß „Version 2026.10.0 → 2026.11.0“.
- **Update schlecht zu sehen:** deutlich besser. Der Reiter zeigt „Updates“ mit rundem Zähler-Badge statt „Updates • 1“. „Zum Update“ ist jetzt eine gefüllte (tonale) Schaltfläche statt einer Umrandung. Für Screenreader klingt der Reiter wie „Updates, 2 verfügbar“, und axe ist sauber.
- Texte über i18n (de + en), klar und ohne Fachjargon. Assistent nicht betroffen, CLI nicht betroffen. Ohne Rechte gibt es keinen Hinweis und keinen Badge, die Version sieht man aber (wie auf der Detailseite). Mit leerer Version fehlt die Zeile. „Jetzt nicht“ blendet Hinweis und Badge aus, das Update bleibt aber im Reiter „Updates“ erreichbar.

## Befunde
1. [niedrig] module-card.tsx `cardHint` – Hat ein Modul zugleich „Anmeldung fehlt“ oder ist es gestört, verdrängt dieser Hinweis das Update auf der Karte. Dann sieht man das Update nur am Badge des Reiters. → Wie in der Spec unter „Später“ vermerkt: das Update als zweite, kleine Zeile auch dann zeigen. Kein Handlungsbedarf in diesem Job.
2. [niedrig] admin-modules.tsx Badge – Der Badge in Fehlerrot (`bg-error`) entspricht der M3-Konvention, kann ängstliche Nutzer aber an „etwas ist kaputt“ denken lassen. → Beobachten. Falls Rückmeldungen kommen, `bg-primary text-on-primary` nehmen (die Spec nennt das schon als Ausweichlösung).
3. [niedrig] Startseite/Navigation – Wer selten im System ist, öffnet die Modulseite nicht von selbst und bemerkt Updates deshalb weiterhin nicht. → Wie in der Spec unter „Später“: Hinweis „n Modul-Updates verfügbar“ auf der Startseite der Verwaltung bzw. Badge am Navigationspunkt „Module“. Das ist der nächste sinnvolle Schritt für „schlecht zu sehen“.

Urteil: OK
