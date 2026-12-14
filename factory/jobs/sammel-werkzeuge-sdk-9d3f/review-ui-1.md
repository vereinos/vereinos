# UI-Review Runde 1

## Geprüfte Oberfläche
- `web/topbar/src/styles.ts`, `nav-styles.ts`, `nav.ts` (`:host`-Absicherung mit `!important`, `:host([hidden])`, Beobachter-/Listener-Härtung in `<vos-nav>`)
- `core/cmd/vos-testcore/corepage.go` + `testcore.go` (neue Hinweisseite im Testkern)
- Dazugehörige Vitest-/Go-Tests, `sdk/nav.md`, `sdk/topbar.md`

Die CLI-/Supervisor-/Testvektor-Teile des Jobs betreffen keine Oberfläche und wurden nicht geprüft.

## Befunde
1. [niedrig] `core/cmd/vos-testcore/corepage.go:35-50` – Die Hinweisseite hat wegen `default-src 'none'` keine Stile: keine Dunkel-Theme-Unterstützung, Link „Zurück zum Modul“ ohne vergrößerte Klickfläche (≥48 px wäre nur per CSS erreichbar). Das folgt direkt aus der Spec-Vorgabe „kein Inline-Style, kein Skript, strenge CSP“ für diese testkerninterne Seite (nicht Teil des Produkts) und ist damit ein bewusster, dokumentierter Kompromiss – keine Änderung nötig, nur zur Kenntnis.
2. [niedrig] `web/topbar/src/styles.ts`, `nav-styles.ts` – `:host([hidden]) { display: none !important; }` ist korrekt spezifischer als `:host` und wird durch Regel-Tests abgedeckt (jsdom kann `:host` nicht live berechnen); keine Beanstandung, nur als Beleg genannt, dass die Prüfung hier auf Text- statt Style-Vergleich beruht, was für die SDK-Dokumentation (`sdk/nav.md`, `sdk/topbar.md`) ausreichend und konsistent beschrieben ist.

Keine Funde zu Material-3-Token-Verstößen (alle Farben weiterhin über `c(...)`/`fallbacks(...)`, keine neuen festen Werte), zu responsivem Verhalten (keine neuen festen Breiten, Nav-Verhalten unverändert außer Beobachter-/Listener-Logik), zu Hell/Dunkel (Topbar/Nav nutzen weiterhin bestehende Tokens, Testkern-Seite hat gemäß Spec bewusst keine Gestaltung) oder zu PWA/externen Ressourcen (keine neuen Fonts/CDNs, strenge CSP sogar strikter als bisher).

Barrierefreiheit: `<vos-nav>`/`<vos-topbar>` erhalten durch die `hidden`-Absicherung eine robustere, vorhersehbarere Sichtbarkeit (wichtig auch für Screenreader, da `hidden` Elemente aus dem Accessibility-Tree nimmt); die Listener-Änderung (Dokument-`keydown`/`pointerdown` nur bei offenem „Mehr“) verbessert die Isolation mehrerer `<vos-nav>`-Instanzen ohne Tastaturfunktion einzuschränken (Escape schließt weiterhin nur das offene Menü, laut Test). Die Testkern-Hinweisseite hat korrektes `lang`, eine `<h1>`, echten Fließtext und einen Link mit Fokus (Standard-Browserverhalten, kein `tabindex`-Eingriff) – ausreichend für eine reine Entwicklerhinweisseite.

Urteil: OK
