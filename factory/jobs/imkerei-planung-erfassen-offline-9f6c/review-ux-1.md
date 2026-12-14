# UX-Review Runde 1

## Befunde

1. [niedrig] `pages/inspection-form.tsx`, `notRecordable`-Hinweis – Der Text erklärt technisch korrekt, warum nicht erfasst werden kann („ihre Beobachtungen oder Aktionen sind nicht auf dem Gerät, oder sie wurde vor dieser Version gespeichert“), ist für eine ehrenamtliche Imkerin am Stand aber recht erklärungsbedürftig (zwei Gründe in einem Satz, „vor dieser Version gespeichert“ ist Entwicklersprache). → Für Betroffene unkritisch, da selten (nur alte `plan:`-Einträge oder Planungen mit Beobachtungen/Aktionen); Formulierung bei Gelegenheit vereinfachen, z. B. „Diese Planung ist noch nicht vollständig auf dem Gerät. Erfasse sie, sobald wieder Netz da ist.“

2. [niedrig] `components/planning.tsx` `PlanDialog` – Die Notiz wird jetzt immer über die Warteschlange gesendet, auch ohne Netz; es gibt aber keinen sichtbaren Hinweis im Dialog selbst, dass die Notiz „wartet“ (nur global über den Offline-Banner und „wird später übertragen“ beim Speichern). Für die Nutzerin aber konsistent mit dem bestehenden Muster bei Verschieben/Absagen, daher kein Hochstufen nötig.

3. [niedrig] Konflikttext „Die Planung wurde inzwischen erledigt, abgesagt oder geändert“ (`queue.reason.planChanged`) nennt drei mögliche Gründe disjunktiv, ohne dass die Nutzerin unterscheiden muss – das ist bewusst so gehalten (keine Diagnose nötig) und passt zum Ton der bestehenden `planClosed`/`planGone`-Texte. Positiv vermerkt, kein Befund.

Alle geprüften Punkte:
- **Ablauf:** Die Erfassen-Aktion ist dort sichtbar, wo man sie erwartet (Volk-Übersicht, Stand „Heute fällig“), vorbelegtes Formular mit Notiz, ein Klick zum Speichern – kein doppeltes Eintippen. Rückmeldung per `role="status"` nach dem Speichern vorhanden, führt sinnvoll zurück zum Volk, nicht zu einer nicht-existenten Offline-Detailseite.
- **Zustände:** gesperrt (Konflikt eines `plan.*`/`plan.record`-Eintrags, eigener Text `lockedPlan`), nicht erfassbar (`notRecordable`, s. Befund 1), Konflikt in `/queue` mit „Neu erfassen“ (vorbelegtes Formular, neue Kennung, alter Eintrag verworfen) – alles bedacht und durch E2E-Abläufe 3 und 4 abgedeckt (Screenshots `mobile-hell/06…`–`09…` zeigen Notiz-Vorbelegung, Offline-Banner, „Ohne Netz – wird später übertragen“).
- **Texte:** klar, freundlich, auf Deutsch/Englisch über i18n, ohne sichtbaren Fachjargon außer dem in Befund 1 genannten Fall.
- **Assistent:** kein neuer Assistent nötig (Spec „Bedienung“), Muster „Später“/„Jetzt nicht“ nicht einschlägig für diesen Job.
- **CLI/Barrierefreiheit:** keine CLI-Änderung; Marken als Text, Ziele ≥ 48 px laut Screenshots, kein hartkodiertes Farbschema (Material-3-Tokens). Der im Build-Protokoll erwähnte axe-Kontrastbefund auf der Stand-Seite trat außerhalb der geänderten Dateien auf und war beim Wiederholungslauf nicht reproduzierbar (siehe Backlog-Eintrag „flaky contrast finding“) – nicht Gegenstand dieses Reviews.

Urteil: OK
