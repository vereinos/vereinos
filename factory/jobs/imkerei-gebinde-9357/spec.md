# Imkerei: Gebinde statt Glasarten

## Ziel
Imkerinnen und Imker füllen Honig nicht nur in Gläser, sondern auch in Eimer (2,5 kg, 12 kg), Hobbocks und Kunststoffflaschen (Bären). Heute heißt alles „Glasart“, und das Füllgewicht endet bei 5 kg. Danach legt man **Gebinde** mit Gebindeart und bis zu 40 kg an, füllt und etikettiert sie wie Gläser. Texte sprechen von Gebinden, wo sie nicht nur Gläser meinen.

## Umfang
- **Datenbank** `modules/imkerei/internal/store/migrations/0016_containers.sql`: `jar_types` wird neu angelegt (SQLite kann keinen CHECK ändern). Neu ist die Spalte `kind TEXT NOT NULL DEFAULT 'jar' CHECK (kind IN ('jar','bucket','hobbock','bottle','other'))`, außerdem `fill_weight_g BETWEEN 10 AND 40000`. Bestehende Zeilen werden zu `jar`, und alle Kennungen bleiben gleich. Ablauf nach dem 12-Schritte-Verfahren von SQLite: `jar_types_new` anlegen, Daten kopieren, `jar_types` löschen, `jar_types_new` umbenennen.
- **Migrationslauf** `internal/store/store.go` `migrate`: Bisher läuft jede Migration in einer Transaktion mit `foreign_keys(1)`. In dem Zustand würde `DROP TABLE jar_types` per `ON DELETE CASCADE` die `jar_type_parts` löschen und per `SET NULL` die Fertigware von ihrem Gebinde lösen. Deshalb läuft jede Migration künftig auf **einer** festen Verbindung (`db.Conn`): zuerst `PRAGMA foreign_keys=OFF` außerhalb der Transaktion, dann die Transaktion mit der Migration, vor dem Commit `PRAGMA foreign_key_check`. Gibt dieser Check Zeilen zurück, wird die Transaktion zurückgerollt und ein Fehler gemeldet. Danach kommt `foreign_keys=ON` auf dieselbe Verbindung, auch im Fehlerfall. Die Migrationen 0001–0015 laufen unverändert weiter.
- **Store** `internal/store/honey.go`: `JarType.Kind` mit Konstanten `KindJar`, `KindBucket`, `KindHobbock`, `KindBottle`, `KindOther`. Lesen, Anlegen und Ändern unterstützen das Feld. Die Gebindeart lässt sich auch ändern, wenn das Gebinde schon benutzt ist (`inUse`). Fest bleibt nur das Füllgewicht. `FillTolerance` (3 % der Charge) bleibt: Es geht um die Menge der Charge, nicht um die Größe des Gebindes. Die Mengenprüfung rechnet schon in g×Anzahl. Eine Charge von 100 000 kg und höchstens 10 000 Stück sind weiter die Grenzen.
- **API** `internal/api/honey.go`: `maxFillWeightG = 40000`. `kind` kommt in die JSON-Antwort der Gebinde und in `POST`/`PATCH /api/honey/jar-types`. Fehlt `kind` beim `POST`, gilt `jar`. Ein unbekannter Wert ergibt `400`. Fehlermeldungen sagen „container“ statt „jar type“.
- **Export** `internal/api/vos.go`: `jarTypes[]` bekommt nur das Feld `kind` dazu. Alle übrigen Felder und Namen bleiben, damit das Format rückwärtskompatibel ist.
- **Technische Namen bleiben**: Tabellen (`jar_types`, `jar_type_parts`), Routen (`/api/honey/jar-types`, Seite `/honey/jar-types`) und JSON-Felder (`jarTypeId`, `jarCount`, `components`). Gründe: Die API hat dieselben Pfade und JSON-Formen wie Stockkarte (README), der Export soll stabil bleiben, und eine Umbenennung würde eine zweite Tabellen-Neuanlage und Brüche in Lesezeichen, Tests und Fake-Server bringen, ohne dass Nutzende davon etwas haben. Ein Kommentar in 0016 und am Typ `JarType` hält fest: „jar type = container (Gebinde)“.
- **Etiketten** `internal/ui/honeylabels.go`: Etiketten lassen sich für jede Gebindeart drucken. Die Nettofüllmenge steht unter 1000 g in g, ab 1000 g in kg mit höchstens 3 Nachkommastellen, ohne Nullen am Ende und mit dem Dezimalzeichen der Sprache (de „2,5 kg“, en „2.5 kg“, „12 kg“). Die Ziffernhöhe folgt der freigegebenen Regel R2 (`fillWeightClass` bleibt: ≤50 g 2 mm, ≤200 g 3 mm, ≤1000 g 4 mm, darüber 6 mm). Im Hinweis „Vorlage nach nicht geprüften Annahmen“ entfällt R2.
- **Oberfläche** `web/imkerei/src/pages/honey/*`, `types/honey.ts`, `lib/honey.ts`, `test/fake-server.ts`:
  - Im Formular „Neues Gebinde“ steht zuerst das Pflichtfeld „Gebindeart“ (Auswahl, Vorgabe Glas), danach Name, Füllgewicht (Eingabe in g oder kg wie im Lager, 10 g bis 40 kg) und „Teile je Gebinde“ (optional wie bisher). Die Liste zeigt die Art und das Füllgewicht in g oder kg.
  - Abfüllen: „Gebinde × Anzahl“.
  - Im Etiketten-Dialog ist das Bogenformat für Eimer und Hobbock mit `105x74` vorbelegt. Für alle anderen Arten gilt wie bisher das zuletzt gewählte Format. Die Anzahl ist mit der Stückzahl der Abfüllung vorbelegt.
- **Begriffe** (i18n de/en, Druck und CSV der Rückverfolgung `honeytrace.go`, Lager-Fertigware, README, `docs/datenschutz/imkerei.md`, `docs/konzept-imkerei-etappe3.md`): Aus „Glasart/Glasarten“ wird „Gebinde“ (en „container/containers“). Wo die Anzahl gemeint ist, steht „Gläser“ → „Stück“ (en „pcs“/„items“), z. B. bei `jars_one/other` und in der Spalte der Rückverfolgung. „Glas“ bleibt nur dort, wo wirklich ein Glas gemeint ist (Beispiel-Teile „Glas, Deckel, Etikett“, Gebindeart „Glas“).
  - Bezeichnungen der Gebindearten: de Glas, Eimer, Hobbock, Kunststoffflasche (z. B. Bär), Sonstiges; en Jar, Bucket, Hobbock, Plastic bottle (e.g. bear), Other.
  - Das Freitextfeld `container` der Charge heißt bisher ebenfalls „Gebinde“. Damit es nicht verwechselt wird, heißt es künftig „Lagerbehälter (optional)“ (en „Storage container (optional)“). Das Feld selbst bleibt unverändert.
- **Version**: Imkerei `module.json` auf `2026.11.14`. Der `imkerei`-Eintrag in `packaging/module-images.json` wird entfernt. Die endgültige Nummer setzt der Orchestrator beim Merge.

## Nicht im Umfang
- Gebindeart als eigene Tabelle oder vom Verein pflegbar (fünf feste Arten mit „Sonstiges“ reichen).
- Verkauf und Preise je Gebinde (Etappe 3e), Pfand und Mehrweg für Eimer und Hobbocks.
- Mehr Etikettenformate als die vier vorhandenen, ein Etikett je Gebindeart oder Logo.
- Umbenennen von Tabellen, Routen oder JSON-Feldern (siehe oben).

## Akzeptanzkriterien
1. Ein Migrationstest legt eine Datenbank auf Stand 0015 mit Gebinde, Teilen, Abfüllung und Fertigware an und migriert auf 0016. Danach sind alle Zeilen von `jar_types`, `jar_type_parts`, `honey_fillings` und `stock_items.jar_type_id` unverändert vorhanden, jedes Gebinde hat `kind = 'jar'`, und `PRAGMA foreign_key_check` liefert keine Zeilen.
2. Ein Test zeigt, dass der Migrationslauf zurückrollt und einen Fehler meldet, wenn eine Migration einen Fremdschlüssel verletzt. Danach ist `user_version` unverändert und `foreign_keys` wieder `1`.
3. `POST /api/honey/jar-types` mit `fillWeightG` 40000 ergibt 201, mit 40001 oder 9 ergibt es 400. Auch die Datenbank lehnt 40001 ab (CHECK).
4. `POST` ohne `kind` speichert `jar`. Mit `kind: "hobbock"` wird `hobbock` gespeichert und zurückgegeben. `kind: "barrel"` ergibt 400. `PATCH` ändert `kind` auch bei einem benutzten Gebinde, `fillWeightG` dagegen weiterhin nicht.
5. Ein Gebinde „Eimer 12 kg“ ohne Teile lässt sich aus einer Charge von 12 kg einmal abfüllen. Zwei Stück werden abgelehnt (Toleranz 3 %). Die Fertigware heißt „<Sorte> · Eimer 12 kg“.
6. `/vos/export` enthält `jarTypes[].kind`. Alle anderen Felder des bisherigen Exports bleiben unverändert (Golden- bzw. Feldtest).
7. Die Etiketten-Druckseite zeigt die Füllmenge so: 500 g → „500 g“ (Klasse `w4`), 1000 g → „1 kg“ (`w4`), 2500 g → „2,5 kg“ bzw. en „2.5 kg“ (`w6`), 12000 g → „12 kg“ (`w6`). Tabellengetriebener Test.
8. Oberfläche (vitest): Gebinde mit Art „Eimer“ und Füllgewicht „12 kg“ anlegen sendet `{kind:"bucket", fillWeightG:12000}`. Die Liste zeigt „Eimer · 12 kg“. Im Etiketten-Dialog ist bei einer Hobbock-Abfüllung 105×74 vorbelegt, bei einer Glas-Abfüllung das gespeicherte Format.
9. In `web/imkerei/src/locales/de.json` kommen „Glasart“ und „Glasarten“ nicht mehr vor, in `en.json` nicht mehr „jar type“ (Test oder grep in `./scripts/check`). de und en haben dieselben Schlüssel.
10. README, Datenschutzdoku und Konzept sprechen von Gebinden. Das Charge-Feld heißt „Lagerbehälter“.
11. `./scripts/check` ist grün. `./scripts/browsercheck` für die Gebinde-Seite und den Etiketten-Dialog besteht (360 px und Desktop, hell und dunkel, axe).

## Sicherheit & Datenschutz
- Es kommen keine neuen personenbezogenen Daten dazu. Die Gebindeart ist eine Betriebsangabe. Zweck, Löschfrist, `/vos/erase` und `/vos/records` bleiben gleich. In der Datenschutzdoku ändern sich nur die Begriffe.
- Rechte bleiben unverändert: Gebinde sieht und schreibt nur die Person selbst mit `imkerei.staende.schreiben`. Helfer und Gäste sehen weiterhin 404.
- Der Migrationslauf schaltet Fremdschlüssel nur auf seiner eigenen Verbindung und nur während der Migration ab. `foreign_key_check` vor dem Commit verhindert, dass Verweise kaputtgehen. Läuft Code des Moduls noch, bevor `migrate` fertig ist, gibt es keine Verbindung ohne Fremdschlüssel.
- In Logs stehen weder Namen noch Werte von Gebinden.

## Bedienung
- Kein neuer Assistent. Die Einführung auf der Honig-Seite (mit „Später“ und „Jetzt nicht“ wie bisher) heißt jetzt: „Gebinde anlegen: Art, Füllgewicht und was je Gebinde aus dem Lager geht, etwa Glas, Deckel, Etikett.“
- Jeder Text läuft über i18n (de und en), Farben kommen aus Material-3-Tokens. Die Auswahl der Gebindeart ist ein beschriftetes Feld mit 48 px Trefferfläche.

## Vorbild
Stockkarte `JarType` bleibt das Modell (Stückliste, festes Füllgewicht nach der ersten Abfüllung). Neu ist nur die Gebindeart, angelehnt an den Handelsbegriff „Gebinde“ und die Füllmengen-Stufen der Fertigpackungsverordnung (R2). Die Tabellen-Neuanlage folgt dem dokumentierten 12-Schritte-Verfahren von SQLite (sqlite.org/lang_altertable.html, Abschnitt 7).

## Später
- Pfand und Mehrweg für Eimer und Hobbocks, Preise je Gebinde im Verkauf (3e).
- Eigene Etikettenformate, z. B. Rundetiketten für Bären.
- Bei Bedarf technische Umbenennung `jar_types` → `containers` zusammen mit einer späteren ohnehin nötigen Tabellen-Neuanlage.
