# Finanzen F3c-iii: Teilkasse mit „Kassenbuch ansehen“

## Ziel
Wer `finanzen.lesen` und eine Teilkasse hat, aber kein `finanzen.buchen` (z. B. Abteilungskassierer im Vorstand), sieht heute alles nur lesend. Buchen, Storno, Zählen und Entwürfe fehlen, obwohl der Server sie auf den eigenen Kassen erlaubt. Danach bietet die Oberfläche diese Aktionen genau auf den eigenen Kassen an. Alle anderen Konten bleiben lesbar, ohne Aktionen und mit kurzer Erklärung.

## Umfang
- **Server: wie er heute entscheidet (F3b, unverändert).** `api()` prüft zuerst das Recht der Route (`whole` → alle Konten). Fehlt es und hat die Route `partialFiltered`, gilt `subCashScope` (Konten der Rollen). Für die Mischform (lesen + teilkasse, ohne buchen) heißt das:
  - Alle Lese-Routen (`GET /api/accounts`, `/entries`, `/entries/{id}`, `/accounts/{id}/counts…`, `/restore`, Übersicht, Bericht, `GET …/closing`, `GET …/audit/report`) gelten vereinsweit.
  - `POST /api/entries`: `account_id` und bei Umbuchung auch `to_account_id` müssen im Bereich liegen, sonst `403`. Mit `draft_id` muss der Entwurf im Bereich liegen, sonst `404 draft_not_found`.
  - `POST /api/entries/{id}/reverse`: Liegt das Konto der Buchung oder bei einer Umbuchung ein Konto des Paars außerhalb des Bereichs, antwortet der Server `404 not_found`.
  - `GET/POST /api/accounts/{id}/count[s]` (Vorschau und Speichern, auch Tageslosung): fremdes Konto → `404`. Liste, Einzelansicht und Bericht der Zählungen sind Lese-Routen und gelten vereinsweit.
  - `GET /api/drafts`: nur Entwürfe eigener Konten. `GET/PUT/DELETE /api/drafts/{id}`: fremd → `404`. `POST`/`PUT` mit fremdem Konto → `403`.
  - Gesperrt (`403`) sind alle Routen von `abschliessen`, `bestaetigen`, `pruefen` und `einrichten`. Ohne Rolle oder bei leerem Bereich sind die Schreib-Routen gesperrt bzw. liefern leere Listen. Kern nicht erreichbar → `503 core_unavailable`.
  - `GET /api/me` liefert `sub_cash.account_ids` für jede Sitzung mit `finanzen.teilkasse`, also auch für die Mischform. Fehlt es, war der Kern nicht erreichbar. **Keine Server-Änderung nötig**, nur ein zusätzlicher Go-Test, der diesen Vertrag festhält.
- **Rechte im Client** (`lib/rights.ts`): `permissionsOf(rights, subCash?)` bekommt `sub_cash` aus `/api/me` (`usePermissions` reicht es weiter). Neu ist `bookAccounts: 'all' | string[]`:
  - `'all'` mit lesen + buchen;
  - `account_ids` für reine Teilkasse und Mischform;
  - `[]` ohne Teilkasse oder wenn `sub_cash` fehlt (fail-closed).
  - Dazu der Helfer `mayBook(accountId)` und `scoped` (Buchen nur über die Teilkasse).
  - `book` = `bookAccounts` ist `'all'` oder nicht leer. `subCash`, `access`, `close`, `confirm`, `audit` und `setup` bleiben unverändert. Die Mischform ist kein `subCash`: Übersicht, `/closing` und `/audit` bleiben wie mit lesen allein, nach den eigenen Rechten (Abschluss nur lesend, Prüfung „kein Zugriff“).
- **Kassenbuch** (`pages/ledger.tsx`): „Buchen“, „Kasse zählen“, Entwürfe und „Stornieren“ erscheinen nur, wenn `mayBook(account.id)` gilt. Auf fremden Konten steht bei `scoped` der kurze Hinweis „Diese Kasse führst du nicht – hier kannst du nur lesen“ mit Hilfe-Link `finanzen-teilkasse#mit-lesen`. Untertitel der Mischform: „Buchen kannst du nur auf deinen Kassen“.
- **Buchen** (`pages/book.tsx`): Die Auswahl für Konto und Gegenkonto enthält nur Konten mit `mayBook`. Ein fremdes `?account=` fällt auf die erste eigene Kasse zurück. Ein Entwurf mit fremdem Gegenkonto öffnet mit leerem Gegenkonto und einem Hinweis. `/book` ohne eigene Kasse zeigt `NoAccessPage`.
- **Zählen** (`pages/count.tsx`): Zur Auswahl stehen nur eigene Barkassen; ein fremdes `?account=` fällt zurück.
- **`sub_cash` fehlt in der Mischform:** Lesen geht weiter. Das Kassenbuch zeigt die Meldung „Deine Kassen lassen sich gerade nicht laden – Buchen geht gleich wieder“ mit „Erneut versuchen“ (lädt `/api/me`). Kein Buchen-Menüpunkt.
- **Storno einer Umbuchung (Mensch-Prüfpunkt vor Merge):** Die Oberfläche kennt das Konto der Gegenbuchung nicht (`transfer_pair_id` ist nur eine Paar-ID). Vorschlag wie bei der reinen Teilkasse: „Stornieren“ steht bei Umbuchungen auf eigenen Kassen. Der Storno-Dialog sagt bei `scoped`: „Eine Umbuchung kannst du nur stornieren, wenn du beide Kassen führst.“ Auf `404` folgt dort die Meldung „Die Gegenbuchung liegt auf einer Kasse, die du nicht führst – wende dich an den Kassenwart.“ Alternative: siehe „Später“.
- **Menü** (`lib/nav.ts`): „Buchen“ mit `needs: 'book'`, also nur mit mindestens einer eigenen Kasse.
- **Fake-Server** (`test/fake-server.ts`): Er bildet die Mischform nach – Lese-Routen vereinsweit, Schreib-, Zähl- und Entwurfs-Routen nach `subCash` gefiltert, wie F3b.
- **Testkern** (`core/cmd/vos-testcore`): neue erfundene Person „Lea Lindner“ (Cookie `lea`) mit Rechten aus dem neuen Flag `-mixed-rights`. Das Flag wird wie `-rights` gegen `provides.rights` geprüft; leer heißt keine Rechte. Lea ist neben Kai Inhaberin der Rolle `abteilungskasse`. `scripts/browsercheck --module finanzen` setzt `-mixed-rights finanzen.lesen,finanzen.teilkasse`. Neuer Ablauf `web/e2e/flows/finanzen/teilkasse-lesen.spec.ts`; `docs/browserpruefung.md` nennt Lea und den Ablauf. Kai und die anderen Abläufe bleiben unverändert.
- **Hilfe:** Abschnitt `#mit-lesen` in `docs/hilfe/{de,en}/finanzen-teilkasse.md` (≤ 60 Zeilen je Seite): Was man mit „Kassenbuch ansehen“ zusätzlich sieht und wo man bucht.
- **Texte:** de und en über i18n. Manifest-Version `2026.11.26`, README nennt den Stand F3c-iii. Keine Migration.

## Nicht im Umfang
Änderungen an der Routentabelle oder an Fachregeln. `finanzen.buchen` ohne `finanzen.lesen`. Konto der Gegenbuchung in der API. Abgabe an die Hauptkasse.

## Akzeptanzkriterien
1. Go-Test (`TestSubCashWithRead` erweitert): Lesen + Teilkasse ohne buchen bekommt von `GET /api/me` `sub_cash.account_ids` = [Barkasse]. `GET /api/drafts` liefert nur Entwürfe der Barkasse. Storno einer Bank-Buchung → `404`. Zählvorschau der Bank → `404`. `GET …/counts` der Bank → `200`. `TestPartialTable` bleibt unverändert grün.
2. Vitest `permissionsOf`: Tabelle über {lesen+buchen, lesen+teilkasse mit [K1], mit [], ohne `sub_cash`, nur teilkasse, lesen allein} → `bookAccounts`, `book` und `scoped` wie in „Umfang“. Lesen + buchen + teilkasse ergibt `'all'`.
3. Vitest Kassenbuch, Mischform mit [K1]: K1 zeigt „Buchen“, „Kasse zählen“, Entwürfe und „Stornieren“. Auf B1 fehlen alle vier, der Hinweis „nur lesen“ steht da, Buchungen und Endbestand von B1 bleiben sichtbar.
4. Vitest Buchen, Mischform: In Konto- und Gegenkonto-Auswahl steht nur K1 (bei [K1, K3] beide, Umbuchung K1→K3 ergibt `201`). `?account=B1` wählt K1. Ein Entwurf mit Gegenkonto B1 öffnet mit leerem Gegenkonto und Hinweis.
5. Vitest Zählen, Mischform: Zur Auswahl steht nur die eigene Barkasse. Speichern einer Tageslosung auf ihr ergibt `201`. Der Fake-Server zählt keinen Schreibaufruf auf fremde Konten.
6. Vitest Storno einer Umbuchung mit fremder Gegenbuchung: Der Dialog zeigt den Hinweis; die Server-Antwort `404` erscheint als Meldung „Gegenbuchung auf einer Kasse, die du nicht führst“.
7. Vitest: Mischform mit `[]` oder ohne `sub_cash` sieht kein „Buchen“ im Menü. `/book` und `/count` zeigen „kein Zugriff“. Ohne `sub_cash` steht im Kassenbuch die Meldung mit „Erneut versuchen“, die `/api/me` neu lädt.
8. Vitest Regression: Für die Mischform bleiben „Übersicht“, `/overview` und `/closing` lesend erreichbar, `/audit` zeigt „kein Zugriff“. Lesen + buchen und die reine Teilkasse verhalten sich wie bisher (bestehende Tests grün).
9. Testkern-Go-Test: Cookie `lea` meldet Lea mit genau `-mixed-rights` an. `abteilungskasse` enthält die `sub` von Kai und Lea. Ein Recht außerhalb von `provides.rights` lässt den Start scheitern. Der bestehende Test für Kai bleibt grün.
10. Browserprüfung `finanzen/teilkasse-lesen`:
    - Anna ordnet `S<slot>` der Rolle „Abteilungskasse“ zu.
    - Mit Cookie `lea` öffnet sich das Kassenbuch: K1 lesbar ohne „Buchen“ und mit Hinweis.
    - `S<slot>` → „Buchen“ → Einnahme ergibt die Nummer `S<slot>-…`; Gegenkonto-Auswahl ohne `K1`.
    - `/overview` ist sichtbar.
    - Geprüft bei 360 px und Desktop, hell und dunkel: axe ohne Befund, keine Konsolenfehler.
11. Hilfe: `docs/hilfe`-Tests grün (de/en vollständig, ≤ 60 Zeilen). Der Hinweis „nur lesen“ verlinkt auf `finanzen-teilkasse#mit-lesen`.
12. `./scripts/check` grün. Der i18n-Test findet alle neuen Schlüssel in de und en. Manifest `2026.11.26`, README mit Stand F3c-iii.

## Sicherheit & Datenschutz
- Der Server entscheidet weiter allein (F3b). Die Oberfläche blendet nur aus und bietet nie eine Schreibaktion auf einem Konto außerhalb von `sub_cash.account_ids` an. Ausnahme ist das Storno von Umbuchungen; der Server bleibt dort die Grenze (Prüfpunkt).
- Fail-closed: fehlendes `sub_cash` heißt „keine eigene Kasse“, nie „alle“. Lesen bleibt erlaubt, denn das gibt `finanzen.lesen` ohnehin.
- Keine neuen personenbezogenen Daten. `account_ids` sind keine Personendaten. Nichts in Logs.
- Lea ist erfunden und existiert nur im Testkern.

## Bedienung
Kein Assistent. Aktionen erscheinen je Konto. Fremde Konten bekommen statt deaktivierter Knöpfe einen kurzen Hinweis mit Hilfe-Link. Auf 360 px bleibt der Hinweis eine Zeile unter der Kontoauswahl. Alle Texte über i18n (de + en).

## Vorbild
hitobito: Leserechte auf Ebene, Schreibrechte nur in der eigenen Gruppe. Die Oberfläche zeigt Bearbeiten-Aktionen nur dort, wo die Rolle schreiben darf.

## Später
- Die API liefert das Konto der Gegenbuchung, z. B. `pair_account_id` in `GET /api/entries`. Dann erscheint „Stornieren“ bei Umbuchungen nur, wenn beide Konten eigene sind.
- `finanzen.buchen` ohne `finanzen.lesen` als eigene Form.
- Abgabe der Teilkasse an die Hauptkasse.
