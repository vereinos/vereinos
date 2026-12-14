# UI-Review Runde 1
## Befunde
1. [niedrig] web/topbar/src/topbar.test.ts:60 – Der Doc-Kommentar „Text of the bar people see or hear“ steht jetzt über `nameOf` statt über `visibleTexts` (neue Funktion wurde dazwischengesetzt) → Kommentar wieder an `visibleTexts` schieben.
2. [niedrig] web/topbar/src/topbar.ts (Profilknopf) – `title` bleibt gleich dem Namen. Das ist unkritisch (Tooltip für Mausnutzer, Name unverändert), doppelte Ansage ist bei Button mit Namen aus Inhalt unüblich → nur beobachten, im Browsercheck mit Screenreader-Sicht (Accessibility-Tree) bestätigen.

## Prüfung der gefragten Punkte
- **aria-controls entfernt (Grid-, Profil-, „Mehr“-Knopf, ActionMenu):** Unkritisch. Das ARIA-Authoring-Practices-Muster Menü-Button verlangt `aria-controls` nicht (nur optional). `aria-haspopup` und `aria-expanded` tragen die Information. `aria-controls` wird von NVDA, VoiceOver und TalkBack kaum ausgewertet. Vorher war es zudem nur im geöffneten Zustand gesetzt und beim Kern-Profilmenü (außerhalb des Shadow Roots) ohnehin wirkungslos. Kein Verlust. Der Fokus wandert beim Öffnen weiter ins Panel (Tests vorhanden), `role="menu"`/`dialog` mit Name bleibt erhalten.
- **Profilknopf mit Initialen:** Zugänglicher Name kommt aus dem Inhalt (`.vh`-Text, z. B. „EM – Profil von Erika Mustermann“). Der sichtbare Avatar ist `aria-hidden`, also keine Doppelansage. WCAG 2.5.3 (Label in Name) erfüllt: Der sichtbare Text „EM“ steht am Anfang des Namens (Test für alle Sprachen vorhanden). Ohne Initialen bleibt Icon plus `aria-label`.
- **`.vh`-Technik:** Standardmuster (1 px, `clip-path: inset(50%)`, `nowrap`, absolut). Bleibt auslesbar, nimmt keinen Platz, kein horizontaler Überlauf, da ohne Offsets an der statischen Position. Kein fester Farbwert, keine Inline-Styles.
- **Fokus/Zielgröße:** Die Änderung betrifft nur Kind-Elemente und Attribute. Padding, Größe und Fokusring des `.profile-btn` bleiben unverändert (Diff zeigt keine Änderung der Knopfmaße). Offener Zustand (`outline` am Avatar) unverändert.
- **Hell/Dunkel, Sprachen, PWA:** Nicht berührt (keine Farben, keine Schriften, keine neuen Texte).
- **Übersetzte Seite / Forced Colors:** Hidden Text wird von Übersetzern mit übersetzt, kein Problem.

Urteil: OK
