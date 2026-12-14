# UI-Review Runde 2
Geprüft: Commit 97f03df (harvest-follow-up.tsx, harvest-detail.tsx, task-list.tsx, task-settings.tsx, Locales de/en) und Browsercheck `r2-ernte`, `r2-uebersicht`, `r2-gast-handy`, `r2-honig` (alle Exit 0: 360 px/Desktop, hell/dunkel, CSP, Konsole, axe).

## Stand der Befunde aus Runde 1
1. Rückgängig bleibt stehen: behoben. `MESSAGE_MS` = 10 s, ein neuer Hinweis startet die Zeit neu, Meldung und Knopf verschwinden gemeinsam; „Nicht nötig“ bietet jetzt ebenfalls Rückgängig.
2. Lange Übersetzungen: unverändert unkritisch (`flex-wrap`); „Ändern“ ist kürzer als „Mehr zu …“, Knopftext ist kurz, das lange Label ist nur `aria-label`.
3. Kern-Link: nicht Teil dieser Nacharbeit, bleibt niedrig und ohne Folgen.
4. Gesamtlauf Browsercheck: die vier betroffenen Abläufe sind erneut einzeln grün (r2-*). Ein Gesamtlauf bei normaler Last bleibt eine Merge-Aufgabe, keine Codeänderung.

## Befunde
1. [niedrig] web/imkerei/src/pages/harvest/harvest-detail.tsx:562 – Der Hinweis „Aufgaben angelegt …“ (`role="status"`) bleibt bis zum Verlassen der Seite stehen, während Rückgängig-Meldungen nach 10 s verschwinden → optional ebenfalls nach einigen Sekunden ausblenden; kein Blocker.
2. [niedrig] web/imkerei/src/components/harvest-follow-up.tsx:106 – Der Hinweis bei gesperrtem „Übernehmen“ (`none`) ist per `aria-describedby` am Knopf verknüpft, aber bei zugleich offline wird nur die Ursache „keine Auswahl“ beschrieben → unkritisch, Offline-Grund steht ohnehin als eigener Text im Dialog.

## Geprüft ohne Befund
- Material 3: neue Elemente nur mit Tokens (`text-on-surface-variant`, `text-error`, `text-body-*`), keine festen Farben, kein Inline-Style; `Button` (outline) aus `web/ui`, Lucide-Icons mit `aria-hidden`.
- Knopf „Folgeschritte planen“: Icon plus sichtbarer Text, in der vorhandenen `flex-wrap`-Leiste, Standard-Knopfhöhe (≥ 48 px wie die Nachbarn), offline gesperrt mit `aria-describedby`; nur bei abgeschlossener Ernte mit vorhandenem Volk.
- Wizard wird mit `key` neu eingehängt: Standardwerte und Fokus (`data-autofocus`) werden zurückgesetzt, „Später“ und „Jetzt nicht“ bleiben erhalten (Spec).
- Schalter-Fehlerzeile: `role="alert"`, Text plus „Erneut versuchen“-Knopf, Fehler nicht nur über Farbe; bricht um.
- „Ändern“ statt „Mehr“: Beschriftung mit sichtbarem Text am Anfang des Accessible Names (WCAG 2.5.3); de/en vollständig und konsistent.
- Hinweis bei gesperrtem Übernehmen: Text erklärt die Sperre und den Ausweg, per `aria-describedby` verknüpft.
- Hell/Dunkel, Responsivität, axe, CSP, Konsole: alle vier Browserchecks grün; axe-Hinweise „ungeprüft“ (ernte 2, honig 8) sind Hinweise ohne Fehler.
- PWA: keine externen Ressourcen; Offline-Text in Aufgabenliste verständlicher, Aktionen offline gesperrt.

Urteil: OK
