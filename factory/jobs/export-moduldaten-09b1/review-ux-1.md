# UX-Review Runde 1

## Befunde

Diese Runde ändert nur: `vos` CLI (Auflösung der Exportart über `/kinds` statt feste Liste), Manifest-Validierung (`provides.exports`) und Dokumentation für Modul-Autoren (`docs/export.md`, `docs/cli.md`, `docs/datenschutz/export.md`, `sdk/pflicht-endpunkte.md`). Zielgruppe hier sind Entwickler von Modulen und Administratoren an der Kommandozeile, nicht die Oberfläche für Vorstände/Kassierer – die kommt erst in c-ii. Trotzdem kurz geprüft, da `vos export` auch von technisch versierten Vereinsmitgliedern genutzt wird:

1. [niedrig] `core/cmd/vos/export.go`, Fehlermeldung bei unbekannter/nicht erlaubter Art – „unknown kind %q or not allowed“ vermischt zwei Ursachen (Tippfehler vs. fehlendes Recht) bewusst zu einer Meldung, um nichts über nicht sichtbare Arten zu verraten. Das ist aus Sicherheitssicht richtig begründet (gleiche Antwort wie bei der Oberfläche/API, keine Rückschlüsse), für den Nutzer aber im Zweifel verwirrend, weil er nicht weiß, ob er sich vertippt hat oder das Recht fehlt. Vorschlag: in `docs/cli.md` oder der Meldung selbst kurz ergänzen, dass beide Fälle gleich aussehen (z. B. „...or not allowed (accounts without the right see the same message)“), damit niemand erfolglos nach einem Tippfehler sucht. Keine Code-Änderung nötig, nur ein Satz mehr Kontext – daher niedrig.
2. [niedrig] `vos module validate`-Meldungen für `provides.exports` (`core/internal/manifest/manifest.go`) sind auf Englisch, präzise und nennen die Regel (z. B. „1–32 characters, lowercase letters, digits and underscores, starting with a letter“) – konsistent mit den übrigen Validierungsmeldungen im Projekt. Kein Problem, nur als Positivbefund vermerkt.

Keine hohen oder mittleren Befunde. Die Oberfläche (Assistent mit „Später“/„Jetzt nicht“, Hinweise bei `personal`-Spalten) ist in dieser Runde explizit nicht im Umfang und bleibt unverändert (`web/app/src/lib/club-export.ts` verwirft Modularten bewusst bis c-ii, wie in `build.md` vermerkt). Die Doku für Modul-Autoren (`sdk/pflicht-endpunkte.md`) ist klar strukturiert, mit Beispiel-Manifest und Tabelle der Fehlercodes; das hilft Modulentwicklern, den neuen optionalen Endpunkt richtig umzusetzen.

Urteil: OK
