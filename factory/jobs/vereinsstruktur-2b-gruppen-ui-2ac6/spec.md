# Vereinsstruktur Teil 2b: Gruppen-Oberfläche

## Ziel
Seit 2a gibt es Gruppen im Kern, aber nur über die API. Vorstände können darum weder „Übungsleiter“ von Hand pflegen noch „Jugend Fußball“ als Regel anlegen. Danach legen sie Gruppen unter *Verwaltung → Gruppen* an, auch mit einem Assistenten. Sie sehen vor dem Speichern, für wie viele Mitglieder eine Regel wirkt, pflegen Gruppen auf der Mitgliederseite und filtern die Mitgliederliste nach einer Gruppe. **Schnitt:** Druckliste, Exportart und `vos groups` folgen in 2c (siehe „Später“).

## Umfang
- **`web/app/src/lib/groups.ts`:** Client für die 2a-API, `GROUPS_PATH = /verwaltung/gruppen`, Rechte-Konstanten. Dazu `useGroupErrorText`, das Fehler in Text übersetzt: `409 exists` (Name oder Key vergeben), `409 rule_group`, `404`, `400 invalid` mit den Feldcodes aus 2a (`required`, `too_long`, `invalid_chars`, `too_many`, `unknown`, `other_department`, `duplicate`, `fixed`, `left`; Pfade `rule.N.*`), Unbekanntes als allgemeiner Fehler. Muster ist `lib/departments.ts`.
- **Navigation:** Eintrag „Gruppen“ in `ADMIN_DESTINATIONS` direkt nach Abteilungen (`anyOf: [core.groups.read]`, Hinweis-Kachel auf der Verwaltungs-Startseite). Unter 600 px erscheint er über `hiddenInBar` hinter „Mehr“. Es wird nichts Neues gebaut.
- **Seite `pages/admin-groups.tsx`** (`/verwaltung/gruppen`):
  - Liste mit Name, Art („von Hand“ / „nach Regel“) und Zahl für heute. Die Zahl verlinkt auf `/verwaltung/mitglieder?group=<id>`.
  - Mit `core.groups.write` gibt es „Neue Gruppe“, „Umbenennen“ (Name und Key, den Key schlägt `SuggestKey` vor wie bei Abteilungen) und „Löschen“ (Rückfrage, „Abbrechen“ hat den Fokus). Die Dialoge folgen `department-dialogs.tsx`.
- **Detailseite `pages/admin-group.tsx`** (`/verwaltung/gruppen/:id`):
  - Mitglieder aus `GET …/members` mit Herkunft.
  - Bei einer Gruppe von Hand: „Mitglied hinzufügen“ (Suche über `GET /api/v1/members`) und „Entfernen“.
  - Bei einer Regelgruppe: **Regel-Editor** (`components/group-rule-editor.tsx`). Er zeigt den Abteilungsbaum aus `GET /api/v1/departments` als eingerückte Liste. Je Zeile gibt es: Abteilung, „mit Unterabteilungen“, optional eine Beitragsart. Die Beitragsart ist nur ohne Unterabteilungen wählbar, so wie es der 2a-Trigger verlangt. Höchstens 20 Zeilen, danach ist „Zeile hinzufügen“ deaktiviert und nennt den Grund.
  - Unter dem Editor steht „Wirkt heute für N Mitglieder“; die Zahl wird bei jeder Änderung neu geholt (entprellt).
- **API-Ergänzung 1, nötig für die Vorschau:** `POST /api/v1/groups/preview {rule}` antwortet mit `{count}` für heute. Ohne diesen Pfad lässt sich N nicht vor dem Speichern berechnen: Der Mitgliederfilter kennt keine Beitragsart und keine Oder-Verknüpfung, und eine Probe-Gruppe anzulegen würde Prüfprotokoll und Guard auslösen.
  - Recht: `core.groups.write`, geprüft vor dem Lesen des Body (16 KiB).
  - Die Regel wird wie bei `Create` geprüft (`400 invalid` mit denselben Feldcodes). Es wird nichts geschrieben und nichts protokolliert.
  - Ausgewertet wird mit derselben Funktion wie `MembersOf`, ohne zweite Implementierung.
- **API-Ergänzung 2, nötig für den Filter:** `GET /api/v1/members?group=<id>`, mit `status` kombinierbar und nicht mit `department`. Gebaut wie der Abteilungsfilter: `members.Service.SetGroupFilter(MemberFilter-artig)`, verdrahtet in `core/cmd/vos-core/main.go`, damit `members` das Paket `groups` nicht importiert.
  - Recht: `core.groups.read` zusätzlich zu `members.read`, sonst `403` mit `rights`.
  - Fehler: ungültige Kennung ergibt `400 fields.group = invalid`, eine unbekannte `= unknown`, beides mit `department` zusammen `fields.group = conflict`; nie `500`.
- **Mitgliederliste (`pages/members.tsx`):** Filter „Gruppe“ (Auswahl) neben dem Abteilungsfilter, im Zustand der URL `?group=`. Ist der Abteilungsfilter gesetzt, wird er beim Wählen einer Gruppe zurückgesetzt (und umgekehrt).
- **Mitgliederseite: neuer Abschnitt „Gruppen“** (`components/member-groups.tsx`, Muster `member-departments.tsx`):
  - Nur mit `core.groups.read`; Daten aus `GET /api/v1/members/{id}/groups`.
  - Regelgruppen sind mit „aus Regel“ markiert, ohne Entfernen-Knopf.
  - Mit `core.groups.write` gibt es „Zu Gruppe hinzufügen“ (nur Gruppen von Hand) und „Entfernen“.
- **Assistent `pages/groups-wizard.tsx`** (`/verwaltung/gruppen/assistent`), siehe Bedienung. **Annahme:** Keine Migration, deshalb wird der Zustand des Hinweises („Später“/„Jetzt nicht“) im `localStorage` des Browsers gespeichert (Schlüssel `vos.groupsWizard`, enthält keine Personendaten). Der Hinweis erscheint nur auf der leeren Gruppenseite und nur mit `core.groups.write`.
- **Abteilungsseite:** `409 in_use` mit Grund `group_rules` beim Löschen einer Abteilung oder Beitragsart wird als Text angezeigt („wird in einer Gruppenregel verwendet“).
- **Hilfe und Doku:**
  - Hilfe: `docs/hilfe/{de,en}/gruppen.md`, Eintrag in `HELP_PAGES`, Hilfe-Link auf beiden Seiten.
  - Doku: `docs/mitglieder.md` (Filter), `docs/rollen.md` (Preview-Pfad), `docs/datenschutz/gruppen.md` (Vorschau gibt nur eine Zahl zurück).
- **i18n:** alle Texte in de und en (`locales`), Material-3-Tokens, ab 360 px bedienbar.
- **Browserprüfung:** `web/e2e/flows/core/gruppen.spec.ts` deckt Gruppenseite, Detailseite mit Regel-Editor, Assistent und Mitgliederseite ab.

## Nicht im Umfang
Druckliste, Exportart `groups`/`group-members`, Spalte `groups` im Mitglieder-Export, CLI `vos groups` (alle 2c). Weiter nicht dabei: Rollen über Gruppen, `useDesktopOnly` für Gruppen und die Bestätigung bei Regelgruppen (T3), Transport (T3b) und `vos-groups.v1` (T5). Ebenso fehlen eine Gruppenauswahl in „Neues Mitglied“ und Mehrfachauswahl beim Hinzufügen. Keine Migration.

## Akzeptanzkriterien
1. Mit `core.groups.read` erscheint „Gruppen“ in der Navigation, bei 360 px hinter „Mehr“. Ohne das Recht fehlt der Eintrag, und ein direkter Aufruf von `/verwaltung/gruppen` zeigt `Forbidden` (vitest).
2. Gruppe von Hand: anlegen, umbenennen, Mitglied hinzufügen und entfernen, löschen (mit Rückfrage, Fokus auf „Abbrechen“). Die Liste zeigt danach Zahl und Art richtig (vitest mit API-Mock und e2e).
3. Regelgruppe: Im Editor Abteilung mit Unterabteilungen und eine zweite Zeile mit Beitragsart wählen; „Wirkt heute für N“ stimmt mit `count` nach dem Speichern überein. Mit „mit Unterabteilungen“ ist die Beitragsart deaktiviert, bei 20 Zeilen ist „Zeile hinzufügen“ deaktiviert und nennt den Grund.
4. `POST /api/v1/groups/preview`: ohne `groups.write` gibt es `403` (ohne den Body zu lesen), eine ungültige Regel ergibt `400 invalid` mit Feldcodes wie bei `Create`. Danach sind weder `groups` noch `group_rules` noch das Prüfprotokoll verändert. Ein Tabellentest vergleicht `count` mit `len(MembersOf)` für die Fälle aus 2a-AK 3.
5. `GET /api/v1/members?group=<id>` liefert genau die `MembersOf`-Menge für heute, geschnitten mit `status`. Ungültige oder unbekannte Kennung ergibt `400 invalid`/`unknown`, zusammen mit `department` `400 conflict`, ohne `groups.read` `403` mit `rights`. `go list -deps ./core/internal/members` enthält `groups` nicht.
6. Die Mitgliederliste übernimmt `?group=` aus der URL, zeigt den gewählten Filter und setzt den Abteilungsfilter zurück, wenn eine Gruppe gewählt wird (vitest).
7. Mitgliederseite: Der Abschnitt „Gruppen“ zeigt Gruppen von Hand und Regelgruppen mit „aus Regel“. Hinzufügen und Entfernen gehen nur bei Gruppen von Hand. Ohne `groups.read` fehlt der Abschnitt, und es gibt keinen Aufruf von `…/groups`.
8. Jeder Fehlercode aus 2a (`409 exists`, `409 rule_group`, `404`, `400 invalid` mit jedem Feldcode) erscheint als eigener verständlicher Text in de und en. Ein Tabellentest für `useGroupErrorText` stellt sicher, dass kein Code roh erscheint. Die Abteilungsseite übersetzt `in_use`/`group_rules`.
9. Assistent: Auf der leeren Gruppenseite erscheint der Hinweis. Bei „Später“ kommt er beim nächsten Aufruf wieder, bei „Jetzt nicht“ bleibt er in diesem Browser weg und lässt sich über das Menü der Seite neu starten. Ein vollständiger Durchlauf legt die Gruppe an und führt mit Meldung auf ihre Detailseite.
10. `i18ncheck` ist für alle neuen Schlüssel in de und en grün, die Hilfe-Seite ist in beiden Sprachen über den Hilfe-Link erreichbar, und `no-fixed-colors.test.ts` ist grün.
11. `./scripts/browsercheck --core` ist für `gruppen.spec.ts` grün: 360 px und Desktop, hell und dunkel, CSP, Konsole, axe.
12. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Die Oberfläche zeigt Gruppen und Mitgliedsnamen nur mit `core.groups.read`; Schreiben nur mit `core.groups.write`. Maßgeblich ist der Kern, die Oberfläche blendet nur aus.
- Gruppennamen können auf Art. 9 hinweisen. Sie gehören nicht in URLs (dort steht nur die UUID), nicht in `localStorage`, nicht in Logs und nicht in Fehlermeldungen an die Konsole.
- Die Vorschau gibt nur eine Zahl zurück, keine Kennungen und keine Namen. Weil die Zahl bei kleinen Mengen Rückschlüsse zulässt, ist `groups.write` nötig statt nur `read`. Es gibt keinen Protokolleintrag, denn es wird nichts verarbeitet, was nicht über `GET /groups` ohnehin sichtbar wäre.
- Der `?group=`-Filter verlangt `groups.read`, damit über die Mitgliederliste nicht die Gruppenzugehörigkeit ohne Recht abgefragt werden kann.
- Keine neue Datenart und keine neue Löschfrist; es gilt `docs/datenschutz/gruppen.md` aus 2a.
- Modulgrenzen unverändert: Module sehen keine Gruppen (T5).
- „Nur am Computer“ ist nicht vorgesehen (Begründung in 2a, Pflicht ab T3).

## Bedienung
- **Assistent „Gruppen einrichten“:**
  1. „Wofür braucht ihr Gruppen?“ mit zwei Karten: „Von Hand“ (Beispiel: Übungsleiter) und „Nach Regel“ (Beispiel: Jugend Fußball). Dazu „Später“ und „Jetzt nicht“.
  2. Name; der Key wird vorgeschlagen und ist unter „Mehr“ änderbar.
  3. Je nach Art: Mitglieder wählen (überspringbar) oder den Regel-Editor mit „Wirkt heute für N“.
  4. Zusammenfassung, dann „Anlegen“. Scheitert das Hinzufügen von Mitgliedern teilweise, nennt er, was schon angelegt ist.
- **Leerer Verein ohne Abteilungen:** Die Art „Nach Regel“ ist deaktiviert und verweist auf den Abteilungsassistenten.
- Material-3-Tokens aus `web/ui`, alle Texte über i18n (de und en). Knöpfe brechen bei 360 px um (`wrapButtonClass`). Die Baumliste ist mit der Tastatur bedienbar.

## Vorbild
- **Teil 1b (Abteilungen):** Seiten, Dialoge, Fehlertexte, Filter und Assistent werden übernommen.
- **Microsoft Entra, dynamische Gruppen:** „Regel prüfen“ zeigt vor dem Speichern, wer betroffen ist; wir zeigen nur die Zahl.

## Später
- **2c:** Druckliste einer Gruppe (Druckansicht mit Name und Vorname), Exportarten `groups` und `group-members` sowie eine Spalte `groups` in der Mitglieder-Art (`clubexport`, dadurch auch `vos export groups`), CLI `vos groups list|members <key>`, Browserprüfung dazu.
- Gruppenauswahl in „Neues Mitglied“, Mehrfachauswahl beim Hinzufügen, gemeinsamer Zustand des Assistenten für alle Admins (Migration).
