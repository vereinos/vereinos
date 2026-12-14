# UI-Review Runde 2
Grundlage: Commit 2e09c9b (Code gelesen) und Browsercheck `.cache/browsercheck/20261119T145648Z`: grün, 4/4 (mobil/Desktop, hell/dunkel), Konsole, CSP, Überlauf, Zielgröße und axe ohne Fehler. Ein axe-Hinweis „ungeprüft 1“ ist ein Hinweis, kein Fehler.

## Befunde
1. [niedrig] web/imkerei/src/components/varroa-count.tsx (Methoden-Segmente) – Runde-1-Befund 1 behoben, aber anders als vorgeschlagen: `grid grid-cols-3` mit `min-w-0`, `wrap-anywhere`, `hyphens-auto`, `min-h-12`. Rundungen bleiben an den Enden. Bei 360 px sind es ca. 105 px je Segment; sehr lange finnische Wörter brechen mitten im Wort. → Kein Handlungsbedarf, nur beobachten.
2. [niedrig] Runde-1-Befunde 2, 3, 4 behoben: `aria-live` nur auf dem Ergebnistext, Badge „unbestätigt“ einmal (Karte oder über den Monaten), Schwellen-Raster `grid-cols-1 min-[420px]:grid-cols-2`.
3. [niedrig] Neuer Link „Behandlung eintragen“ im Alert: `min-h-12`, Tokens, nur mit Berechtigung. Kein Mangel.

Keine festen Farben, keine Inline-Styles, keine neuen Hinweise zu Offline oder Schriften.

Urteil: OK
