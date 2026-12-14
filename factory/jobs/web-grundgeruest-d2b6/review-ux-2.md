# UX-Review Runde 2
## Befunde
Runde 2 behebt genau einen Punkt aus Runde 1 (UX/Barrierefreiheit): Der Tastatur-Fokusring war durch `outline-none` auf Button, Navigationszielen/Einstellungen-Auslöser, Radio-Optionen und Sprunglink unsichtbar, weil dieses Utility `--tw-outline-style: none` setzt, das die spätere `focus-visible:outline-3`-Regel mitliest. Das ist für ehrenamtliche Nutzer ohne Maus (Tastatur, Switch-Zugänge, viele ältere Screenreader-Nutzer) sicherheitsrelevant (WCAG 2.4.7) und war in Runde 1 zu Recht als hoch eingestuft.

Geprüft:
- Der Diff ist auf genau diese Korrektur beschränkt (`button.tsx`, `nav-styles.ts`, `settings-menu.tsx`, `app-shell.tsx` + neuer Test `focus-ring.test.ts`) – keine weiteren Texte, Zustände oder Abläufe betroffen.
- Alle vier dokumentierten Stellen mit `outline`-Klassen in `web/` sind jetzt auf `focus-visible:outline-solid` bzw. `has-focus-visible:outline-solid` umgestellt; eine Grep-Prüfung zeigt keine übersehene Stelle. Der Retry-Button auf der Startseite nutzt die gemeinsame `Button`-Komponente und profitiert automatisch mit.
- `<main>` bekommt bewusst `focus:outline-hidden` statt eines sichtbaren Rings: Es ist nur das per Sprunglink angesteuerte, nicht interaktive Scroll-Ziel (`tabIndex={-1}`), kein regulär per Tab erreichbares Element – ein Ring wäre hier nicht aussagekräftig. Der Sprunglink selbst bekommt weiterhin einen sichtbaren Ring. Das ist ein etabliertes, nachvollziehbares Muster.
- Mausklick löst weiterhin keinen Ring aus (`:focus-visible` korrekt verwendet), d. h. keine optische Unruhe für Maus-/Touch-Nutzer, aber ein klar sichtbarer Ring bei Tastaturbedienung – laut build.md mit echten Tab-Tests sowohl in der Rail- (1024 px) als auch in der Bar-Ansicht (375 px) nachgewiesen.
- Der neue Test `focus-ring.test.ts` kompiliert die betroffenen Klassenlisten mit dem echten Tailwind-Compiler und verbietet `outline-none` im gesamten Quellcode; laut build.md schlägt er auf dem Stand von Runde 1 an 3 von 7 Stellen fehl – die Regression wäre damit künftig automatisch abgefangen.
- Texte, i18n, CLI, leer/lädt/Fehler/Rechte/KI-Zustände: unverändert, keine neuen Strings, kein neuer Zustand.
- Transparent dokumentiert, aber bewusst nicht Teil dieser Runde: Nach „Erneut versuchen“ verschwindet der Knopf während des Ladens und der Fokus fällt auf `<body>`. Das ist eine vorbestehende, in build.md offen benannte Schwäche aus Runde 1 (nicht durch diesen Diff verursacht) und für einen Folgejob vorgesehen (Knopf mit `disabled`/`aria-busy` stehen lassen oder Fokus gezielt setzen). Keine Korrektur in dieser Runde nötig, da außerhalb des Diffs.

Keine Befunde mit Einstufung hoch oder mittel in dieser Runde.

Urteil: OK
