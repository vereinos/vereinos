# Imkerei: Bestandsbuch-Frist in der Zeitzone des Vereins

## Ziel
Die Frist des Bestandsbuchs (Art. 108 Abs. 4 VO (EU) 2019/6) rechnet heute Kalenderjahr und Fristende in UTC. Ein Eintrag in der Silvesternacht nach Ortszeit landet so im falschen Jahr, und das Fristende liegt nicht auf Mitternacht des Vereins. Nach der Entscheidung des Maintainers (2026-11-02) gelten beide in der Zeitzone des Vereins. Danach stimmen Frist, `/vos/records` und README mit dem Kalender der Imkerin überein.

## Umfang
- **Umgebung (`cmd/imkerei/main.go`):** neue Variable `VOS_TIMEZONE` (IANA-Name, z. B. `Europe/Berlin`), Standard `Europe/Berlin` wie `calendar.DefaultZone` im Kern. Annahme: `VOS_`-Präfix, weil die Zeitzone eine Einstellung des Vereins ist, die später der Kern bzw. Supervisor liefert (wie `VOS_MODULE_ID`). `IMKEREI_*` bleibt für Modul-Interna. `TZ` wird bewusst nicht verwendet, weil es `time.Local` und damit Logs verändert.
  - `configFromEnv` liest den Wert. `run` lädt ihn mit `time.LoadLocation`, **bevor** die Datenbank geöffnet wird. Ein ungültiger Name und `Local` brechen den Start mit Fehler ab (`imkerei: VOS_TIMEZONE "<wert>": …`, Exit-Code 1). Es gibt keinen stillen Rückfall auf UTC. `UTC` ist als Wert erlaubt.
  - Beim Start steht die Zone in der Log-Zeile „listening“ (`zone=Europe/Berlin`).
  - `import _ "time/tzdata"` in `cmd/imkerei`: Das Image ist `scratch` und hat keine Zeitzonendaten (Standardbibliothek, keine neue Abhängigkeit, `TestImports` bleibt grün, das Binary wird etwa 450 KB größer).
- **Store (`internal/store`):**
  - `Options` bekommt `Location *time.Location`. Bei `nil` gilt `DefaultZone = "Europe/Berlin"` (neue Konstante im Store, geladen in `Open`; ein Fehler dabei ist ein Fehler von `Open`). Gespeichert wird die Zone im `Store`.
  - `holdEnd` bekommt die Zone. Y = `latest.In(loc).Year()`, Ende = `time.Date(Y+HoldYears+1, 1, 1, 0, 0, 0, 0, loc)`.
  - Alle Aufrufer (`holdAdministrations`, `holdAcquisitions`, `PurgeHolds`) reichen `s.loc` durch.
  - Kommentare an `HoldYears` und `holdEnd` sagen „club time zone“ statt „UTC“.
- **Speicherung:** Zeitpunkte bleiben UTC (`FormatTime`). `held_until` ist ein Instant, z. B. `2031-12-31T23:00:00Z` für das Ende 1. Januar 2032 in Berlin. Es gibt **keine Migration**: Vorhandene `held_until`-Werte zieht `PurgeHolds` beim Start über `refreshHolds` auf den neuen Wert nach. `held_until` ist ohnehin nie das Löschkriterium.
- **`/vos/records` (`internal/api/vos.go`, ~Z. 746/747):** „(UTC)“ wird ersetzt durch „in der Zeitzone des Vereins (Standard Europe/Berlin, `VOS_TIMEZONE`)“, englisch entsprechend „in the club's time zone (default Europe/Berlin, `VOS_TIMEZONE`)“.
- **README `modules/imkerei/README.md`:**
  - Tabelle „Umgebung“ bekommt die Zeile `VOS_TIMEZONE`.
  - Absatz „Image“: Zeitzonendaten sind eingebettet.
  - Abschnitt „Sperre“: „1. Januar Y+6, 00:00 in der Zeitzone des Vereins“, Y ist das Kalenderjahr des jüngsten Eintrags in dieser Zone, gespeicherte Zeitpunkte bleiben UTC.
  - Abschnitt „Sperre“, nach „… gilt das als Korrektur … und sperrt nichts“: Ist der korrigierte Eintrag der jüngste, rückt das Fristende auf den verbleibenden jüngsten Eintrag zurück. Im Extremfall löscht der nächste stündliche Lauf gesperrte Einträge sofort (aus review-security-1 von imkerei-frist-04e9).
- **Tests:** `holds_test.go` (`TestHolds`, `TestHoldEnd` auf Berlin umstellen, neue Fälle siehe unten), `main_test.go` (`TestConfigFromEnv`, neuer Test für das Laden der Zone).

## Nicht im Umfang
- Vereins-Zeitzone im Kern, Weitergabe durch den Supervisor, Feld in `module.json`.
- Tagesgrenzen anderer Funktionen des Moduls (z. B. „überfällig/heute fällig“ bei Durchsichten, heute in UTC-Tagen).
- Änderung von `HoldYears`, des Sperr-Umfangs oder des Ablaufs von Sperren und Aufräumen.

## Akzeptanzkriterien
1. `TestHoldEnd` mit Zone `Europe/Berlin` (Erase 2026-10-27T09:00Z):
   - Behandlung `2026-03-01T10:00:00Z` ergibt `held_until` = `2031-12-31T23:00:00Z`.
   - Behandlung `2026-12-31T23:30:00Z` (Berlin: 1. Januar 2027) ergibt `2032-12-31T23:00:00Z`.
   - Einträge bis `2020-12-31T22:59:59Z` (Berlin: 23:59:59 am 31. Dezember 2020) ergeben „abgelaufen, nichts gesperrt“.
2. Derselbe Fall `2026-12-31T23:30:00Z` mit `Options{Location: time.UTC}` ergibt `2032-01-01T00:00:00Z`. Damit ist die Zone wirksam und änderbar.
3. `TestHolds`: `PurgeHolds` löscht bei Uhr `2031-12-31T22:59:59Z` nichts und bei `2031-12-31T23:00:00Z` alle gesperrten Einträge der Person (jüngster Eintrag 2026, Berlin).
4. Ein gesperrter Eintrag mit altem UTC-Ende (`2032-01-01T00:00:00Z`) hat nach `PurgeHolds` vor dem Fristende `held_until` = `2031-12-31T23:00:00Z`.
5. `TestConfigFromEnv`: ohne `VOS_TIMEZONE` gilt `Europe/Berlin`, mit `VOS_TIMEZONE=UTC` gilt `UTC`. Die Ladefunktion für die Zone liefert einen Fehler für `Mars/Olympus` und `Local`. Die Fehlermeldung nennt die Variable.
6. Manuell: `docker build -f modules/imkerei/Dockerfile .`, dann `docker run` ohne `VOS_TIMEZONE` startet, das Log zeigt `zone=Europe/Berlin`. Mit `VOS_TIMEZONE=America/New_York` startet das Image ebenfalls, die Zone wird also aus dem eingebetteten tzdata geladen. Mit `VOS_TIMEZONE=Mars/Olympus` endet es mit Exit-Code 1 und klarer Meldung.
7. `/vos/records` enthält bei der Frist in de/en kein „(UTC)“ mehr, dafür die Vereinszone und `VOS_TIMEZONE`. Ein bestehender Test der Records-Antwort wird angepasst, falls es ihn gibt.
8. README enthält `VOS_TIMEZONE`, die lokale Frist und den Satz zum Extremfall „Korrektur des jüngsten Eintrags verkürzt die Frist“.
9. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Es werden keine neuen personenbezogenen Daten gespeichert. Die Zone ist Konfiguration und darf ins Log, Daten der Personen nicht.
- Keine Löschung vor Ablauf: Gegenüber UTC endet die Frist in Berlin höchstens 1–2 Stunden früher (Mitternacht Ortszeit). Das sind immer noch volle fünf Jahre nach dem Ende des lokalen Kalenderjahres. Ein Eintrag in der Silvesternacht nach Ortszeit verlängert die Frist korrekt um ein Jahr.
- Der fehlerhafte Wert wird nicht still ersetzt: Eine falsche Zone würde die Löschfrist verschieben, deshalb bricht der Start ab (Stabilität vor Bequemlichkeit).
- Modulgrenzen bleiben: kein Kern-Paket, nur Standardbibliothek. Rechtsgrundlage und Löschpflicht bleiben unverändert (Art. 6 Abs. 1 lit. c, Art. 17 Abs. 3 lit. b, Art. 18 DSGVO).

## Vorbild
`core/internal/calendar` (`DefaultZone = "Europe/Berlin"`, `time.LoadLocation`): gleiche Standardzone, damit Kalender und Imkerei dieselbe Jahresgrenze haben. Home Assistant (`time_zone` in der Grundkonfiguration, an Add-ons als `TZ` weitergereicht): Wir übernehmen die eine Vereinszone als Plattform-Einstellung, nicht aber `TZ` als Name.

## Später
- Vereins-Zeitzone als Einstellung im Kern, vom Supervisor als `VOS_TIMEZONE` an alle Module gegeben.
- Tagesgrenzen der Durchsichten („heute fällig“) in derselben Zone.
