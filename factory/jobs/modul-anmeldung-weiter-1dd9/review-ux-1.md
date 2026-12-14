# UX-Review Runde 1

## Befunde
1. [niedrig] `continue-to-module.tsx` – Während des automatischen Sprungs steht nur Fließtext („Es geht weiter zum Modul …“) ohne Lade-Indikator; auf langsamen Verbindungen könnte der kurze Moment wie ein Stillstand wirken → optional einen kleinen Spinner/Indikator ergänzen (kein Pflichtbefund, da die Seite in der Regel sofort weiterspringt).
2. [niedrig] `continue-to-module.tsx` – „Zur Startseite“ nutzt SPA-Navigation (`navigate`), während „Weiter zum Modul“ eine volle Navigation (`goTo`) auslöst; für die Person ist das nicht sichtbar, aber falls künftig weitere Fälle über diese Seite laufen, auf die Konsistenz der beiden Pfade achten.

Die Hinweisseite „Du bist angemeldet“ folgt dem geforderten Muster: automatischer Sprung zum Modul, bei erkannter Schleife klarer Hinweistext plus den zwei verlangten Knöpfen „Weiter zum Modul“ und „Zur Startseite“. Texte sind kurz, freundlich, ohne Fachjargon, für Laien verständlich und vollständig über i18n (de/en) gepflegt; `role="status"` sorgt für Screenreader-Ankündigung. Die bestehende Zweiter-Faktor-Pflicht wird weiterhin vorrangig geprüft, kein Konflikt mit dem neuen Zweig. Die Doku (`docs/ingress.md`, `docs/module-anmeldung.md`) erklärt den `*.localhost`-Fall für Maintainer in einfachen, klaren Sätzen. CLI ist nicht betroffen. Zustände leer/lädt/Fehler/ohne Rechte/ohne KI: Für diesen rein technischen Redirect-Fix nicht einschlägig; der einzige neue Zustand (Schleife erkannt) ist abgedeckt.

Urteil: OK
