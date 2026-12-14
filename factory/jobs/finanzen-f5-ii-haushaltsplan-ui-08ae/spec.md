# Finanzen F5-ii: Oberfläche Haushaltsplan (Versionen, Entwurf, Beschluss, Nachtrag)

## Ziel
Seit F5-i speichert die Vereinskasse Haushaltspläne mit Versionen und Beschluss, bedienen lässt sich das aber nur über die API. Danach stellt der Kassenwart den Plan je Geschäftsjahr in der Oberfläche auf, trägt den Beschluss ein und legt Nachträge an. Vorstand und Kassenprüfer mit `finanzen.lesen` sehen jede Version und können sie drucken.

## Umfang
- **Seite `/budget?year=…`** (`web/finanzen/src/pages/budget.tsx`), Route in `app.tsx` hinter `NotForSubCash`. In `lib/nav.ts` gehört `/budget` zu `also` von „Übersicht“. Die Jahresübersicht bekommt neben „Jahresabschluss“ einen Link „Haushaltsplan {{year}}“.
  - Ohne `year` zeigt die Seite das laufende Jahr, wenn es eröffnet ist, sonst das jüngste. Die Jahreswahl funktioniert wie auf `closing.tsx`.
- **Versionsliste** aus `GET /api/years/{year}/budgets`: je Version Nummer, Zustand („Entwurf“, „beschlossen“, „gültig“ für `current`), Beschlusstag, Gremium, Fundstelle, Summe Einnahmen, Summe Ausgaben, Saldo. Ein Klick wählt die Version (`&version=n`). Ohne Wahl zeigt die Seite den Entwurf, sonst die gültige Version.
- **Ansicht einer Version** aus `GET /api/budgets/{id}`: Positionen gruppiert nach Bereich (Reihenfolge wie in der Jahresübersicht), darin Einnahmen und Ausgaben mit Kategorie-Schlüssel und Namen in der Sprache der Oberfläche, Summen je Bereich und gesamt (aus `areas`). Beträge über `lib/money.ts`.
- **Mit `finanzen.abschliessen`** (`may.close`), Knöpfe nur, wenn die Aktion möglich ist:
  - „Haushaltsplan aufstellen“ (kein Plan) bzw. „Nachtrag anlegen“ (es gibt eine beschlossene Version, aber keinen Entwurf) → `POST …/budgets` mit `{}`.
  - Entwurf: „Position hinzufügen“, „Ändern“ und „Entfernen“ je Zeile im `FormDialog`. Felder: Kategorie (alle aktiven Kategorien sowie die inaktiven, die schon im Plan stehen), Bereich (vorbelegt mit `default_area`), Richtung (nur bei `BOTH` wählbar, sonst fest), Betrag (positiv, `parseOpening`/Betragstastatur wie beim Anfangsbestand). Jede bestätigte Änderung sendet sofort die ganze Liste per `PUT …/lines`; es gibt keinen ungespeicherten Zustand. Ein doppelter Schlüssel (Kategorie, Bereich, Richtung) wird schon im Dialog abgewiesen.
  - „Beschluss eintragen“ (nur bei ≥ 1 Position): Dialog mit Tag (Vorgabe heute, `min` 1.1. des Vorjahres zum Planjahr, `max` heute), Gremium (Auswahl Mitgliederversammlung, Vorstand, anderes Gremium), Fundstelle (optional, ≤ 200, Hinweis „keine Namen“), Kontrollkästchen „Ich bestätige: Diese Version mit {{in}} Einnahmen und {{out}} Ausgaben ist so beschlossen“. Gesendet werden `lines_sha256` der angezeigten Version und `confirm: true`.
  - „Entwurf verwerfen“ über `ConfirmDialog` → `DELETE`.
- **Fehler** über `lib/errors.ts` mit eigenen Texten: `budget_changed` (lädt neu und sagt das), `budget_draft_exists`, `too_many_versions`, `budget_adopted`, `budget_empty`, `restore_unconfirmed`, `unknown_category`, `direction_mismatch`, `invalid`. Nach jedem `409` werden Liste und Version neu geladen.
- **Drucken:** „Drucken“ bei jeder Version. Druckkopf mit Vereinsname, „Haushaltsplan {{year}} – Version {{n}}“, Zustand bzw. Beschluss (Tag, Gremium, Fundstelle) und `PrintedAt`. Bedienelemente sind `print:hidden`, Muster wie der Abschlussnachweis.
- **Typen und Hooks:** `Budget`, `BudgetDetail`, `BudgetLine` in `types.ts`, `useBudgets(year)` und `useBudget(id)` in `api/hooks.ts`.
- **Backend unverändert.** Die Liste liefert schon `in_cents`/`out_cents`, mehr braucht die Seite nicht. Höchstens 20 × 300 Positionen je Jahr sind klein genug. Optimierung per SQL-Summen ist F5-iii vorbehalten, falls die Übersicht die Liste oft lädt.
- **i18n** de + en (`budget.*`, `nav`/`overview`-Link, Fehlertexte), **Hilfe** `docs/hilfe/{de,en}/finanzen-haushalt.md` (Anker `#aufstellen`, `#beschluss`, `#nachtrag`, `#drucken`), Link aus `finanzen.md` und der Seite (`HelpLink`).
- **Tests:** `web/finanzen/src/budget.test.tsx` (vitest, Fake-API wie `closing.test.tsx`). E2E-Ablauf `web/e2e/flows/finanzen/haushalt.spec.ts`, aufgenommen in die Browserprüfung.
- **Doku/Version:** `modules/finanzen/module.json` und README `2026.11.38`. `docs/finanzen-verfahren.md` Abschnitt 14 nennt die Oberfläche, dazu eine Zeile im Änderungsverzeichnis („keine Änderung an Daten oder Schnittstelle“).

## Nicht im Umfang
Soll-Ist-Vergleich, Plan in Jahresübersicht/Kassenbericht/CSV (F5-iii). Übernahme aus dem Vorjahr, Planwerte je Kostenstelle, CSV-Import/-Export des Plans, Vergleich zweier Versionen, Backend- und Manifeständerungen.

## Akzeptanzkriterien
1. `/budget?year=2026` zeigt für ein Jahr ohne Plan einen leeren Zustand. Mit `may.close` erscheint „Haushaltsplan aufstellen“; ein Klick legt Version 1 an und zeigt den leeren Entwurf (vitest).
2. Position hinzufügen: Kategorie wählen belegt den Bereich mit `default_area` vor. Die Richtung ist nur bei `BOTH` wählbar. Betrag „1.234,50“ wird als `123450` gesendet. Der `PUT` enthält die vollständige Liste. Doppelter Schlüssel, Betrag ≤ 0 und fehlende Kategorie werden im Dialog abgewiesen, ohne Anfrage (vitest).
3. Ändern und Entfernen einer Position senden je einen `PUT` mit der geänderten ganzen Liste. Die Summen je Bereich und gesamt auf der Seite entsprechen danach der Antwort (vitest).
4. „Beschluss eintragen“ ist ohne Position nicht da. Der Dialog sendet `adopted_on`, `adopted_body`, `adopted_ref` (leer → weggelassen), das `lines_sha256` der angezeigten Version und `confirm: true`. Ohne Häkchen bleibt der Knopf gesperrt (vitest).
5. Auf `409 budget_changed` lädt die Seite Liste und Version neu, zeigt den Hinweistext und lässt den Dialog nicht stillschweigend erneut senden. Für jeden Fehlercode aus „Umfang“ gibt es einen eigenen Text in de und en (vitest, `scripts/i18ncheck`).
6. Nach einem Beschluss zeigt die Liste Version 1 als „gültig“. „Nachtrag anlegen“ legt Version 2 als Kopie mit denselben Positionen an. Solange ein Entwurf besteht, ist „Nachtrag anlegen“ nicht da (vitest).
7. „Entwurf verwerfen“ fragt nach und sendet `DELETE`. Danach zeigt die Seite die gültige Version bzw. den leeren Zustand. Eine beschlossene Version hat weder Bearbeiten- noch Verwerfen-Knöpfe (vitest).
8. Rechte (vitest, Muster `rights.test.tsx`): Mit `finanzen.lesen` ohne `abschliessen` erscheint alles lesbar, aber kein schreibender Knopf. Eine reine Teilkasse bekommt auf `/budget` die „nicht für Teilkassen“-Seite, ohne dass eine Budget-Route aufgerufen wird. Der Link in der Übersicht fehlt für sie ohnehin.
9. Ein abgeschlossenes Jahr lässt sich wie ein offenes bearbeiten und beschließen (Entscheidung F5-i). Die Seite zeigt dazu den Hinweis, dass der Plan Buchungen und Abschluss nicht berührt (vitest).
10. Drucken: Die Druckansicht (`test/print.ts`) enthält Vereinsname, Jahr, Version, Beschlussangaben, alle Positionen und Summen, aber keine Knöpfe.
11. E2E `haushalt.spec.ts` gegen das echte Modul: aufstellen, zwei Positionen, beschließen, Nachtrag anlegen, Betrag ändern, beschließen, Version 1 weiter lesbar. `./scripts/browsercheck --module finanzen` ist grün (360 px und Desktop, hell/dunkel, CSP, Konsole, axe ohne Verstoß).
12. Hilfeseite de + en mit den Ankern aus „Umfang“; `docs/hilfe`-Tests grün. Version `2026.11.38`, Verfahrensdoku ergänzt, `./scripts/check` grün.

## Sicherheit & Datenschutz
- **Rechte:** Die Oberfläche blendet nur aus, entscheiden tut der Server (fail-closed, F5-i). Die Teilkasse wird schon im Router abgewiesen, wie bei Übersicht und Abschluss.
- **Personenbezogene Daten:** Die Fundstelle ist Freitext. Im Dialog steht der Hinweis „keine Namen“, sie landet weder in `console` noch in Fehlertexten oder im Service-Worker-Cache. Konten-Kennungen (`created_by_sub`) zeigt die Seite nicht.
- **Speicherung:** Keine neue Datenart. Aufbewahrung wie F5-i (Planjahr + 10 Jahre). Kein lokales Speichern von Entwürfen im Browser.
- **Modulgrenzen:** nur die sechs Routen aus F5-i sowie die vorhandenen Kategorien, Jahre und Einstellungen.

## Bedienung
- Kein Assistent: Die Seite ist ein einzelner Arbeitsschritt mit leerem Zustand und Erklärung. „Später“/„Jetzt nicht“ entfallen deshalb. Ein Hinweis „Haushalt aufstellen“ auf der Startseite kann später folgen.
- Alle Texte über i18n (de + en), Material-3-Tokens, keine festen Farben. Zustände mit Wort und Zeichen, nicht nur Farbe.
- 360 px: Positionen als Karten-Liste je Bereich (Kategorie oben, Betrag rechts), ab `medium` als Tabelle.

## Vorbild
OpenJVerein „Wirtschaftsplan“: Erfassung je Buchungsart mit Summen. Für Versionen und Beschluss übernehmen wir das eigene Muster des Jahresabschlusses (Bestätigung mit Häkchen, Druckansicht, Neu laden bei geändertem Stand).

## Mensch-Prüfpunkte
1. **Platz in der Navigation.** Empfohlen: unter „Übersicht“ (`also`), Link in der Jahresübersicht neben „Jahresabschluss“. A: eigener Menüpunkt „Haushalt“ (fünfter Eintrag, eng am Handy). B: nur unter „Einrichten“.
2. **Bezeichnungen.** Empfohlen: „Haushaltsplan“, Knopf „Nachtrag anlegen“, Zustände „Entwurf / beschlossen / gültig“. A: „Wirtschaftsplan“ (OpenJVerein). B: „Nachtragshaushalt“ statt „Nachtrag“.
3. **Speichern der Positionen.** Empfohlen: jede Dialog-Bestätigung speichert sofort (ganze Liste per `PUT`). A: Tabelle frei bearbeiten mit einem Knopf „Speichern“ (schneller bei vielen Zeilen, aber Gefahr ungespeicherter Änderungen).
4. **Darstellung 360 px.** Empfohlen: Karten je Position, gruppiert nach Bereich, Summen je Gruppe. A: waagerecht scrollbare Tabelle. B: nur Summen je Bereich, Positionen aufklappbar.
5. **Erste Version eines neuen Jahres.** Empfohlen: leer beginnen (wie Backend). A: „Werte aus dem Vorjahresplan übernehmen“ (braucht Backend-Erweiterung, eigener Job). B: Vorschlag aus dem Ist des Vorjahres (eigener Job, nach F5-iii).
6. **Drucken.** Empfohlen: Druck jeder Version in diesem Job. A: Druck erst mit Soll-Ist in F5-iii.

## Später
- [ ] Finanzen F5-iv: Haushaltsplan aus dem Vorjahresplan oder Vorjahres-Ist vorbelegen (Backend + Oberfläche) – nach F5-iii, falls Prüfpunkt 5 A/B gewählt
- [ ] Startseiten-Hinweis „Haushaltsplan {{year}} noch nicht beschlossen“
