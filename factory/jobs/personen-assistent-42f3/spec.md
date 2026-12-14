# Personen W2: Assistent „Person einrichten“ und „Funktion und Zugang ändern“

## Ziel
Wer heute eine neue Person mit Funktion einrichtet, muss erst anlegen, dann einladen, auf die Annahme warten und danach die Funktion vergeben. Das sind drei Orte und Tage Abstand (`inventar.md` 5.3, Punkte 2 und 3). Danach führt ein Assistent in fünf Schritten durch alles: einmal mit Passkey bestätigen, und die Person hat Zugehörigkeit, Funktion und Einladung. Bestehende Personen ändert man mit demselben Assistenten und sieht dabei „Vorher / Nachher“.

**Schnitt (> 20 Kriterien): zwei Jobs, nacheinander.** **2a** umfasst den Kern-Baustein „Einladung mit Funktionen“, den Assistenten für neue Personen, den Ersatz von `member-new.tsx`, die Einstiege, die Hilfe und E2E (AK 1–18). **2b** umfasst „Funktion und Zugang ändern“ (AK 19–26) und setzt den gemergten Stand von 2a voraus.

## Umfang
**Kern (2a), Einladung mit Funktionen.** Funktionen lassen sich nur Zugängen geben (`roles.go`: Principals sind Konto-IDs). Deshalb kann `POST /api/v1/accounts/invites` künftig zusätzlich `roles: [{role, department?}]` annehmen (höchstens 10 Einträge). Die Einträge werden in einer neuen Tabelle `invite_roles` gespeichert (Migration). Prüfungen beim Erstellen: `core.roles.write`, frische Bestätigung und `rolereach` je Funktion. Für Einträge mit Abteilung gilt dieselbe Regel wie bei `PUT /roles/{id}/scoped/…`. Bei der Annahme vergibt der Kern die Funktionen in derselben Transaktion wie die Konto-Anlage. Vorher prüft er sie erneut gegen die einladende Person, wie schon `checkGroupRoles`. Darf diese sie nicht mehr vergeben, kommt der vorhandene Fehler `ErrInviteRightsChanged`. Ist eine Funktion oder Abteilung inzwischen gelöscht, entfällt der Eintrag und landet im Prüfprotokoll. `GET …/invites` liefert die vorgemerkten Funktionen mit. Widerruf und Ablauf löschen sie mit. Das Prüfprotokoll `invite.create` nennt nur Kennungen. Die Personenseite zeigt beim Zustand „Eingeladen“: „Bekommt mit dem Zugang: Kassenwart“.

**Oberfläche (2a).** Neu sind `pages/person-wizard.tsx` (Schritte als Komponenten unter `components/person-wizard/`) und `lib/person-wizard.ts` (Entwurf, Ablaufplan, Teilfehler; ohne React, gut testbar). Die Route `${MEMBERS_PATH}/neu` (`/verwaltung/personen/neu`) zeigt den Assistenten, die alte Adresse gilt also weiter. Zum Vorbelegen dienen `?abteilung=<id>` und `?gruppe=<id>`. `member-new.tsx` entfällt. Daraus übernommen werden die Abteilungs- und Beitragsauswahl (`DepartmentFields`), die Nummer-Vorschläge und die Pflicht zur Abteilung bei Bereichsrecht. Es bleibt **kein eigenes Kurzformular**: Fehlt der Person ein Recht, überspringt der Assistent den Schritt und nennt kurz den Grund. Beispiele sind eine Abteilungsleitung ohne `core.roles.write` („Funktionen vergibt jemand mit Administration oder Vorsitz“) oder eine Person ohne `core.accounts.invite`. Einstiege: „Person einrichten“ in der Personen-Liste (wie bisher), auf der Gruppenseite (`admin-group.tsx`, nur bei Gruppen „von Hand“, mit `?gruppe=`) und je Abteilung (`admin-departments.tsx`, mit `?abteilung=`).

**Die Schritte**, mit Fortschrittsleiste „Schritt n von 5“, „Zurück“, „Weiter“, „Später“ und „Jetzt nicht“:
1. *Wer?* Vorname, Nachname und Eintritt (heute vorbelegt), dazu Nummer, wie bisher. Ein Hinweis-Link „Person schon da? In der Liste suchen“ führt zur Liste. Für bestehende Personen dient der Ändern-Assistent (2b).
2. *Wohin?* Abteilung mit Beitragsart und Gruppen (nur „von Hand“). Bringt eine Gruppe Funktionen mit, steht dabei „Bringt mit: Funktion X“.
3. *Welche Funktion?* Karten aus `GET /api/v1/role-templates` und vorhandenen Funktionen, jeweils mit Name, „Für wen“ und „Kann: …“ (`right-sentences.ts`, `role-templates.ts`). Vorbelegt ist „Keine besondere Funktion“; mehrere Funktionen sind möglich. Eine Vorlage im Zustand `create` wird beim Speichern angelegt. Karten, die die Person nicht vergeben darf, sind deaktiviert und nennen den Grund (`roles.reason.*`). Bei „Abteilungsleitung“ (und jeder Funktion mit Abteilung) fragt der Assistent „Für welche Abteilung?“, vorbelegt aus Schritt 2.
4. *Zugang?* Zur Wahl stehen „Einladung per E-Mail senden“ (nur wenn `inviteMailStatus` eine Adresse kennt, sonst mit Grund deaktiviert), „Link erzeugen“ und „Jetzt nicht“. Vorbelegt ist nichts; „Weiter“ geht erst nach einer Wahl. Der Text erklärt: „Funktionen wirken erst mit Zugang.“ Bei „Jetzt nicht“ zusammen mit einer Funktion warnt Schritt 5, dass die Funktion nicht gespeichert wird.
5. *Prüfen.* Unter „<Name> darf dann: …“ stehen Sätze mit Grund und „Nicht: …“, berechnet mit `personRights`/`notAllowed` aus den gewählten Funktionen und den Funktionen der Gruppen (Darstellung aus `person-rights.tsx` wiederverwendet). Hat eine gewählte Funktion ein Recht der Module `finanzen`, `beitraege` oder `spenden` (Liste in `lib/person-wizard.ts`), erscheint der Hinweis „Diese Funktion arbeitet mit Geld des Vereins …“. Darunter steht ein Knopf: „Mit Passkey bestätigen und einrichten“.

**Ablauf beim Speichern.** Eine frische Bestätigung kommt über `useReauth`, und zwar vor dem ersten Schreibaufruf. Die folgenden Aufrufe liegen im 10-Minuten-Fenster. Läuft das Fenster doch ab, fragt der Dialog erneut, nur dann. Reihenfolge: (a) fehlende Vorlagen anlegen, (b) `createMember` mit Abteilung (atomar wie heute), (c) `addGroupMember` je Gruppe, (d) `createInvite` mit `roles` und gegebenenfalls Mail. Jeder erledigte Schritt wird im Ablaufplan vermerkt, die neue Mitglieds-ID sofort auch im Entwurf. **Teilfehler:** Die Seite zeigt eine Liste mit Häkchen für Erledigtes und dem Fehlertext beim gescheiterten Schritt. „Erneut versuchen“ wiederholt nur Offenes und legt die Person nie doppelt an. „Ohne diesen Teil abschließen“ führt zur Personenseite. **Abschluss:** „<Name> ist eingerichtet“ mit Einladungslink, QR-Code und „Link kopieren“ (Teile aus `InviteDialog`, Link nur jetzt sichtbar). Nächste Schritte: „Zur Personenseite“, „Weitere Person einrichten“, „Angaben ergänzen“.

**Entwurf („Später“).** Er liegt im `sessionStorage` des Tabs unter `vos.personWizard`: Schritt, Vor- und Nachname, Eintritt, Nummer, IDs von Abteilung, Beitragsart, Gruppen und Funktionen, Wahl beim Zugang und die schon angelegte Mitglieds-ID. **Begründung:** Den Namen braucht man zum Fortsetzen. `sessionStorage` endet mit dem Tab und landet nicht auf dem Server. `localStorage` bliebe auf geteilten Vereinsrechnern liegen. Weitere Angaben wie Geburtsdatum, Anschrift oder Notizen fragt der Assistent gar nicht ab. Gelöscht wird der Entwurf bei Abschluss, bei „Jetzt nicht“ und beim Abmelden (dort, wo heute die `desktop-only`-Schlüssel entfernt werden). Die Personen-Liste zeigt einen Hinweis „Angefangene Einrichtung von <Vorname> fortsetzen“ mit „Verwerfen“.

**Handy.** Die Bereiche `roles` und `accounts` bleiben gesperrt. Auf dem Handy zeigt Schritt 3 statt der Karten „Funktionen bitte am Computer vergeben“ (`DesktopOnly`) und geht ohne Funktion weiter. Personen und Gruppen anlegen und einladen (ohne Funktionen) geht wie heute.

**2b „Funktion und Zugang ändern“.** Der Einstieg ist der Knopf auf der Personenseite (`person-access.tsx`). Route: `${MEMBERS_PATH}/:id/aendern`. Gleiche Schrittkomponenten, Start bei Schritt 2, Schritt 1 als erledigt mit Namen. Schritt 2: Gruppen „von Hand“ hinzufügen oder entfernen; Abteilungen nur lesend mit Link „Abteilung ändern“ (Austrittsdatum und Beitrag regelt die Personenseite). Schritt 3 ist mit den direkten und abteilungsgebundenen Funktionen vorbelegt. Funktionen über Gruppen erscheinen mit „über Gruppe X“ und sind nicht abwählbar. Schritt 4 hängt vom Zustand ab:
- Zugang ja: nur Anzeige.
- Eingeladen: „Einladung neu ausstellen“ ist Pflicht, wenn sich Funktionen ändern; die alte wird widerrufen.
- Kein Zugang: wie bei 2a.
- Gesperrt: Funktionen nicht änderbar, mit Hinweis auf „Entsperren“.

Schritt 5 zeigt „Vorher / Nachher“ in zwei Spalten mit „neu“ und „entfällt“ als Text und Symbol, nicht nur als Farbe. Schreibaufrufe: Gruppen, dann `PUT`/`DELETE …/principals` bzw. `…/scoped`, dann Einladung. Teilfehler werden wie bei 2a behandelt; Wiederholen ist idempotent, weil der Assistent den Ist-Stand neu lädt und nur die Differenz schreibt. Ändert sich nichts, bleibt der Bestätigungsknopf deaktiviert („Nichts geändert“). Nimmt man sich selbst eine Funktion, fragt der Assistent nach („Du nimmst dir selbst …“).

**Texte und Hilfe.** Neue Schlüssel unter `personWizard.*` in `de.json` und `en.json`. Die übrigen Sprachen bekommen den englischen Fallback wie üblich. Neue Hilfeseite `docs/hilfe/de|en/person-einrichten.md` (höchstens 60 Zeilen, in `HELP_PAGES`, verlinkt aus jedem Schritt). Die Hilfe zu Personenseite und Personen-Liste verweist darauf. 2b ergänzt einen Abschnitt „Ändern“. Kern-Doku: `docs/rollen.md` beschreibt die Einladung mit Funktionen.

## Nicht im Umfang
„Wie bei einer anderen Person einrichten“ und alle anderen Punkte aus Welle 3. Amtszeiten. Einzelrechte für Personen. Änderungen an der Liste der Handy-Sperren. Abteilungswechsel im Ändern-Assistenten. Vorgemerkte Funktionen einer offenen Einladung ohne Neuausstellung ändern. Personen auf dem Schreibtisch als „Offener Assistent“.

## Akzeptanzkriterien
**2a**
1. Go-Test: Eine Einladung mit `roles` legt beim Einlösen das Konto an und vergibt genau diese Funktionen, auch abteilungsgebundene, in einer Transaktion.
2. Go-Test: Ohne `core.roles.write`, ohne frische Bestätigung oder mit einer Funktion jenseits der eigenen Reichweite gibt es 403 bzw. den vorhandenen Eskalationsfehler, und es entsteht keine Einladung.
3. Go-Test: Verliert die einladende Person die Reichweite vor der Annahme, schlägt das Einlösen mit `ErrInviteRightsChanged` fehl. Eine gelöschte Funktion wird ausgelassen und im Prüfprotokoll vermerkt.
4. Go-Test: Widerruf und Ablauf entfernen `invite_roles`. `GET …/invites` liefert die Funktionen. Die Logs enthalten keine Namen.
5. `/verwaltung/personen/neu` zeigt den Assistenten mit „Schritt 1 von 5“. „Zurück“ behält alle Eingaben. „Später“ und „Jetzt nicht“ gibt es auf jedem Schritt (vitest).
6. Ohne Eingriff steht Schritt 3 auf „Keine besondere Funktion“ und Schritt 4 auf keiner Wahl; „Weiter“ in Schritt 4 ist bis zur Wahl deaktiviert.
7. Funktionskarten zeigen Name, „Für wen“ und „Kann:“-Sätze ohne technische Kennung im Haupttext. Nicht vergebbare Karten sind deaktiviert und nennen den Grund.
8. Abteilungsleitung fragt „Für welche Abteilung?“, vorbelegt mit der Abteilung aus Schritt 2. Ohne Abteilungen im Verein ist die Karte deaktiviert und nennt den Grund.
9. Schritt 5 zeigt „<Name> darf dann:“ mit denselben Sätzen, die `personRights` für diese Funktionen und Gruppen liefert, und den Geld-Hinweis genau dann, wenn eine Funktion ein Recht aus `finanzen`, `beitraege` oder `spenden` hat.
10. Ein vollständiger Durchlauf löst genau einen Bestätigungsdialog aus (vitest mit Attrappe von `useReauth`). Die Aufrufe laufen in der Reihenfolge Vorlage → Person → Gruppen → Einladung.
11. Teilfehler: Scheitert die Gruppe, zeigt die Seite Person ✓ und Gruppe ✗ samt Text. „Erneut versuchen“ ruft `createMember` kein zweites Mal auf, ebenso nach Neuladen mit Entwurf.
12. Der Entwurf liegt nur im `sessionStorage` und enthält kein Geburtsdatum, keine Anschrift und keinen Einladungslink. Er ist nach Abschluss, nach „Jetzt nicht“ und nach dem Abmelden leer (vitest).
13. Nach „Später“ zeigt die Personen-Liste „Angefangene Einrichtung von <Vorname> fortsetzen“. Ein Klick öffnet den gespeicherten Schritt.
14. Abteilungsleitung ohne `core.roles.write`: Schritt 3 ist übersprungen und begründet, die Abteilung ist Pflicht und auf den eigenen Bereich begrenzt. Ohne `core.accounts.invite` ist Schritt 4 übersprungen.
15. Bei 360 px Breite zeigt Schritt 3 den Hinweis „am Computer“, und der Ablauf vergibt keine Funktion. `./scripts/browsercheck --core` ist grün (360 px und Desktop, hell und dunkel, axe).
16. Die Einstiege in Personen-Liste, Gruppenseite (`?gruppe=`) und Abteilung (`?abteilung=`) öffnen den Assistenten vorbelegt. `member-new.tsx` existiert nicht mehr.
17. Die Hilfeseite `person-einrichten` (de und en) hat höchstens 60 Zeilen und ist in `HELP_PAGES` eingetragen. `vocabulary.test.ts` und die i18n-Tests sind grün.
18. E2E `web/e2e/flows/core/person-einrichten.spec.ts`: Admin richtet „Anna“ mit Abteilung, Kassenwart und Link ein. Anna löst den Link ein und hat danach die Funktion Kassenwart. `./scripts/check` ist grün.

**2b**
19. Auf der Personenseite öffnet „Funktion und Zugang ändern“ den Assistenten bei Schritt 2 mit dem heutigen Stand (Gruppen, direkte und abteilungsgebundene Funktionen).
20. Funktionen über Gruppen erscheinen mit „über Gruppe X“ und sind nicht abwählbar.
21. Schritt 5 zeigt Vorher und Nachher und markiert Neues und Entfallendes als Text. Ohne Änderung ist der Knopf deaktiviert.
22. Es wird nur die Differenz geschrieben, mit einer einzigen Bestätigung. Teilfehler und Wiederholen erzeugen keine doppelten Zuordnungen (vitest).
23. Die letzte Administration lässt sich nicht abwählen: Die Karte ist deaktiviert und nennt den Grund. Die Kernantwort `last_admin` wird verständlich angezeigt.
24. Wer sich selbst eine Funktion nimmt, muss das in Schritt 5 ausdrücklich bestätigen.
25. Eingeladene Person: Eine geänderte Funktion stellt die Einladung neu aus und widerruft die alte. Gesperrter Zugang: Funktionen sind nicht änderbar.
26. E2E: Eine Funktion wechseln (Kassenwart → Kassenprüfung) zeigt Vorher und Nachher, danach stimmt die Personenseite. Die Hilfe hat den Abschnitt „Ändern“. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
Der Kern entscheidet, die Oberfläche erklärt nur. Funktionen in Einladungen gelten als Funktionsvergabe: Es gelten `core.roles.write`, frische Bestätigung und `rolereach` beim Erstellen und erneut beim Einlösen. Wer nicht mehr darf, vergibt nichts. Die Schutzregeln für die letzte Administration bleiben im Kern. Die Handy-Sperre ist eine Leitplanke der Oberfläche und bleibt unverändert. `invite_roles` enthält nur Kennungen, hat die Lebensdauer der Einladung (höchstens 7 Tage) und gehört nicht in Export oder Auskunft (keine Personendaten außer der Verknüpfung über die Einladung). Der Entwurf im Browser ist so knapp wie möglich (siehe Umfang) und nur im Tab gespeichert. Logs und Prüfprotokoll enthalten keine Namen.

## Bedienung
Assistentenmuster wie `module-install-wizard.tsx` und `groups-wizard.tsx`: Überschrift erhält den Fokus beim Schrittwechsel, Fortschritt als Text und Leiste, „Später“ und „Jetzt nicht“ als Ghost-Knöpfe. Karten als Radio- bzw. Checkbox-Gruppe mit Tastaturbedienung. Material-3-Tokens, alle Texte über i18n (de und en). Wortschatz: Funktion, Zugang, Administration.

## Vorbild
Microsoft 365 „Benutzer hinzufügen“: feste Schritte, Rollen optional, „Überprüfen und beenden“, Abschluss mit Weitergabe der Zugangsdaten. Nextcloud: sicherer Start ohne Gruppe und Rechte, Delegation an Gruppen-Admins. Siehe `recherche-admin-konsolen.md`, Muster 2, 3, 6, 7, 9 und 12.

## Später
Funktionen einer offenen Einladung ändern, ohne sie neu auszustellen. Abteilungswechsel im Ändern-Assistenten. „Wie bei einer anderen Person einrichten“ (W3).
