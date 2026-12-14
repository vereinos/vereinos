## Runde 1
Status: FERTIG (ERFOLGREICH)
Commits: 3ad0ad0 topbar: keep full width above the rail despite page resets
Geändert:
- `web/topbar/src/styles.ts` – `:host { margin-left: calc(-1 * var(--vos-nav-inset-left, 0px)) !important; }`, Kommentar nennt das Warum (normale Seitenregeln wie Preflight schlagen `:host`). Gilt für Constructable Stylesheet und `<style>`-Rückfall (gleiche Zeichenkette `STYLES`).
- `web/topbar/src/topbar.test.ts` – Prüfung der `:host`-Regel verlangt jetzt `… !important;`.
- `core/cmd/vos-testcore/selftest.go` – `navStyle` mit `*, ::before, ::after { margin: 0; }` und `vos-topbar { margin: 0; }` vor der unveränderten Body-Regel, Kommentar nennt den Zweck.
- `core/cmd/vos-testcore/testcore_test.go` – prüft, dass `/nav.css` beide Reset-Regeln liefert (Prüfseite bleibt durch den Ingress mit Standard-CSP erreichbar, bestehender Test).
- `web/e2e/flows/imkerei/grundablauf.spec.ts` – Leiste `x = 0` und volle Breite (Desktop und Handy), Desktop zusätzlich Rail unterhalb der Leiste.
- `sdk/nav.md` (Darstellung, Layout-Regel), `sdk/topbar.md` – Leiste gleicht den Abstand selbst aus, auch gegen Preflight; Modul tut nichts und setzt den Rand von `vos-topbar` nicht.
- `docs/browserpruefung.md` – Zeilen `sdk/nav` und `imkerei/grundablauf` ergänzt.

Prüfungen:
- `./scripts/check` – grün („all checks passed“, inkl. `go test ./...` mit `vos-testcore`, `pnpm test`/Typecheck in `web/`).
- Browserprüfung (docker-Shim mit `DOCKER_BUILDKIT=0` nur im Scratchpad vorn im `PATH`, wie in `sdk-modul-menue-65b6`; System/Repo unverändert, `vos-test-core`/`vos-test-imkerei` nicht angefasst, kein Prune):
  - `--flow sdk/nav`: grün in desktop-hell/-dunkel, mobile-hell/-dunkel (Exit 0).
  - `--flow imkerei/grundablauf`: grün in allen vier Projekten (Exit 0).
  - Komplett (`./scripts/browsercheck`), report.md:

    | Ablauf | Projekt | Status | Befunde |
    | --- | --- | --- | --- |
    | imkerei/grundablauf | desktop-dunkel / desktop-hell / mobile-dunkel / mobile-hell | grün | 0 |
    | imkerei/planung | desktop-dunkel / desktop-hell / mobile-dunkel / mobile-hell | grün | 0 |
    | sdk/nav | desktop-dunkel / desktop-hell / mobile-dunkel / mobile-hell | grün | 0 |

    Selbsttest: erkannt axe, console, csp, overflow. CSP des Moduls unverändert (`default-src 'self'; script-src 'self' http://localhost:8399; connect-src 'self' http://localhost:8399; frame-ancestors 'none'`). Hinweise, kein Fehler: axe ungeprüft 8, Ziele < 48 px (mobil) 9 (wie vorher, nicht Teil dieses Jobs). Exit 0, 28 s.
- **Gegenprobe (AK 4):** `!important` in `styles.ts` vorübergehend entfernt (nicht committet, danach `git checkout`), beide Abläufe neu gebaut und geprüft:
  - `sdk/nav`: Exit 1, rot in desktop-dunkel und desktop-hell – `expect(received).toBe(expected) Expected: 0 Received: 80` (Leiste `x`).
  - `imkerei/grundablauf`: Exit 1, rot in desktop-dunkel und desktop-hell, Schritt nach „Angemeldet, Stände mit Leiste“ – `Expected: 0 Received: 80`. Mobil jeweils grün (Variable `0px`).
  - Screenshot: `gegenprobe-imkerei-desktop-hell.png` (leere Ecke), dagegen `imkerei-desktop-hell.png` mit Fix (AK 6: Raster-Knopf und „Imkerei“ ganz links, Rail darunter, keine leere Ecke).

Review-Punkte: – (Runde 1)

Verworfene Alternativen:
- Inline-Style per `style.setProperty(…, 'important')`: ebenso robust, aber `style` gehört der Seite (React kann es überschreiben) und braucht Code statt einer CSS-Zeile.
- Anderes Layoutmuster (nur Inhaltsbereich einrücken, Leiste `position: fixed` + `padding-top`): ändert den Vertrag `sdk/nav.md` und verlangt von jedem Modul mehr; Ursache ist die Kaskade, nicht das Padding-Muster.

Abweichungen: keine. Zusätzlich zur Spec ein kleiner Go-Test auf den Inhalt von `/nav.css`.

Hinweise für Reviewer:
- Der Kommentar im `:host` enthält bewusst keine geschweiften Klammern: der Test sucht mit `:host \{[^}]*…` und ein `{ margin: 0 }` im Kommentar hätte ihn gebrochen.
- Übrige `:host`-Eigenschaften (`position`, `top`, `z-index`, `height`) bleiben ungeschützt (Spec „Später“).
