# Finanzen F10-ii: Browserprüfung Kassenprüfung im Durchgang „Vorjahr“

## Ziel
Die Prüfseite `/audit` (F4c-ii) wurde im Browser bisher nur im Zustand „offenes Jahr, befangen“ geprüft. Entwurf, Stichprobe, Unterschreiben, Verwerfen, Vermerk und die beiden Ausdrucke sind nur in vitest gegen eine nachgestellte API belegt. Danach laufen sie über die echten Server-Wege, bei 360 px und am Desktop, hell und dunkel, mit zwei unbefangenen Prüfern und der befangenen Anna. Ein Vermerk sperrt das Wiederöffnen, die Wiederöffnen-Abläufe aus F10-i bleiben trotzdem gültig.

## Umfang
- **Testkern** (`core/cmd/vos-testcore`): zwei erfundene Personen nach dem Muster von Lea. Beide sind keine Mitglieder, haben keine Rolle und nur die Rechte ihres Flags:
  - **Ina Innig** (`sub-ina-…`, Cookie `ina`, Flag `-auditor-rights`)
  - **Ole Ortmann** (`sub-ole-…`, Cookie `ole`, Flag `-co-auditor-rights`)
  
  Ein leeres Flag heißt: keine Rechte. Ein Recht außerhalb von `provides.rights` wird abgelehnt. Die Personen kommen in `Account`, `cookiePerson` und `HasRight`, dazu Tests wie bei Lea.
- **`scripts/browsercheck`**: Nur für `finanzen` werden die Flags gesetzt:
  - Ina: `finanzen.lesen,finanzen.pruefen`
  - Ole: `finanzen.lesen,finanzen.pruefen,finanzen.bestaetigen`, damit der Hinweis auf `held_rights` im Unterschreiben-Dialog und im Bericht sichtbar wird. `bestaetigen` löst nach R13-c keine Befangenheit aus.
  
  Bei anderen Modulen bleiben beide Flags leer. In `browsercheck_test.go` werden die erwarteten Kommandozeilen angepasst.
- **Zwei Prüfer statt Einstellung 1.** „Zahl der Prüfer“ ist ein Feld beim Anlegen (1–3, vorbelegt 2) und keine Einstellung. Mit 2 sieht man mehr vom Produkt: „1 von 2 unterschrieben“, beide Varianten des Unterschreiben-Dialogs (noch eine fehlt / letzte Unterschrift), „Du hast unterschrieben“ und einen Vermerk mit zwei Namen und genannten Rechten. Dafür kommt nur eine Person mehr dazu, und der Code bleibt gleich groß.
- **Aufbau der Jahre** (`flows/finanzen-vorjahr/setup.ts`), gewählte Variante „drittes Vorjahr“:
  - Das erste Jahr ist **Y-3**. K1 bekommt den Anfangsbestand Y-3 = 990,00 € und eine Spende 10,00 € in Y-3. Y-3 schließt mit 1000,00 €, deshalb wird Y-2 mit 1000,00 € übernommen, und alle Beträge und Konstanten aus F10-i bleiben gleich.
  - Danach schließt Anna Y-3 ab, und wie bisher Y-2. Y-1 bleibt offen und bereit, Y bleibt offen.
  - Danach im Setup (Desktop hell): Ina legt für Y-3 einen Entwurf an (CLEAN, Entlastung YES, 2 Prüfer) und unterschreibt. Ole unterschreibt als Letzter, der **Vermerk Y-3** entsteht. Die Dialoge prüft das Setup mit `vos.check`.
  - Gewählt, weil `pastYears()` das **jüngste** abgeschlossene Jahr nimmt (Y-2). Dadurch bleiben „Abschluss bereit“ (Y-1), „Nachweis und Wiederöffnen“ (Y-2) und die Fokus- und Drucktests unverändert. Die Sperre zeigt bei Y-3 `audited`, das geht vor `next_year_closed` (`reopenBlock`). F10-iii kann denselben Aufbau weiterverwenden.
- **Neuer Ablauf `flows/finanzen-vorjahr/pruefung.spec.ts`** in allen vier Projekten. Die Person wechselt wie in `teilkasse-lesen.spec.ts`: Cookies leeren, Personen-Cookie setzen, neu anmelden.
  - Test „Prüfentwurf Y-2“ ganz unter der vorhandenen Sperre `finanzen-vorjahr-y2`, damit er nie neben einem Wiederöffnen-Antrag läuft:
    1. Anna öffnet `/audit?year=Y-2`. Sie sieht den Befangenheitstext und kein Formular.
    2. Ina geht über `/closing?year=Y-2` und „Zur Kassenprüfung“ auf die Seite. Sie sieht 9 Abschnitte, darunter „Übertragskorrekturen“ (seit F4a-iii) mit „Keine“ und „Nachbuchungen“ ≥ 1, und klappt einen auf und wieder zu.
    3. Im Formular prüft sie die Feldfehler: FINDINGS ohne Text und einen Prüfungstag in der Zukunft.
    4. Sie legt mit FINDINGS „Beleg fehlt, Probe {slot}“ (ohne Namen) und 2 Prüfern an. Der Dialog „anlegen“ hat `hold`.
    5. Die Entwurfskarte zeigt die Stichprobe mit einem Link ins Kassenbuch (Ziel `/?year=Y-2&account=…`).
    6. Ina druckt den Entwurf.
    7. Unterschreiben-Dialog: Das Namensfeld ist leer und gibt beim Absenden einen Feldfehler mit Fokus. Ina sieht keinen held_rights-Hinweis. Sie unterschreibt, danach steht „1 von 2“ und „Du hast unterschrieben“.
    8. Anna sieht den Entwurf ohne Unterschreiben und Verwerfen, aber mit „Entwurf drucken“.
    9. Ole öffnet den Dialog in der Variante „letzte Unterschrift“ mit dem Hinweis „Bestätigen“ und bricht ab.
    10. Ole verwirft über den Verwerfen-Dialog. Danach sind Formular und Meldung wieder da.
    
    Am Ende ist kein Entwurf mehr offen und Y-2 ist ungeprüft. Der Test lässt sich also wiederholen, und die Wiederöffnen-Tests sehen den Zustand von vorher. Die Zahlen in „Wiederabschlüsse“ wachsen mit den Anträgen der anderen Projekte, deshalb prüft der Test sie nicht genau.
  - Test „Prüfvermerk Y-3“, nur lesend und ohne Sperre, als Anna:
    1. Vermerkkarte (Prüfer Ina und Ole mit Zeitpunkt, bei Ole „Bestätigen“, Ergebnis, Entlastung, Kettenkopf), ohne Aktionsknopf.
    2. Befangenheit von Anna.
    3. Prüfbericht drucken.
    4. `/closing?year=Y-3` zeigt im Text, dass Wiederöffnen gesperrt ist, weil ein Vermerk vorliegt. Es gibt keinen Knopf „Antrag stellen“.
- **Druckfenster** (`openPrintout`, Blob im neuen Fenster): `window.opener === null`. Der Inhalt enthält „Entwurf“ bzw. die Sätze aus R13-g und die Namen, aber kein `sub-`. Das Fenster hat keine Konsolen- oder CSP-Meldungen und bekommt einen Screenshot unter den Abläufen. Geht `vos.check` nicht für ein zweites Fenster, kommt eine kleine Hilfe nach `web/e2e/src`.
- **Bei 360 px** wird jeder geprüfte Teil vor `vos.check` mit `show()` ins Bild gescrollt.
- **Fehler im Produkt** werden nicht behoben. Sie werden je als kleiner Test mit hartem `expect` und `test.fail('bekannter Fehler, <Ticket>: …')` eingetragen. Der Builder schlägt eine Backlog-Zeile vor (z. B. „Finanzen F4c-iv“), der Orchestrator legt sie an. In `build.md` stehen sie unter „Im Produkt gefunden“.
- **`docs/browserpruefung.md`**: Jahre Y-3…Y, Personen Ina und Ole, beide Tests in der Ablauf-Tabelle, gemessene Laufzeit.
- **Laufzeit-Schätzung**: Das Setup braucht +10–15 s. Der gesperrte Prüftest braucht ca. 15 s je Projekt, nacheinander also +60 s. Der Vermerk-Test läuft parallel. Der Durchgang „Vorjahr“ wächst damit von ~25–50 s auf ~90–130 s.

## Nicht im Umfang
- Jede Änderung an `modules/`, `web/finanzen/src`, `web/ui`, `core/internal`, `sdk/`, `packaging/`.
- Andere Module und `--core` (außer den leeren Flags in der Kommandozeile).
- Warnzustand „Achtung“ (Kettenbruch, `head_matches = false`): Er lässt sich über normale Wege nicht erzeugen, siehe „Später“.
- Übertragskorrekturen mit Inhalt (F10-iii), Zeuge einer Zählung, `facts_changed`.

## Akzeptanzkriterien
1. `vos-testcore` meldet mit Cookie `ina` bzw. `ole` genau die Rechte von `-auditor-rights` bzw. `-co-auditor-rights` an. Ohne Flag haben sie keine Rechte, und ein fremdes Recht wird abgelehnt (Go-Tests). `browsercheck_test.go` zeigt die Flags für `finanzen` und leere Flags für ein anderes Modul.
2. Das Setup baut die Jahre nur über Klicks auf: Y-3 und Y-2 abgeschlossen, Y-1 und Y offen, Vermerk Y-3 mit 2 Unterschriften. Der Unterschreiben-Dialog „letzte Unterschrift“ wird dabei mit `vos.check` geprüft.
3. Alle bisherigen Tests in `finanzen-vorjahr/abschluss.spec.ts` bleiben ohne inhaltliche Änderung grün, und Y-2 wird weiter mit 1000,00 € übernommen.
4. „Prüfentwurf Y-2“ zeigt in allen vier Projekten mit `vos.check`:
   - die 9 Abschnitte mit Zahl, davon einer aufgeklappt
   - die Befangenheit Annas ohne Formular
   - die Feldfehler im Formular, mit Fokus am ersten fehlerhaften Feld
   - den Dialog „anlegen“
5. Die Entwurfskarte zeigt die Stichprobe mit gültigem Link ins Kassenbuch (`/?year=Y-2&account=`) und Ergebnis, Feststellungen und Entlastung. Nach Inas Unterschrift steht „1 von 2 unterschrieben“ mit Name und Zeit, und ihr Knopf „Unterschreiben“ fehlt.
6. Der Unterschreiben-Dialog:
   - lehnt einen leeren Namen mit Feldfehler und Fokus ab
   - zeigt bei Ina „noch 1 Unterschrift“ ohne held_rights
   - zeigt bei Ole die Variante „letzte Unterschrift“ mit „Bestätigen“
   
   Jeder Zustand wird mit `vos.check` geprüft. Nach „Abbrechen“ ist kein Vermerk entstanden (`GET …/audit`).
7. Als Anna sind bei offenem Entwurf weder Unterschreiben noch Verwerfen zu sehen, „Entwurf drucken“ ist da. Oles Verwerfen-Dialog führt zurück zum Formular mit Meldung. Am Ende des Tests ist kein Entwurf mehr offen und Y-2 ist ohne Vermerk.
8. „Prüfvermerk Y-3“ zeigt die Vermerkkarte mit beiden Prüfern, bei Ole „Bestätigen“, und ohne Aktionsknopf. `/closing?year=Y-3` zeigt den Sperrtext für `audited`, ohne „Antrag stellen“. Beides wird mit `vos.check` geprüft.
9. Entwurfsdruck und Prüfbericht öffnen je ein Fenster mit `opener = null`. Das Fenster hat den erwarteten Inhalt („Entwurf“ bzw. die Sätze aus R13-g und die Namen), kein `sub-`, keine Konsolen- oder CSP-Meldung und einen Screenshot.
10. `./scripts/browsercheck --module finanzen` ist zweimal hintereinander grün, ohne Wiederholungen. Bekannte Fehler stehen nur als `test.fail` mit Ticket da. Der Durchgang „Vorjahr“ braucht warm ≤ 3 min, die Zeit steht in `docs/browserpruefung.md`. `git diff main -- modules/ web/finanzen/src web/ui core/internal sdk/ packaging/` ist leer, `./scripts/check` ist grün (auch der Packaging-Test ohne `vos-testcore`), und `--module spenden` ist unverändert grün.

## Sicherheit & Datenschutz
- Ina und Ole sind erfunden und existieren nur im Testkern, der nie ins Paket kommt (AK 10). Sie haben keine Rolle, kein Mitglied und nur die Rechte ihres Flags.
- Namen in Unterschriften und Feststellungen sind erfunden und ohne echte Personen („Beleg fehlt, Probe {slot}“). Die Datenbank liegt im tmpfs des zweiten Durchgangs.
- Keine Änderung an Rechten oder Routen des Moduls. Geprüft wird, dass der Server Befangenheit (Anna) und Rechte (Ina ohne held_rights) so meldet, wie die Oberfläche sie zeigt.

## Vorbild
Lea aus F3c-iii (Person mit eigenem Flag, Cookie-Wechsel in `teilkasse-lesen.spec.ts`), F10-i (Sperre `finanzen-vorjahr-y2`, `test.fail` mit Ticket) und die Druckfenster in `spenden/sachspende.spec.ts`.

## Später
- Warnzustand „Achtung“ (Kettenbruch, geänderte Zählung, `head_matches = false`): Er braucht einen beschädigten Speicher und geht nur mit einem Test-Weg im Modul. Ohne den kein Browser-Test.
- `facts_changed` im Browser (Entwurf, dann eine Nachbuchung in Y-2): Das stört F10-i und braucht ein eigenes Jahr.
- Übertragskorrekturen mit Inhalt auf der Prüfseite: kommt mit F10-iii.
- Der Prüfhinweis im Kassenbericht Y-3 (R13-h) im Browser.
