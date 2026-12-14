# Gäste 3: Auskunft und Löschung je Konto durch die Verwaltung

## Ziel
Ein Gast ohne gültige Sitzung (gesperrt in der 7-Tage-Frist, Handy verloren, schriftliche Anfrage) kommt nicht an *Meine Daten*, und die Verwaltung kann heute Auskunft nur für **Mitglieder** erzeugen (`/api/v1/data-export/members/{id}`). Danach erzeugt die Verwaltung mit `core.privacy.manage` für jedes Konto eine vollständige Auskunft (Kern + alle Module per `/vos/export`) und löscht ein Gastkonto mit einer Rückfrage, die sagt, was mit Gastgebern und Modulen passiert. Damit ist die Bedingung erfüllt, unter der `guests_enabled` eingeschaltet werden darf (Konzept Abschnitt 9 und 14, Job 3).

## Umfang
Bestand (geprüft, bleibt): `dataexport` kann eigene und Mitglieds-Auskunft inkl. `core/helpers.json` und `kind`; `DELETE /api/v1/accounts/{id}` (Recht `core.accounts.manage`, frische Bestätigung, nicht das eigene Konto) beendet über `withGuestsDelete` alle Beziehungen (`helper.remove`, `reason=account_deleted`) und reiht `/vos/erase` für alle Module ein (`erasure.start`, `reason=admin`). **Lücken, die dieser Job schließt:**
- **Kern `core/internal/dataexport/http.go`:** neue Routen unter `accountsPrefix = Prefix + "/accounts/{id}"`, gleich gebaut wie die Mitglieds-Routen: `POST` (frisch), `GET`, `DELETE`, `GET …/download` (frisch), `GET …/download/check` (frisch); Recht `core.privacy.manage`; Person über `Directory.OfAccount` (unbekannte/ungültige ID → `404 not_found`). Annahme: gilt für **jedes** Konto (Gast, Konto ohne Mitglied, auch Konto mit Mitglied – dann dieselbe Person und derselbe `jobKey` wie über `members/{id}`, also `409 exists` statt Doppelauftrag). Auch gesperrte Konten. Prüfprotokoll wie bisher (`dataexport.*`, Ziel `principal/<id>`). Einhängen in `cmd/vos-core` (Präfix an `server.WithAPI`), Gast-Freigabeliste `auth.GuestRoutes` bleibt unverändert (Gäste erreichen die neuen Routen nicht).
- **Oberfläche `web/app`:**
  - `lib/data-export.ts`: `exportBase` nimmt statt `memberId` ein Ziel `{ member: id } | { account: id } | undefined`; `DataExportPanel` ebenso (Aufrufer in `member-edit.tsx`, `my-data.tsx`, `guest-access.tsx` anpassen).
  - Neue Seite `pages/account-data.tsx` unter `/verwaltung/konten/:id/auskunft`: Überschrift „Auskunft für {{name}}“ (Name und Art aus `listAccounts`; ohne `core.accounts.read` generisch „Auskunft für ein Konto“), Kennzeichen „Gast“, kurzer Hinweis (Datei auf sicherem Weg übergeben, 24 Stunden), `DataExportPanel` mit `{ account: id }` und `useReauth`, Link zurück zu *Konten*. Ohne `core.privacy.manage` → `Forbidden`.
  - `pages/accounts.tsx`/`components/account-actions.tsx`: je Konto Knopf „Auskunft“ (Link auf die Seite), nur mit `core.privacy.manage` (Rechte wie in `member-edit.tsx` ermitteln).
  - Rückfrage „Konto endgültig löschen?“ für `kind === 'guest'` mit eigener Liste: Geräte-Anmeldungen und Passkeys, Zusammenarbeit mit allen Gastgebern endet (sie sehen den Helfer nicht mehr), Daten in den Modulen; kein Satz zu Mitglied/Einladung, keine Zeile Authenticator-App/Rollen. Satz „Brauchst du vorher eine Auskunft? Erzeuge sie zuerst.“ mit Link auf die Auskunftsseite (nur mit `core.privacy.manage`).
  - Hinweistext des Schalters „Gäste zulassen“ (`admin.club…guests.hint`, de+en) ohne den Satz „kommen erst mit einer späteren Version“; neu: Auskunft und Löschung je Gast unter *Konten*.
- **Doku (de):** `docs/datenschutz/auskunft.md` (Auskunft je Konto, Routen, Recht, frisch), `docs/datenschutz/gaeste.md` (Abschnitte Auskunft/Löschung durch die Verwaltung; Satz „erst an, wenn … (Gäste 3)“ ersetzen – ab Werk bleibt aus), `docs/datenschutz/loeschung.md` (Tabelle: Löschen eines Gasts beendet Beziehungen), `docs/konzept-gastkonten.md` Abschnitt 14 Job 3 als erledigt vermerken; Hilfe `docs/hilfe/de|en/gaeste.md` Abschnitt „Auskunft und Löschung durch die Verwaltung“.
- **Browserprüfung:** Ablauf `core/gaeste` (web/e2e/flows/core) nach „Zugang beenden“ verlängern: `/verwaltung/konten` zeigt den Helfer als „Gast ohne Gastgeber“ → „Auskunft“ → Seite → „Auskunft anfordern“ (Passkey-Bestätigung unter Sperre `passkey-admin`) → „bereit“ → „Löschen“ der Auskunft; zurück → „Löschen“ des Kontos mit Gast-Rückfrage → Konto weg. Tabelle in `docs/browserpruefung.md` anpassen.
- **Migration:** keine nötig. Nächste freie Kern-Nummer wäre `0043`.

## Nicht im Umfang
- Löschen eines Kontos mit `core.privacy.manage` allein (bleibt `core.accounts.manage`, wie bisher); kein eigener Löschgrund `request` für Konten.
- Zustellung der Auskunft ins Postfach oder an den Gast; Gäste haben keinen Kontaktweg (E2).
- „Wiederherstellen“ in der 7-Tage-Frist, Inaktivitätsfrist (Job 6); Modul-Vertrag für Gäste (Job 4).
- Sperre kritischer Aktionen am Handy (eigener Backlog-Punkt vom 2026-11-17).
- Schalter `guests_enabled` bleibt ab Werk aus.

## Akzeptanzkriterien
1. Go-Test (tabellengetrieben, `dataexport/http_test.go`): `POST /api/v1/data-export/accounts/{id}` ohne Recht → `403`; mit `core.privacy.manage`, nicht frisch → `403 reauth_required`; frisch → `202`, Auftrag mit Modul-Teilen; unbekannte/ungültige ID → `404`; zweiter Start → `409 exists`; vierter Start in 24 h → `429` mit `Retry-After`.
2. Go-Test: `download` und `download/check` verlangen frisch; `GET`/`DELETE` nicht; ein anderer Auslöser sieht den Auftrag nicht (`GET` → `200 null`).
3. Go-Test: Auskunft für einen **gesperrten Gast ohne Beziehung und ohne Passkey/Sitzung** enthält `core/person.json` mit `kind=guest`, `core/helpers.json` (Gastgeber leer bzw. bisherige) und ruft `/vos/export` jedes Moduls mit dessen paarweisem `sub` auf (Fake-Modul in den bestehenden Test-Helfern).
4. Go-Test: Auskunft über `accounts/{id}` für ein Konto mit Mitglied und über `members/{id}` teilen sich den Auftrag (`409 exists`).
5. Go-Test (Route-Test der Gast-Sperre): eine Gast-Sitzung erreicht `/api/v1/data-export/accounts/…` nicht (`401`/`403` wie andere gesperrte Routen); der bestehende Test aus allen registrierten Routen bleibt grün.
6. Go-Test (vorhanden prüfen, sonst ergänzen): `DeleteAccount` auf einen Gast mit zwei Gastgebern beendet beide Beziehungen (`helper.remove`, `reason=account_deleted`), schreibt `account.delete` und `erasure.start` mit je einem Teil pro Modul; auch für einen gesperrten Gast in der 7-Tage-Frist.
7. vitest: `exportBase` liefert die drei Pfade (eigene, `members/…`, `accounts/…`, URL-kodiert); Seite `account-data` zeigt ohne `core.privacy.manage` `Forbidden`, mit Recht das Panel; Knopf „Auskunft“ auf *Konten* nur mit Recht.
8. vitest: Lösch-Rückfrage eines Gasts nennt Gastgeber und Module, nicht Mitglied/Rollen/Authenticator-App; die eines regulären Kontos ist unverändert.
9. Alle neuen Texte in `de.json` und `en.json` von `web/app` (und `core/internal/i18n` falls nötig); `scripts/i18ncheck` grün; keine festen Farben.
10. `./scripts/browsercheck --core --flow core/gaeste` Exit 0 in allen vier Projekten (360 px/Desktop, hell/dunkel; CSP, Konsole, axe).
11. `./scripts/check` grün.

## Sicherheit & Datenschutz
- Recht `core.privacy.manage` (nicht `core.accounts.read`), Start und Download frisch bestätigt; Auftrag sieht nur das auslösende Konto; Zähler je Auslöser und Person wie bisher.
- Löschen bleibt bei `core.accounts.manage` + frisch + nicht eigenes Konto + Rückfrage; Rollen-Eskalationsregeln unverändert.
- Keine Kennungen, Namen, `sub` oder Dateinamen in Logs; Prüfprotokoll nur mit `principal/<id>`.
- Gäste kommen an die neuen Routen nicht heran (Freigabeliste unverändert); IDOR ausgeschlossen, weil nur Verwaltung mit Recht.
- Löschfristen unverändert: ZIP 24 h, Gast ohne Beziehung 7 Tage; Erasure-Wiederholung bis Erfolg.

## Bedienung
Kein Assistent nötig (Einzelaktion). Seite *Konten → Auskunft* nutzt das bestehende Panel (Anfordern, Fortschritt, Herunterladen mit Bestätigung, Jetzt löschen). Rückfrage zum Löschen mit „Abbrechen“ als Standard. Material-3-Tokens aus `web/ui`, 360 px zuerst, alle Texte über i18n (de + en).

## Vorbild
hitobito und OpenJVerein: Auskunft/Löschung der Verwaltung am Personendatensatz; übernommen: Aktion am Konto, Datei herunterladen und selbst übergeben.

## Später
- Löschantrag eines Gasts mit `core.privacy.manage` (Grund `request`) statt `core.accounts.manage`.
- Auskunft und Löschung am Handy nur in der Desktop-Ansicht (Backlog 2026-11-17).
- Vorschau, was Module aus gesetzlicher Pflicht behalten (braucht `/vos/records`-Änderung).
