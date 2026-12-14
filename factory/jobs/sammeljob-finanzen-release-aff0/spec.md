# Finanzen Sammeljob vor dem Release

## Ziel
Vor dem Release wurden alle Finanzen-Punkte in `factory/ideen.md` gegen den Code auf `main` (2026.11.77) geprüft. Nach dem strengen Maßstab (falsche Zahlen oder Aussagen, Sicherheit/Datenschutz, echte Bedienblockaden) bleiben nur zwei kleine Fehler übrig: ein falscher Prozentwert in der Ampel und ein veralteter Satz in der Verfahrensdokumentation. Danach zeigen Übersicht, Druck und Verfahrensdoku in diesen Fällen nichts Falsches mehr.

## Umfang
**Aufgenommen**
1. (a) Anteil an der Grenze bei negativer Grundlage (aus F1d-ii): `sharePercent` rundet ab und zeigt z. B. bei −0,30 € Grundlage „−1 %“. Künftig gilt: Ist die Grundlage negativ, gibt es keinen Anteil. Die Zeile „Anteil“ fehlt in der Übersicht (`web/finanzen/src/lib/share.ts` gibt `null` zurück), die Zelle im Druck bleibt leer (`modules/finanzen/internal/printout/overview.go`, `sharePercent` gibt `ok=false` zurück). Ampelzustand, Grundlage und Grenze bleiben unverändert.
2. (a) Verfahrensdoku `docs/finanzen-verfahren.md`, Abschnitt 16, Absatz „Oberfläche (F4d-ii)“: Der Satz „Jeder Antrag sagt: ‚Sag ihr Bescheid – sie bekommt noch keine Nachricht.‘“ gilt seit F4d-v nicht mehr. Er wird als überholt gekennzeichnet, mit Verweis auf den Absatz „Benachrichtigung (F4d-v)“ (aus F4d-v). Im Änderungsverzeichnis kommt ein Vermerk dazu, dass die Versionsnummer 2026.11.43 übersprungen wurde (aus F4d-i). Bestehende Zeilen bleiben unverändert.

**Annahmen:** Modulversion 2026.11.78 (`module.json`, Stand-Zeile im README, eine neue Zeile im Änderungsverzeichnis). **Keine Migration**: Nummer 0032 bleibt ungenutzt. Keine neue Route, kein neues Recht, keine Änderung an `sdk/`, keine Hilfe-Seite.

**Bewusst nicht aufgenommen** (bleibt in `ideen.md`)
- Übertragskorrektur, Barkassen-Text bei einem Girokonto (F4a-iii): Das tritt erst bei Beständen über 1 Mrd. € auf, ist also praktisch nicht erreichbar.
- Kassenbericht Tag, Storno der Losung (F3a): Der Bericht gibt die Zählung zu ihrem Zeitpunkt wieder und rechnet Stornos bis dahin richtig. Ein späteres Storno steht im Kassenbuch.
- Anfangsbestand nach der ersten Zählung (F3a): Eine Zählung ohne Differenz bestätigt den Anfangsbestand. Eine Differenz wird gebucht. Der Text „schon gebucht … Korrekturbuchung“ stimmt also.
- Entwurf auf einem deaktivierten Konto blockiert den Abschluss (F4c-i): Der Link führt aufs falsche Konto, aber der Entwurf läuft nach höchstens 10 Tagen von selbst ab.
- `target_counted` bei Bestand 0 und `count_new_year` erst nach dem Absenden (F3a-ii): Die Meldung nennt den Ausweg.
- Kennzeichen für wartende Zählung, Kontoänderung oder Schließung (F4d-vi/vii/viii): Die 409-Meldung führt zu „Freigaben“. Das ist Komfort.
- Dritte abweichende Fassung derselben Revision im Eingangskorb (F8-ii): Das ist ein Vertragsbruch der Quelle, der schon als Konflikt gemeldet wurde.
- Import, niedrige Befunde (F2b-ii): Kopfzeile nach Neuladen, gemerkter Schritt, 429 beim Entprellen und unvollständige Endbestand-Regel. Laut Review lässt sich alles von Hand beheben, falsch gebucht wird nichts.
- Rollenverzeichnis ohne kurzes Zeitlimit, VerifyChain in der Schreibtransaktion, Abläufe beim Bestätigen (K-S2, F1b-i, F4d-i): Das betrifft Stabilität bzw. Leistung und heilt sich selbst.
- Alles Übrige: Wortlaut, Fokus/a11y, Fotos, Tests, Kommentare und Komfort.

**Bereits erledigt:** Hash der Zählungen bei der Kettenprüfung (F3a, `store/chain.go`); Abschnitt „Importe“ der Prüfseite (F4b, seit F1c gefüllt); `approval_id` nur mit Freigabe-Recht (F8-ii); Hilfe en Abstimmung „Below the result stand …“ (F8-iv); roter „Schließen“-Knopf und Test Rückbuchung/Jahresabschluss (F3a-ii, mit E4 bzw. F3a-v); Dialog Anfangsbestand kennt `opening_carried` (F3c-i). Die „Datenkorrektur setzt retain_until mit“ (F8-ii, Migration 0020) braucht nichts: NEW- und SUPERSEDED-Zeilen haben dieselbe Frist.

## Nicht im Umfang
Neue Kennzeichen, Wortlaut-Glättungen, Tests ohne Fehlerbezug, Browsercheck-Fixtures und alle Punkte unter „Bewusst nicht aufgenommen“.

## Akzeptanzkriterien
1. vitest für `sharePercent`: Grundlage −1, −30 und −1 000 000 ct ergibt `null`. 0 ergibt `0n`, positive Werte bleiben wie bisher (z. B. 4 999 999 von 5 000 000 ct ergibt `99n`).
2. vitest für die Übersicht: Eine Ampel mit Grenze und negativer Grundlage zeigt keine Zeile „Anteil“, Zustand und Grundlage erscheinen weiter.
3. Go-Test (tabellengetrieben) für `printout.sharePercent` mit denselben Fällen wie AK 1. Der gedruckte Übersichtsbericht mit negativer Grundlage enthält kein „-1 %“, die Zelle „Anteil“ ist leer.
4. Verfahrensdoku: Der Satz aus Umfang 2 ist als überholt gekennzeichnet und verweist auf „Benachrichtigung (F4d-v)“. Im Änderungsverzeichnis steht ein Vermerk zu 2026.11.43 und eine Zeile 2026.11.78 mit „keine Migration, keine Änderung an Daten, Rechten oder Schnittstelle“.
5. `module.json` und die README-Stand-Zeile nennen 2026.11.78. Es gibt keine Datei `0032_*.sql`. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
Keine neuen Daten, Rechte oder Routen. Die Ampel zeigt nur Vereinssummen, keine personenbezogenen Daten.

## Entscheidungen für den Maintainer
Keine davon blockiert diesen Job, alle bleiben in `ideen.md`:
- **Erinnerung bei Barkasse mit Bestand 0:** Eine aktive Barkasse mit Bestand 0 erinnert alle 31 Tage ans Zählen (R3-h, F3a-ii). Soll sie das weiter tun?
- **Geprüft-Stand ohne Prüfrecht:** Soll `/closing` den Geprüft-Stand auch ohne Prüfrecht zeigen (F4c-iv)? Das wäre neue Sichtbarkeit.
- **Abgabe von Teilkasse an Hauptkasse:** Soll eine Abgabe als Umbuchung über die Bereichsgrenze möglich werden (F3b)? Das ist eine Buchungsregel.
- **Grenzwerte 2028:** Werden nachgetragen, sobald sie beschlossen sind (F1d). Bis dahin zeigt die Ampel „keine Grenzwerte hinterlegt“, und das stimmt.
