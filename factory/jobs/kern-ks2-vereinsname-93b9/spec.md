# Kern K-S2: Vereinsname für Module (GET /api/v1/module/club) – erster Nutzer: Druckblätter der Kasse

## Ziel
Seit F4c-iii blendet der Druck Leiste und Menü aus. Seitdem trägt kein Blatt der Vereinskasse mehr den Vereinsnamen, weder der Abschlussnachweis noch Kassenbericht, Jahresübersicht, Prüfbericht oder Tagesblatt. Module kennen den Namen nur, wenn er in ihren Einstellungen doppelt gepflegt wird (spenden, beitraege). Nach diesem Job holt ein Modul den Namen über eine kleine Route des Rückwegs beim Kern, und die Kasse druckt ihn auf alle Blätter.

## Umfang
- **Entscheidung Weg (b):** Neue Modul-API `GET /api/v1/module/club` nur auf dem Rückweg (`VOS_CORE_URL`). Antwort: `{"name":"TSV Musterstadt e. V."}`, Vertrag `sdk/contracts/vos-club.v1.json` (`name`: String mit 0–100 Zeichen, `additionalProperties: false`). Solange der Verein keinen Namen hat, kommt `""`.
  - Verworfen **(a) Feld in `GET /api/v1/topbar`:** Die Antwort lebt nur im Browser. Ein Modul käme an sie nur über ein neues Leisten-Ereignis oder eine Eigenschaft, und die Server-Druckseiten, also die wichtigeren Blätter, bekämen nichts.
  - Verworfen **(c) Kern setzt den Namen beim Ausliefern:** Der Ingress müsste HTML von Modulen umschreiben. Das ist ein großer Eingriff in einen Sicherheitsweg und ein Vertrag ohne Schema.
- **Keine neue Berechtigung:** Jedes installierte Modul mit gültigem Client (HTTP Basic, wie `structdir`/`roledir`) bekommt den Namen. Der Name ist heute schon öffentlich: `GET /api/v1/club` ohne Anmeldung, die Anmeldeseite, Einladungs- und Modul-Mails. Er ist eine Organisationsangabe (`core/internal/club`, `docs/verein.md`). Daraus folgt: kein Zustimmungsdialog, keine Mindest-Kernversion, `packaging/catalog-floor` bleibt unverändert.
- **Nur der Name.** Farbe und `guests_enabled` gibt die Route nicht heraus. Eine Anschrift des Vereins führt der Kern gar nicht (`club.Club` = Name, Farbe, Gäste). Die Anschrift des Verantwortlichen im Verzeichnis gehört zum Datenschutz-Werkzeug und wird nicht weitergegeben.
- **Kern:** Handler in `core/internal/club` (neue Datei `module.go`, `ModulePath`). Er liest `Service.Get`, authentifiziert über das vorhandene Interface `Clients` aus `oidc` und liefert starkes `ETag` mit `304`, `Cache-Control: private, no-cache` und `405` mit `Allow: GET, HEAD`. Ein Query-Parameter ergibt `400 invalid_request`, ohne gültigen Client gibt es `401 invalid_client`. Eingehängt wird er nur in `newBackHandler` (`core/cmd/vos-core/backchannel.go`, `backRoutes.club`), nicht im Haupt-Handler. Einzelne Abrufe protokolliert der Kern nicht, und er loggt weder Name noch Client-Secret. **Keine Migration** (höchste bleibt 0053).
- **Testkern:** `core/cmd/vos-testcore` antwortet auf `GET /api/v1/module/club` über `tc.backChannel` mit festem Namen „Musterverein Testhausen e. V.“.
- **Kasse (finanzen) als erster Nutzer, ohne Änderung an `permissions`:**
  - `internal/coredir`: `ClubName(ctx) string` mit Zeitlimit des vorhandenen Clients, Cache höchstens `MaxAge` (60 s) und `If-None-Match`.
  - Jeder Fehler ergibt `""`, also das Blatt ohne Namen: `404` (alter Kern), Zeitüberschreitung, falscher Vertrag. `404` landet nur im Debug-Log. Andere Fehler erzeugen höchstens eine Warnung je 10 Minuten, ohne Namen.
  - `internal/fakecore` bedient die Route, abschaltbar für den Test „alter Kern“.
- **Druckseiten:** `internal/printout`: Kassenbericht (`report.go`), Jahresübersicht (`overview.go`), Prüfbericht (`audit.go`) und Tagesblatt (`day.go`) bekommen das Feld `Club string`. Im `<header>` steht über der `<h1>` eine Zeile `<p class="club">`, HTML-escaped über `html/template`. Ist `Club` leer, fehlt das Element ganz, und die golden-Dateien bleiben bis auf den neuen Fall gleich. Die CSV-Ausgaben bleiben unverändert.
- **Abschlussnachweis:** `GET /api/me` liefert zusätzlich `clubName` (String, `""` ohne Namen). `web/finanzen/src/pages/closing.tsx` zeigt ihn nur im Druck (`hidden print:block`) über der Zeile „Gedruckt am“. Ohne Namen erscheint die Zeile nicht.
- Version der Kasse: nächste Kalenderversion (Image-Sprung). README/Hilfe sagen: „Vereinsname auf Ausdrucken ab Kern <erstes Release mit K-S2>, sonst ohne“.
- **Doku:**
  - `sdk/kern-erreichen.md`: Tabellenzeile und Abschnitt „Vereinsname“ mit Form, Fehlern, ETag und Datenschutz.
  - `docs/verein.md`: Absatz „Vereinsname für Module“.
  - `docs/architektur.md` Abschnitt 4: ein Spiegelpunkt, Wortlaut unter „Offene Fragen“.
  - `docs/datenschutz/verzeichnis.md` nur, wenn dort Datenflüsse des Kerns an Module aufgezählt sind.

## Nicht im Umfang
Die Zeile „Geprüft am / Unterschrift“ im Abschlussnachweis. Vorbelegen aus dem Kern in spenden und beitraege. Anschrift, Logo oder Farbe des Vereins für Module. Ein Feld in der Topbar-Antwort oder ein Leisten-Ereignis. Eine Berechtigung `core.club.read`. Änderungen an `GET /api/v1/club`.

## Akzeptanzkriterien
1. Tabellentest Handler: Mit gültigem Client und gesetztem Namen kommt `200` und `{"name":"…"}` (gültig gegen `vos-club.v1.json`). Ohne Namen kommt `{"name":""}`. `If-None-Match` mit dem ETag ergibt `304`. Nach `Service.Update` ändern sich ETag und Name. Ohne oder mit falschem Client: `401 invalid_client`. Mit Query: `400`. `POST`: `405` mit `Allow`.
2. Ein Modul, dessen Manifest weder `core.club.read` noch sonst eine `core.*`-Berechtigung hat, bekommt `200`. Es gibt also keine neue Berechtigung, und `vos module validate modules/*/module.json` bleibt unverändert grün.
3. Rückweg-Test (`backchannel_test.go`): `GET /api/v1/module/club` ist über den Rückweg erreichbar. Über den Haupt-Handler (öffentliche Adresse) kommt `404`. Die Antwort enthält weder Farbe noch `guests_enabled`.
4. `coredir`-Tabellentest gegen `fakecore`: Mit Route liefert `ClubName` den Namen, ein zweiter Aufruf innerhalb von 60 s geht nicht an den Kern. Bei `404`, `500`, Zeitüberschreitung, kaputtem JSON und einem Namen über 100 Zeichen kommt `""` ohne Panik.
5. golden-Tests `printout`: Alle vier Blätter mit `Club = "TSV <Muster> & Co"` zeigen die escaped Zeile über der Überschrift. Mit `Club = ""` ist die Ausgabe byteweise gleich dem Stand vor K-S2.
6. `api`-Test: `GET /api/me` enthält `clubName`, auch für eine Teilkasse. Bei altem Kern (fakecore ohne Route) ist der Wert `""`, und die Antwort ist trotzdem `200`. Vitest `closing`: Der Name steht im Druckbereich über „Gedruckt am“ und ist am Bildschirm nicht sichtbar. Ohne Namen gibt es kein leeres Element.
7. `./scripts/browsercheck --module finanzen` ist grün (360 px/Desktop, hell/dunkel, CSP, axe). Der Testkern liefert den Namen, und die Druckansicht des Abschlussnachweises zeigt ihn (Ablauf mit `emulateMedia print`). `--core` bleibt grün.
8. `./scripts/check` ist grün (`# skipped 0`). Die Doku aus „Umfang“ beschreibt Route, Vertrag, Fehlerverhalten, „keine Berechtigung, weil öffentlich“, Rückwärtsverträglichkeit und Datenschutz.

## Sicherheit & Datenschutz
- Der Vereinsname eines e. V. ist kein personenbezogenes Datum. Er kann eines sein, wenn ein Einzelunternehmer oder eine Person namensgebend ist. Auch dann ist er heute schon ohne Anmeldung öffentlich, eine neue Offenlegung entsteht also nicht. Datensparsam gibt die Route nur den Namen heraus.
- Nur auf dem Rückweg erreichbar, nur für authentifizierte Modul-Clients. Die Ratenbegrenzung des Rückwegs gilt. Der Kern speichert nichts Neues, es gibt keine neue Datenart und keine Löschfrist.
- Die Kasse hält den Namen nur im Speicher (≤ 60 s) und in der erzeugten Druckseite, nie in ihrer Datenbank. Darum braucht es keinen Eintrag unter `/vos/records`. Logs enthalten nie den Namen.
- **Rückwärtsverträglich:** Ein altes Modul mit neuem Kern ändert nichts. Ein neues Modul mit altem Kern bekommt `404` → Blatt ohne Namen, kein Fehler. Kein Manifest-Feld, keine Berechtigung → ein alter Kern nimmt das neue Manifest an, und die Kasse bleibt im signierten Katalog auch für Installationen ab `2026.11.14`.

## Bedienung
Es gibt keinen Assistenten. Die Kasse braucht keinen neuen sichtbaren Text, denn der Name kommt aus dem Kern. Gibt es ein Label für Screenreader im Druckbereich, steht es in i18n (de + en). Die Farbe der Druckzeile kommt aus den vorhandenen Druck-Tokens, es gibt keine feste Farbe.

## Vorbild
Home Assistant Supervisor: `GET /info` und `/core/info` liefern Add-ons allgemeine Angaben der Installation (Name, Ort) über die Supervisor-API mit dem Add-on-Token, ohne eigene Freigabe. Allgemeine Angaben zur Installation bekommt also jedes Add-on, Daten über Personen nur mit Recht. Wir übernehmen diese Trennung.

## Später
- **Finanzen F4c-v:** Zeile „Geprüft am ____ / Unterschrift ____“ (Kassenprüfer) unter dem Abschlussnachweis, nur im Druck (≤ 4 AK).
- **Spenden S-x / Beiträge B-x:** `club_name` in den Einstellungen (Zuwendungsbestätigung, Gläubigerangaben im Mandat) beim ersten Einrichten aus `GET /api/v1/module/club` vorbelegen, mit Hinweis bei Abweichung. Die Pflege im Modul bleibt, weil Bestätigung und Mandat den rechtlich genauen Namen brauchen.
- Anschrift des Vereins als Stammdatum des Kerns (K4) und dann eigene Berechtigung `core.club.address` mit Zustimmung und Mindest-Kernversion.

## Offene Fragen
Mensch-Prüfpunkt vor dem Build. Der Orchestrator fragt den Maintainer:
1. **Weg:** Darf ein Modul den Vereinsnamen über die neue Rückweg-Route `GET /api/v1/module/club` (Vertrag `vos-club.v1`, Feld `name`) holen statt über ein Feld in der Topbar-Antwort? *Empfehlung: ja.* Nur so bekommen auch die Server-Druckseiten den Namen, und der Browser-Vertrag der Leiste bleibt unberührt.
2. **Berechtigung und Umfang:** Bekommt jedes installierte Modul den Namen ohne neue Berechtigung, und zwar nur den Namen (keine Anschrift, keine Farbe)? *Empfehlung: ja.* Der Name ist schon ohne Anmeldung öffentlich. Eine Berechtigung `core.club.read` würde Zustimmung beim Update und eine Mindest-Kernversion erzwingen, und der Katalog würde die Kasse für alte Installationen weglassen. Das kostet viel und schützt nichts.
3. **Architektur-Absatz (Wortlaut, Abschnitt 4, neuer Spiegelpunkt):**
   > - **Vereinsname:** Jedes Modul mit Oberfläche liest über den Rückweg `GET /api/v1/module/club` den Namen des Vereins (`vos-club.v1`, nur `name`, leer, solange keiner gesetzt ist). Eine Berechtigung braucht es nicht, denn der Name ist ohnehin öffentlich (Anmeldeseite). Weitere Vereinsdaten (Anschrift, Farbe) gibt die Route nicht heraus. Ein Modul speichert den Namen nicht dauerhaft und kommt ohne ihn aus: Ein älterer Kern antwortet mit `404`, und das Modul zeigt dann keinen Namen ([Den Kern erreichen](../sdk/kern-erreichen.md#vereinsname)). Keine Migration.
