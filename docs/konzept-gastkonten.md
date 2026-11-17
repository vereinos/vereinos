# Konzept: Gastkonten und Helfer je Mitglied

**Entschieden 2026-11-16 (Maintainer):** alle Empfehlungen E1–E13 angenommen, ebenso das Menü „Mein Gastzugang“.

Stand 2026-11-16. Anlass: VM-Test 2026-11-16, Modul Imkerei – eine Halterin kann Helfer nur aus dem Mitgliederverzeichnis des Kerns wählen (`modules/imkerei/README.md` „Freigaben“, `GET /api/directory`, `core/internal/memberdir`). Ehepartner und Freunde fehlen, weil heute jedes Konto über eine Einladung für ein Mitglied entsteht (`docs/rollen.md`, `core.accounts.invite`). **Bindende Entscheidung Maintainer 2026-11-16:** Helfer bzw. Gäste gibt es **pro Mitglied**; ein Helfer **muss kein Mitglied sein, kann es aber**. **Zweite bindende Entscheidung 2026-11-16** (Abschnitt 16): Gäste gibt es nur für Module, sie landen direkt im Modul und melden sich per Einmal-Link auf dem Handy an (Geräte-Sitzung 90 Tage, Passkey optional, kein Passwort, keine E-Mail). Grundlage: `docs/architektur.md`, `docs/rollen.md`, `docs/mitglieder.md`, `docs/konzept-vereinsstruktur.md`, `docs/konzept-systemlandschaft.md`, `docs/datenschutz/{anmeldung,mitgliederverzeichnis,auskunft,loeschung}.md`, Kern-Pakete `auth`, `members`, `memberdir`, `roles`, `access`, `oidc`, `notify`, Migrationen `0005`, `0008`, `0009`, `0010`, `0036`, `sdk/kern-erreichen.md`, `sdk/topbar.md`, Job `handy-angemeldet-bleiben-931a` (Geräte-Sitzung). Spec für Job 1: `spec.md` daneben. Reviews: `review-security-konzept.md`, `review-code-konzept.md`, `review-security-konzept-2.md`.

## 1. Ziel

Ein Mitglied lädt Menschen, mit denen es im Verein arbeitet, selbst ein – auch ohne Mitgliedschaft. Das Mitglied schickt einen Link aufs Handy (WhatsApp, SMS); der Gast tippt auf „Annehmen“ und bleibt auf diesem Handy angemeldet (90 Tage ohne Nutzung, höchstens 180 Tage), ohne Passwort, ohne E-Mail, ohne Passkey-Pflicht. Er landet direkt im Modul (zuerst Imkerei), sieht nichts vom Verein außer dem, was „sein“ Mitglied ihm dort freigibt, und verschwindet von selbst, wenn keine Beziehung mehr besteht. Der Verein bekommt keine zweite, schlecht gepflegte Personenkartei: Gäste sind keine Mitglieder, stehen in keiner Mitgliederliste und in keinem Vereins-Verzeichnis.

## 2. Begriffe

| Begriff | Bedeutung |
|---|---|
| **Gast** | Person mit einem Konto der Art `guest`: ohne Mitglied, ohne Rolle, nur über mindestens eine Beziehung zu einem Mitglied im System. |
| **Helfer** | jedes Konto (Gast **oder** Mitglied), das ein Mitglied in seine Liste „Meine Helfer“ aufgenommen hat. „Gast“ ist die Kontoart, „Helfer“ die Beziehung. |
| **Gastgeber** (einladendes Mitglied) | das Mitglied, zu dessen Liste der Helfer gehört. Ein Gast kann mehrere Gastgeber haben. |
| **Haupt-Gastgeber** | der Gastgeber mit der ältesten Beziehung zu einem Gast, also zuerst das Mitglied, dessen Einladung das Gastkonto angelegt hat. Endet diese Beziehung, rückt der Gastgeber mit der nächstältesten nach. Nur er erzeugt Anmeldelinks (E11). |
| **Beziehung** | Eintrag „Mitglied M hat Helfer K“ (n:m). Grundlage aller Gast-Rechte. |
| **Gast-Link** | Einmal-Link `<public_url>/gast#<token>`. Zwei Arten: **Einladung** (legt Gast und Beziehung an, 7 Tage gültig) und **Anmeldelink** („Neuen Link senden“: meldet einen bestehenden Gast auf einem Gerät an und ersetzt alle bisherigen Zugänge, 24 Stunden gültig; E12). |
| **Geräte-Sitzung** | Sitzung aus Job `handy-angemeldet-bleiben-931a`: 90 Tage, bei Nutzung verlängert, höchstens 180 Tage ab der letzten Bestätigung, mit grobem Gerätenamen („Android · Chrome“). Für einen Gast ohne Passkey der **einzige** Zugang. |
| **Meine Helfer** | die Kontakt-Liste eines Mitglieds; nur das Mitglied selbst, die Administration (Abschnitt 9) und Module mit eigener Berechtigung (Abschnitt 6) sehen sie. |
| **Gast-Recht** | ein Modul-Recht, das ein Modul ausdrücklich für Gäste freigibt (`provides.guest_rights`) und das nur über Freigaben an einzelnen Objekten wirkt. |

## 3. Datenmodell

```
accounts.kind            TEXT NOT NULL DEFAULT 'regular' CHECK (kind IN ('regular','guest'))
                         CHECK (kind <> 'guest' OR member_id IS NULL)
accounts.guest_ended_at  TEXT  – Zeitpunkt, zu dem die letzte Beziehung eines Gasts endete; Basis der Löschfrist
helper_relations         id UUIDv4, host_member_id → members (CASCADE, nur Netz), helper_account_id → accounts (CASCADE),
                         note (0–64 Zeichen, nur für den Gastgeber, aus dem label der Einladung), created_at;
                         UNIQUE (host_member_id, helper_account_id);
                         Haupt-Gastgeber = Beziehung mit kleinstem (created_at, id) je Gast, abgeleitet, keine eigene Spalte
guest_links              id UUIDv4, token_hash (SHA-256, UNIQUE), host_member_id → members (CASCADE),
                         account_id → accounts (CASCADE) – NULL = Einladung, gesetzt = Anmeldelink für diesen Gast,
                         label (0–64 Zeichen, nur Einladung, nur für den Gastgeber), created_at,
                         expires_at (Einladung 7 Tage, Anmeldelink 24 Stunden);
                         UNIQUE (account_id) WHERE account_id IS NOT NULL – höchstens ein offener Anmeldelink je Gast
sessions (Job 931a)      Geräte-Sitzung: 90 Tage gleitend, höchstens 180 Tage ab verified_at, Token-Rotation, device_name (grob, aus User-Agent)
club.guests_enabled      INTEGER NOT NULL DEFAULT 0 – Gast-Einladungen zugelassen (Abschnitt 14)
```

- **Gast = Konto ohne Mitglied mit `kind='guest'`.** Konten ohne Mitglied gibt es schon (Ersteinrichtung, `member_erased_at`); `kind` unterscheidet sie. `kind` ändert sich nie (Trigger `BEFORE UPDATE OF kind`).
- **Zugang eines Gasts:** eine Geräte-Sitzung aus Job 931a, entstanden durch das Einlösen eines Gast-Links; optional zusätzlich Passkeys. **Kein Passwort, keine E-Mail, kein TOTP, keine externen Anbieter.** Das Einlösen eines **Anmeldelinks** löscht in derselben Transaktion **alle Sitzungen und alle Passkeys** des Gasts („bindet genau dieses Gerät“, ersetzt alle bisherigen Zugänge); ohne Passkey hat ein Gast damit höchstens ein angemeldetes Gerät. Der Link ist für Gäste der einzige Weg zur Wiederherstellung und muss deshalb auch einen Passkey beenden, den jemand mit einem abgefangenen Link angelegt hat. „Gerät gebunden“ heißt technisch: Sitzungs-Cookie dieses Browsers (`__Host-`, `HttpOnly`, `Secure`, `SameSite=Strict`, Token-Rotation aus 931a), keine Geräte-Attestierung.
- **Obergrenze 180 Tage:** Die Obergrenze `DeviceMaxSinceConfirm` aus 931a (180 Tage ab `verified_at`) gilt auch für Gäste, ohne Ausnahme. Ein Gast ohne Passkey kann sich nicht erneut bestätigen; seine Geräte-Sitzung endet also spätestens 180 Tage nach dem Einlösen, auch bei täglicher Nutzung, und er braucht dann einen neuen Link. Ein gestohlenes Cookie lebt so nie unbegrenzt. Mit Passkey verlängert eine Passkey-Bestätigung wie bei Mitgliedern.
- **Eigener Weg zur Geräte-Sitzung:** 931a legt fest, dass nur `login/finish` (Passkey) eine Geräte-Sitzung erzeugt. Job 1 ergänzt genau einen zweiten, benannten Weg `auth.createDeviceSessionTx`, den nur `guest-link/accept` aufruft; er gibt immer ein neues Token aus und setzt `verified_at` auf den Zeitpunkt des Einlösens.
- **Faktorlose Gäste im bestehenden Code:** Ein Gast ohne Passkey ist ein Konto ohne Faktor. `restricted()` (Pflicht zum zweiten Faktor nach `MaxFactorlessLogins`) nimmt Gäste nur über `kind` aus, das `loadSession` aus der Datenbank liest (nie aus Anfrage oder Cookie); `factorless_logins` wird für Gäste nie erhöht; die Bedingung `f.admin` bleibt in der Formel (ein Gast kann wegen des Triggers nie Admin sein, sie schadet aber nicht). `fresh()` bleibt für faktorlose Konten immer falsch; Gäste brauchen keine frische Bestätigung (Abschnitt 4, „Was ein Gast darf“).
- **Fenster für den ersten Passkey:** Den ersten Passkey kann ein Gast nur innerhalb von 10 Minuten nach dem Einlösen eines Links anlegen (bestehendes `requireSetupFresh`). `verified_at` setzen nur `accept` und eine Passkey-Bestätigung; die Bestätigung per Knopf bei `POST /api/v1/me/hosts`, die Token-Rotation (931a) und jede andere Aktivität setzen es **nicht**, damit sich das Fenster nicht erneut öffnet. Eine gestohlene Sitzung kann so keinen Passkey anlegen; ein Passkey aus einem abgefangenen Link endet mit dem nächsten Anmeldelink oder mit „Zugang zurücksetzen“ (Abschnitt 4), und alle Gastgeber werden über jeden neuen Passkey benachrichtigt.
- **Mitglied als Helfer** braucht kein neues Konto: Die Beziehung zeigt auf das bestehende Konto des Mitglieds (`kind='regular'`). Endet sie, ändert sich am Konto nichts. Anmeldelinks gibt es nur für Gäste; Mitglieder melden sich wie bisher an (Handy: Job 931a).
- **Gastgeber ist das Mitglied, nicht sein Konto**, weil die Beziehung mit dem Austritt bzw. der Löschung des Mitglieds enden soll. Handeln kann nur das aktive Konto des Mitglieds.
- **Keine Rollen für Gäste**, in der Datenbank durchgesetzt: Trigger auf `role_assignments` (und ab VS T4 auf `scoped_role_assignments`) lehnt `principal_id` mit `kind='guest'` ab. Damit greifen alle Regeln gegen Rechteausweitung und „Immer ein Admin“ unverändert; `effective_admins` (0036) braucht keine Änderung, weil ein Gast dort ohne Rollenzuweisung nie ankommt (kein toter Code, Code-Review 2).
- **Sperre:** `disabled_reason` hat einen festen `CHECK` (`admin`, `member_left`, Migration 0009); ein Umbau der viel referenzierten Tabelle `accounts` wäre riskanter als der Umweg (Code-Review 1). Gäste ohne Beziehung werden deshalb mit `disabled_reason='member_left'` gesperrt und `guest_ended_at` gesetzt; das Prüfprotokoll trägt `reason=guest_ended`. `member_left` bedeutet damit „ausgetreten **oder** Gast ohne Beziehung“; jede Stelle, die den Wert liest, bekommt einen Kommentar und einen Test (Abschnitt 8, „Lesestellen“).
- **Invariante (eine Stelle):** *Gast ohne Beziehung ⇒ gesperrt mit `member_left` und `guest_ended_at`.* Durchgesetzt in **einer** Dienstfunktion `endRelationTx` (Beziehung löschen, Prüfprotokoll `helper.remove`, danach Invariante prüfen und ggf. sperren, Sitzungen und offene Anmeldelinks beenden). Alle Wege zum Ende einer Beziehung rufen sie auf, auch die Löschung des Gastgeber-Mitglieds **vor** dem `DELETE FROM members`; die Kaskade bleibt nur Netz. Ist der Gast schon gesperrt (z. B. `admin`), setzt sie trotzdem `guest_ended_at` und stellt `disabled_reason` auf `member_left`. Endet nur eine von mehreren Beziehungen, löscht sie einen offenen Anmeldelink, den genau dieser Gastgeber erzeugt hat.
- **Sicherheitsnetz:** der tägliche Lauf sucht `kind='guest' AND guest_ended_at IS NULL AND NOT EXISTS (Beziehung)` und wendet dieselbe Funktion an (Prüfprotokoll mit `reason=guest_ended`, Detail `repair`).
- **Grenzen (E4):** je Gastgeber höchstens 20 Beziehungen und 5 offene Einladungen, je Gast höchstens 20 Gastgeber; dazu höchstens 10 erzeugte Gast-Links (Einladungen **und** Anmeldelinks) je Gastgeber und 24 Stunden (zählt auch widerrufene und eingelöste), damit Entfernen und neu Einladen nicht beliebig viele Konten oder Geräte erzeugt.

## 4. Einladung, Annahme und neuer Link

**Schalter `guests_enabled`** (Verein → Einstellungen, ab Werk aus): ohne ihn lehnt der Kern Erzeugen und Einlösen von Gast-Links mit `409 guests_disabled` ab. Die Administration darf ihn einschalten, seit Auskunft und Löschung je Konto bereitstehen (Job 3, Abschnitt 14).

**Recht `core.guests.invite`** („Gäste und Helfer einladen“): neues Kern-Recht, ab Werk bei niemandem außer `admin`, nicht explizit, **`scopable=false`** (Liste VS T4 c): Es wirkt nur vereinsweit. Typisch vergibt der Verein es über eine Rolle „Imker“. Zusätzlich muss das handelnde Konto **zu einem aktiven Mitglied** gehören (ohne erreichtes oder eingetragenes Austrittsdatum: `409 member_leaving`); ein Konto ohne Mitglied bekommt `409 no_member`. Ein Recht statt „jedes Mitglied darf“ (E1): Der Verein entscheidet, wer Fremde ins System bringt, und kann es mit einem Klick entziehen.

**Einladung erzeugen** (`POST /api/v1/me/helpers/invites {"label"?}`): frische Bestätigung des Mitglieds (10 Minuten, wie `core.accounts.invite`), Ratenbegrenzung, Grenzen aus Abschnitt 3. Token 32 Byte aus `crypto/rand`, nur SHA-256 gespeichert, Link `<public_url>/gast#<token>` einmal als Text und QR-Code mit „Kopieren“/„Teilen“ (Web Share → WhatsApp, SMS), 7 Tage, einmal einlösbar. `label` ist eine Gedächtnisstütze nur für den Gastgeber („Schwager Tom“), ohne Steuerzeichen. Kein E-Mail-Versand; das Mitglied gibt den Link selbst weiter. Abgelaufene Links löscht `PurgeExpired` (wie `invitations`).

**Neuen Link senden** (`POST /api/v1/me/helpers/{id}/link`, nur für Helfer mit `kind='guest'`): gleiche Bedingungen wie Einladen (Recht, aktives Mitglied, Schalter, frische Bestätigung, Tageslimit), zusätzlich **nur der Haupt-Gastgeber** (E11); andere Gastgeber bekommen `409 not_primary` und sehen „Einen neuen Link sendet *Erika*“. Sonst könnte ein Mit-Gastgeber den Link selbst einlösen, als der Gast auftreten und die Freigaben der anderen Gastgeber lesen – Benachrichtigung und Prüfprotokoll würden das erst danach zeigen. Endet die Beziehung des Haupt-Gastgebers, rückt der Gastgeber mit der nächstältesten Beziehung nach (abgeleitet aus `created_at`, `endRelationTx` muss nichts pflegen). Der Link gilt 24 Stunden (E12) und ersetzt einen offenen Anmeldelink dieses Gasts. Für neues Handy, abgelaufene Geräte-Sitzung, verlorenen Passkey. Konto, Beziehungen und Freigaben bleiben; Sitzungen und Passkeys ersetzt das Einlösen (Abschnitt 3). Hat der Gast weitere Gastgeber, bekommen sie eine Benachrichtigung („Erika hat für Tom einen neuen Link erstellt“).

**Zugang zurücksetzen** (`POST /api/v1/me/helpers/{id}/reset`, nur Gäste, **jeder** Gastgeber, ohne frische Bestätigung, weil schützend): löscht alle Sitzungen **und alle Passkeys** des Gasts (`helper.access_reset` mit Anzahl Sitzungen und Passkeys, ohne Namen) und den offenen Anmeldelink. Die Beziehung bleibt; der Gast braucht einen neuen Link vom Haupt-Gastgeber. **Zugang beenden** heißt Helfer entfernen (Abschnitt 8). `GET /api/v1/me/helpers` zeigt bei Gästen die angemeldeten Geräte (Gerätename, verbunden seit; keine letzte Nutzung, keine IP), **„Passkey eingerichtet: ja/nein“**, ob man selbst Haupt-Gastgeber ist, und einen offenen Anmeldelink mit Ablauf.

**Erneute Prüfung des Gastgebers beim Einlösen** (wie VS Abschnitt 6, Weg 6): Bei `peek`, `accept` (in der Transaktion) und `POST /api/v1/me/hosts` gilt ein Gast-Link nur, wenn `guests_enabled` an ist, das Gastgeber-Mitglied kein `left_on` hat, sein Konto aktiv ist und `core.guests.invite` hat und – beim Anmeldelink – die Beziehung zum Gast noch besteht und der Gast nicht gesperrt ist; sonst `401 invalid_token` wie jeder ungültige Link. **Widerruf offener Links:** Sperre des Gastgeber-Kontos, eingetragener Austritt und Entzug von `core.guests.invite` löschen die offenen Gast-Links des Mitglieds in derselben Transaktion (`guest.link_revoke`, `reason` = `host_locked`, `host_leaving`, `right_revoked`). Die Prüfung beim Einlösen bleibt maßgeblich, falls ein Weg (z. B. später Gruppen) den Widerruf nicht auslöst.

**Einlösen – nie beim Aufruf, erst nach Klick.** `GET /gast` liefert nur die statische Seite; der Token steht im Fragment und erreicht den Server beim Aufruf nicht. Link-Vorschauen von Messengern (WhatsApp, Signal, Telegram) holen nur diese Seite und verbrauchen nichts. Die Seite fragt per `POST /api/v1/auth/guest-link/peek {token}` (verbraucht nichts, Ratenbegrenzung, `401 invalid_token`) Art des Links, Vereinsname und Anzeigename des Gastgebers ab und zeigt den Datenschutzhinweis (Abschnitt 9). Erst der Knopf „Annehmen“ bzw. „Auf diesem Gerät anmelden“ sendet `POST /api/v1/auth/guest-link/accept` (gleicher Ursprung). Die Seite setzt `Referrer-Policy: no-referrer`, `noindex` und entfernt das Fragment nach dem Lesen aus der Adresszeile. **Eingebaute Browser von Messengern** (Telegram, Instagram, teils WhatsApp) speichern das Cookie in ihrem eigenen Speicher, in den der Anbieter Skript einschleusen kann. `peek` meldet deshalb `in_app: true`, wenn der User-Agent zur Positivliste bekannter In-App-Browser gehört (wie die Gerätenamen aus 931a, User-Agent nicht gespeichert), und `/gast` bietet vor dem Knopf „Annehmen“ „Im Browser öffnen“ an – nur Hinweis, keine Sperre.

**Annahme einer Einladung** – ein Link, zwei Wege:
1. **Ohne Anmeldung:** Die Person wählt einen Anzeigenamen (1–64 Zeichen, Pseudonym erlaubt, `checkDisplayName`: keine Steuer-, Format- oder Bidi-Zeichen) und tippt „Annehmen“. `accept {token, display_name}` legt in einer Transaktion das Gastkonto, genau eine Beziehung und eine Geräte-Sitzung an und verbraucht den Link atomar (`DELETE … WHERE id = ?`, `RowsAffected == 1`, wie `invite.go`); von zwei gleichzeitigen `accept` gewinnt genau eines. Danach bietet ein Assistent „Passkey einrichten?“ mit „Später“ und „Jetzt nicht“ an (nur in den ersten 10 Minuten möglich, danach wieder nach einem neuen Link).
2. **Angemeldet** (Mitglied oder schon Gast eines anderen Mitglieds): Die Seite nennt das angemeldete Konto („Annehmen als *Erika*“) und bietet „Anderes Konto / neues Gastkonto“. `POST /api/v1/me/hosts {"token"}` legt nur die Beziehung an. Konten mit Faktor brauchen eine frische Bestätigung; ein Gast ohne Passkey bestätigt durch den Knopf (seine Geräte-Sitzung ist sein einziger Faktor).

Abgelehnt: eigener Link (`409 self`), schon bestehende Beziehung (`409 exists`), Grenze des Gasts (`409 limit`), Gastgeber nicht mehr berechtigt (`401 invalid_token`).

**Einlösen eines Anmeldelinks:** Die Seite nennt den Gast („Als *Tom* anmelden“) und weist darauf hin, dass alle bisherigen Geräte und Passkeys dabei enden; ist auf dem Gerät ein anderes Konto angemeldet, fragt sie vorher nach. `accept {token}` verbraucht den Link atomar und löscht in derselben Transaktion **alle** Sitzungen und **alle** Passkeys des Gasts; danach legt `createDeviceSessionTx` eine Geräte-Sitzung an (`guest.signin` mit Anzahl gelöschter Sitzungen und Passkeys, ohne Namen).

**Mitgeschickte Sitzung beim Einlösen (beide Arten):** `accept` beendet eine mitgeschickte Sitzung – auch die eines Mitglieds oder eines anderen Gasts – **auf dem Server** und gibt immer ein neues Token aus (wie 931a); das Überschreiben des Cookies allein reicht nicht (Schutz vor Session-Fixation).

**Benachrichtigung über `notify`** (Empfänger `MemberID`, Text über i18n): bei Annahme an den Gastgeber („Deine Einladung *Schwager Tom* wurde als *Tom* auf *Android · Chrome* angenommen“); beim Einlösen eines Anmeldelinks an **alle** Gastgeber des Gasts („*Tom* ist jetzt auf *iPhone · Safari* angemeldet, Link von *Erika*“); beim Anlegen eines Passkeys durch einen Gast an **alle** Gastgeber („*Tom* hat auf *Android · Chrome* einen Passkey eingerichtet“). Der `label` bleibt als `note` an der Beziehung, nur für den Gastgeber, und endet mit ihr. So fällt ein abgefangener Link vor der ersten Freigabe auf; der Gastgeber sieht Gerät und Passkey und kann den Zugang zurücksetzen.

**Was ein Gast im Kern darf** (Freigabeliste): eigene Sitzungen und Abmelden, `GET /api/v1/me` (mit `kind`), Anzeigename und Sprache ändern, ersten bzw. weiteren Passkey anlegen, umbenennen und entfernen (Regeln wie oben), Bestätigung per Passkey, Meine Daten (Auskunft), Meine Gastgeber (`GET`, `DELETE` „Verlassen“, `POST` angemeldet annehmen), Leiste, OIDC-Anmeldung an Modulen (erst ab Job 4). Keine dieser Aktionen braucht eine frische Bestätigung außer dem Passkey-Fenster. Gäste können kein weiteres Gerät per QR-Code verbinden (Job 931a); das tut nur der Haupt-Gastgeber mit einem neuen Link.

**Wo die Sperre greift (fail-closed):** Sitzungen werden heute an mehreren Stellen geprüft (`auth.Identify` als Authorizer der API, `CurrentSession` für OIDC und Leiste, `CheckSession` für laufende Terminal- und Modul-Sitzungen, `handler.current`/`currentSetup` im Mux `/api/v1/auth/*`, `terminal.go`). Eine Middleware um einen Mux würde nicht alle erfassen. Deshalb liegt die Sperre wie beim bestehenden `restricted()` **in `findSession`/`loadSession` selbst**: `Identify`, `CurrentSession` und `CheckSession` liefern für `kind='guest'` `ErrUnauthenticated` bzw. `ErrSessionEnded`. Nur eigene Funktionen `IdentifyGuest`/`currentGuest` lassen Gäste zu, und nur die Handler der Freigabeliste rufen sie auf. Die Liste nennt Methode und Muster genau, keine Präfixe: `POST /auth/logout`, `POST /auth/logout-all`, `GET`/`DELETE /auth/sessions[/{id}]`, `GET /auth/passkeys`, `POST /auth/passkeys/begin|finish`, `PATCH`/`DELETE /auth/passkeys/{id}`, `POST /auth/reauth/begin|finish` (nur Passkey), `GET /me`, die Endpunkte für Name und Sprache, Auskunft, `/me/hosts`, Leiste. **Ausdrücklich nicht** darauf: `totp/*`, `reauth/totp`, `cli/*`, `invite/*`, `recover/*` und `/oidc/*` (bis Job 4). Eine neue Route ohne Eintrag ist für Gäste damit automatisch gesperrt; ein Test erzeugt die Fälle aus den **registrierten** Routen aller Muxe, nicht aus einer Hand-Liste.

**Missbrauch „Konto für eine fremde Person“.** Ein Mitglied kann den Link selbst annehmen und ein Gastkonto unter fremdem Namen führen. Folgen begrenzt: Ein Gast hat keine Kern-Rechte, sieht keine Personen und bekommt Modul-Rechte nur über Objekte, die *seine* Gastgeber freigeben (Abschnitt 7). Gegen Täuschung: Kennzeichen „Gast“ (`vos_guest`, Helferverzeichnis, Verwaltung), keine Auffindbarkeit, Anzeigenamen ohne unsichtbare Zeichen, Prüfprotokoll mit Gastgeber. Gegen Massenanlage: Grenzen und Ratenbegrenzung je Tag. Gegen Übernahme über einen Mit-Gastgeber (Anmeldelink selbst einlösen): Anmeldelinks erzeugt nur der Haupt-Gastgeber (E11); dazu Benachrichtigung aller Gastgeber, Abmeldung des bisherigen Geräts (der echte Gast merkt es), Prüfprotokoll.

**Gerät neu, verloren oder Sitzung abgelaufen (E2):** Der Haupt-Gastgeber sendet einen neuen Link; das Konto bleibt. `vos-core recover` lehnt Gäste ab (bei fehlendem `admin` kein Link, Hinweis „Gastkonto: der Gastgeber sendet einen neuen Link“; die Auswahl ohne `--account` überspringt Gäste).

## 5. Was ein Gast sieht

- **Keine Kern-Oberfläche:** kein Schreibtisch, keine Verwaltung, keine Vereinsfunktionen (Mitglieder, Abteilungen, Rollen, Postfach, Kalender, Chat, MCP, Web-Terminal). Nach Annahme oder Anmeldung leitet der Kern direkt ins Modul: ein sichtbares Modul → dorthin; mehrere → das zuletzt genutzte; keins → Warteseite „Noch nichts freigegeben – *Erika* gibt dir in der Imkerei etwas frei“ mit Link „Mein Gastzugang“ (bis Job 4 immer diese Seite).
- **Obere Leiste:** Raster nur mit Modulen, in denen der Gast ein wirksames Gast-Recht hat, ohne „Verein“ und „Verwaltung“; keine Glocke, kein Chat, kein Postfach; rechts **„Abmelden“**. **Annahme:** Der Knopf „Abmelden“ öffnet ein kleines Menü mit „Abmelden“ und „Mein Gastzugang“ – in der Kern-Leiste **und** in der Leiste im Modul (`topbar.v1`, Job 4); die Warteseite verlinkt die Seite ebenfalls, weil Gäste direkt im Modul landen und die Kern-Leiste womöglich nie sehen. „Mein Gastzugang“ ist eine einzelne Kern-Seite unter der Freigabeliste (ihre Endpunkte prüft allein der Server) mit Anzeigename, Sprache, optional Passkey, Meine Gastgeber („Verlassen“, letzter Gastgeber: Warnung „Dein Konto wird gesperrt und nach 7 Tagen gelöscht“) und Meine Daten. Ohne sie könnte ein Gast Auskunft und Austritt (Art. 15, 17, 21 DSGVO) nur über den Verein wahrnehmen.
- **Zentrale Sichtbarkeitsfunktion:** Die Regel „Modul ohne `provides.rights` ist für jedes Konto sichtbar“ steht heute in `topbar`, `oidc`, `tiles/tiles.go`, `counters/counters.go`, `notify/notify.go` und `calendar/calendar.go`. Job 1 ersetzt sie durch **eine** Funktion `access.ModuleVisible(account, module)`, die `kind` berücksichtigt (Gast: nie, ab Job 4 nur mit wirksamem Gast-Recht). Alle Stellen nutzen sie; je Stelle ein Test mit Gast und Modul ohne Rechte.
- **Module:** OIDC-Codes für Gäste nur für Module mit bestätigten `guest_rights`, in denen der Gast ein wirksames Gast-Recht hat; sonst Fehlerseite ohne Weiterleitung. Das schließt Chat aus. Die Leiste im Modul zeigt für Gäste dasselbe Menü mit „Abmelden“ und „Mein Gastzugang“ (`topbar.v1` bekommt dafür einen Eintrag; Job 4).
- **Fail-closed bis Job 4:** Solange es keine Gast-Rechte gibt, bekommen Gäste für kein Modul einen Code.

## 6. Verzeichnis für Module: „Meine Helfer“ statt Vereins-Verzeichnis

- **Gäste stehen nie in `GET /api/v1/module/members`** (`memberdir` filtert `kind='guest'`) und nie im Rollenverzeichnis.
- **Neu `GET /api/v1/module/helpers`**, Manifest-Berechtigung `core.helpers.read`, nur über den Rückweg (öffentlich `404`), Basic-Auth mit Client-Secret, `ETag`, ohne Query, vollständig, sortiert, Logs ohne Kennungen – wie `memberdir`:

```json
{"helpers":[{"host":"<sub Gastgeber>","sub":"<sub Helfer>","name":"Tom","guest":true}]}
```

- `host` und `sub` sind paarweise Kennungen des Moduls; keine Konto- oder Mitglieds-IDs, keine `note`, keine Geräte. Enthalten sind nur Beziehungen, bei denen Gastgeber- und Helfer-Konto aktiv sind **und** das Gastgeber-Konto ein vereinsweites Recht dieses Moduls hat. **Gast-Einträge nur an Module, deren `guest_rights` die Administration bestätigt hat** (E10); andere Module bekommen nur Mitglied-Helfer.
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
| Mitglied entfernt Helfer („Zugang beenden“, `DELETE /api/v1/me/helpers/{id}`) | ebenso; ein Mitglied-Helfer bleibt unverändert |
| Gastgeber setzt Zugang zurück (`POST /api/v1/me/helpers/{id}/reset`, jeder Gastgeber) | alle Sitzungen und Passkeys des Gasts und sein offener Anmeldelink weg; Konto und Beziehungen bleiben; Zugang erst wieder per neuem Link |
| Haupt-Gastgeber sendet neuen Link (andere Gastgeber: `409 not_primary`) | offener Anmeldelink des Gasts ersetzt; beim Einlösen alle Sitzungen und Passkeys weg, mitgeschickte Sitzung beendet, neue Geräte-Sitzung, Benachrichtigung aller Gastgeber |
| Beziehung des Haupt-Gastgebers endet | Gastgeber mit der nächstältesten Beziehung wird Haupt-Gastgeber (abgeleitet) |
| Geräte-Sitzung 90 Tage ungenutzt oder 180 Tage nach Einlösen bzw. letzter Passkey-Bestätigung (Job 931a) | Sitzung abgelaufen; Gast braucht neuen Link (bzw. Passkey) |
| Austritt des Gastgebers (Sperre `member_left`, sofort oder täglicher Lauf) | alle Beziehungen (`endRelationTx`, `reason=host_left`) und offenen Gast-Links enden in derselben Transaktion |
| Austritt mit künftigem Datum eingetragen | offene Gast-Links widerrufen; Beziehungen bleiben bis zum Austritt |
| Löschung des Gastgebers (Frist **oder** Antrag eines aktiven Mitglieds) | vor dem Löschen `endRelationTx` je Beziehung (`reason=host_erased`); Kaskade nur Netz |
| Sperre des Gastgeber-Kontos durch die Administration | offene Gast-Links widerrufen; Beziehungen bleiben, wirken aber nicht; Entsperren stellt sie her |
| Entzug von `core.guests.invite` | offene Gast-Links widerrufen; Beziehungen bleiben (Helfer behalten, Lesen, Zugang zurücksetzen und Entfernen erlaubt; kein neuer Link) |
| Gast ohne Beziehung (auch schon gesperrt) | gesperrt `member_left`, `guest_ended_at`, Sitzungen und Links weg; nach 7 Tagen (E5) gelöscht mit `/vos/erase` in allen Modulen. Der Löschlauf verlangt `NOT EXISTS (Beziehung)` |
| Administration entsperrt einen Gast | nur mit Beziehung; ohne Beziehung `409 guest_without_host` |
| Gast 12 Monate ohne Nutzung (E6) | Hinweis an die Gastgeber, nach weiteren 30 Tagen Beziehungen beendet (Job 6) |
| Administration sperrt/löscht Gast (`core.accounts.manage`) | wie bei jedem Konto; Löschen beendet alle Beziehungen (`reason=account_deleted`) |

**Lesestellen von `disabled_reason`** (je ein Test mit Gast): `deleteErased` (`auth.go`, schließt `kind='guest'` aus; löscht keinen Gast vor Ablauf der 7 Tage), `LockLeftMembers`, Entsperren (`lock.go`, für Gäste `409 member_left` bzw. `guest_without_host`), `ListAccounts`/`http_accounts.go` (Gast zeigt nicht „Mitglied ausgetreten“, sondern „Gast ohne Gastgeber“), `recover.go`, Auskunft `dataexport`.

**Weitere Stellen mit „Konto ohne Mitglied“ bzw. „ohne Faktor“:** `LinkMemberTx` (`lock.go`, `POST /api/v1/members/self`) bekommt `AND kind = 'regular'`, damit ein Gast als `ErrMemberLinked`/`409` statt als 500 am `CHECK` endet; `memberdir` und `roledir` filtern `kind='guest'`; `restricted()`/`factorless_logins` (`auth.go`, `external.go`) nehmen Gäste aus.

## 9. Datenschutz (DSGVO)

- **Rechtsgrundlage:** Konto und Geräte-Sitzung des Gasts Art. 6 Abs. 1 lit. b (Nutzungsverhältnis mit dem Verein, freiwillig durch Annahme); Beziehung, Notiz, Gerätename für den Gastgeber und Sichtbarkeit für Module lit. f (Zusammenarbeit, die das Mitglied angestoßen und der Gast angenommen hat; Schutz vor abgefangenen Links). Das Sitzungs-Cookie ist technisch erforderlich (§ 25 Abs. 2 Nr. 2 TDDDG).
- **Zweck:** Zusammenarbeit eines Mitglieds mit selbst gewählten Helfern in Modulen.
- **Datenarten minimal:** Anzeigename (selbst gewählt), Geräte-Sitzung mit grobem Gerätenamen (Gerätetyp, System, Browser; keine Versionen, keine IP), optional Passkeys, Beziehungen (Kennungen, Zeitpunkt, Notiz des Gastgebers), Gast-Links (Hash, Gastgeber, Gedächtnisstütze bis Einlösen oder Ablauf). **Kein Kontaktweg** (E2): keine Telefonnummer, keine E-Mail – der Messenger-Versand läuft beim Mitglied, nicht über den Kern.
- **Informationspflicht (Art. 13):** Die Seite `/gast` zeigt **vor** dem Knopf „Annehmen“ Verantwortlichen (*Verein → Datenschutz*), Zweck, Daten (inkl. Gerätename, den der Gastgeber sieht), Fristen (Einladung 7 Tage, Anmeldelink 24 Stunden, Sitzung 90 Tage ohne Nutzung und höchstens 180 Tage ab Einlösen bzw. letzter Passkey-Bestätigung, Löschung 7 Tage nach Ende), **Weitergabe von Anzeigename und Beziehung an Module, in denen der Gastgeber arbeitet**, Link zur Datenschutzerklärung und einen **Hinweis zum Mindestalter** („Unter 16 Jahren nur mit Zustimmung der Eltern“, Art. 8 analog; Kinder von Imkern sind ein realer Fall). Text über i18n.
- **Auskunft:** *Mein Gastzugang → Meine Daten* (dieselbe Auskunft wie *Konto → Meine Daten*); neu `core/helpers.json` (Gastgeber bzw. Helfer mit Anzeigenamen, seit wann; beim Gastgeber auch Notiz und Gerätenamen seiner Gäste). **Auskunft und Löschung durch die Administration je Konto** (gesperrte Gäste in der Frist, Gäste ohne gültige Sitzung, schriftliche Anfragen) kommen in Job 3, **vor** jeder Gast-Unterstützung in Modulen (erledigt: *Konten → Auskunft* und *Löschen*); `guests_enabled` bleibt ab Werk aus.
- **Löschung:** Abschnitt 8; Sitzungen samt Gerätename nach Ablauf (Job 931a); Löschweitergabe an Module über das bestehende Erasure-Verfahren, auch nach Restore (`erasure_replays`). Abgelaufene Gast-Links löscht `PurgeExpired`.
- **Verarbeitungsverzeichnis:** Eintrag `helpers` in `records.Core` (inkl. Übermittlung an Module mit `core.helpers.read`) und `docs/datenschutz/gaeste.md`; Imkerei ergänzt `/vos/records`.
- **Prüfprotokoll:** `guest.link_create` (`kind` = `invite`|`signin`), `guest.link_revoke` (`reason` = `host`, `host_locked`, `host_leaving`, `right_revoked`, `replaced`), `guest.accept` (bei neuem Konto zusätzlich `account.create` mit `kind=guest`), `guest.signin` (mit Anzahl gelöschter Sitzungen und Passkeys), `helper.add`, `helper.remove` (`reason` = `host`, `helper`, `host_left`, `host_erased`, `account_deleted`), `helper.access_reset` (mit Anzahl Sitzungen und Passkeys), `account.lock`/`account.delete` mit `reason=guest_ended`. Ziel `member/<Gastgeber>` bzw. `principal/<Konto>`, nie Namen, Gerätenamen, `label` oder `note`.
- **Logs:** keine Kennungen, Namen, Gerätenamen, Labels, Notizen oder Tokens.

## 10. Transport und Systemkopie

**Nie transportiert:** Gastkonten, Beziehungen, Gast-Links, Sitzungen, `guests_enabled` (Personen bzw. Betriebsentscheidung, `konzept-systemlandschaft.md` Abschnitt 5). Transportiert werden nur Manifeste mit `guest_rights`; die Bestätigung erfolgt in der Produktion im Zustimmungsdialog. Neue oder erweiterte `guest_rights` (Update, auch per Transport) wirken erst nach erneuter Bestätigung; bis dahin gelten die zuletzt bestätigten. Die Systemkopie Produktion → Test enthält keine Gäste.

## 11. Änderungen am Modul Imkerei (Job 5)

- Manifest: Berechtigung `core.helpers.read`, neues Recht `imkerei.helfen` („an freigegebenen Ständen mitarbeiten“) in `provides.rights` und `provides.guest_rights`.
- Wer nur `imkerei.helfen` hat, sieht nur freigegebene Stände; eigene Stände, Lager, Futtersorten, Mittel und Bestandsbuch: `403`. Was er an einem Stand darf, bestimmt wie heute die Freigabe-Rolle (`EDITOR`/`VIEWER`). Die Startseite eines Gasts ist die Liste der freigegebenen Stände (Handy zuerst).
- `GET /api/directory`: zuerst „Meine Helfer“ des Aufrufers (aus dem Helferverzeichnis, mit `guest`), dann Mitglieder wie bisher; zwei Abschnitte, Kennzeichen „Gast“, Hinweis auf „Helfer einladen“ im Kern.
- Abgleich: eine Freigabe an `sub` zählt, wenn `sub` im Mitgliederverzeichnis steht **oder** das Paar (Halter-`sub`, `sub`) im Helferverzeichnis. Freigabe an einen Gast fremder Gastgeber: `400`.
- Namen aus beiden Verzeichnissen; Frische und „im Zweifel geschlossen“ für beide. Mehrfacheinträge nicht anzeigen.
- Fristen unverändert (30 Tage `missing_since`), `/vos/records`, README, `docs/datenschutz/imkerei.md`.

## 12. Bedrohungsmodell

| Angreifer / Fehler | Ziel | Gegenmittel |
|---|---|---|
| Mitglied mit `core.guests.invite` | Fremde Person vortäuschen, Konten massenhaft anlegen | Kennzeichen „Gast“, Namen ohne unsichtbare Zeichen, keine Auffindbarkeit, Grenzen, Tageslimit, frische Bestätigung, Prüfprotokoll |
| Mitglied nach Entzug/Sperre/Austritt | offene Links weiter nutzen | erneute Prüfung bei `peek`/`accept`/`POST /me/hosts`, Widerruf offener Links |
| Mitlesender im Messenger (Link abgefangen, weitergeleitet, Gruppenchat) | Gastkonto bzw. Gast-Gerät übernehmen | 256 Bit, Token im Fragment, einmal einlösbar (atomar), Einladung 7 Tage, Anmeldelink 24 Stunden, ein offener Anmeldelink je Gast, Widerruf; Benachrichtigung des Gastgebers bzw. aller Gastgeber **mit Gerätename**, auch bei neuem Passkey; Gastgeber sieht Gerät und Passkey und kann den Zugang zurücksetzen (Sitzungen **und** Passkeys); der nächste Anmeldelink löscht ebenfalls alle Passkeys; Passkey nur im 10-Minuten-Fenster, das sich nicht neu öffnet; der echte Gast sieht „Link schon benutzt“ und meldet sich; ohne Freigabe kein Zugriff |
| Link-Vorschau-Bot des Messengers | Link beim Abruf verbrauchen | Token im Fragment erreicht den Server beim `GET` nicht; `peek` verbraucht nichts; Einlösen nur per `POST` nach Klick, gleicher Ursprung; `no-referrer`, `noindex` |
| Mit-Gastgeber eines Gasts | Anmeldelink selbst einlösen, Freigaben anderer Gastgeber sehen | Anmeldelinks nur vom Haupt-Gastgeber (`409 not_primary`, E11); Benachrichtigung aller Gastgeber bei Erzeugen und Einlösen, bisheriges Gerät abgemeldet, Prüfprotokoll; „Zugang zurücksetzen“/„Zugang beenden“ für jeden Gastgeber |
| Messenger mit eingebautem Browser | Cookie der 90-Tage-Sitzung im Speicher des Anbieters | Hinweis „Im Browser öffnen“ vor „Annehmen“ (`peek` → `in_app`); Cookie `HttpOnly`; Obergrenze 180 Tage |
| Fremde Sitzung auf dem Gerät / Session-Fixation | vorher gesetztes Token weiter nutzen | `accept` beendet die mitgeschickte Sitzung auf dem Server und gibt immer ein neues Token aus |
| Dieb des Handys / kopiertes Sitzungs-Cookie | Zugang als Gast | Gastgeber setzt Zugang zurück, Gast verlässt; Cookie `HttpOnly`/`Secure`/`SameSite`, Token-Rotation, Ablauf nach 90 Tagen ohne Nutzung und spätestens 180 Tage nach Einlösen (931a); kein Passkey ohne frisches Einlösen; kein weiteres Gerät verbinden; Gast hat keine Kern-Rechte |
| Gast | Mitglieder ausforschen, Kontakt aufnehmen | keine Kern-Oberfläche, Freigabeliste der Kern-Endpunkte, nicht in Verzeichnissen, kein Chat, kein Kalender, zentrale Sichtbarkeitsfunktion |
| Entwickler vergisst eine neue Route | Gast erreicht Kern-Endpunkt | Sperre in `findSession`/`loadSession`, Freigabe nur über `IdentifyGuest`/`currentGuest`; Test aus allen registrierten Routen |
| Gast | Rechte ausweiten | Trigger gegen Rollen; Gast-Rechte nur berechnet, nur aus bestätigten `guest_rights`, nur bei Gastgeber mit vereinsweitem Modul-Recht; `recover` lehnt Gäste ab |
| Gast | fremde Beziehungen/Links/Geräte beenden (IDOR) | jede `{id}` an Mitglied bzw. Konto der Sitzung gebunden, sonst `404` |
| Lebenszyklus-Lücke (Kaskade, schon gesperrter Gast) | Gast bleibt ohne Gastgeber aktiv bzw. ewig gespeichert | eine Dienstfunktion für die Invariante, täglicher Reparaturlauf, Entsperren ohne Beziehung `409` |
| Fremdes Gerät angemeldet | Einladung landet am falschen Konto | Annahme nennt Konto, frische Bestätigung bei Konten mit Faktor, „anderes Konto“ |
| Kompromittiertes Modul | Helfer-Graph abziehen | eigene Berechtigung, nur Paare eigener Nutzer, Gäste nur bei bestätigten `guest_rights`, paarweise Kennungen, keine Geräte |
| Bestehender Code mit „Konto ohne Mitglied/Faktor“ / `member_left` | Gast falsch behandelt (z. B. Faktor-Pflicht sperrt Gast aus) | `kind` explizit; Liste der Stellen mit Test (Abschnitt 8) |

## 13. Oberfläche

- **Mitglied – *Konto → Meine Helfer*:** Liste (Name, Notiz, „Gast“ oder „Mitglied“, seit; bei Gästen Gerät „Android · Chrome, seit 3. Mai“ oder „kein Gerät angemeldet“), „Passkey eingerichtet: ja/nein“, Knöpfe „Neuen Link senden“ (nur Haupt-Gastgeber, sonst Hinweis „Einen neuen Link sendet *Erika*“), „Zugang zurücksetzen“ (meldet alle Geräte ab und löscht Passkeys; mit Bestätigung), „Zugang beenden“ (mit Bestätigung); offene Links mit Gedächtnisstütze, Ablauf, „Widerrufen“. Assistent „Helfer einladen“: Erklärung → Gedächtnisstütze → frische Bestätigung → Link mit „Teilen“ (WhatsApp/SMS über das Teilen-Menü des Handys), „Kopieren“ und QR-Code; „Später“ und „Jetzt nicht“. Ohne Recht oder bei `guests_enabled` aus sind „Einladen“ und „Neuen Link senden“ ausgeblendet.
- **Gast – `/gast`:** in eingebauten Messenger-Browsern zuerst Hinweis „Im Browser öffnen“ (überspringbar); Vereinsname, Gastgeber, Datenschutzhinweis mit Mindestalter und Fristen, Anzeigename, Knopf „Annehmen“ bzw. „Auf diesem Gerät anmelden“; angemeldet „Annehmen als …“ bzw. „anderes Konto“. Link benutzt/abgelaufen: „Bitte *Erika* um einen neuen Link“. Danach Assistent „Passkey einrichten?“ („Später“, „Jetzt nicht“), dann direkt ins Modul bzw. Warteseite.
- **Gast – *Mein Gastzugang*:** Anzeigename, Sprache, Passkey (optional), Meine Gastgeber mit „Verlassen“, Meine Daten. Erreichbar über das Menü am Knopf „Abmelden“ in der Kern-Leiste und in der Leiste im Modul (Job 4) sowie über einen Link auf der Warteseite.
- **Verwaltung:** *Verein → Einstellungen* Schalter „Gäste zulassen“ mit Hinweis; *Konten* Filter „Gäste“, Spalte Art, Zahl der Gastgeber, mit `core.accounts.read` die Gastgeber. Alle Texte über i18n (de, en), Material-3-Tokens, WCAG 2.2 AA, 360 px zuerst.

## 14. Jobs und Reihenfolge

| # | Job | Inhalt | braucht |
|---|---|---|---|
| 0 | **Handy: angemeldet bleiben** (`handy-angemeldet-bleiben-931a`, eigener Job) | Geräte-Sitzung 90 Tage gleitend für alle Konten, Token-Rotation, Gerätename, Geräteliste mit Abmelden, heikle Aktionen weiter frisch, Handy per QR/Link verbinden | – |
| 1 | **Gäste 1: Kern** | Migration, Schalter, Recht, Gast-Links (Einladung, Anmeldelink), `peek`/`accept` ohne Passkey mit Geräte-Sitzung, angemeldete Annahme, erneute Prüfung, Widerruf, Beziehungen, Haupt-Gastgeber, Zugang zurücksetzen (Sitzungen + Passkeys), `createDeviceSessionTx`, Invariante + Reparaturlauf, Gast-Sperre in `loadSession` mit Freigabeliste, zentrale Sichtbarkeitsfunktion, Faktor-Pflicht ohne Gäste, `recover`, API, Prüfprotokoll, Benachrichtigungen, Auskunft `core/helpers.json` | 0 |
| 2 | **Gäste 2: Oberfläche** | Meine Helfer, Assistent, `/gast`, Passkey-Assistent, Mein Gastzugang, Warteseite und Weiterleitung, Schalter, Verwaltung Konten, Hilfe, Browserprüfung | 1 |
| 3 | **Gäste 3: Auskunft und Löschung je Konto** (vorgezogen, **erledigt** mit `gastkonten-3-4c09`) | Admin-Auskunft (`core.privacy.manage`, `/api/v1/data-export/accounts/{id}`, Seite *Konten → Auskunft*) und -Löschung mit Gast-Rückfrage; `guests_enabled` darf eingeschaltet werden, bleibt ab Werk aus | 1 |
| 4 | **Gäste 4: Modul-Vertrag** | `provides.guest_rights`, `core.helpers.read`, `GET /api/v1/module/helpers`, `vos-helpers.v1`, Zustimmungsdialog (inkl. erneuter Bestätigung), berechnete Gast-Rechte, OIDC, Leiste für Gäste (nur Module, Menü „Abmelden“/„Mein Gastzugang“), Weiterleitung ins Modul, `vos_guest` | 3; nach VS-Job 3 |
| 5 | **Imkerei: Helfer und Gäste** | Abschnitt 11 | 4 |
| 6 | **Gäste 6: Pflege** | Inaktivitätsfrist mit Hinweis, „Wiederherstellen“ innerhalb der 7 Tage, Grenzen als Einstellung | 1, 2 |

Einordnung Vereinsstruktur: unabhängig von VS T2–T5. Job 1 legt den Rollen-Trigger an; VS T4 übernimmt ihn für `scoped_role_assignments` und führt `core.guests.invite` in `scopable=false`. VS Abschnitt 6 bekommt den Vermerk, dass Gast-Rechte außerhalb der Wegeliste liegen. VS T3 Weg 6 betrifft Gast-Einladungen nicht (kein Mitglied, keine Rolle), Job 1 übernimmt aber dessen erneute Prüfung beim Einlösen. Migration: nächste freie zur Bauzeit (heute 0041; Job 0 kommt vorher). Annahmen über Job 0 (Sitzungsart, `device_name`, Rotation, `DeviceMaxSinceConfirm`): weicht dessen Spec ab, passt Job 1 sich an; Job 0 darf Gäste nicht vorwegnehmen. Job 0 erlaubt Geräte-Sitzungen nur aus `login/finish`; Job 1 ergänzt bewusst den zweiten Weg `createDeviceSessionTx` (nur `guest-link/accept`) und vermerkt das in der Doku von Job 0.

## 15. Entscheidungen (mit Empfehlung)

| # | Frage | Empfehlung |
|---|---|---|
| E1 | Wer darf einladen? | Recht `core.guests.invite` (`scopable=false`) plus aktives Mitglied; erneute Prüfung beim Einlösen, Widerruf offener Links bei Entzug/Sperre/Austritt. |
| E2 | Kontaktweg beim Gast? | Nein. Zugang per Einmal-Link aufs Handy; neues Gerät, Sitzung abgelaufen oder Passkey verloren: Haupt-Gastgeber sendet einen neuen Link, der alle bisherigen Geräte und Passkeys ersetzt; Konto und Freigaben bleiben; `recover` lehnt Gäste ab. |
| E3 | Gast-Rechte nur, wenn ein Gastgeber Rechte im Modul hat? | Ja, nur vereinsweite Rechte des Gastgebers; wirkt in beide Richtungen (auch über Regelgruppen). |
| E4 | Grenzen | 20 Beziehungen, 5 offene Einladungen je Gastgeber, 20 Gastgeber je Gast, dazu 10 Gast-Links je Gastgeber und 24 h; Konstanten, später Einstellung. |
| E5 | Frist bis zur Löschung eines Gasts ohne Beziehung | 7 Tage; greift dank Invariante und Reparaturlauf für jeden Gast. |
| E6 | Inaktive Gäste | 12 Monate ohne Nutzung → Hinweis, nach 30 Tagen Beziehungen beendet (Job 6). |
| E7 | Mitglied als Helfer nur nach Zustimmung? | Ja (Annahme mit Nennung des Kontos und frischer Bestätigung; Gast ohne Passkey per Knopf); Modul-Freigaben an Mitglieder wie heute. |
| E8 | Wie melden sich Gäste an? | Einmal-Link aufs Handy, bindet dieses Gerät mit Geräte-Sitzung (Job 931a): 90 Tage ohne Nutzung, höchstens 180 Tage, dann neuer Link (mit Passkey: Bestätigung verlängert); Passkey freiwillig, nur in den ersten 10 Minuten nach dem Einlösen einzurichten; kein Passwort, keine E-Mail, keine externen Anbieter. |
| E9 | Sieht die Administration die Gastgeber eines Gasts? | Ja, mit `core.accounts.read`; nie im Modul-Verzeichnis anderer. |
| E10 | Gast-Rechte bestätigen | Im Zustimmungsdialog bei Installation und Update; neue oder erweiterte `guest_rights` (auch per Transport) erst nach erneuter Bestätigung. |
| E11 | Wer darf für einen bestehenden Gast einen neuen Anmeldelink erzeugen? | Nur der Haupt-Gastgeber (wer eingeladen hat, danach die älteste Beziehung); andere Gastgeber `409 not_primary`, dürfen aber „Zugang zurücksetzen“ und „Zugang beenden“. **Alternative**, falls jeder Gastgeber Links senden soll: Nach dem Einlösen ruhen die Gast-Rechte aus den Beziehungen der **anderen** Gastgeber, bis jeder von ihnen in *Meine Helfer* „Gerät bestätigen“ drückt (mehr Aufwand für Vereinsleute, mehr Code). |
| E12 | Wie lange gelten Links? | Einladung 7 Tage (legt nur ein leeres Konto an); Anmeldelink 24 Stunden (öffnet ein Konto mit Freigaben). Seite `/gast` und Datenschutzhinweis nennen beide Fristen. |
| E13 | Was beendet einen Gast-Passkey? | Jeder eingelöste Anmeldelink und „Zugang zurücksetzen“ löschen alle Passkeys des Gasts; alle Gastgeber sehen „Passkey eingerichtet“ und werden bei jedem neuen Passkey benachrichtigt. |

## 16. Entscheidung 2026-11-16 (2)

Bindend, Maintainer 2026-11-16, nach dem VM-Test:
1. **Gäste nur in Modulen** (zuerst Imkerei). Ein Gast landet nach der Anmeldung direkt im Modul und sieht keine Kern-Oberfläche (Schreibtisch, Verwaltung, Vereinsfunktionen); obere Leiste nur mit den freigegebenen Modulen und Abmelden. Umgesetzt in Abschnitt 5; die Seite „Mein Gastzugang“ hinter dem Menü „Abmelden“ ist eine Annahme dieses Konzepts für Auskunft und Verlassen.
2. **Anmeldung per Link auf das Handy**, ohne Passkey-Pflicht und ohne Passwort: Das Mitglied schickt den Link (WhatsApp, SMS); Öffnen und Bestätigen auf dem Handy bindet genau dieses Gerät mit der Geräte-Sitzung aus Job 931a (90 Tage, verlängert bei Nutzung); Link einmal gültig; neues Gerät oder abgelaufen → „Neuen Link senden“; Mitglied kann den Zugang jederzeit beenden. Passkey optional. Kein Passwort, keine E-Mail. Umgesetzt in Abschnitten 3, 4, 8, 12.
3. **Mitglieder auf dem Handy** bleiben ebenfalls 90 Tage angemeldet – eigener Job `handy-angemeldet-bleiben-931a`, Voraussetzung für Gäste 1.

Folgen gegenüber dem geprüften Stand: Passkey-Zeremonie bei der Annahme entfällt (`guest-invite/begin|finish` → `guest-link/peek|accept`); `guest_invitations` wird `guest_links` mit Anmeldelinks; neues „Gerät beenden“ (seit Runde 2 „Zugang zurücksetzen“); Freigabeliste der Kern-Endpunkte für Gäste statt Gast-Schreibtisch; Faktor-Pflicht nimmt Gäste aus; E2, E7, E8 neu gefasst.

Review 2026-11-16: eingearbeitet (Security-Review Befunde 1–13 und Bewertung E1–E10; Code-Review 1–7: Kommentar an `member_left`-Lesestellen, keine tote Prüfung in `effective_admins`, `LinkMemberTx` mit `kind`-Prüfung).

Review Runde 2 2026-11-16: eingearbeitet (`review-security-konzept-2.md`, Befunde 1–8): Anmeldelink und „Zugang zurücksetzen“ löschen auch Passkeys, Gastgeber sehen und erfahren neue Passkeys (1); Anmeldelinks nur vom Haupt-Gastgeber, E11 mit Alternative (2); Gast-Sperre in `findSession`/`loadSession` mit genauer Freigabeliste und Test aus registrierten Routen (3); Obergrenze 180 Tage und eigener Weg `createDeviceSessionTx` (4); Passkey-Fenster öffnet sich nicht neu (5); Anmeldelink 24 Stunden, E12 (6); `accept` beendet mitgeschickte Sitzung, Hinweis „Im Browser öffnen“ (7); „Mein Gastzugang“ aus Modul-Leiste und Warteseite (8).
