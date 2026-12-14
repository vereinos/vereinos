# UI-Review Runde 1
Geprüft ohne Browser: Diff, `tooltip.tsx`, `hint.tsx`, Seiten und Tests.

## Befunde
1. [niedrig] web/ui/src/components/tooltip.tsx:143 – Terminal: Hovert die Maus auf „Beenden“ und der Fokus steht in der Shell, verschluckt das erste Esc die Kurzhilfe, die Shell bekommt es nicht (z. B. in vim). Das ist so gewollt (WCAG 1.4.13, Spec). Nach dem Fix mit `isOpen` gilt es nur, solange sie offen ist. → Nichts ändern. Optional in `docs/architektur.md` §7 als bekannte Folge notieren.
2. [niedrig] web/app/src/components/hint.tsx:112 – `BlockedHint` hält den Knopf stabil: `Tooltip` gibt bei leerem Text den Knopf zurück, sonst Fragment mit Knopf und Kurzhilfe. React nimmt den ersten Knoten bei gleichem Typ und Schlüssel wieder, daher bleibt der Fokus. Der Test `blocked-hint.test.tsx` belegt das, auch mit `activeElement`. → Kein Handlungsbedarf. Der Kommentar könnte nennen, dass das an dieser Reconciler-Eigenschaft hängt.
3. [niedrig] web/app/src/pages/admin-transport.tsx:878 – Der gesperrte „Transport starten“ zeigt als Kurzhilfe den Grund (`mode="label"`) und verweist per `aria-describedby` auf den sichtbaren Absatz mit eigener ID. Der Screenreader liest den Grund einmal, und die Kurzhilfe ist `aria-hidden`. Der Absatz steht nur bei `step === 2 && !confirmed`, wie der Knopf. → In Ordnung.
4. [niedrig] web/app/src/pages/admin-ai.tsx:395 – „Schlüssel entfernen“ ist ein Kästchen und hat deshalb einen sichtbaren Hinweis (`ps-11` mit `aria-describedby`) statt Kurzhilfe. Das ist auf Touch richtig. Der Hinweis nutzt Tokens und kein Inline-Style, `ps-11` passt zur Einrückung neben Kästchen und Text. → Passt.

## Geprüft ohne Befund
- **Tooltip-Verhalten:** 400 ms Verweilen nur ohne Touch, Tastaturfokus sofort, 150 ms Abstand zum Hinüberfahren. Es ist nur eine Kurzhilfe offen. Blur und Klick schließen sie.
- **Esc und Fokus:** Der Listener läuft in der Capture-Phase und schluckt nur bei `isOpen.current`. Ein Esc nach Blur geht an das neue Element (neuer Unit-Test). Der Fokus bleibt am Knopf, in der Kurzhilfe ist nichts fokussierbar.
- **aria-describedby:** Die ID wird angehängt, ein vorhandener Verweis bleibt, etwa auf einen Grund oder einen Fehler wie bei „Hinzufügen“. Die Kurzhilfe steht mit `hidden` immer im DOM. Im Modus `label` ist sie `aria-hidden` ohne ID, also nichts doppelt.
- **Gesperrte Knöpfe:** `aria-disabled` bleibt fokussierbar und hat Hover. Der Grund wird sichtbar und per `aria-describedby` genannt. Gesperrte Knöpfe nutzen `opacity-38` zusammen mit Text, der Grund steht sichtbar daneben, also nicht nur über Farbe.
- **Handy:** Touch öffnet nie eine Kurzhilfe. Jede Folge ist sonst sichtbar oder im Dialog erklärt: Dialog bei Entfernen, Zurücksetzen und Kern-Update, Text neben dem Kästchen im KI-Bereich. Der Transport-Start ist auf dem Handy per `desktop.blocked` ausgeblendet.
- **Material 3 und PWA:** Es gibt keine festen Farben, keine Inline-Styles im Markup (Position per CSSOM) und keine neuen Abhängigkeiten. Die Kurzhilfe liegt im Top-Layer (`popover`), `max-w` ist auf 100vw−1rem begrenzt und der Text bricht um. Das hält de, fi, zh, el und bg im Rahmen. Offline-Zustände ändern sich nicht.
- **Hell/Dunkel:** `inverse-surface` auf `inverse-on-surface` sind Token-Paare mit M3-Kontrast. Der e2e-Lauf mit axe war grün (laut build.md).

Urteil: OK
