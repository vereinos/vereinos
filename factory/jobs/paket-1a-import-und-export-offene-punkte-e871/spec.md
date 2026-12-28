# Paket 1a: Import und Export, offene Punkte
## Ziel
Wer eine Mitgliederliste einliest, soll jeden Fall im Assistenten lösen können, auch zwei Personen mit gleichem Namen und gleichem Eintritt, und nicht aus Versehen viele Mitglieder doppelt anlegen. Lange Listen verdecken keine Knöpfe mehr, der Export für das erneute Einlesen ist eine klare Auswahl, und seine Spalten heißen in der deutschen Oberfläche deutsch.

## Umfang
Kern: `core/internal/clubimport`, `core/internal/members/import.go`, `core/internal/clubexport`, `core/cmd/vos`. Oberfläche: `web/app/src/pages/admin-import.tsx`, `admin-export.tsx`, `components/club-import/`, `lib/club-import.ts`, `lib/club-export.ts`, Texte de + en.

**A. Verschiedene Personen, gleicher Name und Eintritt**
- `options.rows["<Zeile>"]` kennt zusätzlich `"distinct": true`, allein oder mit `joined_on`, nie mit `omit`. Zulässig nur bei Zeilen, die als doppelt gelten (sonst wie bisher `400 invalid`, `options`).
- Doppelte sind gelöst, wenn **jede** bleibende Zeile mit diesem Namen und Datum `distinct` trägt. Fehlt es bei einer, auch bei einer nicht gezeigten, bleiben alle offen und es bleibt `duplicate_in_file`. Dieselbe Kennung zweimal bleibt immer ein Fehler.
- `members.ImportMember` bekommt das flüchtige Feld `Distinct`; `ImportWith` prüft in der Transaktion dieselbe Regel und legt beide mit ihrem Datum aus der Datei bzw. dem gemeinsamen Datum an. Nichts davon wird gespeichert. Digest-Version auf 8.
- **Schon im Register** (n Mitglieder mit diesem Namen und Datum, m bleibende `distinct`-Zeilen ohne bekannte Kennung): n = 0 → alle anlegen; n ≥ m → alle „bereits vorhanden“, nichts ändert sich; 0 < n < m → neuer Zeilenfehler `namesake_in_register`, denn der Import rät nicht, wer schon da ist. Text: eine der Zeilen weglassen und die fehlende Person in der Mitgliederliste anlegen. `ImportWith` prüft das ebenso.
- **Erneuter Import ohne Kennung** (gleiche Datei, beide im Register): Die Frage kommt wieder, ohne Antwort Fehler, mit „verschiedene Personen“ werden beide übersprungen. Heute gäbe eine Abteilungsspalte dann immer `ambiguous_member`; neu entfällt dieser Fehler, wenn alle Namensgleichen schon einmal in der Abteilung waren. Sonst bleibt er.
- **Erneuter Import mit Kennung:** beide „unverändert“; eine Änderung etwa der E-Mail trifft nur die eine Person.
- Oberfläche: je Satz gleicher Zeilen (Name und Datum) die Wahl „Sind verschiedene Personen, beide übernehmen“ (ab drei: „alle übernehmen“), dazu „Auswahl aufheben“. Sie setzt `distinct` nur für die gezeigten, nicht weggelassenen Zeilen. Ändert man danach eine Zeile des Satzes, fällt `distinct` für den Satz weg. „Eigenes Eintrittsdatum“ und „Zeile weglassen“ bleiben; der Text `fixedDate` („ändere eines der Daten dort“) entfällt.
- `vos import members --distinct ZEILE` (wiederholbar, mit `--row-date` kombinierbar).

**B. Bestätigung bei vielen bekannten Namen**
- Treffer = neue Zeilen, deren Name mit anderem Eintritt im Register steht (heutige `name_warnings`, gezählt auch über 100 hinaus). Übersprungene Zeilen zählen nicht, sie legen nichts an.
- **Schwelle:** Treffer ≥ 5, oder Treffer ≥ 2 und mindestens die Hälfte der neuen Zeilen. Berechnet nur im Kern; die Vorschau liefert `name_matches` und `confirm_names` (Zahl, 0 = nicht nötig).
- `POST /members` verlangt dann das Formularfeld `confirm_names` mit genau dieser Zahl, sonst `422 names_unconfirmed`, nichts geändert. Geprüft nach dem Digest. Das Feld gehört nicht zu `options`, damit das Bestätigen keine neue Vorschau braucht.
- Oberfläche: Kästchen direkt über „Importieren“: „Ja, {{count}} Personen als neue Mitglieder anlegen, obwohl ihre Namen schon in der Mitgliederliste stehen.“ Daneben der Hinweis auf die Export-Auswahl aus C. Ohne Haken importiert der Knopf nicht, sondern zeigt einen Fehler und setzt den Fokus auf das Kästchen. Jede neue Vorschau nimmt den Haken zurück; „Später“ speichert ihn nicht.
- `vos import members --confirm-names N`; ohne sie Exit-Code 1 mit der Zahl.

**C. Export zum erneuten Einlesen**
- Mitgliederliste, Schritt „Spalten“, oben die Auswahl „Wofür brauchst du die Datei?“: „Liste zum Ansehen“ (bisherige Vorauswahl), „Zum Bearbeiten und erneuten Einlesen“ (Spalten aus `contactsChoice`), „Eigene Auswahl“. Der Wert ergibt sich aus den angehakten Spalten und wird nicht gespeichert. `?auswahl=kontaktdaten` öffnet die zweite.
- Ist sie gewählt und das Format JSON oder vCard, steht dort, dass sich nur XLSX und CSV wieder einlesen lassen.
- **Deutsche Überschriften** in CSV und XLSX der Mitgliederliste: `lang` gilt nun auch für `/members`. `de` → Vorname, Nachname, Eintritt, Austritt, Status, Mitgliedsnummer, E-Mail, Telefon, Straße, Postleitzahl, Ort, Land, Abteilungen, Gruppen, **VereinOS-Kennung**. `en` oder ohne `lang` → die bisherigen Schlüssel, damit Skripte weiterlaufen. JSON, vCard, Zellwerte und Prüfprotokoll bleiben.
- Die Überschriften stehen als feste Tabelle in `clubexport`: Sie sind Dateiformat, eine Übersetzung darf den erneuten Import nicht brechen. Der Import kennt neu das Synonym `vereinoskennung`; „Kennung“ allein nicht, weil fremde Programme darunter anderes führen.

**D. Lange Listen und Texte**
- Die Namensliste „Kontaktdaten bleiben draußen“ steht in Vorschau und Ergebnis ganz am Seitenende, hinter allen Knöpfen, mit eigener Überschrift; der Hinweis oben behält Zahl und Schritte und verlinkt dorthin.
- „Vielleicht schon im Verein“ und „Nummern mit 49“ zeigen 5 Einträge, den Rest über „Alle {{count}} anzeigen“ (`<details>`).
- `errorsIntro`: „… und wähle die Datei danach noch einmal; …“, englisch „… and then choose the file once more; …“.
- `questions.more`: „Danke! Eine Frage ist noch offen.“ / „Danke! {{count}} Fragen sind noch offen.“, englisch sinngleich.
- Die Liste der Doppelten bleibt beim Ändern des gemeinsamen Datums stehen und zeigt bei Zeilen ohne eigenes Datum das neue. Antworten bleiben, wenn alle Zeilen des Namens das gemeinsame Datum oder alle ein festes haben; bei gemischten Namen fallen sie weg, mit Hinweis. „Weiter“ prüft neu.

**E. Doku:** `docs/import.md`, `docs/export.md`, `docs/cli.md`, Hilfe `docs/hilfe/{de,en}/import.md`. Überall, wo Texte die Spalte „id“ nennen: „VereinOS-Kennung“ (in älteren Dateien „id“).

## Nicht im Umfang
- Keine neuen Rechte, gespeicherten Daten, Migration oder Abhängigkeit; nichts unter `.claude/`.
- Kein Zusammenführen von Zeilen, kein Ändern über Name und Eintritt. Eine einzelne Zeile, die Name und Eintritt eines Mitglieds hat, wird weiter übersprungen.
- Deutsche Überschriften anderer Datenarten.

## Akzeptanzkriterien
1. Go: Zwei gleiche Zeilen, je einmal mit Datum in der Datei und mit gemeinsamem Datum: ohne Antwort `duplicate_in_file`; mit `distinct` bei beiden zwei Mitglieder mit unverändertem Eintritt; mit `distinct` bei nur einer Fehler. Drei Zeilen, eine weggelassen, zwei `distinct`: zwei Mitglieder.
2. Go: `distinct` mit `omit`, bei einer nicht doppelten Zeile oder bei einer Zeile mit bekannter Kennung: `400`.
3. Go, Rundreise: Nach 1 Export mit Kennung (CSV und XLSX, `lang=de` und ohne `lang`), erneuter Import: 0 neu, 0 geändert, 2 unverändert, `updated_at` gleich, keine Rückfrage. Neue E-Mail bei einer Person ändert nur sie.
4. Go: Dieselbe Datei erneut ohne Kennung: ohne Antwort Fehler, mit `distinct` 0 neu und 2 übersprungen, auch mit Abteilungsspalte, wenn beide schon in dieser Abteilung waren. Eine im Register, zwei Zeilen: `namesake_in_register`. `ImportWith` direkt aufgerufen verhält sich in allen Fällen gleich.
5. Go, Tabelle der Schwelle (Treffer/neu → nötig): 1/1 nein, 2/4 ja, 2/5 nein, 4/9 nein, 5/1000 ja, 150/150 ja mit Zahl 150. Import ohne oder mit falscher Zahl: `422 names_unconfirmed`, Register und Prüfprotokoll unverändert.
6. Go: Jede Überschrift aus C (außer Abteilungen, Gruppen) ordnet `Suggest` dem richtigen Feld zu, ebenso jeder bisherige Schlüssel. `/members` ohne `lang` liefert die bisherige Kopfzeile.
7. Vitest: Wahl je Satz setzt nur gezeigte Zeilen und lässt sich aufheben; Liste bleibt beim Tippen des Datums stehen, der Fokus im Feld; ohne Haken kein Import; neue Vorschau löscht den Haken; Export-Auswahl hakt die richtigen Spalten an und springt bei Handänderung auf „Eigene Auswahl“.
8. Browserablauf (`web/e2e/flows/core/import.spec.ts`, `export.spec.ts`), 360 px und Desktop, hell und dunkel, axe ohne Fund: Export über das Menü, erneuter Import, zwei gleichnamige Personen, Bestätigung.
9. Browser, 100 Namen bei 360 px: Bild von Vorschau und Ergebnis. Die Namensliste beginnt unter dem letzten Knopf; kein Teil davor enthält eine offene Liste mit mehr als 5 Namen.
10. CLI-Tests für `--distinct`, `--confirm-names` und `vos export members --lang de`. `./scripts/check` und `./scripts/browsercheck --core` grün.

## Sicherheit & Datenschutz
- Rechte wie bisher (`core.members.write`, `core.members.read`, frische Bestätigung). Die Schwelle setzt der Kern durch, die Oberfläche zeigt sie nur.
- Export: gleiche Daten, nur andere Kopfzeile. Kontaktdaten bleiben ohne ausdrückliche Wahl abgewählt; der Hinweis zur sicheren Aufbewahrung bleibt.
- Antworten und Bestätigung leben nur in der Anfrage. Logs, Fehler und CLI nennen Zahlen, Zeilen und Codes, nie Namen. Löschfristen unverändert.

## Bedienung
Der Assistent behält „Zurück“, „Später“ und „Jetzt nicht“. Nichts ist vorausgewählt. Alle Texte über i18n (de + en), Du-Form, ohne Fachwörter. Neue Auswahlfelder mit Tastatur und Screenreader bedienbar, Fehler am Feld verknüpft.

## Horst-Probe
Horst (Lehrer, ehrenamtlich Vorsitzender, keine IT-Kenntnisse) liest die Vereinsliste ein. Zwei „Peter Müller“ sind am selben Tag eingetreten: Er sieht die verschiedenen Adressen, wählt „Sind verschiedene Personen, beide übernehmen“ und ist fertig, ohne die Datei anzufassen. Später holt er über „Zum Bearbeiten und erneuten Einlesen“ eine Datei mit deutschen Überschriften, ergänzt E-Mails und liest sie ein. Nimmt er versehentlich die alte Liste mit anderen Daten, hält ihn die Bestätigung mit der Zahl auf und nennt den richtigen Weg. Schafft er allein: ja. Schwächste Stelle ist `namesake_in_register`; der Text muss beide Schritte nennen.

## Später
- Bei `namesake_in_register` im Assistenten wählen, welche Person schon im Register steht.
- Deutsche Überschriften für die übrigen Datenarten des Exports.
