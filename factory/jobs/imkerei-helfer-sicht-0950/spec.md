# Imkerei: Helfer sehen Halterin/Halter und Chargen, kein Futtersorten-Link im Kopf von /apiaries

## Ziel
Wer an einem fremden Stand hilft, sieht heute nicht, wem der Stand gehört, und muss die Charge bei einer Behandlung abtippen, obwohl der Verbrauch ohnehin auf das Lager der Halterin bucht. Danach zeigt das Modul Helfern den Anzeigenamen der Halterin oder des Halters, und der Behandlungsdialog schlägt die offenen Chargen der Halterin zum gewählten Mittel vor. Der doppelte Link „Futtersorten“ im Kopf von `/apiaries` entfällt. Umsetzung der Entscheidung 2026-11-04, Punkte 1, 3 und 4; Punkt 2 bleibt unverändert.

## Umfang
Keine Migration (0013 bleibt frei). `vos.go`: nur die Texte in `processing` (/vos/records), sonst nichts (parallel sdk-vertrag-49da). Nicht anfassen: `markOverdue`, due-today, `Store.Location`, Bestandsbuch-Jahresgrenze (parallel imkerei-zeitzone-6290).
1. **Name der Halterin/des Halters**, serverseitig aufgelöst (Datensparsamkeit: der Helfer bekommt genau einen Namen, nicht das Verzeichnis; `GET /api/directory` bleibt bei `RightWrite`, und die Oberfläche braucht es dafür nicht).
   - `store.Apiary` bekommt `OwnerSub` (aus `a.owner_sub` in `apiaryColumns`). Die JSON-Ausgabe enthält die Kennung nicht.
   - `apiaryJSON` bekommt `ownerName *string` (`json:"ownerName"`). Bei Rolle `OWNER` ist er immer `null`. Bei `EDITOR`/`VIEWER` kommt der Name aus `s.Directory.Current(ctx)` per `snap.Name(OwnerSub)` (Muster wie `memberOut`), sonst `null`. Das gilt für `GET /api/apiaries`, `GET /api/apiaries/{id}`, `PATCH` und `POST` (dort immer `null`). `apiaryOut` bekommt dafür den Snapshot als Parameter. `listApiaries` ruft `Current` nur auf, wenn mindestens ein Stand nicht eigener ist. So löst eine Halterin ohne Freigaben keinen Abruf des Verzeichnisses aus.
   - Oberfläche: Typ `Apiary.ownerName?: string | null`. In `apiary-list.tsx` stehen an fremden Ständen (`isShared`) „Stand von {{name}}“ und in `apiary-detail.tsx` unter dem Titel bei `RoleBadge` „Halterin/Halter: {{name}}“. Ohne Namen steht dort nichts (kein „Unbekannt“). `saveApiaries` speichert schon nur `{id, name, role}`. Das bleibt so und wird mit einem Test gesichert: Der Name kommt nie in IndexedDB, und ohne Netz zeigt das Modul keinen Namen.
2. **Futtersorten-Link entfernen**: Der Knopf `feedTypes` (`Droplets`) im `PageHeader` von `apiary-list.tsx` entfällt samt Import. Das Menü (`/feed-types`, Symbol `drop`) bleibt der einzige Weg. Tests (`feed-types-archive.test.tsx` u. a., die über den Link navigieren) gehen über das Menü oder direkt über die Route. In `web/e2e/flows/imkerei/` (z. B. `grundablauf.spec.ts`, `bearbeiten-offline.spec.ts`) wird jede Nutzung des Kopf-Links auf das Menü umgestellt.
3. **Chargen-Vorschlag für Helfer**: neuer Endpunkt `GET /api/apiaries/{id}/treatment-lots?productId=<id>` (`s.apiRight(RightWrite, …)`).
   - Die Rolle am Stand prüft `keeperFor(…, RoleEditor)`. Kein Zugang ergibt `404`, `VIEWER` ergibt `403` (`ForbiddenError`), `OWNER` und `EDITOR` sind erlaubt. Fehlt `productId`, ist er leer oder länger als `maxSubLen`, antwortet der Server mit `400`.
   - Neue Store-Funktion `KeeperTreatmentLots(ctx, actor, apiaryID, productID)`: Sie sucht den nicht archivierten Posten der Halterin mit `treatment_product_id = productId`, nach derselben Regel wie `syncConsumption`. Die Chargen-Abfrage teilt sie mit `StockLots` (gemeinsame Hilfsfunktion, gleiche Reihenfolge, `lotEpsilon`).
   - Antwort: `{"unit": "ml"|"g"|"pcs"|null, "lots": [{lotNumber, expiryDate, quantity}]}`. Ohne passenden Posten ist es `{"unit": null, "lots": []}`. Der Endpunkt liefert keine Posten-ID, keinen Namen, keinen Lieferanten, keinen Preis, keinen Gesamtbestand und keine Bewegungen. `GET /api/inventory/*` bleibt für Helfer `404`.
   - Oberfläche: Die Rolle kommt als `stockAccess: 'own' | 'keeper' | 'none'` an die Komponenten. Sie ersetzt `ownStock` an `ActionForm`/`TreatmentFields`/`TreatmentLotField` in allen heutigen Aufrufern. `own` gilt bei `role === 'OWNER'` (wie bisher), `keeper` bei `role === 'EDITOR'`, sonst `none`.
   - Bei `keeper`, mit Netz und einem Mittel aus der Liste (nicht `OTHER_PRODUCT`) lädt der neue Hook `useKeeperLots(apiaryId, productId)` die Chargen (`gcTime: 0`, nie in IndexedDB oder Schnappschüssen).
   - Mit Chargen erscheint dasselbe `<select>` wie bei der Halterin („<Charge> · noch <Rest>“, mit Ablauf, „Andere Charge eingeben“, Regel `!value || known`). Den Hinweis „Im Lager: <Bestand>“ und „Keine offene Charge im Lager“ gibt es für Helfer nicht. Ohne Chargen, bei einem Fehler oder ohne Netz bleibt der Freitext ohne Fehlermeldung.
4. **Texte** de+en für die neuen Zeilen. **README** Imkerei: `ownerName` am Stand, der neue Endpunkt im API-Abschnitt und unter „Lager“, die Zeile `/apiaries` ohne Futtersorten-Link, Behandlung auch für Helfer mit Vorschlag, „Später“ bereinigen. **Verarbeitungsverzeichnis**: `docs/datenschutz/imkerei.md` und `processing` in `vos.go` anpassen, siehe „Sicherheit & Datenschutz“.

## Nicht im Umfang
Löschmarken fremder Einträge (Entscheidung: bleiben sichtbar). Name der Halterin offline. Menge aus dem Lager vorschlagen, Überverbrauch einer Charge melden. Chargen-Vorschlag für `VIEWER` (darf nicht behandeln). Halter-Name in Volk-, Durchsicht- oder Sammelansichten.

## Akzeptanzkriterien
1. Go (tabellengetrieben, `api`): Halterin, `EDITOR` und `VIEWER` lesen `GET /api/apiaries` und `/{id}`. `ownerName` ist für die Halterin `null` und für beide Helfer der Name aus dem Test-Verzeichnis. Ohne frisches Verzeichnis ist er `null` und die Antwort trotzdem `200`. Das JSON enthält keine Kennung der Halterin.
2. Go: Hat eine Halterin nur eigene Stände, ruft `GET /api/apiaries` das Verzeichnis nicht ab (gezählt am Test-Kern).
3. Go (tabellengetrieben, `store` und `api`): `treatment-lots` liefert für `EDITOR` und `OWNER` die offenen Chargen des Postens der Halterin zum Mittel, in der Reihenfolge von `StockLots`, mit `unit`. Für `VIEWER` antwortet der Server mit `403`, ohne Zugang zum Stand mit `404`, ohne `productId` mit `400`. Ein archivierter Posten oder ein Mittel ohne Posten ergibt `{"unit":null,"lots":[]}`. Ein Posten des Helfers selbst wird nie geliefert. Die Antwort hat genau die Felder aus Umfang 3.
4. Go: `GET /api/inventory/items` und `…/lots` der Halterin bleiben für den Helfer `404` (bestehender Test bleibt grün).
5. Vitest: Rolle `EDITOR`, online, zwei Chargen. Der Dialog zeigt das `<select>`, die Wahl speichert `lotNumber`. Es gibt keinen Aufruf von `/api/inventory/*` (Zählung im `fake-server`) und keinen Hinweis „Im Lager“.
6. Vitest: Bei `VIEWER`, ohne Netz, mit „Anderes Mittel“ oder bei einem Fehler des Endpunkts gibt es keinen bzw. keinen sichtbar fehlerhaften Abruf, nur den Freitext. Die Halterin nutzt weiter `/api/inventory/items/{id}/lots`; die bestehenden Tests bleiben unverändert grün.
7. Vitest: Fremder Stand mit `ownerName` zeigt „Stand von …“ in der Liste und „Halterin/Halter: …“ im Stand. Mit `ownerName: null` steht dort kein Text. Der Schnappschuss `apiaries` nach `saveApiaries` enthält keinen `ownerName`.
8. Vitest und Browserprüfung: `/apiaries` hat im Kopf keinen Link auf `/feed-types`, das Menü führt weiter dorthin. `i18n.test.tsx` und `no-fixed-colors.test.ts` sind grün.
9. Browserprüfung (`docs/browserpruefung.md`, Tabelle angepasst): `grundablauf` prüft, dass der Kopf von `/apiaries` keinen Futtersorten-Link hat, und erreicht Futtersorten nur über das Menü. Alle Flows, die den Kopf-Link nutzten, sind umgestellt. 360 px/Desktop, hell/dunkel und axe zeigen keine neuen Befunde.
10. `/vos/records` (`vos_test.go`, falls Texte geprüft werden) und `docs/datenschutz/imkerei.md` nennen die neue Verwendung von Verzeichnis und Lager wie unten.

## Sicherheit & Datenschutz
- **Name:** Neu ist der Zweck „Name der Halterin oder des Halters für Helfer des Stands“. Empfänger sind nur Personen mit aktiver Freigabe, und nur der Anzeigename wird gezeigt. Gespeichert wird nichts: Der Name kommt zur Laufzeit aus dem Verzeichnis im Arbeitsspeicher, beim Client liegt er nur im React-Query-Speicher, nie in IndexedDB. Löschfrist wie beim Verzeichnis. Eine entzogene Freigabe bedeutet `404` und damit keinen Namen mehr. Im Verarbeitungsverzeichnis wird die Zeile „Verzeichnis“ (Zweck) ergänzt, ebenso „Betroffene“ (Halterinnen und Halter: Anzeigename gegenüber ihren Helfern).
- **Chargen:** Helfer mit Rolle `EDITOR` sehen Charge, Rest und Ablauf der offenen Chargen der Halterin, und zwar nur zu einem Mittel, das sie am Stand wählen. Lieferant, Preis, Bestand und andere Posten sehen sie nicht. Im Verarbeitungsverzeichnis bekommt die Zeile Lager/Bewegungen die Empfänger „Helfer mit Bearbeiten-Rolle (Charge, Rest, Ablauf)“. Eine neue Datenart oder Löschfrist gibt es nicht.
- Die Rechte prüft der Server (`RightWrite` plus Rolle am Stand über `access`/`keeperFor`). Kennungen, Namen und Chargen kommen nie in Logs. Das Modul spricht nur über die Kern-API (Verzeichnis wie bisher).

## Bedienung
Kein Assistent. Die Zeile „Stand von …“ bzw. „Halterin/Halter: …“ ist Text mit Material-3-Tokens, ohne Link. Das Chargen-Feld verwendet dieselbe Komponente wie bei der Halterin (natives `<select>`, `aria-describedby`). Alle Texte laufen über i18n (de, en).

## Vorbild
Stockkarte `treatment-lot-field.tsx`, schon übernommen. Neu ist nur die Quelle für Helfer. hitobito zeigt ebenfalls den Verantwortlichen einer Gruppe auch Mitgliedern ohne Verwaltungsrecht.

## Später
- Browserprüfung aus Sicht eines Helfers (Name, Chargen-Vorschlag): Dafür braucht der Testkern eine zweite angemeldete Person. Bis dahin decken Vitest und Go das ab.
- Menge aus dem Lager vorschlagen, Überverbrauch einer Charge melden.
- Name der Halterin auch ohne Netz (bräuchte eine Entscheidung, ob er in IndexedDB darf).
