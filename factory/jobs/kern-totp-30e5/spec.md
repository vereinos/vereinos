# Kern: TOTP, mehrere Passkeys je Konto, Wiederherstellung mit `vos-core recover` (#36)

## Ziel
Nach #5 hat ein Konto genau einen Passkey. Geht dieser verloren, kommt der Admin nicht mehr hinein, und es gibt keinen zweiten Faktor außer dem Passkey. Nach diesem Job kann jedes Konto mehrere Passkeys und eine Authenticator-App (TOTP) verwalten. Heikle Änderungen brauchen eine frische Bestätigung. Wer lokalen Zugriff auf den Server hat, erzeugt mit `vos-core recover` einen Einmal-Link für einen neuen Passkey. Voraussetzung: #5 ist in `main`, der Builder holt `main` herein.

## Umfang
**Annahme TOTP bei der Anmeldung:** Ein Passkey mit Benutzerverifikation ist schon zwei Faktoren. TOTP ist laut Architektur §3 ein *zweiter* Faktor. Einen ersten Faktor außer dem Passkey (Passwort, E-Mail-Link, externe Anbieter #6) gibt es noch nicht. „Nur TOTP“ als Anmeldung wäre ein einziger Faktor mit 6 Ziffern, für Admins zu schwach. Deshalb gilt in diesem Job: TOTP wird eingerichtet, zählt als zweiter Faktor (für #37) und dient zur **Bestätigung heikler Aktionen**. Der Anmeldeschritt „zweiter Faktor nach dem ersten“ kommt mit dem ersten Nicht-Passkey-Anmeldeweg (siehe Später). Den Rückfall bei verlorenem Passkey decken ein weiterer Passkey und `recover` ab.

- **Migration `0006_factors.sql`** (STRICT, Zweck-Kommentar je Spalte wie in 0005):
  - `totp(account_id PK FK→accounts CASCADE, secret_enc BLOB, last_step INTEGER, created_at, last_used_at)`
  - `passkeys` + `name TEXT NOT NULL DEFAULT '' CHECK(length ≤ 64)`
  - `sessions` + `verified_at` (Zeitpunkt der letzten Bestätigung; bestehende Zeilen bekommen `created_at`)
  - `recovery_tokens(token_hash BLOB PK len 32, account_id FK CASCADE UNIQUE, created_at, expires_at)`
- **`auth/totp.go`** (nur Standardbibliothek): RFC 6238 mit HMAC-SHA-1, 6 Stellen, 30 s, Geheimnis 20 Byte aus `crypto/rand`, Base32 ohne Padding. Toleranz ±1 Zeitschritt, Vergleich in konstanter Zeit.
  - **Wiederverwendung:** Ein Code gilt nur, wenn sein Zeitschritt größer als `last_step` ist (atomar per `UPDATE … WHERE last_step < ?`).
  - **Sperre je Konto im Speicher:** Nach 5 Fehlversuchen in 15 min werden 15 min lang alle Codes abgelehnt (429 `totp_locked`). Das IP-Rate-Limit aus #5 gilt zusätzlich.
  - URI: `otpauth://totp/<Aussteller>:<display_name>?secret=…&issuer=<Aussteller>&algorithm=SHA1&digits=6&period=30` mit Aussteller `VereinOS (<Host aus public_url>)`. So lassen sich Test- und Produktionsinstanz in der App unterscheiden.
- **Schlüssel `auth/keys.go`:** `<data_dir>/core.key` mit 32 Byte. Fehlt die Datei, wird sie beim Start angelegt (`O_EXCL`, Rechte 0600). Hat sie unter Unix eine falsche Größe oder Rechte, die mehr als 0600 erlauben, bricht der Start mit Exit-Code 2 ab.
  - TOTP-Schlüssel = HKDF-SHA256(core.key, info `vereinos totp v1`). AES-256-GCM, 12-Byte-Nonce, AAD = Konto-ID.
  - Begründung: Eine Kopie der DB (Support, Fehlerbericht) enthält dann kein nutzbares Geheimnis. Vorbild ist Forgejos `SECRET_KEY`.
  - Lässt sich ein Geheimnis nicht entschlüsseln, schlägt die Prüfung geschlossen fehl, und es gibt eine einmalige Warnung ohne Code.
- **Frische Bestätigung (Sudo-Modus):** `ReauthWindow = 10 min` ab `verified_at`. Die Passkey-Anmeldung setzt `verified_at`.
  - Heikle Endpunkte antworten sonst mit 403 `reauth_required`.
  - `POST /reauth/begin|finish` nutzt einen Passkey desselben Kontos (`allowCredentials` = eigene Passkeys). `POST /reauth/totp {code}` nutzt TOTP.
- **Endpunkte** unter `/api/v1/auth` (Regeln aus #5: JSON, `no-store`, Origin-Prüfung, 16 KiB). „Frisch“ = nur mit frischer Bestätigung.
  - `GET /passkeys` liefert `[{id: base64url(credential_id), name, created_at, last_used_at, synced}]`.
  - `POST /passkeys/begin|finish {ceremony, credential, name?}` (frisch, `excludeCredentials`, höchstens 20 je Konto, sonst 409).
  - `PATCH /passkeys/{id} {name}` (Prüfung wie `display_name`, leer erlaubt). `DELETE /passkeys/{id}` (frisch). Ist es der letzte Passkey, kommt 409 `last_passkey`; Prüfung und Löschen laufen in einer Transaktion. Solange der Passkey der einzige Anmeldeweg ist, schützt diese Regel vor dem Aussperren. Die Regel steht zentral in `canRemove`, damit sie später „letzter Faktor“ heißen kann.
  - `POST /totp/begin` (frisch) liefert `{ceremony, secret, uri, qr:{size, modules}}`. Die Zeremonie gilt 10 min. Hat das Konto schon TOTP, kommt 409.
  - `POST /totp/finish {ceremony, code}` speichert erst, wenn der Code passt. `DELETE /totp` (frisch).
  - `GET /status` bekommt zusätzlich `account.factors:{passkeys, totp}`. Neu ist `Service.Factors(ctx, id)` für #37.
- **QR-Code:** wird im Server mit `rsc.io/qr` erzeugt (neue Abhängigkeit, BSD-3, reines Go, ohne eigene Abhängigkeiten). Die Antwort enthält die Modulmatrix als Bitfeld. React zeichnet sie als `<svg>`.
  - Es gibt keinen externen Dienst. Das Geheimnis verlässt den Server nur in dieser einen Antwort.
- **`vos-core recover [--account <id>]`** (Unterbefehl in `core/cmd/vos-core`) liest dieselbe Konfiguration.
  - Fehlt `core.db`, bricht der Befehl ab und legt keine Datei an.
  - Unter Unix gilt: Die effektive UID muss der Eigentümer von `core.db` sein. Sonst Exit-Code 2 mit dem Hinweis `sudo -u <Eigentümer> vos-core recover` (damit -wal/-shm nicht root gehören).
  - Bei genau einem Konto wird dieses genommen. Bei mehreren listet der Befehl `id, display_name, created_at`, die Zahl der Passkeys und TOTP ja/nein auf und endet mit Exit-Code 1.
  - Token: 32 Byte. In der DB steht nur SHA-256 davon, gültig 30 min. Ein neues Token ersetzt das alte desselben Kontos.
  - Ausgabe nur auf stdout (nie slog/Journal): `<public_url>/wiederherstellen#<token>`. Das Token steht im Fragment und landet so weder in Logs noch im Referer.
  - Läuft der Server nicht, gilt der Link ab seinem Start, weil das Token in der DB liegt.
- **`POST /recover/begin {token}`** liefert die Erstellungsoptionen für dieses Konto. **`/recover/finish {ceremony, credential, name?}`** macht in einer Transaktion Folgendes:
  - Token prüfen und löschen.
  - Passkey anlegen.
  - **Alle** Sitzungen des Kontos löschen.
  - Neue Sitzung mit `verified_at = now` anlegen.
  - `purgeLoop` löscht abgelaufene Tokens.
- **Prüfprotokoll** (Schema aus #5): `auth.passkey_add`, `auth.passkey_remove`, `auth.totp_add`, `auth.totp_remove`, `auth.reauth`, `auth.reauth_failed` (`reason`: `totp_invalid`, `totp_replay`, `totp_locked`, `verification`), `auth.recover_issued` (Akteur `system/cli`), `auth.recover_used`. Umbenennen wird nicht protokolliert.
- **Oberfläche `web/app`:**
  - Seite `/konto/sicherheit`, erreichbar über das Einstellungsmenü unter „Konto“.
  - Bestätigungsdialog bei 403 `reauth_required`: Passkey oder Code; danach wird die Aktion wiederholt.
  - TOTP-Dialog in zwei Schritten.
  - Seite `/wiederherstellen`.
  - Dialoge mit nativem `<dialog>`/`showModal()`, ohne neue npm-Abhängigkeit.
- **Doku:** `docs/datenschutz/anmeldung.md` ergänzen. `docs/konfiguration.md` bekommt die Abschnitte „core.key und Backup“ (Verlust → TOTP neu einrichten; Passkeys sind nicht betroffen) und „Zugang wiederherstellen“.

## Nicht im Umfang
TOTP als Anmeldeschritt, Wiederherstellungscodes, Zurücksetzen der Faktoren anderer Konten durch einen Admin, Schonfrist und Onboarding (#37), weitere Konten, Konto löschen, Conditional UI, QR-Code im Terminal, `core.key` an anderem Ort bzw. über systemd-credentials, Sitzungsliste in der Oberfläche.

**Wiederherstellungscodes, bewusst nicht:** Heute gibt es nur Admin-Konten, und deren Inhaber hat Serverzugriff. `recover` ist stärker (lokaler Zugriff), wird protokolliert und kann nicht als Zettel verloren gehen. Mehrere Passkeys verringern den Bedarf zusätzlich. Neu zu prüfen ist das bei Mitgliederkonten oder gehosteten Instanzen ohne Shell (siehe Später).

## Akzeptanzkriterien
1. `./scripts/check` ist grün. 0006 läuft auf einer leeren DB und auf einer DB mit Stand 0005 mit Daten (Test aus #5). Bestehende Passkeys haben danach `name=''`, Sitzungen haben `verified_at=created_at`.
2. TOTP-Kern (tabellengetrieben): RFC-6238-Vektoren aus Anhang B für SHA-1 (8 Stellen, z. B. T=59 → `94287082`) und deren 6-stellige Kürzung (`287082`). Schritte −1, 0 und +1 werden angenommen, ±2 abgelehnt. Ein Code desselben oder eines älteren Schritts als `last_step` wird abgelehnt (`totp_replay`), auch bei zwei gleichzeitigen Anfragen (genau eine gewinnt).
3. Der 6. falsche Code in 15 min ergibt 429 `totp_locked`, auch wenn der Code richtig ist. Nach 15 min (Uhr per `Now`) geht es wieder.
4. Einrichten: `totp/begin` ohne frische Bestätigung ergibt 403. Mit Bestätigung enthält die URI genau die genannten Parameter, und das `secret` dekodiert zu 20 Byte. Ein falscher Code bei `finish` speichert nichts. Mit richtigem Code gibt es eine Zeile, deren `secret_enc` die Klartext-Bytes nicht enthält. Dazu kommt `auth.totp_add`. Ein zweites `begin` ergibt 409. `DELETE /totp` (frisch) entfernt TOTP und schreibt `auth.totp_remove`.
5. `core.key`: Fehlt die Datei, wird sie mit 0600 angelegt. 0644 oder falsche Größe ergeben Exit-Code 2 mit Meldung. Mit einem anderen Schlüssel schlägt die TOTP-Prüfung fehl, ohne Panic.
6. Passkeys (zweiter virtueller Authenticator aus `authtest`): Hinzufügen setzt `excludeCredentials`. Der 21. Passkey ergibt 409. Umbenennen prüft den Namen. Ein fremder Passkey ergibt 404. Den letzten Passkey zu löschen ergibt 409 `last_passkey`. Zwei gleichzeitige DELETE auf die letzten beiden lassen genau einen übrig. Anmelden mit dem zweiten Passkey funktioniert.
7. Bestätigung: Ist `verified_at` älter als 10 min, antworten alle frischen Endpunkte mit 403 `reauth_required`, nicht-frische nicht. Nach `reauth/finish` mit eigenem Passkey oder `reauth/totp` mit gültigem Code geht es wieder. Ein Passkey eines anderen Kontos ergibt 401 und `auth.reauth_failed`.
8. `recover` (Test in `core/cmd/vos-core` mit injizierbarer UID und Uhr):
   - Bei einem Konto wird der Link ausgegeben, und in der DB steht nur der Hash.
   - Bei mehreren Konten ohne `--account` gibt es die Liste und Exit-Code 1. Ohne DB gibt es einen Fehler und es entsteht keine Datei. Bei fremder UID gibt es Exit-Code 2.
   - Ein zweiter Aufruf macht den ersten Link ungültig. `auth.recover_issued` steht im Protokoll.
9. Wiederherstellung im Web: Mit gültigem Token ist der neue Passkey angelegt, das Token gelöscht und alte Sitzungen sind ungültig. Die neue Sitzung ist frisch, `auth.recover_used` steht im Protokoll. Ein wiederverwendetes, abgelaufenes oder falsches Token ergibt 401. `PurgeExpired` löscht abgelaufene Tokens.
10. `GET /status` liefert `factors` richtig für die Fälle (1 Passkey, ohne TOTP) und (2 Passkeys, mit TOTP).
11. vitest:
    - Die Sicherheitsseite listet, benennt um und entfernt (Bestätigungsdialog). Beim letzten Passkey ist Entfernen deaktiviert, mit sichtbarer Begründung.
    - Der TOTP-Dialog zeigt das QR-SVG (`role="img"`, `aria-label`) und das gruppierte Geheimnis als Text. Ein falscher Code wird per `aria-live` angesagt.
    - Bei 403 öffnet sich der Bestätigungsdialog und die Aktion wird wiederholt.
    - `/wiederherstellen` liest das Fragment und entfernt es per `history.replaceState`.
    - de/en sind vollständig, es gibt keine festen Farben, der Fokusring ist sichtbar.
12. Manuell (Reviewer bzw. Mensch): Der QR-Code einer lokalen Instanz lässt sich mit Aegis und mit Google oder Microsoft Authenticator scannen, und der erzeugte Code wird angenommen. In der App erscheint der Aussteller `VereinOS (localhost)`.

## Sicherheit & Datenschutz
- **Geheimnisse:** TOTP-Geheimnis, Codes, URIs und Tokens erscheinen nie in Logs oder im Prüfprotokoll. Das Geheimnis wird nur einmal ausgeliefert (bei `totp/begin`), nicht erneut anzeigbar. `core.key` wird nie geloggt und nicht in Git abgelegt.
- **Grenze der Verschlüsselung:** Wer Server und Datenverzeichnis kompromittiert, hat auch den Schlüssel. Die Verschlüsselung schützt DB-Kopien, nicht den laufenden Host. Das steht so in der Doku.
- **Rechte:** Jedes Konto verwaltet nur die eigenen Faktoren; fremde IDs ergeben 404. `recover` setzt lokalen Zugriff als Dienstnutzer voraus und wird protokolliert. Nach einer Wiederherstellung sind alle alten Sitzungen beendet. Die Oberfläche weist darauf hin, verlorene Passkeys zu entfernen.
- **Datenarten und Fristen:**
  - TOTP-Geheimnis: bis zum Entfernen bzw. bis zur Kontolöschung (CASCADE).
  - Passkey-Name: selbst gewählt; Hinweis „kein Klarname nötig“.
  - `verified_at`: wie die Sitzung.
  - Recovery-Tokens: höchstens 30 min, beim Einlösen gelöscht.
  - Sperrzähler: nur im Speicher.
- **Modulgrenzen:** Module sehen keine Faktoren. `Factors` ist nur im Kern erreichbar.

## Bedienung
- **`/konto/sicherheit`** mit zwei Karten (M3-Tokens aus `web/ui`, Texte `auth.security.*` in de und en):
  - **Passkeys:** Name (leer → „Passkey vom <Datum>“), erstellt, zuletzt genutzt, Kennzeichen „synchronisiert“. Aktionen: Umbenennen, Entfernen, „Passkey hinzufügen“.
  - **Authenticator-App:** Einrichten oder Entfernen.
- **TOTP-Dialog:**
  - Schritt 1: QR-Code auf hellem Grund über eigene Tokens `--vos-qr-fg/--vos-qr-bg` (auch im Dunkelmodus, damit jede App ihn liest). Darunter „Kann nicht scannen?“ mit dem Geheimnis in 4er-Gruppen und „Kopieren“.
  - Schritt 2: Code-Feld (`inputmode="numeric"`, `autocomplete="one-time-code"`).
  - Abbrechen jederzeit möglich. „Später“ und „Jetzt nicht“ gehören zum Onboarding-Assistenten #37, nicht zu diesem Dialog auf der Einstellungsseite.
- **Bestätigungsdialog:** „Mit Passkey bestätigen“ und, falls eingerichtet, ein Code-Feld.
- **`/wiederherstellen`:** Erklärung, Namensfeld und „Neuen Passkey erstellen“. Nach Erfolg geht es weiter zur Sicherheitsseite mit dem Hinweis, alte Passkeys zu prüfen. Bei ungültigem Link steht dort der Befehl für einen neuen Link.
- Fokus beim Öffnen auf die Überschrift bzw. den Dialog, beim Schließen zurück zum Auslöser. Alles per Tastatur bedienbar, Ergebnisse über `aria-live`, WCAG 2.2 AA.

## Vorbild
- **Forgejo/Gitea:** TOTP (RFC 6238, SHA-1/6/30) mit Geheimnis per `SECRET_KEY` und AES-GCM verschlüsselt, Schutz gegen Wiederverwendung über den zuletzt genutzten Code, benannte WebAuthn-Schlüssel je Konto, Admin-CLI für Notfälle. Wir übernehmen das ohne `pquerna/otp`, weil TOTP mit der Standardbibliothek ca. 60 Zeilen sind und gegen die RFC-Vektoren getestet werden.
- **Authelia:** Standardwerte SHA1/6/30 mit Toleranz 1 (Kompatibilität mit allen Apps), Speicher-Verschlüsselungsschlüssel, Einmal-Bestätigung vor dem Registrieren neuer Geräte → unser Recover-Link.
- **GitHub „sudo mode“:** zeitlich begrenzte Bestätigung vor heiklen Kontoänderungen.
- **QR-Bibliothek:** verworfen wurde `uqr` (npm, MIT, ohne Abhängigkeiten), weil der Server-Weg bleibt und das Bundle klein hält; ebenso Eigenbau (Reed-Solomon und Masken, fehleranfällig).

## Später
- Anmeldeschritt „zweiter Faktor“ (Passkey oder TOTP) nach einem ersten Faktor (Passwort/E-Mail für Mitglieder, externe Anbieter #6). `canRemove` wird dann zu „letzter zweiter Faktor“.
- Schonfrist von 10 Anmeldungen, Onboarding-Hinweise, Zwang für Admins (#37) auf Basis von `Factors`.
- Admin setzt die Faktoren eines anderen Kontos zurück (mit Protokoll). Danach Wiederherstellungscodes für gehostete Instanzen neu bewerten.
- Bestätigung als Step-up für das Web-Terminal (#21) auf Basis von `verified_at`.
- `recover --qr` (Link als QR-Code im Terminal), `core.key` über systemd-credentials, Schlüsselrotation.
