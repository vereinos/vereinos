# Chat: Anwesenheit nach Lebenszeichen, Leitung übergeben, kleine Korrekturen
## Ziel
Ein Handy, das im offenen Chat ins Funkloch fällt, gilt heute bis zu ~20 Minuten als anwesend und bekommt in dieser Zeit keine Benachrichtigung. Danach zählt nur noch ein frisches Lebenszeichen des Geräts (höchstens 60 s alt), nicht mehr der offene Stream. Dazu kommen kleine Korrekturen aus zwei Reviews. Die Leitung einer Gruppe lässt sich jetzt gezielt übergeben, und die Leitung einer Rollengruppe kann Name und Beschreibung in der Oberfläche ändern.

## Umfang
**Anwesenheit (modules/chat/internal/events, api, vos):**
- Der Hub merkt sich je Kennung nur den Zeitpunkt des letzten Lebenszeichens (`seen map[string]time.Time`, ersetzt `left`). `Hub.Seen(subject)` setzt ihn. `Present(subject)` ist genau dann wahr, wenn das letzte Lebenszeichen höchstens `Options.Presence` alt ist (neuer Standard 60 s). Ein offener Stream allein zählt **nicht** mehr. Der Aufräumtimer bleibt (Einträge älter als `Presence` fallen weg), und `Disconnect`/`Close` löschen wie bisher.
- Lebenszeichen sind: Öffnen eines Streams, `POST /api/v1/presence` (neu), `POST …/read` und `POST …/messages`. Herzschläge des Streams zählen nicht.
- `POST /api/v1/presence` mit Body `{}` läuft über die bestehende `write`-Kette (Origin, JSON, Sitzung, Ratenbegrenzung) und antwortet `204`. Es gibt keinen Datenbankzugriff außer der Sitzungsprüfung.
- Paketkommentar von `events`, README (Abschnitt Anwesenheit/Benachrichtigungen, Endpunkt-Tabelle, Bekannte Grenzen) und Eintrag `presence` in `internal/vos/records.go` (de+en) anpassen: „Zeitpunkt des letzten Lebenszeichens eines Geräts, nur im Arbeitsspeicher, höchstens 60 Sekunden“. Das ist keine neue Datenart, nur eine geänderte Beschreibung.

**Oberfläche (web/chat/src/lib/chat.ts):**
- Solange `document.visibilityState === 'visible'` ist, sendet die Seite alle 25 s `POST /presence`. Wird der Tab sichtbar, sendet sie sofort eines. Im verborgenen Tab sendet sie nichts. Ein Fehler wird nicht angezeigt; `401` geht wie bisher an die Sitzungserneuerung. `HIDDEN_CLOSE` (60 s) bleibt wegen der Ressourcen.
- Der Backoff beim Neuverbinden bekommt Jitter: Die Wartezeit liegt zufällig zwischen 50 und 100 % des bisherigen Werts (2 s, verdoppelt, höchstens 60 s).

**Abgleich (internal/reconcile, store):**
- Neben den Gruppenmitgliedern prüft der Abgleich auch die Kennungen mit gültiger Sitzung (`store.SessionSubjects`, neu). Fehlt eine davon zweimal im Abstand von `MinGap` im Mitgliederverzeichnis (gleiche Schutzregeln wie beim Verlassen), löscht er ihre Sitzungen (`store.DeleteSessions(subject)`, neu) und ruft `hub.Disconnect(subject)` auf. Logs enthalten nur Zählwerte.

**Leitung übergeben:**
- `PUT /api/v1/conversations/{id}/lead {subject}`: nur für die Leitung (`403 forbidden`), auch in Rollengruppen. Das Ziel muss Mitglied sein (`400 not_member`), sich selbst als Ziel gibt `400 self`, ein Direktgespräch `400 not_a_group`, ein unbekanntes Gespräch `404 not_found`. In einer Transaktion wird das Ziel `lead` und die bisherige Leitung `member`; es bleibt bei genau einer Leitung. Danach folgt `conversation.updated` an alle Mitglieder. Antwort `200` mit dem Gespräch.
- Gruppeninfo: Für die Leitung bekommt jede Mitgliedszeile außer der eigenen ein Menü ⋮ (`components/menu.tsx`, aria-label „Aktionen für {{name}}“) mit „Leitung übergeben“ und, nur in normalen Gruppen, „Entfernen“. Das Menü ersetzt den Textknopf „Entfernen“, damit die Zeile bei 360 px passt. „Leitung übergeben“ fragt über den vorhandenen `ConfirmDialog` nach („{{name}} leitet danach die Gruppe. Du kannst dann nichts mehr bearbeiten.“). Nach Erfolg kommt eine Meldung über die Liveregion, `403` lädt neu wie beim Entfernen.

**Kleine Korrekturen der Oberfläche:**
- Rollengruppen: Die Leitung sieht „Bearbeiten“ (Name, Beschreibung) wie in normalen Gruppen. Hinzufügen, Entfernen und Verlassen bleiben aus.
- „Gruppe anlegen“ (`new-group.tsx`, `new-role-group.tsx`): Während der Anfrage ist der Knopf gesperrt und zeigt „Wird angelegt …“, damit nichts doppelt abgeschickt wird.
- `errors.group.unknown_subject` (de+en) sagt zusätzlich, dass die Auswahl schon bereinigt ist.
- `add-members.tsx`: Die Bestätigung „{{name}} ist jetzt in der Gruppe.“ ist auch sichtbar, als Text unter der Suche (`role="status"`, Tokens, kein `sr-only`), bis zur nächsten Aktion.
- Neue Texte nur in `de.json` und `en.json`.

## Nicht im Umfang
Streams einer Sitzung beim Abmelden gezielt beenden (endet weiter spätestens beim nächsten Herzschlag nach 20 s und zählt nicht mehr für die Anwesenheit). Erkennung von Untätigkeit (Maus/Tastatur). Ein Abmelden „abwesend“ beim Verbergen des Tabs. Mehrere Leitungen. Änderungen am Kern (dort läuft parallel Web-Terminal 21b).

## Akzeptanzkriterien
1. Go-Test `events` mit falscher Uhr: Ein offener Stream ohne weiteres Lebenszeichen ist nach 61 s nicht mehr `Present`. `Seen` macht ihn wieder anwesend. `Disconnect` vergisst den Eintrag sofort. Nach `Presence` ist die Map leer (`remembered() == 0`).
2. Go-Test `api`: `POST /api/v1/presence` gibt `204` und macht anwesend; ohne Sitzung `401`, mit fremdem Origin `403 origin_not_allowed`. `POST …/read` und `…/messages` machen den Absender anwesend.
3. Go-Test `notify`: Ein Mitglied mit offenem Stream, aber ohne Lebenszeichen seit über 60 s, bekommt eine Benachrichtigung. Eines mit Lebenszeichen vor 10 s bekommt keine.
4. Go-Test `api`/`store` zu `PUT …/lead`: Erfolg tauscht die Rollen (genau eine Leitung) und veröffentlicht `conversation.updated`. Geprüft werden außerdem `403` für Nichtleitung, `400 not_member`, `400 self`, `400 not_a_group` und `404`, jeweils ohne Änderung in der Datenbank. In Rollengruppen ist die Übergabe erlaubt.
5. Go-Test `reconcile`: Eine Kennung mit Sitzung, die im Verzeichnis fehlt, verliert nach zwei Abrufen im Abstand von `MinGap` ihre Sitzungen, und ihre Streams enden. Nach nur einem Abruf, bei leerem oder nicht verfügbarem Verzeichnis passiert nichts.
6. vitest: Im sichtbaren Tab kommt `POST /presence` sofort und dann alle 25 s, im verborgenen nicht, beim Sichtbarwerden sofort. Der Backoff liegt mit gemocktem `Math.random` (0 und 1) bei 1 s bzw. 2 s und steigt bis höchstens 60 s.
7. vitest Gruppeninfo: Die Leitung sieht das Menü je fremdem Mitglied. „Leitung übergeben“ sendet nach dem Dialog `PUT …/lead` und meldet den Erfolg, danach fehlt „Bearbeiten“. In Rollengruppen enthält das Menü nur „Leitung übergeben“ und „Bearbeiten“ ist für die Leitung da (`PATCH` wie bei normalen Gruppen). Nichtleitungen sehen kein Menü.
8. vitest: „Gruppe anlegen“ ist während der Anfrage gesperrt, ein zweiter Klick sendet nichts. Die Erfolgsmeldung beim Hinzufügen ist sichtbar (nicht `sr-only`).
9. e2e `web/e2e/flows/chat/gruppe.spec.ts`: Die Leitung übergibt die Leitung an ein Mitglied, danach ist „Bearbeiten“ weg. `./scripts/browsercheck` für die Gruppeninfo ist grün (360 px, hell/dunkel, axe).
10. `./scripts/check` ist grün (inkl. i18ncheck). README und `records.go` beschreiben Anwesenheit als „höchstens 60 s nach dem letzten Lebenszeichen“. Die Aussage über ~15–20 Minuten ist entfernt.

## Sicherheit & Datenschutz
Anwesenheit bleibt nur im Arbeitsspeicher und wird nie geloggt. Je Kennung gibt es höchstens einen Zeitpunkt, er verschwindet nach 60 s, bei Löschung sofort. Die Map ist durch die angemeldeten Konten begrenzt, und `presence` ist ratenbegrenzt wie jedes Schreiben. Ein verschwundenes Gerät ist nach höchstens 60 s abwesend. Die Übergabe prüft das Recht nur auf dem Server, in derselben Transaktion wie den Rollentausch. Der Abgleich löscht Sitzungen nur mit dem doppelten Schutz gegen kurz falsche Kernantworten. Gesperrte oder ausgetretene Personen kommen ohnehin nicht mehr über OIDC hinein. Alles bleibt im Modul, ohne Kern-Pakete.

## Bedienung
Kein Assistent. Material-3-Tokens aus `web/ui`, vorhandene `Button`/Menü/`ConfirmDialog`, Ziele ≥ 48 px, bei 360 px ohne Überlauf. Fokus geht nach dem Dialog zurück an den Menüknopf, oder an die Überschrift, wenn die Zeile verschwunden ist. Alle Texte über i18n (de + en).

## Vorbild
Zulip: Der Client meldet seine Anwesenheit regelmäßig per `POST /users/me/presence`, der Server wertet nur frische Meldungen aus. Wir übernehmen das ohne Status „idle“ und ohne Speicherung.

## Später
- Streams einer Sitzung beim Abmelden sofort beenden (Hub kennt die Sitzung je Stream).
- Untätigkeit trotz sichtbarem Tab erkennen; beim Verbergen sofort „abwesend“ melden (Mehr-Tab-Fall bedenken).
- Mehrere Leitungen je Gruppe.
