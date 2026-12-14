## Runde 1
Status: FERTIG
Commits: ab4b84ec beitraege: book and reject submitted collections in the UI (B5-ii)
Geändert:
- `web/beitraege/src/pages/collection.tsx`: bei `SUBMITTED` und `collect` die Knöpfe „Als gebucht vermerken“ (ConfirmDialog mit Tag, Anzahl, Summe und Folgen, Hilfe `#buchen`; gesperrt vor `collection_date > me.today` mit sichtbarem „Ab <Tag> möglich“ als `aria-describedby`) und „Von der Bank zurückgewiesen“ (eigener `RejectDialog` auf `Modal`, Fokus auf dem Pflicht-Häkchen, Hilfe `#zurueckweisen`). Beide laufen über denselben `sending`-Ref. Bei `restore.locked` sind beide gesperrt, mit Hinweistext. Im Kopf steht bei `BOOKED` „Gebucht“ mit `booked_cents`, bei Abweichung ein Hinweis für die Kassenprüfung. Bei `REJECTED` steht ein Hinweis „Posten wieder offen“. Fehler beim Zurückweisen laufen mit dem Kontext `statement_checked`.
- `lib/api.ts`: `collectionState` nimmt `BOOKED`. Neu ist `rejectCollection` (sendet `{to:"REJECTED", statement_checked:true}`).
- `lib/errors.ts`: neu `not_due` → `error.notDue`, `invalid` im Kontext `statement_checked` → `error.invalidStatementChecked`. Der Kontext zählt zu den Lastschrift-Formularen (`forbiddenCollect`).
- `components/collect.tsx`: `SetupLink` ohne `beitraege.einrichten` nennt die Rolle und zeigt einen HelpLink auf `/hilfe/beitraege#einrichtung`. Der Banner hat einen eigenen Link „Hilfe zur Wiederherstellung“ (`#wiederherstellung`, Farbe `on-error-container`).
- `components/page.tsx`: `HelpLink` bekommt optional `label` und `className`.
- `pages/mandates.tsx`: Die Spalte „Unterschrieben“ hat `hidden lg:table-cell` (erst ab 1024 px), die Karten bleiben unverändert.
- `pages/mandates|mandate|collections|collection-new.tsx`: Die Hilfe-Links zeigen auf `/hilfe/beitraege-einzug#mandate|#einzug`.
- `locales/{de,en}.json`: `collection.book*`, `collection.reject*`, `collection.booked*`, `collection.closeLocked`, `error.notDue`, `error.invalidStatementChecked`, `restore.help`. Geändert sind `collect.askSetup` (Rolle) und `collections.intro` (nennt jetzt gebucht und zurückgewiesen).
- `docs/hilfe/{de,en}/beitraege-einzug.md` sind neu, mit `#mandate`, `#einzug` (beide verschoben), `#buchen`, `#zurueckweisen` und `#wiederherstellung`. `beitraege.md` hat 58 Zeilen: Mandate und Einzug sind entfernt, der Einleitungssatz verlinkt die neue Seite, und zwei Absätze zum Guthaben sind zusammengelegt.
- `docs/hilfe/hilfe_test.go`: `required` ist angepasst und hat den neuen Eintrag. Die Titelliste in `TestList` hat die neue Seite. `maxLines` ist jetzt die Konstante 60, die Ausnahme für `beitraege.md` ist weg.
- `web/app/src/lib/help.ts`: `HELP_PAGES` um `beitraege-einzug` ergänzt, damit die Liste vollständig bleibt.
- `test/fake-server.ts`: Übergänge `SUBMITTED → BOOKED/REJECTED`, `not_due`, `statement_checked` → 400 `invalid`, `booked_cents` (abweichend über `bookedCents`), die Liste ohne `booked_cents`.
- Tests: `collections.test.tsx` (neuer Block „closing a submitted run“: Buchen, Doppelklick, Abbrechen, nicht fällig, `not_due` de/en, Zurückweisen mit und ohne Häkchen, Restore-Sperre und Freigabe, `restore_unconfirmed`, `invalid_transition`, `booked_cents` gleich, abweichend und fehlend). `rights.test.tsx` (zweiter Lauf `coll-2` in `SUBMITTED`: nur mit `einziehen` beide Knöpfe). `mandates.test.tsx` (Klassen der Spalte, Karte, `askSetup` mit Hilfe-Link). `i18n.test.tsx` (`not_due`, Kontext `statement_checked`).
- e2e: `einzug.spec.ts` geht nach „eingereicht“ weiter. Es prüft „Als gebucht vermerken“ gesperrt mit Beschreibung „Ab … möglich“, dann Zurückweisen (Häkchen fokussiert, Knopf ohne Häkchen gesperrt) bis „zurückgewiesen“ mit Hinweis. `mandat.spec.ts` öffnet am Ende die Liste aller Mandate: Am Desktop ist die Spalte bei 900 px weg (mit `vos.check`) und bei 1280 px da, am Handy steht sie in der Karte. `steps.ts`: `expectHelp` nimmt optional die Hilfeseite.
- `modules/beitraege/module.json`: Version 2026.11.12.

Prüfungen: `./scripts/check` grün („all checks passed“, `# skipped 0`). `./scripts/browsercheck --module beitraege` Exit 0, 40/40 grün (desktop/mobile, hell/dunkel).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Keine Go-Route ist geändert (B3b-1/B3b-2 laufen parallel). Geändert ist nur der Test `docs/hilfe/hilfe_test.go`.
- „Fällig“ ist ein Vergleich von ISO-Strings `collection_date <= me.today`. Solange `/api/me` nicht geladen ist, bleibt der Knopf gesperrt. Entscheiden tut der Server (`not_due`).
- Der Zurückweisen-Dialog nutzt `Modal` statt `ConfirmDialog`, weil der Bestätigen-Knopf vom Häkchen abhängt. Das Muster ist dasselbe wie beim `RestoreDialog`.
- Der Banner-Link hat einen eigenen Namen („Hilfe zur Wiederherstellung“). Sonst gäbe es zwei Links „Hilfe“ auf der Seite, und `expectHelp` wäre im e2e nicht mehr eindeutig.
- Im e2e gibt das Zurückweisen die Posten wieder frei. Der nächste `collectTurn` eines anderen Projekts nimmt sie dann mit in seinen Einzug. Das stört die Prüfungen nicht, denn die suchen nur die eigene Referenz.
