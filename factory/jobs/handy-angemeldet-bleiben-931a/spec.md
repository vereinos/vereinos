# Auf diesem Gerät angemeldet bleiben (Teil 1: Geräte-Sitzung, Geräteliste)

## Ziel
Auf dem Handy muss man sich heute spätestens nach 2 Stunden Pause oder 12 Stunden neu anmelden (`IdleTimeout`/`AbsoluteTimeout` in `core/internal/auth/auth.go`). Danach wählt man bei der Anmeldung mit Passkey „Auf diesem Gerät angemeldet bleiben“ und bleibt 90 Tage ab der letzten Nutzung angemeldet. Heikle Aktionen verlangen weiter eine frische Bestätigung. Unter *Sicherheit* sieht man seine Geräte und kann sie einzeln oder überall abmelden.

## Umfang
- **Migration `core/internal/store/migrations/0041_device_sessions.sql`** (höchste vorhandene ist 0040): `sessions` bekommt `remember INTEGER NOT NULL DEFAULT 0 CHECK (remember IN (0,1))`, `device_name TEXT NOT NULL DEFAULT ''` (≤ 64 Zeichen), `prev_token_hash BLOB` (NULL oder 32 Byte), `prev_valid_until TEXT NOT NULL DEFAULT ''`, `rotated_at TEXT NOT NULL DEFAULT ''`. Bestehende Sitzungen bleiben normale Sitzungen.
- **Fristen (`auth.go`)**: neue Konstanten `DeviceIdleTimeout = 90 Tage` (rollierend ab `last_seen_at`), `DeviceAdminIdleTimeout = 30 Tage` (E2), `DeviceMaxSinceConfirm = 180 Tage` ab `verified_at` (E1), `DeviceRotateInterval = 24 h`, `prevTokenGrace = 2 min`. Für `remember=1` gilt `expires_at = verified_at + 180 Tage`; jede erfolgreiche Bestätigung (Reauth) setzt beide neu. `valid()` unterscheidet nach `remember`; normale Sitzungen bleiben bei 2 h/12 h. Admin-Prüfung nur, wenn `last_seen_at` älter als 30 Tage ist (vorhandene effektive Admin-Abfrage), damit kein Mehraufwand je Anfrage entsteht.
- **Anmeldung**: `POST /api/v1/auth/login/finish` nimmt optional `"remember": true`. Nur dieser Weg (Passkey) erzeugt eine Geräte-Sitzung; Einrichtung, Einladung, Wiederherstellung, externe Anbieter und CLI bleiben normale Sitzungen. Die Anmeldung erzeugt immer ein neues Token. Ein bei der Anmeldung mitgeschicktes altes Sitzungs-Cookie wird nicht übernommen; die alte Sitzung wird beendet. Das Cookie (`__Host-`, `HttpOnly`, `Secure`, `SameSite=Strict`) hält bis zum frühesten Ende aus Leerlauf und Obergrenze.
- **Gerätename**: Beim Anlegen leitet der Kern aus dem User-Agent per Positivliste eine grobe Bezeichnung ab („Android · Chrome“, „iPhone · Safari“, „Windows · Firefox“, sonst „Unbekanntes Gerät“ als i18n-Schlüssel). Der User-Agent selbst wird nicht gespeichert und nicht geloggt.
- **Token-Rotation**: Bei einer Aktivitäts-Anfrage einer Geräte-Sitzung per Cookie, deren `rotated_at` älter als 24 h ist, gibt der Kern ein neues Token aus (Set-Cookie). Der alte Hash wandert nach `prev_token_hash`. Er gilt weiter, bis das neue Token zum ersten Mal benutzt wurde, und danach noch 2 Minuten (parallele Anfragen). Kommt das alte Token später noch einmal, wird die Sitzung gelöscht, das Prüfprotokoll bekommt `auth.session_reuse` (nur Sitzungs-ID), und die Anfrage bekommt 401. Die Umsetzung erfolgt als Middleware/ResponseWriter-Hook, nicht in jedem Handler.
- **Aktivität bei Modul-Erneuerung**: Für Geräte-Sitzungen zählt eine Top-Level-Navigation auf `/oidc/authorize` (`Sec-Fetch-Mode: navigate`, `Sec-Fetch-Dest: document`, `Sec-Fetch-Site` `same-origin`/`same-site`) als Aktivität, damit wer nur die Imkerei vom Startbildschirm nutzt, angemeldet bleibt (E3). Fetch, `<img>` und Cross-Site zählen weiter nicht. Für normale Sitzungen bleibt alles wie heute.
- **Module**: keine Änderung. Chat (`SessionTTL` 1 h) und Imkerei (`session.TTL` 60 min) erneuern weiter still mit `prompt=none`. Solange die Geräte-Sitzung gilt, klappt das. Module brauchen keine langen Sitzungen, und ein gesperrtes Konto bleibt im Modul höchstens 1 h angemeldet (E4).
- **API Geräteliste**: `GET /api/v1/auth/sessions` liefert zusätzlich `device_name`, `remember` und `expires_at` (frühestes Ende). `DELETE /sessions/{id}` und `POST /logout-all` bleiben unverändert.
- **Oberfläche (`web/app`)**: Auf `sign-in.tsx` gibt es die Checkbox „Auf diesem Gerät angemeldet bleiben“, standardmäßig aus, mit dem Hinweis „Nur auf eigenen Geräten“. In `security.tsx` kommt ein neuer Abschnitt „Geräte“: Liste mit Name, „dieses Gerät“, zuletzt genutzt, angemeldet bleiben bis …, Knopf „Abmelden“ je Gerät und „Überall abmelden“. Material-3-Tokens, Texte in `de.json` und `en.json`.
- **Doku**: `docs/datenschutz/anmeldung.md` (Sitzungszeile, Fristen, Gerätename, Rotation), `core/internal/records/records.go` (Löschfrist-Text), `docs/module-anmeldung.md` (Aktivitätsregel), neue Hilfeseite `docs/hilfe/{de,en}/angemeldet-bleiben.md` (registriert wie die übrigen Seiten), Ergänzung in `docs/cli.md` nur dort, wo Fristen genannt sind.

## Nicht im Umfang
„Handy verbinden“ per QR-Code, Gerät umbenennen, angemeldet bleiben bei externen Anbietern, Gerätebindung des Cookies (DBSC), Benachrichtigung bei neuem Gerät, Änderungen an den Modulen.

## Akzeptanzkriterien
1. Migration 0041 läuft auf einer Datenbank mit bestehenden Sitzungen. Diese gelten danach als `remember=0` mit unveränderten Fristen (Test).
2. Login ohne `remember`: Die Sitzung endet nach 2 h Leerlauf bzw. 12 h wie bisher (bestehende Tests bleiben grün).
3. Login mit `remember`: Die Sitzung gilt nach 89 Tagen ohne Nutzung noch, nach 90 Tagen nicht mehr. Nutzung schiebt das Ende. Spätestens 180 Tage nach `verified_at` ist Schluss, eine Bestätigung verlängert (tabellengetriebener Test mit gestellter Uhr).
4. Ein Admin-Konto mit Geräte-Sitzung ist nach 30 Tagen Leerlauf abgemeldet, ein Nicht-Admin nicht (Test).
5. Eine Geräte-Sitzung ist nach 10 Minuten nicht mehr `Fresh`. Rollen ändern, Konto sperren und Mitglied löschen liefern 403 `reauth_required`, nach Passkey/Code-Bestätigung klappt es (Test über einen vorhandenen Fresh-Endpunkt).
6. Rotation: Nach 24 h liefert eine Aktivitäts-Anfrage ein neues Cookie, und beide Tokens gelten. Nach der ersten Nutzung des neuen Tokens und 2 Minuten Frist löscht das alte Token die Sitzung, und das Prüfprotokoll hat `auth.session_reuse` (Test).
7. Session-Fixation: Ein Login mit vorhandenem Cookie liefert ein anderes Token. Die alte Sitzung existiert danach nicht mehr (Test).
8. Konto sperren, Austritt (LockLeftMembers) und Wiederherstellung beenden alle Geräte-Sitzungen sofort (Test).
9. `/oidc/authorize?prompt=none` mit gültiger Geräte-Sitzung liefert einen Code. Als Top-Level-Navigation same-site verschiebt es `last_seen_at`, als Fetch nicht (Test).
10. Die Gerätebezeichnung kommt aus der Positivliste. Der rohe User-Agent steht weder in der Datenbank noch im Log (Test mit einem langen, eigenartigen User-Agent).
11. Oberfläche: Die Checkbox ist auf der Anmeldeseite, die Geräteliste unter *Sicherheit*. „Abmelden“ entfernt einen Eintrag, „Überall abmelden“ führt zur Anmeldeseite (vitest). `./scripts/browsercheck --core` ist grün auf 360 px, hell/dunkel und mit axe.
12. Das Prüfprotokoll enthält `auth.login` mit Detail `remember`, `auth.session_revoke`, `auth.logout_all` und `auth.session_reuse`, ohne Tokens oder User-Agent. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Bedrohung gestohlenes Cookie: `HttpOnly`/`Strict`/`__Host-`, tägliche Rotation mit Wiederverwendungs-Erkennung, Obergrenze ab letzter Bestätigung, Geräteliste zum Widerruf. Heikle Aktionen bleiben durch `ReauthWindow` (10 min) geschützt. Echte Gerätebindung gibt es erst mit DBSC (Später).
- Gesperrte oder ausgetretene Konten: `loadSession` prüft schon `disabled_at`, und das Sperren löscht die Sitzungen. Das wird mit Geräte-Sitzungen erneut getestet.
- Personenbezogene Daten: Gerätebezeichnung (grob, abgeleitet) und `last_seen_at` (minutengenau), Zweck „angemeldet bleiben, Geräte verwalten“. Sie werden mit der Sitzung gelöscht: bei Abmelden, Widerruf, Sperre oder spätestens beim täglichen Bereinigen nach Ablauf (max. 90 Tage ohne Nutzung, 180 Tage ab Bestätigung). `PurgeExpired` berücksichtigt `remember`. In Auskunft/Export erscheinen die Sitzungen mit Gerätebezeichnung.
- Modulgrenzen: Module sehen keine Geräte-Sitzung, nur das ID-Token (`auth_time` = Anmeldung der Kern-Sitzung, wie heute).

## Bedienung
Kein Assistent: Es gibt nur eine Checkbox und eine Liste. Alle Texte laufen über i18n (de, en). Der Hinweis zur Checkbox verlinkt auf die Hilfeseite. „Überall abmelden“ fragt vorher nach.

## Vorbild
Google/GitHub „Angemeldet bleiben“ mit Geräteliste. Die Rotation mit Wiederverwendungs-Erkennung übernehmen wir aus OAuth 2.1 Refresh-Token-Rotation, die es in VereinOS beim MCP-Server schon gibt.

## Später
- Teil 2: „Handy verbinden“ per QR-Code vom angemeldeten PC. Der Kurzzeit-Code (≤ 2 min, einmalig, nur aus frischer Sitzung wie `IssueCLICode`) wird auf dem Handy geöffnet. Der PC zeigt die Gerätebezeichnung und einen 2-stelligen Vergleichscode und bestätigt; erst dann entsteht die Geräte-Sitzung. Das schützt gegen weitergegebene oder abgefangene QR-Codes. Prüfprotokoll `auth.device_link`.
- Gerät umbenennen, angemeldet bleiben bei externen Anbietern, Hinweis-Mail bei neuem Gerät, DBSC, Hinweis auf der Startseite mobil „Angemeldet bleiben einschalten?“.

## Entscheidungen mit Empfehlung (E)
- **E1 Obergrenze:** rollierend 90 Tage, dazu höchstens 180 Tage ab letzter Passkey-/Code-Bestätigung. Wer das Handy täglich nutzt, bestätigt so etwa zweimal im Jahr mit dem Passkey, und ein gestohlenes Cookie lebt nie unbegrenzt.
- **E2 Admins:** 30 Tage Leerlauf statt 90, weil eine Admin-Sitzung ohne Bestätigung alle Mitgliederdaten lesen kann. Die Obergrenze von 180 Tagen bleibt.
- **E3 Aktivität:** Eine Top-Level-Navigation zu `/oidc/authorize` von derselben Site zählt nur bei Geräte-Sitzungen. Ein offenes Modul-Tab kann sie so höchstens bis zur Obergrenze (E1) halten.
- **E4 Module:** Die 1-h-Sitzungen bleiben. Die stille Erneuerung über die Kern-Geräte-Sitzung reicht, und eine Sperre wirkt im Modul spätestens nach 1 h.
- **E5 Checkbox:** standardmäßig aus (Datenschutz durch Voreinstellung, geteilte PCs).

## Festlegung Orchestrator nach Entscheidung Maintainer 2026-11-16
- E1: wie empfohlen (90 Tage rollierend, höchstens 180 Tage ab letzter Bestätigung).
- E2: **keine** kürzere Frist für Admins – der Maintainer hat „90 Tage für alle Konten“ entschieden; Schutz für Admins bleibt die frische Bestätigung für heikle Aktionen.
- E3, E4: wie empfohlen.
- E5: Checkbox „Auf diesem Gerät angemeldet bleiben“ ist **standardmäßig an** (Ziel des Maintainers: auf dem Handy nicht ständig anmelden); abwählbar.
