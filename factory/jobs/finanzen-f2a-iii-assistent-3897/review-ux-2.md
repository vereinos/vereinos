# UX-Review Runde 2
Geprüft: Commit 3ee41f7f, `de.json`/`en.json`, `setup.ts`/`setup.tsx`, Rückweg `categories`, Zusammenfassung, Build „Runde 2“.

Behoben aus Runde 1: Wiedereinstieg beim ersten offenen Schritt (einmal beim Öffnen festgehalten, springt nicht; gesetztes `?step` gilt; alles erledigt gibt Zusammenfassung), Rückweg „Zurück zum Assistenten“ nur mit `?from=setup` und zu Schritt 3, Doppelung in Schritt 1 (`wizard`-Variante), Satz „alles einzeln änderbar“ in der Zusammenfassung, „Gespeichert: Du kannst jederzeit unter „Einrichten“ weitermachen.“, Bereich in Schritt 3 erklärt, Screenreader-Text am gesperrten Konto. de/en sind gleichwertig, Begriffe („Einrichten“/„Set up“) einheitlich.

## Befunde
1. [niedrig] `setup.accounts.intro` – Inhaltlich richtig und verständlich: Stichtag bleibt der 1. Januar, auch bei Start mitten im Jahr, Rest wird nachgebucht. Aber es ist ein einziger Block mit rund 70 Wörtern und drei Gedanken (was, warum, Sonderfall); am Handy wirkt das schwer. „Bzw.“ und „Zählung“ sind knapp → In zwei bis drei Absätze oder Sätze trennen (Was eintragen / Auch bei Start mitten im Jahr), „bzw.“ ausschreiben („laut Kontoauszug oder Kassenzählung vom 31. Dezember“). Kein Blocker.
2. [niedrig] `setup.accounts.intro` – „Das gilt auch, wenn du mitten im Jahr mit VereinOS beginnst; was seitdem geschah, buchst du nach.“ Es fehlt der Hinweis, dass dann der Stand vom 31. Dezember nötig ist und nicht der heutige (steht indirekt davor). → Optional: „Nicht den heutigen Stand eintragen.“
3. [niedrig] Schritt 1 `fiscal_year.intro` – „ein Geschäftsjahr ist ein Kalenderjahr“ ist knapp und gut. Beim Strichpunkt ist der Satz etwas amtlich → Optional zwei Sätze.

Zustände (leer, lädt, Fehler, ohne Recht, Abschlussfehler) unverändert bedacht; Rückweg und Wiedereinstieg haben Tests.

Urteil: OK
