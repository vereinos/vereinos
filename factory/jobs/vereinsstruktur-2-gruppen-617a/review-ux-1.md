# UX-Review Runde 1

## Befunde

Dieser Job betrifft Kern und API (Migration, Dienst, HTTP-Fehlercodes, Prüfprotokoll, Auskunft, Verzeichnis). Für Menschen sichtbar sind ausschließlich:

- die zwei neuen Rechte `core.groups.read` und `core.groups.write` auf der Rollen-Seite (Name, Kurzname, Erklärung, Voraussetzung) in `web/app/src/lib/roles.ts`, `lib/admin.ts` sowie `locales/de.json` und `locales/en.json`,
- die zugehörigen Textstellen in `docs/rollen.md`.

Geprüft:
- **Texte de/en:** Beide Sprachfassungen sind vorhanden, inhaltlich parallel, verständlich und ohne unnötigen Jargon ("Gruppen von Hand", "Regelgruppe" sind bereits etablierte Begriffe aus dem Konzept). Kurz- und Langform passen zum bestehenden Muster der anderen Rechte.
- **Voraussetzungen sichtbar gemacht:** Die Erklärung von `core.groups.read` nennt explizit, warum `core.members.read` nötig ist ("weil Namen von Mitgliedern erscheinen") – das hilft Vorständen, die Abhängigkeit zu verstehen, statt nur eine technische Regel hinzunehmen.
- **Konsistenz:** `admin.ts`, `roles.ts`, Testdaten (`test/render.tsx`, `test/roles.ts`) und die Zählung in `role-edit.test.tsx` (18→20) sind synchron aktualisiert; kein Text ist hartkodiert außerhalb i18n.
- **API-Fehlercodes** (`409 rule_group`, `400 fields`, `409 in_use`/`conflict` usw.) sind maschinenlesbare JSON-Antworten nach dem etablierten `departments`-Muster; sie werden in dieser Runde noch nicht von einer Oberfläche in menschliche Fehlermeldungen übersetzt – das ist für 2b vorgesehen und laut Spec korrekt so verschoben.
- **Assistent/Später/Jetzt-nicht, Ablauf, Zustände (leer/lädt/Fehler/ohne Rechte):** Nicht betroffen, da keine neue Seite, kein neuer Assistent und keine neue CLI-Ausgabe in dieser Runde entsteht (Gruppen-Seiten folgen in 2b).

Keine Befunde mit Risiko für Nutzer in dieser Runde.

Urteil: OK
