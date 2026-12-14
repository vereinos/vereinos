# UI-Review Runde 3

Geprüft habe ich Commit f33c8034 gegen die Befunde aus `review-ui-2.md` und den Browserbericht `.cache/browsercheck/20261207T130631Z`: Exit 0, 160 von 160 Prüfungen grün in 360 px und Desktop, jeweils hell und dunkel.

- **Befund 1 (mittel, Fokus hinter der festen Knopfleiste): erledigt.** `keepFocusClear` (`module-install-wizard.tsx:315-333`) setzt am `<dialog>` ein `scroll-padding-bottom` in Höhe der Leiste. Ein `ResizeObserver` passt den Wert an, wenn die Leiste wegen Umbruch oder Fehlertext höher wird. Die Ref-Callback-Funktion liegt auf Modulebene und ist damit stabil. Das Aufräumen über den Rückgabewert funktioniert mit React 19.3. Beide Leisten (laufender Zustand und Formular) schließen sich gegenseitig aus, sie kommen sich also nicht in die Quere. Der E2E-Test in `modul-rollen.spec.ts` springt bei 360 px per Tab vom letzten Recht über die Hilfe der Rollen und „Details“ bis zur Hilfe des Hinzufügens. Jedes Mal prüft er, dass das fokussierte Element oberhalb der Leiste endet, und er läuft grün. Der Wert wird per CSSOM gesetzt, nicht als `style`-Attribut. Unter der CSP `default-src 'self'` ist das zulässig und hängt an der Laufzeit, Tokens sind dafür nicht nötig.
- **Befund 2 (niedrig, Balken bei reduzierter Bewegung): erledigt.** Mit `motion-reduce:w-full motion-reduce:bg-primary/38` (`module-job-bar.tsx:84`) ist die ganze Spur getönt. Das liest sich als „läuft“ und nicht mehr als Anteil. Die Farbe kommt aus den Tokens, es gibt keinen festen Farbwert.
- Ebenfalls geändert: `setStartedRoles` wird jetzt vor `onInstall` gesetzt. Damit zeigt schon die erste Ansicht des Fortschritts den Rollenschritt, ohne nachträgliches Springen des Layouts.

## Befunde
1. [niedrig] web/app/src/components/module-job-bar.tsx:84 – Mit 38 % Deckkraft hebt sich die getönte Spur bei reduzierter Bewegung von `bg-surface-container-highest` vermutlich mit weniger als 3:1 ab. Im Assistenten (`withText={false}`) tragen aber die Überschrift und die Schrittliste mit `aria-current` die Information, und `role="progressbar"` hat ein `aria-label`. Deshalb ist das kein Verstoß. → Wer mag, nimmt `motion-reduce:bg-primary/60` oder lässt die Spur voll in `bg-primary`.
2. [niedrig] web/app/src/components/module-install-wizard.tsx:171 – Offen aus Runde 2 (Befund 3): Die fokussierte Überschrift „… wird hinzugefügt“ hat noch kein `aria-describedby`. → Optional, wie in Runde 2 vorgeschlagen.

Urteil: OK
