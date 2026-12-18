# UI-Review Runde 1
Geprüft nur am Diff (Code), kein Browserlauf.

## Befunde
1. [niedrig] web/app/src/components/module-install-finish.tsx (AddressLine, Retry-Knopf) – Beim Klick auf „Erneut prüfen“ (`retry` setzt `stuck` zurück) und beim Wechsel auf „ready“ wird der fokussierte Knopf/Link aus dem DOM entfernt; der Fokus fällt auf `body`. → Nach `retry` den Fokus auf den Statusbereich oder die Überschrift setzen (tabIndex -1, wie `headingRef`).
2. [niedrig] module-install-finish.tsx, blockierter „Öffnen“-Knopf / module-dialogs.tsx SetupNowLink – `opacity-38` ohne `cursor-not-allowed`, anders als in domain-setup.tsx:485. → `cursor-not-allowed` ergänzen, damit die Maus „gesperrt“ anzeigt.
3. [niedrig] module-install-finish.tsx, `aria-live`-Bereich – Der Bereich ist beim Mounten schon gefüllt; Screenreader sagen den Anfangstext („wartet“) meist nicht an. Spätere Wechsel (paused, slow, ready) werden angesagt. Der Fokus liegt zudem auf der Überschrift, die „läuft“ nennt. → Akzeptabel, optional den Bereich erst leer rendern und dann füllen.
4. [niedrig] module-install-wizard.tsx, AddressWaitNote – `HelpLink` mit `text-on-secondary-container` auf `bg-secondary-container`: Kontrast ist tokenbedingt ausreichend (Paar ist für Text vorgesehen); Unterstreichung ist vorhanden, Info also nicht nur über Farbe. → Kein Handeln nötig.

## Positiv
- Nur Tokens (`bg-secondary-container`, `text-on-secondary-container`, `text-primary`, `text-on-surface-variant`, `opacity-38`), keine festen Farben, keine Inline-Styles. Vorhandene Komponenten (Alert, Button, BlockedHint, HelpLink, Dialog) wiederverwendet.
- Gesperrte Knöpfe: `aria-disabled="true"` bleibt fokussierbar, `aria-describedby` verweist auf die sichtbare Notiz, derselbe Grund als Tooltip (BlockedHint); entspricht dem Muster in hint.tsx (Regel 3). Kein Link-Ziel, also keine versehentliche Aktion.
- „Warum dauert das?“: `aria-expanded`, `aria-controls`, `hidden` am Panel, `min-h-12` (48 px), sichtbarer Fokusring (outline-3), `text-start`, Chevron mit `aria-hidden`; Drehung nur mit `motion-safe`. Panel nicht nur über Hover erreichbar.
- Überschrift wechselt Icon (Uhr/Haken) und Text, nicht nur Farbe. Statusbereich `aria-live="polite"`, `aria-atomic`, `empty:hidden`.
- Layout: `min-w-0`, `wrap-anywhere`, `wrapButtonClass`, `flex-wrap`, einspaltig, daher kein horizontales Scrollen ab 360 px bei langem Finnisch/Deutsch; Desktop unverändert. Links `min-h-12`.
- PWA: keine externen Ressourcen; Abfragefehler (Offline) ändern nichts, nächste Abfrage folgt; nach 10 Minuten Hinweis mit Domain-Link und „Erneut prüfen“.
- Hell/Dunkel: ausschließlich Token-Paare, keine themenabhängigen Sonderwerte.

Urteil: OK
