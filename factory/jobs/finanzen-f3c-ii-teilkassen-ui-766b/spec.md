# Finanzen F3c-ii: Oberfläche Teilkassen

## Ziel
Ein Abteilungskassierer mit nur `finanzen.teilkasse` kommt heute nicht in die Oberfläche (`app.tsx` verlangt `finanzen.lesen`), und der Kassenwart kann Teilkassen nur über die API zuordnen. Danach führt der Abteilungskassierer am Handy seine Kasse(n) – Kassenbuch, Buchen, Storno, Zählen – und versteht, warum Übersicht und Einrichten fehlen. Der Kassenwart ordnet auf der Kontenseite einem Konto Rollen des Kerns zu.

## Umfang
- **Backend** (`modules/finanzen`): `coredir.Roles(ctx) ([]Role{ID, Name}, error)` aus `GET /api/v1/module/roles` (ohne `members`), Muster `Departments`. Route `GET /api/roles` → `{"roles":[{"id","name"}]}`, Recht `finanzen.einrichten`, ohne `partial` (= `partialDeny`), Kernfehler → `503 core_unavailable`, nichts gespeichert oder geloggt. Manifest-Version `2026.11.17`, keine Migration, README (Route, Stand), `docs/datenschutz/finanzen.md` nur falls nötig.
- **Annahme Kennzeichen:** Das Rollenverzeichnis liefert laut `sdk/kern-erreichen.md` keine Rechte („Rechte der Rollen gibt es hier nicht“). Ein Kennzeichen „Rolle enthält finanzen.teilkasse“ entfällt; stattdessen steht die README-Empfehlung als fester Hinweis im Zuordnungsdialog.
- **Rechte im Client** (`lib/rights.ts`, `types.ts`): `RIGHT_SUB_CASH`, `Me.sub_cash?: {account_ids: string[]}`. `Permissions` bekommt `subCash` (= Teilkasse ohne `finanzen.lesen`) und `access` (lesen oder Teilkasse); `book` gilt auch für `subCash`; `close`/`setup` bleiben an `finanzen.lesen` gebunden. Mit `finanzen.lesen` + Teilkasse bleibt alles wie heute.
- **`app.tsx`:** Zugang mit `access`. Für `subCash`: `/overview` und die Einrichten-Routen zeigen `NoAccessPage` mit eigenem Text (warum, wer hilft); Menü (`lib/nav.ts`) ohne „Übersicht“ und „Einrichten“.
- **Teilkassen-Zustände:** `sub_cash` fehlt → Meldung „VereinOS antwortet gerade nicht – deine Kassen können gerade nicht geladen werden“ mit „Erneut versuchen“ (lädt `/api/me` neu), keine Seiten. `account_ids` leer → Leerzustand „Dir ist noch keine Kasse zugeordnet“ mit Hinweis auf den Kassenwart. `503 core_unavailable` auf Lese-Routen (Konten, Buchungen, Entwürfe, Zählungen) zeigt in `ErrorView` einen Lese-Text (nicht „Gespeichert ist nichts“), beim Speichern bleibt der bestehende Text.
- **Keine verbotenen Abrufe:** `StatusBanners` fragt `GET /api/settings` nur mit `finanzen.lesen` ab; kein Teilkassen-Bildschirm ruft eine `partialDeny`-Route.
- **Kontenseite** (`pages/accounts.tsx`, neue `components/sub-cash-dialog.tsx`): je Konto Zeile „Teilkasse: <Rollennamen>“ bzw. „keine“, Aktion „Rollen zuordnen“. Dialog: Rollen aus `GET /api/roles` als Kontrollkästchen (höchstens 8, danach weitere deaktiviert), Hinweis „Ordne nur Rollen zu, die selbst das Recht ‚Nur zugeordnete Kassen führen‘ haben“; zugeordnete, im Kern unbekannte Rollen erscheinen als ID mit „gibt es nicht mehr“ und lassen sich abwählen. Speichern über `PUT /api/accounts/{id}/sub-cash`; `409 too_many_roles`, `422 unknown_role`, `503` als Meldung. Daten aus `GET /api/sub-cash`. Hooks/Keys in `api/hooks.ts`, Aufrufe in `lib/api.ts`, `fake-server.ts` erweitert.
- **Testkern** (`core/cmd/vos-testcore`): Person „Kai Kassierer“ (Cookie `vos_testcore_person=kai`), Rechte aus neuem Flag `-partial-rights` (wie `-rights` gegen `provides.rights` geprüft), Rolle `abteilungskasse` „Abteilungskasse“ mit Kai als Inhaber. `scripts/browsercheck --module finanzen` setzt `-partial-rights finanzen.teilkasse`. `docs/browserpruefung.md` nennt Kai und das Szenario.
- **Hilfe:** neue Seite `docs/hilfe/{de,en}/finanzen-teilkasse.md` (≤ 60 Zeilen: was eine Teilkasse darf, warum keine Übersicht, Zählen, Storno), Abschnitt `#teilkassen` in `finanzen-einrichten.md` (Zuordnung, Empfehlung). Texte i18n de+en, Material-3-Tokens, 360 px zuerst.

## Nicht im Umfang
Backend-Regeln der Teilkasse (F3b, unverändert); Rechte der Rollen im Kern-Verzeichnis; Abgabe an die Hauptkasse; Migrationen, Kassenprüfung (F4b), Manifest-Felder `provides.group`/`core.ledger.read` (F9) – nur die Version wird gesetzt.

## Akzeptanzkriterien
1. Go-Test: `GET /api/roles` liefert mit `finanzen.einrichten` nur `id` und `name` (kein `members` im Body), ohne das Recht `403`, auch mit `finanzen.teilkasse`; Kernfehler → `503 core_unavailable`. Der Routentabellen-Test von F3b bleibt unverändert grün.
2. Vitest: Sitzung nur mit `finanzen.teilkasse` und `sub_cash.account_ids=[K1]` sieht das Kassenbuch mit nur K1; Menü zeigt Kassenbuch und Buchen, nicht Übersicht und Einrichten.
3. Vitest: Teilkasse auf `/overview`, `/settings`, `/accounts`, `/categories`, `/setup` → Seite „kein Zugriff“ mit dem Teilkassen-Text; der Fake-Server zählt keinen Aufruf von `/api/settings`, `/api/years/*/overview` oder `/api/sub-cash`.
4. Vitest: Teilkasse bucht auf K1, storniert eine K1-Buchung und öffnet „Kasse zählen“ für K1 (Fake-Server antwortet wie F3b).
5. Vitest: `sub_cash` fehlt → Meldung mit „Erneut versuchen“, Wiederholung lädt `/api/me`; `account_ids` leer → Leerzustand mit Hinweis auf den Kassenwart.
6. Vitest: `503 core_unavailable` auf `GET /api/entries` zeigt den Lese-Text, nicht „Gespeichert ist nichts“.
7. Vitest: Ohne `finanzen.lesen` und ohne Teilkasse bleibt „kein Zugriff“; mit `finanzen.lesen` + Teilkasse ist alles wie bisher (Übersicht sichtbar).
8. Vitest Kontenseite: Zuordnung anzeigen, Rolle wählen und speichern sendet `PUT …/sub-cash` mit `role_ids`; das 9. Kästchen ist deaktiviert; unbekannte Rolle erscheint als „gibt es nicht mehr“; `422`/`409`/`503` erscheinen als Meldung, `GET /api/roles` mit `503` lässt den Dialog mit Meldung statt Liste offen.
9. Testkern-Go-Test: Cookie `kai` meldet Kai mit genau den `-partial-rights` an; Rollenverzeichnis enthält `abteilungskasse` mit Kais `sub`; ein Recht außerhalb von `provides.rights` lässt den Start scheitern.
10. Browserprüfung `finanzen/teilkasse`: Anna legt Barkasse an, ordnet ihr auf `/accounts` die Rolle „Abteilungskasse“ zu → Cookie `kai` → `/login`: nur diese Kasse, Menü ohne Übersicht/Einrichten, Buchung speichern, `/overview` zeigt den Text; 360 px und Desktop, hell/dunkel, axe ohne Befund, keine Konsolenfehler.
11. Hilfe: `docs/hilfe`-Tests grün (de/en vollständig, ≤ 60 Zeilen je Seite); die Teilkassen-Seiten verlinken `finanzen-teilkasse`, der Dialog `finanzen-einrichten#teilkassen`.
12. `./scripts/check` grün; i18n-Test findet alle neuen Schlüssel in de und en; Manifest-Version `2026.11.17`, README nennt `GET /api/roles` und den Stand F3c-ii.

## Sicherheit & Datenschutz
- Der Server entscheidet (F3b); die Oberfläche blendet nur aus und ruft nichts ab, was die Routentabelle sperrt.
- `GET /api/roles` gibt nur ID und Namen, nie Inhaber; Antwort weder gespeichert noch geloggt, Query mit `gcTime: 0`. Nur mit `finanzen.einrichten`.
- Fail-closed: fehlendes `sub_cash` heißt „keine Kassen“, nie „alle“. Keine Rollen-Inhaber, `sub` oder Beträge in Logs.
- Testkern-Person und -Rolle sind erfunden und existieren nur im Testkern.

## Bedienung
Kein Assistent. Leer- und Fehlerzustände mit klarer Handlung („Erneut versuchen“, „Wende dich an den Kassenwart“). Dialog auf 360 px als Vollbild-Liste, Kontrollkästchen mit mindestens 48 px Zielfläche; Hilfe-Links an Kontenzeile und Teilkassen-Seiten.

## Vorbild
hitobito: Rolle plus Ebene bestimmt die sichtbaren Daten; die Oberfläche zeigt nur, was die Rolle erlaubt, und erklärt fehlende Bereiche.

## Später
Rechte im Rollenverzeichnis des Kerns (dann Kennzeichen „Rolle enthält finanzen.teilkasse“); Abgabe der Teilkasse an die Hauptkasse mit Freigabe; Prüfseite (F4b) zeigt `SCOPE_CHANGED`.
