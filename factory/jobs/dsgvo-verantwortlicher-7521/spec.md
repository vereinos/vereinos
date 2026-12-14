# DSGVO: Angaben zum Verantwortlichen im Verarbeitungsverzeichnis

## Ziel
Das Verarbeitungsverzeichnis (#25) zeigt im Kopf bisher nur den Vereinsnamen; Anschrift, Vertretung und Datenschutzbeauftragter sind leere Zeilen, die der Vorstand von Hand ausfüllen muss (Art. 30 Abs. 1 lit. a DSGVO). Danach pflegt eine Person mit `core.privacy.manage` diese Angaben einmal im Kern, sie stehen in Seite, Markdown und JSON. Fehlende Angaben werden benannt (Codeberg-Issue #44).

## Umfang
- **Migration `core/internal/store/migrations/0030_privacy_controller.sql`:** Tabelle `privacy_controller` mit genau einer Zeile (`id = 1`, Muster wie `club` in 0011: STRICT, Zeile in der Migration angelegt, Trigger gegen DELETE). Spalten: `address` (≤ 300 Zeichen, mehrzeilig), `representation` (≤ 300, Vorstand nach § 26 BGB, Freitext), `contact` (≤ 200, E-Mail/Telefon), `dpo_appointed` (`INTEGER NULL`: NULL = noch nicht angegeben, 0 = keiner benannt, 1 = benannt), `dpo_contact` (≤ 300), `updated_at`. Leerer Text = nicht angegeben. Annahme: eigene Tabelle statt Spalten in `club`, weil `GET /api/v1/club` ohne Anmeldung lesbar ist und diese Angaben Namen von Personen enthalten.
- **Vereinsname wird nicht doppelt gespeichert:** er kommt weiter aus `club.name` (`Options.ClubName`); die Seite verweist zum Ändern auf die Vereinseinstellungen.
- **`core/internal/ropa/controller.go`:** `ControllerService` mit `Get` und `Update(ctx, by audit.Actor, ControllerSettings)`. Validierung wie `club.Update`: trimmen, gültiges UTF-8, keine Steuerzeichen außer Zeilenumbruch in `address`/`representation`/`dpo_contact`, Längen; `dpo_contact` Pflicht, wenn `dpo_appointed = 1`, und wird bei 0 geleert. `ValidationError` mit Feld-Codes ohne Werte. Eine echte Änderung schreibt in derselben Transaktion einen Prüfprotokolleintrag `privacy.controller_update`, Ziel `privacy_controller`, `Details{"fields": "address,contact"}` – nie Werte. Unveränderte Speicherung schreibt nichts.
- **API in `core/internal/ropa/http.go` (oder eigener Handler im Paket):** `GET /api/v1/privacy/controller` und `PUT /api/v1/privacy/controller` (JSON `{address, representation, contact, dpo_appointed: null|false|true, dpo_contact}`), beide mit `core.privacy.manage`, `Cache-Control: no-store`, Body-Grenze 16 KiB, 400 mit `{"error":"invalid","fields":{…}}`.
- **Register:** `Controller` bekommt `address`, `representation`, `contact`, `dpo_appointed`, `dpo_contact` und `missing` (Liste der Schlüssel aus `club_name`, `address`, `representation`, `contact`, `dpo`; `dpo` fehlt nur, wenn `dpo_appointed` NULL ist). `ropa.Options` erhält `Controller func(ctx) (ControllerSettings, error)`; Verdrahtung in `core/cmd/vos-core/records_wiring.go` und `main.go`.
- **Markdown (`markdown.go`):** Kopf mit allen Angaben; fehlende als leere Zeile wie bisher; bei `dpo_appointed = 0` der Text „Kein Datenschutzbeauftragter benannt“ / „No data protection officer designated“.
- **Oberfläche `web/app/src/pages/admin-records.tsx` + `lib/records.ts`:** Kopf zeigt gespeicherte Werte (mehrzeilig erhalten, `wrap-anywhere`), fehlende weiter als `BlankLine`. Der bisherige Hinweis „fillTitle/fillText“ wird ersetzt: fehlt etwas, Hinweis mit Liste der fehlenden Angaben und Knopf „Angaben ergänzen“; sonst Knopf „Angaben bearbeiten“. Knopf öffnet Formular (Dialog aus `web/ui`) mit den Feldern und einer Auswahl „Datenschutzbeauftragter: benannt / nicht benannt“; „Speichern“ und „Abbrechen“; Feldfehler aus den Codes. Nach dem Speichern lädt die Seite das Register neu. Formular und Knöpfe nicht im Druck.
- **Kern-Verarbeitung `core/internal/records/records.go`:** neuer Eintrag „Angaben zum Verantwortlichen“ (Betroffene: Vorstandsmitglieder, Datenschutzbeauftragter; Zweck: Art. 30 Abs. 1 lit. a; Rechtsgrundlage Art. 6 Abs. 1 lit. c; Löschung: Überschreiben bei Änderung, alte Werte nur noch in Sicherungen bis zu deren Ablauf).
- **i18n:** neue Schlüssel unter `records.controller.*` in `locales/de.json` und `en.json`.
- **Doku:** `docs/datenschutz/verzeichnis.md` (Zeile lit. a, JSON-Format, „Später“-Punkt streichen), Hilfe-Abschnitt zur Seite.

## Nicht im Umfang
- Mehrere Vertreter als strukturierte Liste oder Verknüpfung mit Mitgliedern/Rollen (Freitext reicht).
- Anzeige der Angaben in Datenschutzerklärung, Impressum oder Auskunftsschreiben.
- Felder im Einrichtungsassistenten.
- Versionierung früherer Stände.

## Akzeptanzkriterien
1. Nach Migration 0030 existiert genau eine Zeile; DELETE schlägt fehl; Migrationstest in `store` grün.
2. `GET`/`PUT /api/v1/privacy/controller` ohne Anmeldung → 401, ohne `core.privacy.manage` → 403, mit Recht → 200 (Test in `ropa/http_test.go`).
3. `PUT` mit zu langen Feldern, Steuerzeichen oder `dpo_appointed=true` ohne `dpo_contact` → 400 mit Feld-Codes, Antwort enthält keine eingegebenen Werte (tabellengetriebener Test).
4. Eine Änderung schreibt genau einen Prüfprotokolleintrag `privacy.controller_update` mit geänderten Feldnamen ohne Werte; erneutes Speichern derselben Werte schreibt keinen (Test).
5. `GET /api/v1/privacy/records` liefert die gespeicherten Angaben und `missing`; bei frischer Installation mit gesetztem Vereinsnamen ist `missing = ["address","representation","contact","dpo"]` (Test).
6. Markdown enthält die Angaben in de und en; fehlende als leere Zeile; `dpo_appointed=false` ergibt den Satz „nicht benannt“ (Test in `markdown_test.go`).
7. Seite: ohne Angaben sind Hinweis und „Angaben ergänzen“ sichtbar; nach Ausfüllen und Speichern zeigt der Kopf die Werte und der Hinweis verschwindet (vitest in `admin-records.test.tsx`).
8. Alle neuen Texte existieren in de und en (`i18n.test.tsx`); `./scripts/check` grün; `./scripts/browsercheck --core` für die Seite ohne neue Befunde (360 px, hell/dunkel, axe).

## Sicherheit & Datenschutz
- Lesen und Schreiben nur mit `core.privacy.manage`; nicht über die öffentliche Club-API.
- Personenbezogen: Namen und Kontakte von Vorstand und DSB. Nie in Logs, im Prüfprotokoll nur Feldnamen. Zweck und Löschfrist im Kern-Eintrag in `records.go` (Überschreiben bei Änderung).
- Nicht Teil der Mitglieder-Auskunft/Löschung (`dataexport`/`erasure`), weil nicht mit einem Mitglied verknüpft; Annahme dokumentiert im Kern-Eintrag. Modulgrenze unberührt: Module sehen die Angaben nicht.

## Bedienung
Kein Assistent, sondern ein Formular auf der vorhandenen Seite, nur auf Knopfdruck; „Abbrechen“ schließt ohne Speichern, der Hinweis bleibt dann einfach stehen (entspricht „Später“). Alle Texte über i18n (de + en), Material-3-Tokens aus `web/ui`, Fehlermeldungen je Feld mit `aria-describedby`.

## Vorbild
hitobito/OpenJVerein: Vereinsstammdaten (Anschrift, Vorstand) einmal zentral gepflegt und in Ausgaben eingesetzt – wir übernehmen „einmal speichern, überall einsetzen“, aber nur für das Verzeichnis.

## Später
- Dieselben Angaben in Datenschutzhinweisen, Auskunfts- und Löschbestätigungen sowie Impressum der öffentlichen Seite verwenden.
- Abschnitt „Verantwortlicher“ als optionaler Schritt im Einrichtungsassistenten (mit „Später“/„Jetzt nicht“).
- Vertretung aus Rollen (Vorstand) vorschlagen.
