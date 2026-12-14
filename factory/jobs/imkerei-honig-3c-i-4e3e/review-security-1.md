# Security-Review Runde 1

## Befunde
1. [niedrig] modules/imkerei/internal/api/vos.go (`/vos/records` Eintrag `honey_lots`, `Recipients: keeperOnly`) und docs/datenschutz/imkerei.md:28 – Records und Datenschutztext sagen für Chargen „nur die Halterin, keine Helfer“ bzw. Gäste sehen „keine Chargen“. Über `harvestJSON`/`harvestListJSON` (modules/imkerei/internal/api/harvests.go:200/222/266) sehen aber alle, die die Ernte lesen dürfen, auch Gäste mit nur `imkerei.helfen` über `/api/harvests`, `honeyLotId` und `honeyLotNumber` der Halterin. Kein Personenbezug, der Satz „An der Ernte sehen Helfer, ob und unter welcher Losnummer …“ steht auch in der Doku. Die maschinenlesbaren Records widersprechen dem aber (Transparenz, Art. 13/30). → Entweder `honeyLotNumber` (und `honeyLotId`) nur bei Rolle `OWNER` ausgeben oder im Records-Text `honey_lots` ergänzen: „Helfer und Gäste des Stands sehen an der Ernte nur Kennung und Losnummer der Charge“.

## Ohne Befund geprüft
- Rechte: alle 14 Honig-Routen hängen an `apiRight(RightWrite, …)`, auch `GET`. Keine Änderung an `helperRoutes`/`helperPrefixes`/`apiWith`. Gast mit nur `imkerei.helfen` und Sitzung mit nur `staende.lesen` bekommen 403 (Test über alle Routen), eine fremde Origin bei Schreibzugriffen 403.
- IDOR: `ownLot`, `ownJarType`, `DeleteFilling` (JOIN `honey_lots.owner_sub`), `writeParts` (eigene, nicht archivierte Posten der erlaubten Kategorien), `CreateFillings` (Glasarten `owner_sub`, Teile über `ownItem`), `resolveProduct` (`owner_sub`) sind sauber. Fremde und unbekannte IDs geben dasselbe 404 „Not Found“ (Tabellentest Editor/Viewer/Fremder, auch die Liste ist leer).
- Ernte-Zuordnung nur über `apiaries.owner_sub` und `COMPLETED`, nicht in fremder Charge, eine gemeinsame 400. Apiaries lassen sich nicht übertragen (`UPDATE apiaries` ändert nur Stammdaten). Die Rückverfolgung zeigt nur Behandlungen an eigenen Ständen (`a.owner_sub = ?`).
- Integrität: Wiedereröffnen einer Ernte in einer Charge gibt 409 (auch für Editor-Helfer). Abgeschlossene Ernten lassen sich nicht löschen. Ein Stand-Löschen setzt `honey_lot_id` per SET NULL.
- Transaktion bei der Abfüllung: Prüfung (offen, MHD, E1, Toleranz 1,03), Fertigware, `honey_fillings`, `PRODUCTION`, `CONSUMPTION` laufen in einem `inTx`. `DeleteFilling` prüft den Losbestand und löscht in derselben Transaktion, die Bewegungen gehen per CASCADE mit.
- E1: `withdrawal_unconfirmed` 409. Die Bestätigung mit Notiz (1–500 Zeichen, `keeperValue` lehnt Steuer- und Bidi-Zeichen ab) setzt Zeitpunkt und Sub der Halterin. Eine geänderte Ernte-Liste setzt sie zurück.
- Eingaben: Body über `MaxBytesReader` begrenzt, JSON-Content-Type erzwungen. Losnummer per Regex, höchstens 40 Zeichen. Grenzen geprüft: ≤ 50 Ernten, ≤ 10 Zeilen, ≤ 10 Teile, Gläser 1–10 000, Füllgewicht 10–5000, Menge ≤ 100 000, Wassergehalt 10–30, Freitexte mit Länge und ohne Steuerzeichen. UUIDs in Listen sind geprüft. SQL durchgehend parametrisiert. `json_each` für ID-Listen. Der einzige String-Join ist die feste Tabellenliste in `Erase`.
- Lager: `HONEY` entsteht nur durch Abfüllung. Kein `PURCHASE`. Handbuchung nur mit der Losnummer eines Loses mit Bestand. Die Kategorie wechselt nie von oder zu `HONEY`. Ein Posten in einer Glasart oder Abfüllung gibt beim Löschen 409.
- `/vos/export` enthält Chargen mit Bestätigung, Abfüllungen, Glasarten mit Teilen, `honeyType`/`jarTypeId`/`fillingId` an Posten und Bewegungen und `honeyLotId` an Ernten. Subs erscheinen nur als Bool (`confirmedBySubject`, `createdBySubject`).
- `/vos/erase`: Die Reihenfolge Stände → Chargen (CASCADE Abfüllungen → Bewegungen) → Glasarten (CASCADE Teile, SET NULL an Posten) → Lager verletzt keinen FK. `foreign_key_check` ist im Test leer, Bestandsbuch-Sperren bleiben, R4 ist markiert.
- `/vos/records`: neu sind `honey_lots`, `honey_fillings`, `jar_types` und `jar_type_parts`, jeweils mit Zweck, Rechtsgrundlage und Frist.
- Logs: Keine neuen Log-Aufrufe in `honey.go`. `fail` loggt bei 500 nur das Routenmuster und den Fehler, der aus parametrisierten SQL-Fehlern ohne Werte besteht. Ein Test belegt, dass keine Losnummer, Sorte, Menge oder Notiz im Log steht. `?lotNumber=` wird nicht protokolliert.
- Lieferkette: keine neue Abhängigkeit (Akzent-Faltung per eigener Tabelle statt `x/text`). Container, Manifest-Rechte und Header sind unverändert.
- Tests: `go test ./modules/imkerei/...` ist grün.

Urteil: OK
