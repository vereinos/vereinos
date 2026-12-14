## Runde 1
Status: FERTIG
Commits: d3e12ce auth: stay signed in on this device (device sessions)
(vorher `git merge main`: Fast-Forward auf 3ed30e5, kein Merge-Commit nötig)

Geändert:
- `core/internal/store/migrations/0041_device_sessions.sql` – neue Spalten `remember`, `device_name` (≤ 64), `prev_token_hash` (NULL/32 Byte), `prev_valid_until`, `rotated_at`; Teilindex auf `prev_token_hash`.
- `core/internal/auth/auth.go` – Fristen `DeviceIdleTimeout` (90 T), `DeviceMaxSinceConfirm` (180 T), `DeviceRotateInterval` (24 h), `prevTokenGrace` (2 min); `Session.End()`/`cookieExpires()`; `valid()` nach `remember`; Suche über altes Token; Aktivitätsregel für `/oidc/authorize` (nur Geräte-Sitzungen, Top-Level-Navigation same-site/same-origin); `PurgeExpired` nach `remember`; `issueDevice`.
- `core/internal/auth/rotation.go` (neu) – Middleware `RotateCookies` (ResponseWriter-Hook mit Flush/Unwrap), Rotation mit CAS auf `rotated_at`, Nachfrist und Wiederverwendungs-Erkennung (`auth.session_reuse`, nur Sitzungs-ID, 401).
- `core/internal/auth/device.go` (neu) – Gerätebezeichnung per Positivliste (System · Browser), sonst "".
- `core/internal/auth/passkey.go`, `http.go` – `LoginFinish(…, LoginOptions)`: `remember`, User-Agent nur für die Bezeichnung, mitgeschicktes Cookie wird beendet (`auth.logout reason=new_sign_in`); `auth.login` mit Detail `remember`; Sitzungsliste mit `device_name`, `remember`, `expires_at` (frühestes Ende).
- `core/internal/auth/factors.go` – Bestätigung setzt bei Geräte-Sitzungen auch `expires_at = jetzt + 180 T`.
- `core/cmd/vos-core/main.go` – `RotateCookies` um den Kern-Handler (innerhalb des Ingress).
- `core/internal/dataexport/collect.go`, `core/cmd/vos-core/dataexport_wiring.go` – Sitzungen mit Gerätebezeichnung in `person.json`.
- `core/internal/records/records.go` – Datenarten und Löschfrist-Text.
- Doku: `docs/datenschutz/anmeldung.md`, `docs/module-anmeldung.md` (Abschnitt „Aktivität der Kern-Sitzung“), `docs/cli.md` (Frist-Satz, Verweis *Sicherheit → Geräte*), neue Hilfeseite `docs/hilfe/{de,en}/angemeldet-bleiben.md` (registriert in `hilfe_test.go` und `web/app/src/lib/help.ts`).
- Oberfläche: `sign-in.tsx` Checkbox „Auf diesem Gerät angemeldet bleiben“ (standardmäßig **an**, E5 laut Festlegung) mit Hinweis „Nur auf eigenen Geräten …“ und Hilfe-Link; `components/devices.tsx` (neu) Abschnitt „Geräte“ in `security.tsx`: Name/„Unbekanntes Gerät“, „dieses Gerät“, „bleibt angemeldet“, zuletzt genutzt, angemeldet bis, „Abmelden“ je Gerät (eigenes Gerät mit Rückfrage), „Überall abmelden“ mit Rückfrage; `lib/auth.ts` (`signIn(…, remember)`, `listSessions`, `revokeSession`); Texte in `de.json`/`en.json`.
- Tests: `auth/device_test.go` (Akzeptanz 1–10 im Paket), `cmd/vos-core/device_session_wiring_test.go` (Reauth für Rolle/Sperre/Mitglied-Löschen, Rotation über den echten Handler, `/oidc/authorize` prompt=none Navigation vs. Fetch), `store/migrate_test.go` (0041 mit bestehenden Sitzungen), vitest in `auth.test.tsx`/`security.test.tsx`, e2e-Ablauf `core/anmelden` um Checkbox und Geräteliste erweitert.

Prüfungen: ./scripts/check – grün („✓ all checks passed“, `# skipped 0`). `./scripts/browsercheck --core` – grün, 80/80 (360 px/Desktop, hell/dunkel, axe), Bericht `.cache/browsercheck/20261116T142759Z`.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **E2 (Festlegung Orchestrator):** keine kürzere Admin-Frist; `DeviceAdminIdleTimeout` gibt es daher nicht, Akzeptanzkriterium 4 ist durch `TestDeviceSessionSameForAdmins` (Admin nach 89 Tagen gültig) ersetzt.
- **E5:** Checkbox standardmäßig an (abweichend vom Spec-Abschnitt „Oberfläche“, gemäß Festlegung).
- Rotation nur, wenn die Antwort noch ein Cookie tragen kann (Hook vorhanden, Antwort nicht begonnen), nur per Cookie (nie Bearer) und nur bei Aktivitäts-Anfragen. Zusätzlich rotiert eine Geräte-Sitzung nach einer Bestätigung (`rotated_at < verified_at`), damit das Cookie die verlängerte Obergrenze bekommt. Geht eine Rotations-Antwort verloren, gilt das alte Token weiter (Nachfrist startet erst bei Nutzung des neuen) und rotiert nach 24 h erneut.
- Wiederverwendung wird nur für das unmittelbar vorige Token erkannt; ältere Tokens sind einfach unbekannt (401).
- `auth` importiert jetzt `core/internal/oidc` nur für `oidc.AuthorizePath` (kein Zyklus; oidc hängt nicht von auth ab), statt eine Kopie der Konstante zu halten.
- Normale Sitzungen behalten ihr Cookie bis `expires_at` (12 h); nur Geräte-Sitzungen bekommen Max-Age = frühestes Ende (Leerlauf/Obergrenze). `GET /status` liefert unverändert `expires_at` der Sitzung.
- Normale Sitzungen haben keine Gerätebezeichnung und erscheinen in der Liste als „Unbekanntes Gerät“ (Spec: Bezeichnung nur für Geräte-Sitzungen). Falls das stört, könnte man sie künftig für jede Passkey-Anmeldung ableiten.

## Runde 2
Status: FERTIG
Commits: fb6f47a Merge branch 'main' into factory/handy-angemeldet-bleiben-931a · bbd16d8 auth: keep only the clearing cookie when signing out during rotation
Geändert:
- `core/internal/auth/rotation.go` – `commit` hängt das Rotations-Cookie nicht mehr an, wenn die Antwort schon eine `Set-Cookie`-Zeile für das Sitzungs-Cookie trägt (`setsCookie`, über `http.ParseSetCookie`); damit bleibt bei Abmelden/Überall abmelden/eigenes Gerät abmelden nur das Lösch-Cookie.
- `core/internal/auth/device_test.go` – `TestSignOutAfterRotationIntervalOnlyClears` (tabellengetrieben: `POST /logout`, `POST /logout-all`, `DELETE /sessions/{eigene}` nach 24 h über `RotateCookies`): genau eine Sitzungs-Cookie-Zeile, leer, Max-Age 0. Vor der Korrektur rot (Lösch-Cookie plus 90-Tage-Cookie), danach grün.
- `web/app/src/components/devices.tsx` – Bestätigungsdialoge mit `role="alertdialog"`; Leerzustand-Text bei leerer Geräteliste.
- `web/app/src/locales/{de,en}.json` – `auth.security.devices.empty`.
- `web/app/src/security.test.tsx` – prüft `alertdialog` in beiden Rückfragen und den Leerzustand.
Prüfungen: ./scripts/check – grün (`✓ all checks passed`, 0 fail, 0 skipped; app 1701 Tests grün)
Review-Punkte:
- Security 1 (niedrig, Rotations-Cookie nach Lösch-Cookie): behoben, mit Test.
- UI 1 (niedrig, `role="alertdialog"`): behoben.
- UX 1 (niedrig, leere Geräteliste ohne Text): behoben.
- Code 1 (Max-Age nur bei Rotation neu): nur zur Kenntnis, keine Änderung.
- Code 2 / UX 2 (normale Sitzungen „Unbekanntes Gerät“; Checkbox standardmäßig an): spec-konform bzw. Maintainer-Festlegung, keine Änderung.
Hinweise für Reviewer: Merge mit main war konfliktfrei (nur Doku/Backlog). Die Prüfung in `commit` greift für jede Handler-gesetzte Sitzungs-Cookie-Zeile, also auch für künftige Handler, die selbst ein neues Sitzungs-Cookie ausgeben – dort ist ihr Cookie ebenfalls das richtige.
