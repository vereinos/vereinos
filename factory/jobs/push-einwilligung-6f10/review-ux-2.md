# UX-Review Runde 2

## Befunde

1. [niedrig] `push.tsx` `PushRenew` – Die Snackbar bleibt dauerhaft stehen und wird nur über den eigenen „Schließen“-Knopf entfernt; das ist laut Build-Notiz bewusst so (WCAG 2.2.1, kein Zeitlimit). Für eine Person, die sofort weiterklickt, kann aber eine zweite Snackbar-Meldung kurz nach der ersten (z. B. Dialog erneut geöffnet durch erneuten Start) unbemerkt verschwinden, da immer nur ein `status`-Text existiert und keine Historie. Das ist ein Randfall ohne praktische Auswirkung, da der Dialog nur einmal je Start erscheint. → Kein Handlungsbedarf.

2. [niedrig] `PushConsentDialog` – Bei `variant="renew"` wird jetzt `dialog.renewTitle` verwendet, der Zusatztext `renewIntro` bleibt unverändert davor. Titel und Einleitungssatz ergänzen sich inhaltlich gut („Weiterhin Mitteilungen bekommen?“ + „Wir haben den Hinweis … ergänzt“). Keine Einwände.

3. [niedrig] `PushDevices` – Der neue Zusatztext „Zustimmen geht nur auf dem Gerät selbst.“ erscheint direkt hinter „Zustimmung nötig“ im selben `<span>`, getrennt durch einen Gedankenstrich. Für Screenreader liest sich das als ein zusammenhängender Satz, was in Ordnung ist; visuell könnte der Zusatz auf sehr kleinen Bildschirmen mit dem vorherigen Text verschmelzen. Durch `flex-wrap` sollte das aber umbrechen. Kein Blocker.

Alle drei Befunde aus Runde 1 sind behoben und durch Tests abgesichert: Die Snackbar mit `aria-live="polite"` bestätigt nun sowohl „Jetzt nicht“ (ausgeschaltet, mit Hinweis auf die Einstellungen) als auch „Erlauben“ (eingeschaltet), jeweils de/en über i18n, mit vitest-Abdeckung (inkl. „bleibt bis Schließen“ und „Escape löst keine Snackbar aus“). Der Dialogtitel für `renew` ist jetzt eigenständig und unterscheidet sich klar vom Erstangebot. Bei fremden Geräten erklärt der neue Zusatztext, warum nichts klickbar ist. Die Playwright-Probe bei 360×640 bestätigt, dass der Dialog und seine Knöpfe nicht von der Navigationsleiste verdeckt werden. Die Backend-Änderung (`last_seen_at` bei veralteter Fassung unverändert) hat keine für Endnutzer sichtbare Oberfläche und wirkt sich nur auf die 180-Tage-Bereinigung aus; sie steht im Einklang mit der Spec und den Datenschutz-Dokumenten. CLI ist weiterhin nicht betroffen.

Urteil: OK
