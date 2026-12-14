# Code-Review Runde 1
Prüfungen: ./scripts/check – grün

## Befunde
1. [niedrig] web/app/src/components/navigation.tsx:104 – `data-rail-toggle=""` dient nur dem Test als Selektor (navigation.test.tsx:133). → Im Test per `getByRole('button', { name })` suchen und das Attribut entfernen.
2. [niedrig] web/app/src/components/navigation.tsx:136 – Bei gespeichertem `icons` setzt der Link unter 600 px ebenfalls `title` (Beschriftung ist dort sichtbar). Das ist harmlos und in build.md dokumentiert. → Kein Handlungsbedarf, kommt mit dem Tooltip-Bauteil ohnehin weg.
3. [niedrig] Akzeptanzkriterium 4 (Abmelden und erneut Anmelden) deckt nur ein Komponententest ab, kein E2E-Ablauf. Die Begründung in build.md ist stichhaltig (gemeinsame Sitzung). → Keine Änderung nötig.

Spec-Abgleich: Die Kriterien 1–3 und 5–8 sind im Code und in den Tests umgesetzt. Standard, Namen, `title`, Fokus, Breite 80/96 px, `main`-Abstand, Profilmenü-Gruppe mit `max-medium:hidden`, ungültige Werte, i18n und Vokabular passen. Der `Item`-Link hat ohne Beschriftung weiter den zugänglichen Namen, weil die Beschriftung per `sr-only` im DOM bleibt. Der Knopf ist ein natives `<button>` und bleibt dasselbe Element, daher bleibt der Fokus erhalten. Die Breitenanimation läuft nur mit `motion-safe:`. Es gibt keine neue Abhängigkeit, keine festen Farben und kein Polling. Der volle Browsercheck (49 Abläufe, 4 Projekte) ist laut build.md grün. Ich habe ihn nicht erneut ausgeführt.

Urteil: OK
