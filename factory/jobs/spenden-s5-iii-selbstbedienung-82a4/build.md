## Runde 1
Status: FERTIG
Commits: 535b8c39 spenden: "Meine Spenden" under "For me" (S5-iii, 2026.11.14)
Geändert:
- `modules/spenden/module.json` – Version 2026.11.14, additiv `provides.self_service` (`/mine`, „Meine Spenden“/„My donations“); Rechte, Berechtigungen, Migrationen unverändert.
- `web/spenden/src/app.tsx` – nur Routing: `/mine` gibt es für jede Sitzung; ohne Recht leitet `*` mit `self` nach `/mine`, ohne `self` zeigt es „Kein Zugriff“; mit Recht steht `/mine` immer in den Routen (Menüeintrag weiter nur mit `self`, `lib/nav.ts` unverändert). `MinePage` unverändert.
- `web/spenden/src/mine.test.tsx` – die zwei Fälle ohne `self` neu: ohne Recht zeigt `/mine` Überschrift und Leerzustand, `/` und `/receipts` bleiben „Kein Zugriff“; mit `spenden.lesen` zeigt `/mine` den Leerzustand, Menü ohne „Meine Spenden“ und ohne markierten Eintrag.
- `web/spenden/src/selfservice.test.ts` (neu) – Manifest-Name de/en = `mine.title`, Pfad = Route `/mine` aus `NAV_ITEMS`.
- `web/e2e/flows/spenden/mine.spec.ts` – Ida öffnet das Raster: unter „Für mich“ Link „Meine Spenden“, `href` = Modul-Origin + `/mine`, `aria-current="page"`, Modul „Spenden“ nicht unter den Apps, `vos.check('Ida: Meine Spenden unter „Für mich“')`, Klick führt zur Seite.
- `modules/spenden/README.md` – veralteter Satz zu `unreleased-modules` ersetzt, Satz „nur über einen Link“ ersetzt, Seitenliste zu `/mine` angepasst, neuer Abschnitt „Für mich und Kernversion“ mit Satz für den Release-Hinweis.
- `docs/hilfe/{de,en}/spenden-bestaetigungen.md` – Absatz „Für die Kasse“ ersetzt (je 60 Zeilen).
Prüfungen:
- `./scripts/check` – grün (`# skipped 0`, „all checks passed“).
- `vos module validate modules/spenden/module.json` – grün.
- `GET /api/my` für Nicht-Spender: kein neuer Go-Test nötig, der vorhandene `TestMineRoutes` (`modules/spenden/internal/api/mine_test.go`) prüft „member without donor“, „account without member“ und „spenden.lesen“ ohne Mitglied mit leeren, nicht-null Listen, während andere Mitglieder Daten haben; läuft grün. Kein Go-Code geändert.
- `./scripts/browsercheck --module spenden` – 1. Lauf 43/44: `spenden/bestaetigung` mobile-hell rot mit `net::ERR_CONTENT_LENGTH_MISMATCH` bei `POST /api/receipts/print` (fremder Ablauf, nicht berührt; vermutlich Last durch den parallelen finanzen-Builder). Einmal wiederholt: **44/44 grün** (`.cache/browsercheck/20261126T192809Z`), darunter `spenden/mine`, `sdk/selfservice`, `sdk/group`, `sdk/nav` in allen vier Projekten.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Routing ohne Recht: eine `Routes` mit `/mine` → `MinePage` und `*` → `self ? Navigate('/mine') : NoAccessPage`. Damit ruft ein Nicht-Spender ohne Recht `GET /api/my` nur auf `/mine` auf; auf `/` wie bisher nur `/api/me`.
- Der Menüeintrag „Meine Spenden“ bleibt an `self` gebunden (`needs: 'self'`), also sehen Kassenleute ohne eigene Spenden ihn nicht im Menü, erreichen die Seite aber über „Für mich“.
- Im Raster markiert der Kern den Eintrag „Für mich“ nach Modul (nicht nach Pfad); auf `/mine` ist das `aria-current="page"`.

### Satz für den Release-Hinweis (de, wörtlich)
„Spenden (ab 2026.11.14) meldet ‚Meine Spenden‘ unter ‚Für mich‘ an und braucht einen Kern ab diesem Release (erstes mit K-S1); ältere Kerne und Supervisoren lehnen das Manifest ab. Nicht über einen signierten Katalog an ältere Installationen verteilen. Beim Update stimmt die Verwaltung der Änderung ‚provides‘ zu.“

### Geänderte Hilfe-Absätze
- `docs/hilfe/de/spenden-bestaetigungen.md` (Zeile 60): „Für die Kasse: Die Seite braucht kein Recht im Modul. Das Modul erkennt ein Mitglied an seinem Konto; jedes Mitglied findet sie im App-Raster unter **Für mich**, mit Recht steht sie für Spender auch im Menü. Das geht ab Spenden 2026.11.14 mit einem Kern ab dem ersten Release nach 2026.11.14; beim Update stimmt die Verwaltung der Änderung zu.“
- `docs/hilfe/en/spenden-bestaetigungen.md` (Zeile 60): “For the treasurer: the page needs no right in the module. The module recognises a member by their account; every member finds it in the app grid under **For me**, and with a right it is also in the menu for donors. This works from Donations 2026.11.14 with a core from the first release after 2026.11.14; on the update, the administration agrees to the change.”
