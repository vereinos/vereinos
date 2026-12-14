# Finanzen F5-iv: Erste Planversion aus dem Vorjahresplan übernehmen

## Ziel
Seit F5-ii beginnt der Haushaltsplan eines neuen Jahres leer. Der Kassenwart muss also jede Position des Vorjahres neu eintippen, obwohl sich meist nur wenige Beträge ändern. Danach legt er Version 1 mit einem Klick als Kopie des gültigen Vorjahresplans an und ändert nur noch, was anders wird.

## Umfang
- **Backend, ohne Migration** (`modules/finanzen/internal/store/budgets.go`, `api/budgets.go`, `api/server.go`): `POST /api/years/{year}/budgets` nimmt neben `{}` auch `{"copy_from": "<id>"}` an. Ohne `copy_from` bleibt alles wie bisher (auch beim Nachtrag). Mit `copy_from`, in einer Transaktion:
  - `copy_from` muss die **gültige Version** (höchste beschlossene) von `year − 1` sein, sonst `409 budget_changed`. Das gilt auch für eine fremde, unbekannte oder nicht beschlossene Version und für ein Vorjahr, das kein Geschäftsjahr ist. Eine Kennung, die keine UUID ist, ergibt `400 invalid`.
  - Das Planjahr darf **noch keine Version** haben, sonst `409 budget_exists` (neuer Fehler `store.ErrBudgetExists`). Die übrigen Fehler bleiben wie bei `CreateBudget`.
  - Neuer Entwurf Version 1 mit allen Positionen der Quelle, Beträge 1:1, auch Positionen mit inzwischen deaktivierter Kategorie (das Backend erlaubt das seit F5-i). Die Antwort ist `201` mit dem Entwurf.
  - Prüfprotokoll `BUDGET_CHANGED` mit dem neuen Detail `CREATED_FROM_PREVIOUS` (in `auditDetails`; die Spalte `detail` lässt das schon zu). Kein Betrag, keine Kennung der Quelle.
  - `CreateBudget` bekommt einen Parameter `from string` (leer = bisheriges Verhalten). Es gibt keine neue Route und kein neues Recht.
- **Oberfläche** `web/finanzen/src/pages/budget.tsx`: Im leeren Zustand lädt die Seite mit `may.close` zusätzlich `useBudgets(year − 1)`. Ein `404` oder Fehler dabei gilt als „kein Vorjahresplan“, ohne Fehlermeldung. Gibt es dort eine gültige Version, zeigt die Seite als ersten Knopf „Aus Haushaltsplan {{prev}} übernehmen“ mit der Zeile „Version {{v}}, beschlossen am {{date}}: {{n}} Positionen, Einnahmen {{in}}, Ausgaben {{out}}“. Darunter folgt „Leer aufstellen“ (das bisherige „Haushaltsplan aufstellen“, als Outline-Knopf). Ohne Vorjahresplan bleibt die Seite wie bisher.
  - Ein Klick sendet `copy_from` und zeigt den Entwurf mit der Meldung „Version 1 aus dem Plan {{prev}} übernommen – Beträge bitte prüfen“.
  - Auf `409` laden die Listen beider Jahre neu, mit eigenen Texten für `budget_exists` und `budget_changed`.
  - Positionen, deren Kategorie deaktiviert ist, tragen in jeder Version den Zusatz „deaktiviert“ (`categories.inactive` wiederverwenden), damit der Kassenwart sie nach der Übernahme findet.
- `api.createBudget(year, copyFrom?)`. i18n de + en (`budget.copy.*`, die zwei Fehlertexte).
- **Hilfe** `docs/hilfe/{de,en}/finanzen-haushalt.md`, Abschnitt `#aufstellen`: Übernahme aus dem Vorjahr, deaktivierte Kategorien. **Verfahrensdoku** `docs/finanzen-verfahren.md` Abschnitt 14: Satz „eine neue Version … beginnt leer“ ersetzen, `copy_from` und `budget_exists` in der Routentabelle, Zeile im Änderungsverzeichnis.
- **Tests:** Store/API tabellengetrieben in `budgets_test.go`, vitest in `budget.test.tsx`, E2E `web/e2e/flows/finanzen/haushalt.spec.ts` erweitern.
- **Version** `modules/finanzen/module.json` und README `2026.11.41`.

## Nicht im Umfang
Vorschlag aus dem Ist des Vorjahres. Übernahme in einen bestehenden Entwurf oder Nachtrag. Prozentuale Anpassung beim Übernehmen. Übernahme aus älteren Jahren oder aus einem Vorjahresentwurf. Plan für ein noch nicht eröffnetes Jahr. Stand-Schutz für `PUT …/lines`. Neue Migration.

## Akzeptanzkriterien
1. Store-Test: Vorjahr mit Versionen 1 und 2 (beide beschlossen), `copy_from` = Version 2 → neuer Entwurf Version 1 des Planjahrs mit genau deren Positionen. `lines_sha256` stimmt mit dem der Quelle überein. Die Quelle ist unverändert.
2. Tabellentest der Fehler: `copy_from` = Version 1 (nicht mehr gültig), = Entwurf des Vorjahres, = Version eines anderen Jahres, = unbekannte UUID, Vorjahr ist kein Geschäftsjahr → jeweils `409 budget_changed`. Keine UUID → `400 invalid`. Planjahr hat schon eine Version (Entwurf oder beschlossen) → `409 budget_exists`. In keinem Fall entsteht eine Zeile in `budgets`.
3. Eine Position mit inzwischen deaktivierter Kategorie wird übernommen, und der Entwurf lässt sich danach beschließen.
4. Prüfprotokoll: genau ein `BUDGET_CHANGED`/`CREATED_FROM_PREVIOUS` mit der neuen Kennung. `POST` mit `{}` schreibt weiter `CREATED` und verhält sich wie vorher (bestehende Tests bleiben grün). Rechte: ohne `finanzen.abschliessen` `403`, Teilkasse `403`, ohne Sitzung `401` (`TestBudgetRights` zählt keine neue Route).
5. vitest: leeres Jahr, Vorjahr mit gültiger Version → Knopf und Zusammenfassung (Version, Tag, Positionen, Summen) sichtbar. Der Klick sendet `{"copy_from": id}`, danach zeigt die Seite den Entwurf und die Meldung.
6. vitest: Vorjahr ohne Plan, nur mit Entwurf oder mit `404` → nur „Haushaltsplan aufstellen“ wie bisher, keine Fehleranzeige. Mit `finanzen.lesen` ohne `abschliessen` wird das Vorjahr nicht abgefragt und kein Knopf gezeigt.
7. vitest: Auf `409 budget_exists` und `409 budget_changed` erscheint je der eigene Text, und beide Listen werden neu geladen. Positionen mit deaktivierter Kategorie zeigen „deaktiviert“. `scripts/i18ncheck` ist grün.
8. E2E `haushalt.spec.ts` (360 px und Desktop): Plan 2025 beschließen, 2026 öffnen, „Aus Haushaltsplan 2025 übernehmen“, einen Betrag ändern, beschließen. Der Plan 2025 ist unverändert lesbar. `./scripts/browsercheck --module finanzen` ist grün (CSP, Konsole, axe, hell/dunkel).
9. Hilfe de + en und Verfahrensdoku wie im Umfang, `docs/hilfe`-Tests grün, Version `2026.11.41`, `./scripts/check` grün.

## Sicherheit & Datenschutz
- **Rechte:** dasselbe Recht wie `POST …/budgets` (`finanzen.abschliessen`), fail-closed auf dem Server. Die Teilkasse bleibt im Router abgewiesen und fragt kein Vorjahr ab. Lesen des Vorjahres nur mit `finanzen.lesen`, wie bisher.
- **Personenbezogene Daten:** keine neuen. Kopiert werden nur Kategorie, Bereich, Richtung und Betrag. Fundstelle, Gremium und Konten (`*_by_sub`) der Quelle werden nicht übernommen. `created_by_sub` ist das Konto, das übernimmt. Keine Beträge in Logs oder im Prüfprotokoll.
- **Aufbewahrung:** wie F5-i, die Frist richtet sich nach dem Planjahr, nicht nach der Quelle. Die Quelle bleibt unberührt, ihre Frist auch.
- **Modulgrenzen:** nur eigene Tabellen, keine Kern-Änderung. Prüfwerte (`facts_sha256`, Kettenkopf, Prüfvermerk) beider Jahre bleiben unverändert (bestehender Test um die Übernahme erweitern).

## Bedienung
Kein Assistent, sondern eine zusätzliche Wahl im leeren Zustand. „Später“/„Jetzt nicht“ entfallen, weil „Leer aufstellen“ und Nichtstun daneben stehen. Texte de + en über i18n, Material-3-Tokens, Knöpfe ≥ 48 px. Bei 360 px stehen die Knöpfe untereinander, die Zusammenfassung bricht um und scrollt nicht seitlich.

## Vorbild
OpenJVerein „Wirtschaftsplan“ kopieren (neuer Plan aus bestehendem). Wir übernehmen davon nur die Kopie als Startpunkt. Bearbeiten und Beschluss bleiben im eigenen Muster aus F5-ii.

## Entscheidungen für den Maintainer
1. **Wann angeboten?** Empfohlen A: nur, wenn das Planjahr noch keine Version hat. Ein Nachtrag kopiert schon die gültige Version des eigenen Jahres, eine zweite Quelle würde verwirren. B: auch bei einem leeren Entwurf (ersetzt dessen Positionen, braucht einen Stand-Schutz). C: immer, als „Positionen aus dem Vorjahr hinzufügen“ (Mischregeln nötig).
2. **Quelle, wenn das Vorjahr nur einen Entwurf hat.** Empfohlen A: kein Angebot. Ein unbeschlossener Plan ist keine verlässliche Grundlage, und der Text kann „gültige Version“ eindeutig nennen. B: auch den Entwurf anbieten, mit dem Hinweis „nicht beschlossen“. C: wie A, aber mit dem Hinweis „Der Plan {{prev}} ist noch nicht beschlossen“.
3. **Deaktivierte Kategorien.** Empfohlen A: mitkopieren und „deaktiviert“ anzeigen. Nichts geht still verloren, die Summen stimmen mit dem Vorjahr überein, und Entfernen ist ein Klick. B: weglassen und „{{n}} Positionen mit deaktivierter Kategorie nicht übernommen“ melden. C: Übernahme ablehnen, bis die Kategorien bereinigt sind.
4. **Beträge.** Empfohlen A: 1:1, mit der Meldung „Beträge bitte prüfen“. B: wahlweise Prozentaufschlag (eigener Job, Rundungsregel nötig). C: nur Positionen ohne Betrag (geht nicht, Beträge müssen ≥ 1 Cent sein).
5. **Wortlaut.** Empfohlen A: „Aus Haushaltsplan 2025 übernehmen“ und „Leer aufstellen“. B: „Vorjahresplan kopieren“ und „Haushaltsplan aufstellen“. C: ein Knopf „Haushaltsplan aufstellen“ mit einem Dialog „leer / aus 2025“ (ein Schritt mehr).

## Später
- [ ] Finanzen F5-v: Vorschlag aus dem Ist des Vorjahres (nur nach Entscheidung des Maintainers)
- [ ] Haushaltsplan für ein noch nicht eröffnetes Jahr (Beschluss im Herbst des Vorjahres)
