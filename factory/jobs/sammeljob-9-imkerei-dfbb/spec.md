# Imkerei: Sammeljob 9 – Verfassernamen, Helfer-Dialog, verwaiste Ernte-Aktion, Lagerbuchung

## Ziel
Vier kleine Korrekturen im Modul Imkerei. Die wichtigste betrifft den Datenschutz: Bisher verrät der Name des Verfassers (Name oder `null`), ob ein Gast auch bei anderen Imkern Helfer ist. Dazu kommen ein klarerer Dialog „Helfer hinzufügen“, eine Ernte-Aktion, die sich nach dem Löschen ihrer Ernte wieder löschen lässt, und eine aufgeräumte Buchung von Material im Lager.

## Umfang
1. **Verfassernamen nur im Verhältnis zum Stand** (`modules/imkerei/internal/directory/directory.go`, `internal/api/inspections.go`, `actions.go`, `quickchecks.go`):
   - Neu ist `func (s *Snapshot) NameFor(owner, sub string) (string, bool)`. Sie liefert den Namen nur, wenn `sub` im Mitgliederverzeichnis steht (`Has`) oder das Paar `(owner, sub)` besteht (`pairs`). Bei einem Paar kommt der Name aus dem Helfereintrag dieses Halters. Andernfalls liefert sie `("", false)`, auch bei `s == nil`.
   - `author.name` bekommt den Halter des Stands des jeweiligen Datensatzes: `author.name(owner string, by *string)` ruft `NameFor(owner, *by)` statt `Name(*by)`. Für die eigene Sitzung (`*by == sess.Sub`) gilt weiterhin der Name aus der Sitzung.
   - Annahme: Den Halter liefert der Store als nur lesbares Feld `OwnerSub` an `Inspection`, `Action` und `QuickCheck`. Es wird in den vorhandenen Abfragen per Join auf `apiaries.owner_sub` gefüllt (bei Aktionen über `hives`). Das braucht keine Migration.
   - Betroffen sind alle Ausgaben von `createdByUserName`: Durchsichten, Aktionen (auch eingebettet in Durchsichten) und Schnellkontrollen. Ernten (`harvests.go`) geben heute keinen Verfassernamen aus, dort ist nichts zu tun. `Snapshot.Name` bleibt für Halter- und Mitgliedernamen (`apiaries.go`, `members.go`) unverändert.
2. **Dialog „Helfer hinzufügen“** (`web/imkerei/src/components/apiary-sharing.tsx`, `locales/de.json` + `en.json`):
   - Sind weder Helfer noch Mitglieder wählbar, ersetzt der neue Schlüssel `sharing.nobodyToAdd` = „Niemand zum Hinzufügen gefunden.“ den bisherigen Text `sharing.emptyDirectory`. Der Hinweis `NoHelpers` bleibt darunter, falls er gilt.
   - Steht in der Auswahl mindestens eine Person mit dem Kennzeichen „Gast“, erscheint einmal unter der Liste `sharing.guestHint` = „Gast: Helfer ohne Mitgliedschaft. Sieht nur Stände, die du freigibst.“ (`text-body-medium`, `on-surface-variant`).
   - `sharing.emptyDirectory` entfällt, wenn der Schlüssel sonst nirgends genutzt wird.
3. **Verwaiste HARVEST-Aktion** (`internal/store/actions.go`): In `DeleteAction` gilt die Sperre `ErrHarvestAction` nur noch, wenn `a.Type == ActionHarvest && a.HarvestID != nil`. Eine HARVEST-Aktion ohne Ernte (`harvest_id` ist nach `ON DELETE SET NULL` leer) lässt sich so wie jede andere Aktion löschen. `UpdateAction` bleibt gesperrt, Bearbeiten ist nicht nötig. Annahme: Die Oberfläche zeigt „Löschen“ bei einer HARVEST-Aktion nur, wenn `harvestId === null` ist. Wo sie den Knopf heute für alle HARVEST-Aktionen ausblendet, wird das entsprechend angepasst.
4. **Lagerbuchung bei Material** (`web/imkerei/src/pages/inventory/stock-movement-dialog.tsx`, `stock-item-dialog.tsx`):
   - Das Feld „Charge“ erscheint nur noch bei Arzneimitteln (`TREATMENT`). Bei anderen Kategorien wird es weder angezeigt noch gesendet.
   - Namensvorschlag aus der Futtersorte: Wählt man eine andere Futtersorte, wird der Name neu gesetzt, solange er leer ist oder noch dem Vorschlag der vorher gewählten Sorte entspricht. Einen von Hand geänderten Namen überschreibt der Vorschlag nicht.
5. **Version:** `modules/imkerei/module.json` wird auf `2026.11.9` angehoben (im README steht keine Version). Der Eintrag `imkerei` wird aus `packaging/module-images.json` entfernt.

## Nicht im Umfang
- Kern-Code und Kern-Migrationen. Eine neue Modul-Migration ist ebenfalls nicht nötig (die letzte bleibt 0014).
- HARVEST-Aktionen ohne Ernte bearbeiten. Halter- und Mitgliedernamen außerhalb von `createdByUserName`.
- Verfassernamen in Offline-Schnappschüssen: Sie enthalten heute schon keine.

## Akzeptanzkriterien
1. Tabellentest in `internal/directory`: `NameFor` liefert den Namen für ein Mitglied, für einen Helfer des Halters `owner` den Namen und für einen Helfer nur eines anderen Halters `("", false)`, ebenso bei `nil`. API-Test (z. B. `helper_view_test.go`): Gast G ist Helfer bei Halter A und bei Halter B und erfasst an beiden Ständen je eine Durchsicht mit Aktion und eine Schnellkontrolle. Ein Mitglied, für das nur der Stand von A freigegeben ist, sieht `createdByUserName` von G dort. Ist bei B in dieser Lage G kein Helfer, kommt `null`, und zwar unabhängig davon, ob G anderswo Helfer ist. In Durchsicht, Aktion, eingebetteter Aktion und Schnellkontrolle ist das Ergebnis gleich.
2. vitest in `sharing.test.tsx` oder `guests.test.tsx`: Ohne wählbare Personen zeigt der Dialog „Niemand zum Hinzufügen gefunden.“ und nicht „Keine weiteren Mitglieder im Verzeichnis.“. Ist mindestens ein Gast in der Liste, erscheint der Gast-Hinweis genau einmal, ohne Gast gar nicht. Beide Texte gibt es auf Deutsch und Englisch.
3. Store-Test: Ernte abschließen, Ernte löschen, danach hat die HARVEST-Aktion `HarvestID == nil` und `DeleteAction` gelingt. Eine HARVEST-Aktion mit Ernte liefert weiter `ErrHarvestAction`. Ein API-Test für `DELETE /api/actions/{id}` liefert im ersten Fall `204` bzw. den bisherigen Erfolgsstatus.
4. vitest: In der Buchung für Material oder Futter gibt es kein Feld „Charge“, und die Eingabe enthält kein `lotNumber`. Bei Arzneimitteln bleibt das Feld (Pflicht beim Zugang). Im Artikel-Dialog: Futtersorte X wählen, Name = X; Sorte Y wählen, Name = Y; Name von Hand ändern und Sorte X wählen, der Name bleibt.
5. `module.json` steht auf `2026.11.9`, `packaging/module-images.json` hat keinen Eintrag `imkerei`, und `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Punkt 1 schließt ein Seitenkanal-Leck: Ob ein Gast bei anderen Haltern Helfer ist, darf ein Leser nicht erfahren. Der Name eines Helfers geht nur an Leser von Ständen genau des Halters, bei dem er Helfer ist. Keine neue Datenart, keine neue Frist, Namen weiterhin nicht in Logs.
- Punkt 3 erlaubt das Löschen nur mit der bisherigen Rolle `EDITOR`/`OWNER` am Stand.
- Modulgrenze: nur `modules/imkerei` und `web/imkerei`, kein Kern.

## Bedienung
Kein Assistent. Alle neuen Texte stehen in i18n (de und en), Farben kommen aus den Material-3-Tokens. Der Gast-Hinweis ist ein reiner Text ohne Tooltip, damit er auch auf 360 px und am Touchgerät lesbar ist.
