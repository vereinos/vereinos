# Code-Review Runde 1
Prüfungen: ./scripts/check – grün

## Befunde
Keine.

Stichproben, die die Akzeptanzkriterien abdecken:
- `directory.go`/`directory_test.go`: `NameFor` genau wie in der Spec spezifiziert (Mitglied zuerst, dann Paar `(owner, sub)`, sonst `("", false)`, auch bei `nil`). Tabellentest deckt Mitglied, Mitglied-als-Helfer, Helfer des Halters, Helfer zweier Halter mit dem jeweils richtigen Namen, Helfer nur eines anderen Halters, leerer Halter und `nil` ab.
- `author.name(owner, by)` wird konsequent an allen `createdByUserName`-Stellen (Durchsichten, Aktionen, eingebettete Aktionen, Schnellkontrollen) mit dem `OwnerSub` des jeweiligen Datensatzes aufgerufen; Bestandsbuch/Medikamenten-Export nutzt weiterhin `sess.Sub`, was zur Spec-Begründung passt (nur `OWNER`-Stände sichtbar).
- Store: `OwnerSub` kommt wie im Hinweis beschrieben über eine Unterabfrage statt eines Joins bei Aktionen/Schnellkontrollen, bei Durchsichten über das schon vorhandene `a.owner_sub` – nachvollziehbar begründet, keine Migration nötig (0014 bleibt letzte).
- `DeleteAction` sperrt `HARVEST` nur noch bei `HarvestID != nil`; `UpdateAction` bleibt gesperrt. Store-Test `TestOrphanHarvestAction` prüft genau den Ablauf aus der Spec (Ernte abschließen → Volk verschieben → Ernte wiedereröffnen/löschen → verwaiste Aktion löschbar, `UpdateAction` weiter gesperrt; Aktion mit Ernte bleibt gesperrt). API-Test `TestOrphanHarvestActionDelete` prüft `DELETE` mit 200, `PUT` mit 409.
- `helper_view_test.go`/`TestHelperNameByHost` deckt das Datenschutz-Kriterium ab: Gina hilft Anna und Dieter, Clara liest beide Stände, Name kommt nur dort, wo das Paar (noch) besteht; nach Entzug der Helferrolle bei Dieter liefert Dieters Stand `null`, obwohl Gina weiter Annas Helferin ist (Seitenkanal geschlossen). Prüft Durchsicht, eingebettete Aktion, Aktion einzeln, Schnellkontrolle gleich.
- Oberfläche: `sharing.nobodyToAdd` ersetzt `emptyDirectory` (in de/en entfernt, keine weiteren Fundstellen), `guestHint` erscheint einmal unter der (gefilterten) Liste, nur wenn ein angezeigter Helfer Gast ist; Tests in `guests.test.tsx`/`sharing.test.tsx` decken beide Fälle inkl. „verschwindet beim Filtern“ ab.
- `hive-actions.tsx`: HARVEST-Aktion zeigt „Löschen“ nur bei `harvestId === null`, `ActionButtons` erlaubt jetzt `onEdit` optional, sonstige Aufrufer unverändert.
- Lagerbuchung: „Charge“/`lotNumber` nur bei `TREATMENT`, Namensvorschlag aus Futtersorte überschreibt nur leeren oder noch dem letzten Vorschlag entsprechenden Namen, nicht einen von Hand geänderten; mit `vitest` abgedeckt.
- `module.json` auf `2026.11.9`, `imkerei` aus `packaging/module-images.json` entfernt.

Urteil: OK
