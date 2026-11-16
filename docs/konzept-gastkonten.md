# Konzept: Gastkonten und Helfer je Mitglied

Stand 2026-11-16. Anlass: VM-Test 2026-11-16, Modul Imkerei – eine Halterin kann Helfer nur aus dem Mitgliederverzeichnis des Kerns wählen (`modules/imkerei/README.md` „Freigaben“, `GET /api/directory`, `core/internal/memberdir`). Ehepartner und Freunde fehlen, weil heute jedes Konto über eine Einladung für ein Mitglied entsteht (`docs/rollen.md`, `core.accounts.invite`). **Bindende Entscheidung Maintainer 2026-11-16:** Helfer bzw. Gäste gibt es **pro Mitglied**; ein Helfer **muss kein Mitglied sein, kann es aber**. Grundlage: `docs/architektur.md`, `docs/rollen.md`, `docs/mitglieder.md`, `docs/konzept-vereinsstruktur.md`, `docs/konzept-systemlandschaft.md`, `docs/datenschutz/{anmeldung,mitgliederverzeichnis,auskunft,loeschung}.md`, Kern-Pakete `auth`, `members`, `memberdir`, `roles`, `access`, `oidc`, `notify`, Migrationen `0005`, `0008`, `0009`, `0010`, `0036`, `sdk/kern-erreichen.md`, `sdk/topbar.md`. Spec für Job 1: `spec.md` daneben. Reviews: `review-security-konzept.md`, `review-code-konzept.md`.

## 1. Ziel

Ein Mitglied lädt Menschen, mit denen es im Verein arbeitet, selbst ein – auch ohne Mitgliedschaft. Diese Gäste melden sich mit Passkey an, sehen nichts vom Verein außer dem, was „ihr“ Mitglied ihnen in einem Modul freigibt, und verschwinden von selbst, wenn keine Beziehung mehr besteht. Der Verein bekommt keine zweite, schlecht gepflegte Personenkartei: Gäste sind keine Mitglieder, stehen in keiner Mitgliederliste und in keinem Vereins-Verzeichnis.

## 2. Begriffe

| Begriff | Bedeutung |
|---|---|
| **Gast** | Person mit einem Konto der Art `guest`: ohne Mitglied, ohne Rolle, nur über mindestens eine Beziehung zu einem Mitglied im System. |
| **Helfer** | jedes Konto (Gast **oder** Mitglied), das ein Mitglied in seine Liste „Meine Helfer“ aufgenommen hat. „Gast“ ist die Kontoart, „Helfer“ die Beziehung. |
| **Gastgeber** (einladendes Mitglied) | das Mitglied, zu dessen Liste der Helfer gehört. Ein Gast kann mehrere Gastgeber haben. |
| **Beziehung** | Eintrag „Mitglied M hat Helfer K“ (n:m). Grundlage aller Gast-Rechte. |
| **Meine Helfer** | die Kontakt-Liste eines Mitglieds; nur das Mitglied selbst, die Administration (Abschnitt 9) und Module mit eigener Berechtigung (Abschnitt 6) sehen sie. |
| **Gast-Recht** | ein Modul-Recht, das ein Modul ausdrücklich für Gäste freigibt (`provides.guest_rights`) und das nur über Freigaben an einzelnen Objekten wirkt. |

## 3. Datenmodell

```
accounts.kind            TEXT NOT NULL DEFAULT 'regular' CHECK (kind IN ('regular','guest'))
                         CHECK (kind <> 'guest' OR member_id IS NULL)
accounts.guest_ended_at  TEXT  – Zeitpunkt, zu dem die letzte Beziehung eines Gasts endete; Basis der Löschfrist
helper_relations         id UUIDv4, host_member_id → members (CASCADE, nur Netz), helper_account_id → accounts (CASCADE),
                         note (0–64 Zeichen, nur für den Gastgeber, aus dem label der Einladung), created_at;
                         UNIQUE (host_member_id, helper_account_id)
guest_invitations        id UUIDv4, token_hash (SHA-256, UNIQUE), host_member_id → members (CASCADE),
                         label (0–64 Zeichen, nur für den Gastgeber), created_at, expires_at (7 Tage)
club.guests_enabled      INTEGER NOT NULL DEFAULT 0 – Gast-Einladungen zugelassen (Abschnitt 14)
```

- **Gast = Konto ohne Mitglied mit `kind='guest'`.** Konten ohne Mitglied gibt es schon (Ersteinrichtung, `member_erased_at`); `kind` unterscheidet sie. `kind` ändert sich nie (Trigger `BEFORE UPDATE OF kind`).
- **Mitglied als Helfer** braucht kein neues Konto: Die Beziehung zeigt auf das bestehende Konto des Mitglieds (`kind='regular'`). Endet sie, ändert sich am Konto nichts.
- **Gastgeber ist das Mitglied, nicht sein Konto**, weil die Beziehung mit dem Austritt bzw. der Löschung des Mitglieds enden soll. Handeln kann nur das aktive Konto des Mitglieds.
- **Keine Rollen für Gäste**, in der Datenbank durchgesetzt: Trigger auf `role_assignments` (und ab VS T4 auf `scoped_role_assignments`) lehnt `principal_id` mit `kind='guest'` ab. Damit greifen alle Regeln gegen Rechteausweitung und „Immer ein Admin“ unverändert; `effective_admins` (0036) braucht keine Änderung, weil ein Gast dort ohne Rollenzuweisung nie ankommt (kein toter Code, Code-Review 2).
- **Sperre:** `disabled_reason` hat einen festen `CHECK` (`admin`, `member_left`, Migration 0009); ein Umbau der viel referenzierten Tabelle `accounts` wäre riskanter als der Umweg (Code-Review 1). Gäste ohne Beziehung werden deshalb mit `disabled_reason='member_left'` gesperrt und `guest_ended_at` gesetzt; das Prüfprotokoll trägt `reason=guest_ended`. `member_left` bedeutet damit „ausgetreten **oder** Gast ohne Beziehung“; jede Stelle, die den Wert liest, bekommt einen Kommentar und einen Test (Abschnitt 8, „Lesestellen“).
- **Invariante (eine Stelle):** *Gast ohne Beziehung ⇒ gesperrt mit `member_left` und `guest_ended_at`.* Durchgesetzt in **einer** Dienstfunktion `endRelationTx` (Beziehung löschen, Prüfprotokoll `helper.remove`, danach Invariante prüfen und ggf. sperren, Sitzungen beenden). Alle Wege zum Ende einer Beziehung rufen sie auf, auch die Löschung des Gastgeber-Mitglieds **vor** dem `DELETE FROM members`; die Kaskade bleibt nur Netz. Ist der Gast schon gesperrt (z. B. `admin`), setzt sie trotzdem `guest_ended_at` und stellt `disabled_reason` auf `member_left`.
- **Sicherheitsnetz:** der tägliche Lauf sucht `kind='guest' AND guest_ended_at IS NULL AND NOT EXISTS (Beziehung)` und wendet dieselbe Funktion an (Prüfprotokoll mit `reason=guest_ended`, Detail `repair`).
- **Grenzen (E4):** je Gastgeber höchstens 20 Beziehungen und 5 offene Einladungen, je Gast höchstens 20 Gastgeber; dazu höchstens 10 erzeugte Einladungen je Gastgeber und 24 Stunden (zählt auch widerrufene und angenommene), damit Entfernen und neu Einladen nicht beliebig viele Konten erzeugt.

## 4. Einladung und Annahme

**Schalter `guests_enabled`** (Verein → Einstellungen, ab Werk aus): ohne ihn lehnt der Kern Einladen und Annehmen mit `409 guests_disabled` ab. Die Administration schaltet ihn ein, sobald Auskunft und Löschung je Konto bereitstehen (Job 3, Abschnitt 14).

**Recht `core.guests.invite`** („Gäste und Helfer einladen“): neues Kern-Recht, ab Werk bei niemandem außer `admin`, nicht explizit, **`scopable=false`** (Liste VS T4 c): Es wirkt nur vereinsweit. Typisch vergibt der Verein es über eine Rolle „Imker“. Zusätzlich muss das handelnde Konto **zu einem aktiven Mitglied** gehören (ohne erreichtes oder eingetragenes Austrittsdatum: `409 member_leaving`); ein Konto ohne Mitglied bekommt `409 no_member`. Ein Recht statt „jedes Mitglied darf“ (E1): Der Verein entscheidet, wer Fremde ins System bringt, und kann es mit einem Klick entziehen.

**Einladung erzeugen** (`POST /api/v1/me/helpers/invites {"label"?}`): frische Bestätigung (10 Minuten, wie `core.accounts.invite`), Ratenbegrenzung, Grenzen aus Abschnitt 3. Token 32 Byte aus `crypto/rand`, nur SHA-256 gespeichert, Link `<public_url>/gast-einladung#<token>` einmal als Text und QR-Code, 7 Tage, einmal einlösbar. `label` ist eine Gedächtnisstütze nur für den Gastgeber („Schwager Tom“), ohne Steuerzeichen. Kein E-Mail-Versand; das Mitglied gibt den Link selbst weiter. Abgelaufene Einladungen löscht `PurgeExpired` (wie `invitations`).

**Erneute Prüfung des Gastgebers beim Einlösen** (wie VS Abschnitt 6, Weg 6): Bei `guest-invite/begin`, bei `finish` (in der Transaktion) und bei `POST /api/v1/me/hosts` gilt die Einladung nur, wenn `guests_enabled` an ist, das Gastgeber-Mitglied kein `left_on` hat und sein Konto aktiv ist und `core.guests.invite` hat; sonst `401 invalid_token` wie jeder ungültige Link. **Widerruf offener Einladungen:** Sperre des Gastgeber-Kontos, eingetragener Austritt und Entzug von `core.guests.invite` (Rollenänderung, die das Recht nimmt) löschen die offenen Einladungen des Mitglieds in derselben Transaktion (`guest.invite_revoke`, `reason` = `host_locked`, `host_leaving`, `right_revoked`). Die Prüfung beim Einlösen bleibt maßgeblich, falls ein Weg (z. B. später Gruppen) den Widerruf nicht auslöst.

**Annahme** – ein Link, zwei Wege:
1. **Ohne Anmeldung:** Die Person liest den Datenschutzhinweis (Abschnitt 9), wählt einen Anzeigenamen (1–64 Zeichen, Pseudonym erlaubt, Prüfung mit `checkDisplayName`: keine Steuer-, Format- oder Bidi-Zeichen), erstellt einen Passkey und hat ein neues Gastkonto mit genau einer Beziehung (`POST /api/v1/auth/guest-invite/begin|finish`, wie `invite/begin|finish`). `finish` verbraucht die Einladung atomar (`DELETE … WHERE id = ?`, `RowsAffected == 1`, wie `invite.go`); von zwei gleichzeitigen `finish` gewinnt genau eines.
2. **Angemeldet** (Mitglied oder schon Gast eines anderen Mitglieds): Die Seite nennt das angemeldete Konto („Annehmen als *Erika*“) und bietet „Anderes Konto / neues Gastkonto“. Annehmen braucht eine frische Bestätigung und legt nur die Beziehung an (`POST /api/v1/me/hosts {"token"}`).

Abgelehnt: eigener Link (`409 self`), schon bestehende Beziehung (`409 exists`), Grenze des Gasts (`409 limit`), Gastgeber nicht mehr berechtigt (`401 invalid_token`).

**Benachrichtigung bei Annahme:** Der Kern schickt dem Gastgeber über `notify` (Empfänger `MemberID`) „Deine Einladung *Schwager Tom* wurde als *Tom* angenommen“. Der `label` bleibt als `note` an der Beziehung, nur für den Gastgeber, und endet mit ihr. So fällt ein abgefangener Link vor der ersten Freigabe auf.

**Missbrauch „Konto für eine fremde Person“.** Ein Mitglied kann den Link selbst annehmen und ein Gastkonto unter fremdem Namen führen. Folgen begrenzt: Ein Gast hat keine Kern-Rechte, sieht keine Personen und bekommt Modul-Rechte nur über Objekte, die *seine* Gastgeber freigeben (Abschnitt 7). Gegen Täuschung: Kennzeichen „Gast“ (Kern-Oberfläche, `vos_guest`, Helferverzeichnis), keine Auffindbarkeit, Anzeigenamen ohne unsichtbare Zeichen, Prüfprotokoll mit Gastgeber. Gegen Massenanlage: Grenzen und Ratenbegrenzung je Tag.

**Passkey verloren (E2):** Der Gastgeber lädt neu ein; das alte Konto endet mit dem Entfernen der alten Beziehung. `vos-core recover` lehnt Gäste ab (wie Konten mit Austritt: bei fehlendem `admin` kein Link, Hinweis „Gastkonto, wähle ein anderes Konto“; die Auswahl ohne `--account` überspringt Gäste).

## 5. Was ein Gast sieht

- **Kern-Oberfläche:** Startseite (Schreibtisch) nur mit Kacheln der Module, die er sehen darf; *Konto* (Anzeigename, Sprache, Sicherheit, Meine Daten/Auskunft); neu *Meine Gastgeber* („Verlassen“). **Nicht:** Verwaltung, Mitglieder, Abteilungen, Rollen, Postfach, Kalender-Termine für `all` und `role` (nur `account`), Chat, MCP, Web-Terminal.
- **Zentrale Sichtbarkeitsfunktion:** Die Regel „Modul ohne `provides.rights` ist für jedes Konto sichtbar“ steht heute in `topbar`, `oidc`, `tiles/tiles.go`, `counters/counters.go`, `notify/notify.go` und `calendar/calendar.go`. Job 1 ersetzt sie durch **eine** Funktion `access.ModuleVisible(account, module)`, die `kind` berücksichtigt (Gast: nie, ab Job 4 nur mit wirksamem Gast-Recht). Alle Stellen nutzen sie; je Stelle ein Test mit Gast und Modul ohne Rechte.
- **Obere Leiste:** Raster nur mit Modulen, in denen er ein wirksames Gast-Recht hat; keine Kachel „Verwaltung“; Profil zeigt „Gast“.
- **Module:** OIDC-Codes für Gäste nur für Module mit bestätigten `guest_rights`, in denen der Gast ein wirksames Gast-Recht hat; sonst Fehlerseite ohne Weiterleitung. Das schließt Chat aus.
- **Fail-closed bis Job 4:** Solange es keine Gast-Rechte gibt, bekommen Gäste für kein Modul einen Code.

## 6. Verzeichnis für Module: „Meine Helfer“ statt Vereins-Verzeichnis

- **Gäste stehen nie in `GET /api/v1/module/members`** (`memberdir` filtert `kind='guest'`) und nie im Rollenverzeichnis.
- **Neu `GET /api/v1/module/helpers`**, Manifest-Berechtigung `core.helpers.read`, nur über den Rückweg (öffentlich `404`), Basic-Auth mit Client-Secret, `ETag`, ohne Query, vollständig, sortiert, Logs ohne Kennungen – wie `memberdir`:

```json
{"helpers":[{"host":"<sub Gastgeber>","sub":"<sub Helfer>","name":"Tom","guest":true}]}
```

- `host` und `sub` sind paarweise Kennungen des Moduls; keine Konto- oder Mitglieds-IDs, keine `note`. Enthalten sind nur Beziehungen, bei denen Gastgeber- und Helfer-Konto aktiv sind **und** das Gastgeber-Konto ein vereinsweites Recht dieses Moduls hat. **Gast-Einträge nur an Module, deren `guest_rights` die Administration bestätigt hat** (E10); andere Module bekommen nur Mitglied-Helfer.
- **Beziehungen zwischen Mitgliedern** („A arbeitet mit B“) sind ein neues Datum über Mitglieder. Der Zustimmungsdialog zu `core.helpers.read` und `/vos/records` des Kerns nennen das ausdrücklich.
- Ein Gast mit mehreren Gastgebern steht mehrfach darin; das Modul darf das nicht anzeigen (Vertragsregel in `sdk/kern-erreichen.md`, Prüfung in `sdk/vosconform`, soweit von außen prüfbar).
- Abgleich wie beim Mitgliederverzeichnis: fehlt ein Paar, endet die Freigabe beim nächsten Abgleich.
- **SDK-Vertrag:** Abschnitt „Helferverzeichnis“ in `sdk/kern-erreichen.md`, `sdk/contracts/vos-helpers.v1.json`, `sdk/vosconform`; Manifest: `provides.guest_rights` (Teilmenge von `provides.rights`) und `core.helpers.read`. ID-Token und UserInfo: Claim `vos_guest: true` nur bei Gästen.

## 7. Rechte für Gäste

- **Nie `admin`, nie Kern-Rechte, nie Rollen** (Trigger, Abschnitt 3). Gruppen (VS T2/T3) enthalten Mitglieder, also nie Gäste; Rechte mit Geltungsbereich (T4) bekommen denselben Trigger.
- **Wirksame Gast-Rechte werden berechnet, nicht gespeichert** (`access`, im Authorizer neben den Rollen): Recht `r` aus `guest_rights` von Modul M wirkt für Gast G, wenn (a) M aktiv ist, (b) die Administration die Gast-Rechte von M in der aktuellen Fassung bestätigt hat und (c) G mindestens einen aktiven Gastgeber hat, dessen Konto ein **vereinsweites** Recht von M außerhalb von `guest_rights` hat (wie `HasRight` nach T4; Rechte mit Geltungsbereich zählen nicht; E3).
- **Wechselwirkung mit Regelgruppen:** Gast-Rechte folgen dem Gastgeber in beide Richtungen. Bekommt der Gastgeber über eine Regelgruppe (z. B. eingetragene Abteilung) neu ein Modul-Recht, bekommt sein Gast die `guest_rights` dieses Moduls. Das ist vertretbar, weil Gast-Rechte nur über Objektfreigaben wirken; Gast-Rechte liegen bewusst außerhalb der Wegeliste in VS Abschnitt 6 (dort vermerken).
- **Gast-Rechte wirken nur über Objektfreigaben.** Ein Modul darf ein Recht nur dann in `guest_rights` aufnehmen, wenn es ohne Freigabe eines Mitglieds keinen Zugriff gibt; Beispiel `imkerei.helfen` (Abschnitt 11).
- **Mitglieder als Helfer** behalten ihre Rollen; die Beziehung gibt ihnen kein zusätzliches Recht.

## 8. Lebenszyklus

| Ereignis | Folge |
|---|---|
| Gast verlässt einen Gastgeber (`DELETE /api/v1/me/hosts/{id}`) | `endRelationTx`; war es die letzte: Gast gesperrt |
| Mitglied entfernt Helfer (`DELETE /api/v1/me/helpers/{id}`) | ebenso; ein Mitglied-Helfer bleibt unverändert |
| Austritt des Gastgebers (Sperre `member_left`, sofort oder täglicher Lauf) | alle Beziehungen (`endRelationTx`, `reason=host_left`) und offenen Einladungen enden in derselben Transaktion |
| Austritt mit künftigem Datum eingetragen | offene Einladungen widerrufen; Beziehungen bleiben bis zum Austritt |
| Löschung des Gastgebers (Frist **oder** Antrag eines aktiven Mitglieds) | vor dem Löschen `endRelationTx` je Beziehung (`reason=host_erased`); Kaskade nur Netz |
| Sperre des Gastgeber-Kontos durch die Administration | offene Einladungen widerrufen; Beziehungen bleiben, wirken aber nicht; Entsperren stellt sie her |
| Entzug von `core.guests.invite` | offene Einladungen widerrufen; Beziehungen bleiben (Helfer behalten, Lesen und Entfernen erlaubt) |
| Gast ohne Beziehung (auch schon gesperrt) | gesperrt `member_left`, `guest_ended_at`, Sitzungen weg; nach 7 Tagen (E5) gelöscht mit `/vos/erase` in allen Modulen. Der Löschlauf verlangt `NOT EXISTS (Beziehung)` |
| Administration entsperrt einen Gast | nur mit Beziehung; ohne Beziehung `409 guest_without_host` |
| Gast 12 Monate ohne Anmeldung (E6) | Hinweis an die Gastgeber, nach weiteren 30 Tagen Beziehungen beendet (Job 6) |
| Administration sperrt/löscht Gast (`core.accounts.manage`) | wie bei jedem Konto; Löschen beendet alle Beziehungen (`reason=account_deleted`) |

**Lesestellen von `disabled_reason`** (je ein Test mit Gast): `deleteErased` (`auth.go`, schließt `kind='guest'` aus; löscht keinen Gast vor Ablauf der 7 Tage), `LockLeftMembers`, Entsperren (`lock.go`, für Gäste `409 member_left` bzw. `guest_without_host`), `ListAccounts`/`http_accounts.go` (Gast zeigt nicht „Mitglied ausgetreten“, sondern „Gast ohne Gastgeber“), `recover.go`, Auskunft `dataexport`.

**Weitere Stellen mit „Konto ohne Mitglied“:** `LinkMemberTx` (`lock.go`, `POST /api/v1/members/self`) bekommt `AND kind = 'regular'`, damit ein Gast als `ErrMemberLinked`/`409` statt als 500 am `CHECK` endet; `memberdir` und `roledir` filtern `kind='guest'`.

## 9. Datenschutz (DSGVO)

- **Rechtsgrundlage:** Konto des Gasts Art. 6 Abs. 1 lit. b (Nutzungsverhältnis mit dem Verein, freiwillig durch Annahme); Beziehung, Notiz und Sichtbarkeit für Gastgeber und Module lit. f (Zusammenarbeit, die das Mitglied angestoßen und der Gast angenommen hat).
- **Zweck:** Zusammenarbeit eines Mitglieds mit selbst gewählten Helfern in Modulen.
- **Datenarten minimal:** Anzeigename (selbst gewählt), Faktoren und Sitzungen, Beziehungen (Kennungen, Zeitpunkt, Notiz des Gastgebers), Einladungen (Hash, Gastgeber, Gedächtnisstütze bis Annahme oder Ablauf). **Kein Kontaktweg** (E2).
- **Informationspflicht (Art. 13):** Die Annahmeseite zeigt vor dem Passkey Verantwortlichen (*Verein → Datenschutz*), Zweck, Daten, Fristen, **Weitergabe von Anzeigename und Beziehung an Module, in denen der Gastgeber arbeitet**, Link zur Datenschutzerklärung und einen **Hinweis zum Mindestalter** („Unter 16 Jahren nur mit Zustimmung der Eltern“, Art. 8 analog; Kinder von Imkern sind ein realer Fall). Text über i18n.
- **Auskunft:** *Konto → Meine Daten* gilt auch für Gäste; neu `core/helpers.json` (Gastgeber bzw. Helfer mit Anzeigenamen, seit wann; beim Gastgeber auch die Notiz). **Auskunft und Löschung durch die Administration je Konto** (für Gäste ohne Passkey, gesperrte Gäste in der Frist, schriftliche Anfragen) kommen in Job 3, **vor** jeder Gast-Unterstützung in Modulen; bis dahin ist `guests_enabled` ab Werk aus.
- **Löschung:** Abschnitt 8; Löschweitergabe an Module über das bestehende Erasure-Verfahren, auch nach Restore (`erasure_replays`). Abgelaufene Einladungen löscht `PurgeExpired`.
- **Verarbeitungsverzeichnis:** Eintrag `helpers` in `records.Core` (inkl. Übermittlung an Module mit `core.helpers.read`) und `docs/datenschutz/gaeste.md`; Imkerei ergänzt `/vos/records`.
- **Prüfprotokoll:** `guest.invite_create`, `guest.invite_revoke` (`reason` = `host`, `host_locked`, `host_leaving`, `right_revoked`), `guest.accept` (bei neuem Konto zusätzlich `account.create` mit `kind=guest`), `helper.add`, `helper.remove` (`reason` = `host`, `helper`, `host_left`, `host_erased`, `account_deleted`), `account.lock`/`account.delete` mit `reason=guest_ended`. Ziel `member/<Gastgeber>` bzw. `principal/<Konto>`, nie Namen, `label` oder `note`.
- **Logs:** keine Kennungen, Namen, Labels, Notizen oder Tokens.

## 10. Transport und Systemkopie

**Nie transportiert:** Gastkonten, Beziehungen, Einladungen, `guests_enabled` (Personen bzw. Betriebsentscheidung, `konzept-systemlandschaft.md` Abschnitt 5). Transportiert werden nur Manifeste mit `guest_rights`; die Bestätigung erfolgt in der Produktion im Zustimmungsdialog. Neue oder erweiterte `guest_rights` (Update, auch per Transport) wirken erst nach erneuter Bestätigung; bis dahin gelten die zuletzt bestätigten. Die Systemkopie Produktion → Test enthält keine Gäste.

## 11. Änderungen am Modul Imkerei (Job 5)

- Manifest: Berechtigung `core.helpers.read`, neues Recht `imkerei.helfen` („an freigegebenen Ständen mitarbeiten“) in `provides.rights` und `provides.guest_rights`.
- Wer nur `imkerei.helfen` hat, sieht nur freigegebene Stände; eigene Stände, Lager, Futtersorten, Mittel und Bestandsbuch: `403`. Was er an einem Stand darf, bestimmt wie heute die Freigabe-Rolle (`EDITOR`/`VIEWER`).
- `GET /api/directory`: zuerst „Meine Helfer“ des Aufrufers (aus dem Helferverzeichnis, mit `guest`), dann Mitglieder wie bisher; zwei Abschnitte, Kennzeichen „Gast“, Hinweis auf „Helfer einladen“ im Kern.
- Abgleich: eine Freigabe an `sub` zählt, wenn `sub` im Mitgliederverzeichnis steht **oder** das Paar (Halter-`sub`, `sub`) im Helferverzeichnis. Freigabe an einen Gast fremder Gastgeber: `400`.
- Namen aus beiden Verzeichnissen; Frische und „im Zweifel geschlossen“ für beide. Mehrfacheinträge nicht anzeigen.
- Fristen unverändert (30 Tage `missing_since`), `/vos/records`, README, `docs/datenschutz/imkerei.md`.

## 12. Bedrohungsmodell

| Angreifer / Fehler | Ziel | Gegenmittel |
|---|---|---|
| Mitglied mit `core.guests.invite` | Fremde Person vortäuschen, Konten massenhaft anlegen | Kennzeichen „Gast“, Namen ohne unsichtbare Zeichen, keine Auffindbarkeit, Grenzen, Tageslimit, frische Bestätigung, Prüfprotokoll |
| Mitglied nach Entzug/Sperre/Austritt | offene Links weiter nutzen | erneute Prüfung bei `begin`/`finish`/`POST /me/hosts`, Widerruf offener Einladungen |
| Gast | Mitglieder ausforschen, Kontakt aufnehmen | nicht in Verzeichnissen, kein Chat, kein Kalender `all`, keine Kern-Rechte, zentrale Sichtbarkeitsfunktion |
| Gast | Rechte ausweiten | Trigger gegen Rollen; Gast-Rechte nur berechnet, nur aus bestätigten `guest_rights`, nur bei Gastgeber mit vereinsweitem Modul-Recht; `recover` lehnt Gäste ab |
| Gast | fremde Beziehungen/Einladungen löschen (IDOR) | jede `{id}` an Mitglied bzw. Konto der Sitzung gebunden, sonst `404` |
| Lebenszyklus-Lücke (Kaskade, schon gesperrter Gast) | Gast bleibt ohne Gastgeber aktiv bzw. ewig gespeichert | eine Dienstfunktion für die Invariante, täglicher Reparaturlauf, Entsperren ohne Beziehung `409` |
| Fremdes Gerät angemeldet | Einladung landet am falschen Konto | Annahme nennt Konto, frische Bestätigung, „anderes Konto“ |
| Abgefangener Link | Konto unter fremdem Namen | 256 Bit, Fragment, einmalig (atomar), 7 Tage, Widerruf; Benachrichtigung des Gastgebers mit Notiz; ohne Freigabe kein Zugriff |
| Kompromittiertes Modul | Helfer-Graph abziehen | eigene Berechtigung, nur Paare eigener Nutzer, Gäste nur bei bestätigten `guest_rights`, paarweise Kennungen |
| Bestehender Code mit „Konto ohne Mitglied“ / `member_left` | Gast falsch behandelt | `kind` explizit; Liste der Stellen mit Test (Abschnitt 8) |

## 13. Oberfläche

- **Mitglied – *Konto → Meine Helfer*:** Liste (Name, Notiz, „Gast“ oder „Mitglied“, seit), „Entfernen“ mit Bestätigung; offene Einladungen mit Gedächtnisstütze, Ablauf, „Widerrufen“. Assistent „Helfer einladen“: Erklärung → Gedächtnisstütze → frische Bestätigung → Link und QR-Code mit „Kopieren“/„Teilen“; „Später“ und „Jetzt nicht“. Ohne Recht oder bei `guests_enabled` aus ist „Einladen“ ausgeblendet.
- **Gast – `/gast-einladung`:** Gastgeber, Vereinsname, Datenschutzhinweis mit Mindestalter, Anzeigename, Passkey; angemeldet „Annehmen als …“ bzw. „anderes Konto“. Danach Startseite „Du bist Gast bei …“.
- **Gast – *Konto → Meine Gastgeber*:** Liste, „Verlassen“ (letzter Gastgeber: Warnung „Dein Konto wird gesperrt und nach 7 Tagen gelöscht“).
- **Verwaltung:** *Verein → Einstellungen* Schalter „Gäste zulassen“ mit Hinweis; *Konten* Filter „Gäste“, Spalte Art, Zahl der Gastgeber, mit `core.accounts.read` die Gastgeber. Alle Texte über i18n (de, en), Material-3-Tokens, WCAG 2.2 AA.

## 14. Jobs und Reihenfolge

| # | Job | Inhalt | braucht |
|---|---|---|---|
| 1 | **Gäste 1: Kern** | Migration, Schalter `guests_enabled`, Recht, Einladung, Annahme, erneute Prüfung, Widerruf, Beziehungen, Invariante + Reparaturlauf, Abschottung inkl. zentraler Sichtbarkeitsfunktion, `recover`, API, Prüfprotokoll, Benachrichtigung, Auskunft `core/helpers.json` | – |
| 2 | **Gäste 2: Oberfläche** | Meine Helfer, Assistent, `/gast-einladung`, Meine Gastgeber, Gast-Startseite, Schalter, Verwaltung Konten, Hilfe, Browserprüfung | 1 |
| 3 | **Gäste 3: Auskunft und Löschung je Konto** (vorgezogen) | Admin-Auskunft (`core.privacy.manage`) und -Löschung für Konten ohne Mitglied; danach Freigabe von `guests_enabled` in der Doku | 1 |
| 4 | **Gäste 4: Modul-Vertrag** | `provides.guest_rights`, `core.helpers.read`, `GET /api/v1/module/helpers`, `vos-helpers.v1`, Zustimmungsdialog (inkl. erneuter Bestätigung), berechnete Gast-Rechte, OIDC/Leiste, `vos_guest` | 3; nach VS-Job 3 |
| 5 | **Imkerei: Helfer und Gäste** | Abschnitt 11 | 4 |
| 6 | **Gäste 6: Pflege** | Inaktivitätsfrist mit Hinweis, „Wiederherstellen“ innerhalb der 7 Tage, Grenzen als Einstellung | 1, 2 |

Einordnung Vereinsstruktur: unabhängig von VS T2–T5. Job 1 legt den Rollen-Trigger an; VS T4 übernimmt ihn für `scoped_role_assignments` und führt `core.guests.invite` in `scopable=false`. VS Abschnitt 6 bekommt den Vermerk, dass Gast-Rechte außerhalb der Wegeliste liegen. VS T3 Weg 6 betrifft Gast-Einladungen nicht (kein Mitglied, keine Rolle), Job 1 übernimmt aber dessen erneute Prüfung beim Einlösen. Migration: nächste freie zur Bauzeit (heute 0041).

## 15. Entscheidungen (mit Empfehlung)

| # | Frage | Empfehlung |
|---|---|---|
| E1 | Wer darf einladen? | Recht `core.guests.invite` (`scopable=false`) plus aktives Mitglied; erneute Prüfung beim Einlösen, Widerruf offener Einladungen bei Entzug/Sperre/Austritt. |
| E2 | Kontaktweg beim Gast? | Nein. Passkey verloren: neue Einladung, altes Konto endet mit der Beziehung; `recover` lehnt Gäste ab. |
| E3 | Gast-Rechte nur, wenn ein Gastgeber Rechte im Modul hat? | Ja, nur vereinsweite Rechte des Gastgebers; wirkt in beide Richtungen (auch über Regelgruppen). |
| E4 | Grenzen | 20 Beziehungen, 5 offene Einladungen je Gastgeber, 20 Gastgeber je Gast, dazu 10 Einladungen je Gastgeber und 24 h; Konstanten, später Einstellung. |
| E5 | Frist bis zur Löschung eines Gasts ohne Beziehung | 7 Tage; greift dank Invariante und Reparaturlauf für jeden Gast. |
| E6 | Inaktive Gäste | 12 Monate ohne Anmeldung → Hinweis, nach 30 Tagen Beziehungen beendet (Job 6). |
| E7 | Mitglied als Helfer nur nach Zustimmung? | Ja (Annahme mit Nennung des Kontos und frischer Bestätigung); Modul-Freigaben an Mitglieder wie heute. |
| E8 | Externe Anbieter für Gäste? | In Job 1 nur Passkey; später wie bei Mitgliedern. |
| E9 | Sieht die Administration die Gastgeber eines Gasts? | Ja, mit `core.accounts.read`; nie im Modul-Verzeichnis anderer. |
| E10 | Gast-Rechte bestätigen | Im Zustimmungsdialog bei Installation und Update; neue oder erweiterte `guest_rights` (auch per Transport) erst nach erneuter Bestätigung. |

Review 2026-11-16: eingearbeitet (Security-Review Befunde 1–13 und Bewertung E1–E10; Code-Review 1–7: Kommentar an `member_left`-Lesestellen, keine tote Prüfung in `effective_admins`, `LinkMemberTx` mit `kind`-Prüfung).
