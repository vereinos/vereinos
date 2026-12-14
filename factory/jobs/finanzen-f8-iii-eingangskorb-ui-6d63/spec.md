# Finanzen F8-iii: Oberfläche Eingangskorb – Quellen, Abholen, Buchen, Ignorieren, Konflikte

## Ziel
Seit F8-i/F8-ii holt die Kasse Vorschläge aus Spenden und Beiträgen ab und kann sie entscheiden, aber nur über die API. Wer die Kasse führt, bekommt jetzt die Seite „Eingangskorb“: Quelle mit Stichtag anschließen, sehen, ob eine Quelle gestört ist (verständlich und nach Ursache benannt), abholen, Vorschläge filtern, ansehen, buchen, ignorieren und Konflikte entscheiden. Verknüpfen und Storno-Nachziehen folgen in F8-iii-b.

## Umfang
- **Backend-Ergänzung (ohne Migration):** `internal/inbox/fetch.go` `refused`: Nur `store.ErrInvalid` (Seite/Eintrag abgelehnt) bleibt `invalid`. Jeder andere Speicherfehler (Datenbank belegt, Platte, Abbruch) wird `Result.error = "storage"`, `more: true`, Log `ERROR` ohne Inhalte; er zählt **nicht** als Fehlschlag der Quelle (`failures`, `last_error`, `failing_since`, Cursor bleiben, keine Benachrichtigung `finanzen.inbox`). Grund: `last_error` hat ein CHECK auf drei Codes, und die Ursache liegt bei der Kasse, nicht bei der Quelle. README/`docs/finanzen-verfahren.md` Abschnitt 17 nennen den Code. Version **2026.11.56**.
- **Testkern** `core/cmd/vos-testcore`: `GET /api/v1/module/ledger` und `GET /api/v1/module/ledger/{module}` (Modul-Anmeldung wie `backChannel`). Zwei erfundene Quellen: `spenden` (erreichbar; Feed nach `vos-ledger.v1`, je Slot 0–3 drei Einträge mit eigenem Betrag, Tag relativ zu heute im laufenden Jahr, plus ein Eintrag zwei Jahre zurück → `before_cutoff`; geprüft mit `vosconform.ValidateLedger` im Test) und `beitraege` (antwortet immer `503` → Störung „nicht erreichbar“). Kein Konflikt im E2E (braucht wechselnde Feeds; deckt vitest ab).
- **Seite `/inbox`** (`web/finanzen/src/pages/inbox.tsx`, Teile in `components/inbox-*.tsx`, Logik in `lib/inbox.ts`, Typen in `types.ts`), Route hinter `NotForSubCash`; Eintrag `/inbox/:n` (eigene Seite, nicht Dialog – 360 px). `NAV_ITEMS` + `{ to: '/inbox', labelKey: 'nav.inbox', icon: 'inventory', needs: 'read' }` nach `/book`; `activeItem` erkennt `/inbox/…` als Präfix.
  - **Quellenstatus** je angeschlossener Quelle (Karte): Name (Kern, sonst Modul-ID), Stichtag, zuletzt erfolgreich, offene Vorschläge (`counts.NEW`), offene Konflikte (`conflicts`), Knopf „Jetzt abholen“. Störung als Hinweis mit Ursache: `invalid` „liefert ungültige Daten“, `unavailable` „nicht erreichbar“, `missing` „nicht mehr installiert oder ohne Vorschläge“, dazu „seit … (n Versuche)“; `reachable: false` „vom Kern nicht mehr gemeldet“, `reachable: null` „Kern gerade nicht erreichbar“ (neutral, kein Fehler der Quelle).
  - **Assistent „Quelle anschließen“** (vorhandene `SetupWizard`-Bausteine aus `web/ui` bzw. wie `setup.tsx`): 1 Quelle wählen (aus `available`, mit Arten; nicht erreichbare wählbar mit Hinweis), 2 Stichtag (vorbelegt `cutoff_default`, Erklärung: ältere Einträge werden ignoriert, Stichtag ist danach fest), 3 Prüfen → `POST /api/inbox/sources`, danach Angebot „Jetzt abholen“. Startet aus dem leeren Zustand (keine Quelle) und über „Quelle anschließen“ im Kopf, solange `available` nicht leer ist. Nur mit `finanzen.buchen` (`bookAccounts === 'all'`).
  - **„Jetzt abholen“** je Quelle und „Alle abholen“: `POST /api/inbox/fetch`, Knopf gesperrt mit Fortschritt (bis ~30 s), Ergebnis je Quelle als Statuszeile (neu/ignoriert/ersetzt/Konflikte, „es gibt noch mehr – erneut abholen“ bei `more`, Fehlercode inkl. `storage` „Die Kasse konnte gerade nicht speichern, bitte später erneut abholen“ – ausdrücklich nicht „ungültige Daten“). Danach Quellen und Liste neu laden.
  - **Liste** `GET /api/inbox`: Filter Quelle, Zustand (Standard „Offen“ = `NEW`; Gebucht, Verknüpft, Ignoriert, Ersetzt), Jahr, „nur offene Konflikte“ (`conflict=true`); Filter stehen in der Adresse (`?source=&state=&year=&conflict=`). Zeile: Tag, Betrag mit Richtung, Vorlagentext, Quelle, Zustand/Grund, Konfliktmarke. „Mehr laden“ über `after`. Leere Zustände je Lage (keine Quelle / nichts offen / Filter ohne Treffer).
  - **Eintrag** `GET /api/inbox/{n}`: Daten des Eintrags (Art, Tag, Betrag, Text, Anzahl, Hinweise, Beleg-Ref; `bank_ref` nur `line_key`), Vorschlag vorbelegt. Gesperrt (`locked`) → nur Anzeige mit Grund. `closed_year`/`future` → Hinweis, Buchungstag Pflicht. `reverse` gesetzt, `line_key_entry` gesetzt oder Eintrag mit `reverses` → kein Buchen, Erklärung mit Link zur Buchung im Kassenbuch; Ignorieren bleibt möglich.
  - **Buchen** (eine Position über den ganzen Betrag): Konto, Buchungstag (≥ Tag des Eintrags), Text, Bereich, Kategorie, Kostenstelle optional → `POST …/book` mit `payload_sha256`. `possible_duplicate` → Liste der Kandidaten (Beleg-Nr., Konto, Tag) und „Trotzdem buchen“ (`confirm_duplicate: true`). Erfolg → zurück zur Liste mit Statuszeile samt Beleg-Nr.
  - **Ignorieren**: Dialog mit den vier festen Gründen (`booked_by_hand`, `not_ours`, `no_change`, `source_error`) → `POST …/ignore`.
  - **Konflikt**: nur abweichende Felder gegenübergestellt (gespeichert ↔ neu geliefert), „Gespeicherte Fassung behalten“ (`keep`) und bei `NEW` „Ignorieren“ (`ignore`) → `POST …/conflict` mit `conflict_sha256`.
  - **Fehlertexte** für jeden Code der Seite: `invalid_cutoff`, `no_open_year`, `already_connected`, `too_many_sources`, `unknown_source`, `core_unavailable`, `fetch_running`, `restore_unconfirmed`, `not_found`, `invalid`, `amount_mismatch`, `payload_mismatch` und `conflict_mismatch` (beide: „hat sich geändert“ + neu laden), `inbox_decided`, `inbox_conflict`, `use_match`, `reverse_first`, `line_key_known`, `possible_duplicate`, `year_closed` und die übrigen Codes von `BookEntries` (vorhandene Texte von `book.tsx` wiederverwenden), `403`.
- **Texte** in eigenem Block `inbox.*` (+ `nav.inbox`) in `locales/de.json`/`en.json`; keine Änderung an bestehenden Schlüsseln (parallel .54/.55).
- **Hilfe:** `docs/hilfe/{de,en}/finanzen-eingangskorb.md` (Quellen, Stichtag, Abholen, Störungen) und `finanzen-eingangskorb-entscheiden.md` (Buchen, Doppelbuchung, Ignorieren, Konflikte), je ≤ 60 Zeilen, Abschnitte in `hilfe_test.go`; Links je Bereich.
- **E2E** `web/e2e/flows/finanzen/eingangskorb.spec.ts` (Daten aus dem Testkern, Prüfungen nur über die Oberfläche, Hilfsabfragen nur über `pageFetch`, kein `route.fetch`).

## Nicht im Umfang
Verknüpfen mit vorhandener Buchung, geführter Storno-und-Neubuchung, Aufteilen auf mehrere Positionen, Sammelübernahme, Stichtag ändern/Quelle trennen, Ignorieren zurücknehmen, Hinweis im Kassenbuch/Übersicht, Abstimmung `/ids`. Keine Migration, kein neues Recht, keine Änderung an Kern (außer Testkern) oder SDK.

## Akzeptanzkriterien
1. Go-Test: Speicherfehler beim Ablegen einer Seite → Ergebnis `storage`, `failures`/`last_error`/Cursor unverändert, keine Benachrichtigung; `ErrInvalid` weiter `invalid` mit Zählung. `vos module validate` grün mit 2026.11.56.
2. Menü zeigt „Eingangskorb“ nur mit `finanzen.lesen`; reine Teilkasse: kein Eintrag, `/inbox` zeigt den Teilkassen-Hinweis; nur `finanzen.lesen`: alles lesbar, keine Knöpfe Anschließen/Abholen/Buchen/Ignorieren/Konflikt (vitest).
3. Ohne Quelle: leerer Zustand mit Assistent; der Assistent hat „Später“ (schließt, Hinweis bleibt) und „Jetzt nicht“ (schließt, Hinweis wird zur Zeile mit Knopf), Stichtag vorbelegt, Anschließen sendet `{module, cutoff_on}`; jeder Fehlercode des Anschließens zeigt seinen Text (vitest, tabellengetrieben).
4. Quellenkarte zeigt Stand, offene Vorschläge, offene Konflikte und Störung nach `last_error`, `reachable false/null`; `storage` im Abholergebnis erscheint nie als „ungültige Daten“ (vitest-Tabelle aller Codes).
5. „Jetzt abholen“ und „Alle abholen“: Knopf während des Laufs gesperrt, Ergebnis je Quelle inkl. `more`; `fetch_running`, `restore_unconfirmed`, `core_unavailable` mit Text; danach sind Zähler und Liste aktuell.
6. Liste filtert nach Quelle, Zustand, Jahr, offenem Konflikt; Filter überleben Neuladen (Adresse); „Mehr laden“ hängt die nächste Seite an; jeder leere Zustand hat seinen Text.
7. Eintragsseite: Vorschlag vorbelegt; `locked`, `closed_year`, `future`, `reverse`, `line_key_entry`, Storno-Eintrag führen zu Sperre bzw. Pflichtfeld mit Erklärung (vitest je Fall); unbekanntes `n` → „nicht gefunden“.
8. Buchen sendet `payload_sha256` und die Position; `possible_duplicate` zeigt Kandidaten, „Trotzdem buchen“ sendet `confirm_duplicate`; jeder Buchungs-Fehlercode der Liste zeigt seinen Text; Erfolg nennt die Beleg-Nr.
9. Ignorieren nur mit einem der vier Gründe; Konflikt zeigt die abweichenden Felder, `keep`/`ignore` senden `conflict_sha256`, `ignore` fehlt bei nicht offenen Einträgen; `payload_mismatch`/`conflict_mismatch` laden den Eintrag neu.
10. Alle Texte über i18n (de + en, `scripts/i18ncheck` grün), keine festen Farben (`no-fixed-colors`), zwei Hilfeseiten je ≤ 60 Zeilen mit Links von der Seite, `hilfe_test.go` aktuell.
11. Testkern: Ledger-Routen liefern konforme Seiten (Test mit `ValidateLedger`), `beitraege` antwortet `503`; bestehende Testkern-Tests grün.
12. `./scripts/browsercheck --module finanzen` grün (360 px/Desktop, hell/dunkel, CSP, axe) mit Ablauf: Quelle `spenden` anschließen (unter Sperre, einmal), `beitraege` anschließen und als „nicht erreichbar“ sehen, abholen, eigenen Slot-Eintrag buchen und einen ignorieren, `before_cutoff` unter „Ignoriert“; `./scripts/check` grün.

## Sicherheit & Datenschutz
- Kein neues Recht, keine neue Sichtbarkeit: Seite zeigt nur, was `GET /api/inbox*` mit `finanzen.lesen` schon liefert; Entscheidungen nur mit `finanzen.lesen`+`finanzen.buchen`, der Server entscheidet. Teilkassen sehen den Korb nicht.
- `bank_ref` wird nur als `line_key` angezeigt (keine Mandats-/Gläubigerkennungen); keine Korb-Inhalte in Logs, Konsole oder `localStorage`. „Jetzt nicht“ merkt sich nur ein Flag ohne Personenbezug im Browser.
- Testkern-Daten sind erfunden, ohne Namen.

## Bedienung
Handy 360 px zuerst; Karten untereinander, Filter als Chips/Auswahl, Eintrag als eigene Seite. Assistent mit „Später“ und „Jetzt nicht“. Material-3-Tokens aus `web/ui`. Alle Texte über i18n (de + en).

## Vorbild
GnuCash-Import-Abgleich und Bank-Feeds in Buchhaltungsprogrammen (Liste der Vorschläge, je Zeile Hinzufügen/Überspringen, Status der Verbindung mit Ursache); Assistent wie `setup.tsx`.

## Entscheidungen (nachträglich prüfen)
1. Speicherfehler zählt nicht mehr als Fehlschlag der Quelle (ändert die F8-i-Regel „jeder Speicherfehler zählt“); sonst wäre ohne Migration nur `invalid`/`unavailable` möglich und beides benennt die falsche Ursache. Ein dauernder Datenbankfehler fällt über Log und Modulzustand auf.
2. Menüeintrag `/inbox` in `<vos-nav>` (Gruppe Finanzen); bei mehr als fünf Zielen landet er unter „Mehr“, keine neue Gruppenseite im Manifest.
3. Verknüpfen und geführtes Storno nach F8-iii-b; bis dahin erklärt die Seite den Fall und verlinkt die Buchung.
4. Doppelbuchungs-Bestätigung in diesem Job (nur ein Flag; sonst wäre Buchen in diesem Fall blockiert).
5. Nur eine Position je Buchung aus dem Korb; Aufteilen folgt.
6. E2E-Daten aus dem Testkern statt echtem Spenden-/Beiträge-Modul (Browserprüfung startet nur ein Modul).

## Später
- Finanzen F8-iii-b: Eingangskorb Oberfläche – Verknüpfen (Vorschläge aus `line_key_entry`, Doppelbuchungs-Kandidaten und Storno `reversed_by_id`, dazu freie Suche einer Buchung), geführter Storno-und-Neubuchungs-Ablauf mit Freigabe-Hinweis (`proposal.reverse.approval_id`, Link zu Freigaben), Fehlertexte `entry_mismatch`/`entry_linked`, Browserprüfung – nach F8-iii (≤ 10 AK)
- Finanzen F8-iii-c: Eingangskorb – Buchung auf mehrere Positionen aufteilen und Hinweiszeile im Kassenbuch „n Vorschläge/Konflikte/Störung im Eingangskorb“ mit Link – nach F8-iii (≤ 6 AK)
