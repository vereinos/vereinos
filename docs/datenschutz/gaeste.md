# Verarbeitungsverzeichnis: Gäste und Helfer (Kern)

**Zweck:** Ein Mitglied arbeitet in Modulen (zuerst der Imkerei) mit Helfern zusammen, die es selbst wählt – auch mit Menschen ohne Mitgliedschaft (Gäste), etwa Ehepartnern, Freunden oder Kindern. Das Mitglied schickt einen Einmal-Link aufs Handy; der Gast tippt „Annehmen“ und bleibt auf diesem Gerät angemeldet, ohne Passwort, ohne E-Mail und ohne Passkey-Pflicht. Grundlage: [Konzept Gastkonten](../konzept-gastkonten.md).

**Ab Werk aus.** Die Administration schaltet Gäste unter *Verwaltung → Verein* ein (`PUT /api/v1/club {"guests_enabled": true}`, Recht `core.club.write`, Prüfprotokoll `club.guests`). Solange der Schalter aus ist, erzeugt und löst der Kern keine Gast-Links ein (`409 guests_disabled`). Er bleibt ab Werk aus. Auskunft und Löschung je Gastkonto durch die Administration stehen bereit (siehe unten), damit ist die Bedingung für das Einschalten erfüllt.

**Verantwortlicher:** der Verein (siehe *Verein → Datenschutz*).

**Betroffene:** Mitglieder, die Helfer einladen (Gastgeber); Helfer – Gäste und Mitglieder, die eine Einladung angenommen haben.

**Rechtsgrundlage:** Gastkonto und Geräte-Sitzung nach Art. 6 Abs. 1 lit. b DSGVO (Nutzungsverhältnis mit dem Verein, freiwillig durch die Annahme). Beziehung, Notiz und Gerätebezeichnung für den Gastgeber sowie die Weitergabe an Module (Helferverzeichnis) nach lit. f (Zusammenarbeit, die das Mitglied angestoßen und der Helfer angenommen hat; Schutz vor abgefangenen Links). Das Sitzungs-Cookie ist technisch erforderlich (§ 25 Abs. 2 Nr. 2 TDDDG).

**Mindestalter:** Unter 16 Jahren nur mit Zustimmung der Eltern (Art. 8 DSGVO entsprechend). Die Seite `/gast` nennt das vor dem Knopf „Annehmen“.

## Datenarten

| Daten | Zweck | Frist |
| --- | --- | --- |
| Gastkonto (`accounts` mit `kind = 'guest'`): zufällige Kennung, selbst gewählter Anzeigename (darf ein Pseudonym sein, 1–64 Zeichen, ohne Steuer-, Format- oder Bidi-Zeichen), gewählte Sprache, Anlagezeitpunkt, Sperre | Anmeldung des Gasts, Anzeige beim Gastgeber | bis zur Löschung: 7 Tage nach dem Ende der letzten Beziehung |
| Ende der letzten Beziehung (`accounts.guest_ended_at`) | Beginn der Löschfrist; ein Gast ohne Beziehung ist gesperrt (`disabled_reason = 'member_left'`, das bei Gästen „Gast ohne Gastgeber“ heißt) | mit dem Konto |
| Geräte-Sitzung des Gasts: wie bei jedem Konto (siehe [Anmeldung](anmeldung.md)), mit grober Gerätebezeichnung wie „Android · Chrome“ (aus dem User-Agent abgeleitet, der User-Agent selbst wird nicht gespeichert) | angemeldet bleiben auf genau dem Handy, auf dem der Link eingelöst wurde | 90 Tage ohne Nutzung, höchstens 180 Tage ab dem Einlösen bzw. der letzten Bestätigung mit Passkey; Abmelden, „Zugang zurücksetzen“, ein neuer Anmeldelink, Sperre und Ende der letzten Beziehung löschen sie sofort |
| Passkeys des Gasts (optional): wie bei jedem Konto | schnellere Anmeldung auf weiteren Geräten | bis zum Entfernen, zum nächsten eingelösten Anmeldelink, zu „Zugang zurücksetzen“ oder zur Löschung des Kontos |
| Beziehung (`helper_relations`): Kennungen von Gastgeber-Mitglied und Helfer-Konto, Zeitpunkt, Notiz des Gastgebers (0–64 Zeichen, aus der Gedächtnisstütze der Einladung, nur für den Gastgeber) | Liste *Konto → Meine Helfer* des Mitglieds, *Mein Gastzugang → Meine Gastgeber* des Gasts; der älteste Gastgeber eines Gasts (Haupt-Gastgeber) sendet neue Anmeldelinks | bis Gastgeber oder Helfer sie beenden, das Mitglied austritt (Sperre oder täglicher Lauf) oder gelöscht wird oder das Konto gelöscht wird |
| Gast-Link (`guest_links`): zufällige Kennung, SHA-256 des Tokens (das Token selbst nie), Gastgeber, bei einem Anmeldelink der Gast, Gedächtnisstütze (nur Einladung), Zeitpunkte von Anlage und Ablauf | Einladung (legt Gast und Beziehung an) bzw. Anmeldelink (meldet einen bestehenden Gast auf einem neuen Gerät an und ersetzt alle bisherigen Sitzungen und Passkeys) | Einladung 7 Tage, Anmeldelink 24 Stunden; gelöscht beim Einlösen, Widerrufen, Ersetzen und von der täglichen Bereinigung nach Ablauf |
| Zeitpunkte erzeugter Links (`guest_link_issues`): Gastgeber und Zeitpunkt, kein Token, kein Gast | Grenze von 10 Gast-Links je Gastgeber und 24 Stunden, auch eingelöste und widerrufene | 24 Stunden |

**Kein Kontaktweg:** keine Telefonnummer, keine E-Mail-Adresse. Den Link gibt das Mitglied selbst weiter (WhatsApp, SMS); der Kern verschickt nichts.

**Nicht** gespeichert werden: das Token des Links, der User-Agent (nur die daraus abgeleitete Gerätebezeichnung der Sitzung und, nur für die Antwort, ob es ein eingebauter Browser eines Messengers ist), IP-Adressen außerhalb des flüchtigen Rate-Limiters.

## Ablauf

- **Einladen** (`POST /api/v1/me/helpers/invites {"label"?}`): Recht `core.guests.invite`, Konto eines aktiven Mitglieds (ohne Austrittsdatum), frische Bestätigung, höchstens 5 offene Einladungen, 20 Beziehungen und 10 Gast-Links je 24 Stunden. Antwort `201` mit Link `<public_url>/gast#<token>` und QR-Code, nur dieses eine Mal. Das Token steht im Fragment: Server-Logs, Referer und die Link-Vorschau von Messengern sehen es nicht.
- **Ansehen** (`POST /api/v1/auth/guest-link/peek {"token"}`): verbraucht nichts; Art des Links, Vereinsname, Anzeigename des Gastgebers bzw. des Gasts und `in_app` (eingebauter Browser eines Messengers, Hinweis „Im Browser öffnen“).
- **Annehmen** (`POST /api/v1/auth/guest-link/accept {"token", "display_name"}`): nur nach Klick, nie beim Aufruf von `/gast`. In einer Transaktion: Der Link wird verbraucht (von zwei gleichzeitigen Annahmen gewinnt genau eine), eine mitgeschickte Sitzung – auch die eines Mitglieds – endet auf dem Server, der Gast und seine Beziehung entstehen bzw. beim Anmeldelink enden alle Sitzungen und Passkeys des Gasts, und eine Geräte-Sitzung mit neuem Token entsteht. Das ist neben der Anmeldung mit Passkey der einzige Weg zu einer Geräte-Sitzung (`createDeviceSessionTx`).
- **Erneute Prüfung beim Einlösen** (`peek`, `accept`, `POST /api/v1/me/hosts`): Schalter an, Gastgeber ohne Austrittsdatum, sein Konto aktiv mit `core.guests.invite`, beim Anmeldelink Beziehung besteht und Gast nicht gesperrt; sonst `401 invalid_token` wie jeder ungültige Link.
- **Widerruf:** Sperre des Gastgeber-Kontos, eingetragener Austritt und Entzug von `core.guests.invite` löschen die offenen Links des Mitglieds in derselben Transaktion.
- **Neuer Link** (`POST /api/v1/me/helpers/{id}/link`): nur der Haupt-Gastgeber (älteste Beziehung), sonst `409 not_primary`; ersetzt einen offenen Anmeldelink.
- **Zugang zurücksetzen** (`POST /api/v1/me/helpers/{id}/reset`, jeder Gastgeber): löscht alle Sitzungen, alle Passkeys und den offenen Anmeldelink des Gasts; die Beziehung bleibt.
- **Passkey:** Den ersten Passkey legt ein Gast nur in den ersten 10 Minuten nach dem Einlösen an; weder die Annahme einer weiteren Einladung noch der tägliche Tokenwechsel öffnen das Fenster neu.
- **Benachrichtigungen** an Gastgeber (Kern, Quelle `core.guests`): Annahme der Einladung, neuer Anmeldelink, eingelöster Anmeldelink und neuer Passkey eines Gasts – jeweils mit Gerätebezeichnung, damit ein abgefangener Link auffällt.

## Was ein Gast im Kern darf

Gäste sehen keine Kern-Oberfläche und haben keine Kern-Rechte und keine Rollen (Datenbank-Trigger `role_assignments_no_guest`). Jede Prüfung einer Sitzung (`loadSession`) lehnt Gäste ab, außer für die Freigabeliste `auth.GuestRoutes`: Abmelden (auch überall), eigene Sitzungen sehen und beenden, Passkeys sehen, anlegen (im 10-Minuten-Fenster), umbenennen und entfernen, Bestätigung mit Passkey, `GET`/`PATCH /api/v1/me` (Anzeigename), Sprache, eigene Auskunft, `GET`/`POST`/`DELETE /api/v1/me/hosts` (Meine Gastgeber, Verlassen, angemeldet annehmen) und die obere Leiste. Gäste stehen in keinem Mitglieder- oder Rollenverzeichnis (nur im [Helferverzeichnis](#helferverzeichnis-für-module)) und bekommen einen Anmeldecode nur für Module, in denen sie ein wirksames Gast-Recht haben (siehe [Gast-Rechte in Modulen](#gast-rechte-in-modulen)); sonst Fehlerseite `guest_not_allowed`.

## Ende und Löschung

| Ereignis | Folge |
| --- | --- |
| Gast verlässt den letzten Gastgeber, Gastgeber entfernt ihn, Gastgeber tritt aus oder wird gelöscht | Beziehung endet (`helper.remove`); ohne weitere Beziehung ist der Gast gesperrt, `guest_ended_at` gesetzt, Sitzungen und Links sind weg (`account.lock`, Grund `guest_ended`) |
| 7 Tage ohne Beziehung | Der tägliche Lauf löscht den Gast wie `DELETE /api/v1/accounts/{id}`; die Module löschen seine Daten über `/vos/erase` (`account.delete`, Grund `guest_ended`) |
| Löschen des Kontos durch die Administration | alle Beziehungen enden (`helper.remove`, Grund `account_deleted`), die Gastgeber sehen den Helfer nicht mehr; Sitzungen und Passkeys sind weg, die Module löschen seine Daten über `/vos/erase` (`account.delete`, `erasure.start` mit Grund `admin`) |
| Entsperren eines Gasts ohne Beziehung | abgelehnt (`409 guest_without_host`) |

Ein Mitglied als Helfer bleibt, wie es ist, wenn seine Beziehung endet. `vos-core recover` stellt für Gäste keinen Link aus: Der Haupt-Gastgeber sendet einen neuen Anmeldelink.

## Auskunft

Die eigene Auskunft (*Mein Gastzugang → Meine Daten*, dieselbe wie *Konto → Meine Daten*) enthält `core/helpers.json`: beim Gastgeber die Helfer mit Anzeigename, Notiz, Art, seit wann und die Gerätebezeichnungen seiner Gäste sowie offene Einladungen mit Gedächtnisstütze; beim Helfer die Gastgeber mit Anzeigename und seit wann. Das Konto in `core/person.json` nennt die Art (`kind`).

### Auskunft durch die Verwaltung

Ein Gast ohne gültige Sitzung (gesperrt in der Frist von 7 Tagen, Handy verloren, schriftliche Anfrage) erreicht *Meine Daten* nicht. Die Administration mit `core.privacy.manage` erzeugt deshalb die Auskunft für jedes Konto unter *Verwaltung → Konten → Auskunft* (`/verwaltung/konten/{id}/auskunft`, API `/api/v1/data-export/accounts/{id}`), auch für gesperrte Gäste. Sie enthält dasselbe wie die eigene Auskunft: `core/person.json` mit `kind = guest`, `core/helpers.json` mit den Gastgebern (leer nach dem Ende der letzten Beziehung) und die Antwort von `/vos/export` jedes Moduls unter dem paarweisen `sub`. Start und Download verlangen eine frisch bestätigte Sitzung; nur das auslösende Konto sieht den Auftrag. Die Verwaltung lädt die ZIP-Datei herunter und übergibt sie auf sicherem Weg; einen Kontaktweg zum Gast hat der Kern nicht. Prüfprotokoll `dataexport.*` mit Ziel `principal/<konto-id>`, Einzelheiten unter [Auskunft](auskunft.md).

### Löschung durch die Verwaltung

Die Administration mit `core.accounts.manage` löscht ein Gastkonto unter *Verwaltung → Konten → Löschen* (`DELETE /api/v1/accounts/{id}`, frische Bestätigung, nicht das eigene Konto), auch in der Frist von 7 Tagen. Die Rückfrage nennt, was endet: Geräte-Anmeldungen und Passkeys, die Zusammenarbeit mit allen Gastgebern und die Daten in den Modulen; mit `core.privacy.manage` bietet sie vorher die Auskunft an. Folgen wie in der Tabelle oben.

## Weitergabe

Keine Übermittlung außerhalb des Vereins. Der Gastgeber sieht Anzeigename, Notiz, Gerätebezeichnungen und ob ein Passkey eingerichtet ist. Weitere Gastgeber desselben Gasts sehen den Anzeigenamen des Haupt-Gastgebers und erhalten Hinweise mit dem Namen des Gastgebers, der einen Anmeldelink erzeugt hat; so erfahren Mitglieder, dass ein anderes Mitglied Gastgeber desselben Gasts ist. Die Administration sieht Gastkonten und die Zahl ihrer Gastgeber. Module erhalten Beziehungen nur über das [Helferverzeichnis](#helferverzeichnis-für-module). Gastkonten, Beziehungen, Gast-Links und der Schalter werden nie transportiert.

## Helferverzeichnis für Module

Ein Modul mit der Berechtigung `core.helpers.read` liest über den Rückweg (`GET http://core:8080/api/v1/module/helpers`, siehe [sdk/kern-erreichen.md](../../sdk/kern-erreichen.md#helferverzeichnis)) die Paare „Gastgeber – Helfer“ seiner Nutzer.

- **Welche Paare:** nur Beziehungen, bei denen Gastgeber- und Helfer-Konto aktiv sind und das Gastgeber-Konto vereinsweit ein Recht des Moduls hat, das kein Gast-Recht ist. Ein Modul erfährt so nicht, wer im ganzen Verein mit wem zusammenarbeitet. Gäste stehen nur darin, wenn das gespeicherte Manifest des Moduls Gast-Rechte (`provides.guest_rights`) hat, also die Administration sie bei Installation oder Update bestätigt hat; sonst nur Mitglieder als Helfer. Die eingebaute Rolle `admin` hat jedes Recht jedes Moduls; Beziehungen eines Admins als Gastgeber gehen an jedes Modul mit `core.helpers.read`.
- **Daten je Paar:** je Modul verschiedene pseudonyme Kennungen von Gastgeber und Helfer (wie im ID-Token), Anzeigename des Helfers und ob er Gast ist. **Nicht:** Konto- oder Mitglieds-ID, Notiz, Gerätebezeichnungen, Haupt-Gastgeber, seit wann.
- **Beziehungen zwischen Mitgliedern** („wer mit wem zusammenarbeitet“) sind ein eigenes Datum über Mitglieder; der Zustimmungsdialog nennt sie bei `core.helpers.read` („Helfer der Nutzer sehen: wer mit wem zusammenarbeitet, auch Gäste“).
- **Bestätigung:** Neue oder erweiterte Gast-Rechte ändern `provides` und brauchen bei einem Update die Zustimmung; bis dahin gelten die gespeicherten. Ein ungültiges gespeichertes `guest_rights` zählt als leer.
- **Speicherung im Kern:** keine neue; kein Eintrag im Prüfprotokoll je Abruf. Die Erteilung steht in `oidc.client_set` (`permissions`). Logs nennen nur Modul, Anzahl und Status.
- **Fristen beim Modul:** Fehlt ein Paar beim nächsten Abgleich, endet die Freigabe im Modul; es übernimmt die Frist der Beziehung und nennt sie unter `/vos/records`.

## Gast-Rechte in Modulen

Ein Gast sieht ein Modul (Leiste, Weiterleitung von der Warteseite, Anmeldung) nur mit einem **wirksamen Gast-Recht**. Der Kern berechnet es bei jedem Abruf und speichert es nicht ([Konzept](../konzept-gastkonten.md) E3): Ein Recht wirkt, wenn es in den bestätigten `provides.guest_rights` des gespeicherten Manifests und in `provides.rights` steht, mit der Modul-ID beginnt (nie ein Kern-Recht) und ein aktiver Gastgeber des Gasts vereinsweit ein Recht des Moduls außerhalb der Gast-Rechte hat. Jeder Fehler bei dieser Prüfung verweigert den Zugang.

- **Gastgeber mit `admin`:** Die Rolle `admin` hält jedes Modulrecht. Ein Mitglied mit `admin` ist damit Gastgeber in jedem Modul mit bestätigten Gast-Rechten; seine Gäste sehen alle diese Module.
- **An Module übermittelt:** beim Anmelden `vos_guest: true` (Art des Kontos) und als `vos_rights` nur die wirksamen Gast-Rechte ([Anmeldung](anmeldung.md)). Ein Modul gibt einem Gast nur über Objektfreigaben eines Mitglieds Zugriff.
- **Gäste sehen nichts vom Verein:** keinen Schreibtisch, keinen Kalender, keine Benachrichtigungen, keine Zähler; die obere Leiste zeigt nur ihre Module und das Menü „Mein Gastzugang“/„Abmelden“. `GET /api/v1/topbar` liefert dafür `account.guest: true`, aber nie `admin`.
- **„Zuletzt genutzt“:** Wählt ein Gast mit mehreren Modulen eines auf der Warteseite, merkt sich nur sein Browser die Modul-ID je Konto (`localStorage`, Schlüssel `vereinos.guestApp`); der Kern speichert nichts. Abmelden löscht den Eintrag nicht; er enthält keine Personendaten außer der Konto-Kennung.
- **Logs:** nur Modul, Ergebnis und Fehlerart, nie Konto-Kennungen oder Namen.

## Prüfprotokoll

`guest.link_create` (`kind` = `invite` | `signin`), `guest.link_revoke` (`reason` = `host`, `host_locked`, `host_leaving`, `host_erased`, `right_revoked`, `replaced`), `guest.accept`, `account.create` mit `kind=guest`, `guest.signin` (Anzahl gelöschter Sitzungen und Passkeys), `helper.add`, `helper.remove` (`reason` = `host`, `helper`, `host_left`, `host_erased`, `account_deleted`), `helper.access_reset` (Anzahlen), `account.lock`/`account.delete` mit `reason=guest_ended`, `account.rename`, `club.guests`. Ziel ist `member/<Gastgeber>` bzw. `principal/<Konto>`; nie Namen, Gerätebezeichnungen, Gedächtnisstützen, Notizen oder Tokens. Logs enthalten keine Kennungen, Namen, Gerätebezeichnungen, Labels, Notizen oder Tokens.
