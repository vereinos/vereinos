# Systemlandschaft Job 1: Instanzrolle, Markierung des Tests und Umschalter (#52)

## Ziel
Wer Produktion und Testsystem betreibt (heute auf zwei Servern), sieht nicht, in welchem System er gerade arbeitet, und verwechselt sie leicht. Danach trägt jede Installation eine feste, nur von root gesetzte Rolle (Einzelsystem, Produktion, Test), das Testsystem ist überall dauerhaft markiert, und Verwaltende wechseln mit einem Umschalter in der oberen Leiste ins andere System. Grundlage für alle weiteren Jobs aus `konzept.md`; an der Rolle `production` hängt später die Sperre (Job 7).

## Umfang
- **Konfiguration** (`core/internal/config`): neue Schlüssel in `/etc/vereinos/core.json` bzw. `VOS_LANDSCAPE_ROLE`, `VOS_LANDSCAPE_PEER_URL`:
  - `landscape_role`: `""` (Einzelsystem, Standard), `production` oder `test`; anderer Wert = Exit-Code 2 mit Schlüssel in der Meldung.
  - `landscape_peer_url`: Adresse des anderen Systems, geprüft mit dem vorhandenen `config.ParsePublicURL` (nur Schema, Host, Port; kein Pfad, Query, Fragment, keine Zugangsdaten, keine IP; `http://` nur für `localhost` – dieselbe Lockerung wie bei `public_url`, keine eigene Prüffunktion). Gespeichert und ausgegeben wird die normalisierte Form. Nur erlaubt mit gesetzter Rolle.
  - `peer_url` darf nicht `public_url` sein; verglichen werden die **normalisierten** Ergebnisse von `ParsePublicURL` (Kleinschreibung, Standard-Port `:443`/`:80` entfernt; Punkt am Ende lehnt `validHostName` ohnehin ab).
  - Bewusst **nur** per Datei/Umgebung (root), nicht über Oberfläche oder API: Ein übernommenes Web-Konto soll eine Produktion nicht zum „Test“ umdeklarieren und so der späteren Sperre entgehen.
  - `vos-core config get|set` und `vos-core help` kennen beide Schlüssel (`editKeys`); Doku in `docs/konfiguration.md`.
- **Stand** (`core/cmd/vos-core/stand_wiring.go`): beide Schlüssel in `standConfigKeys` (nicht geheim), `landscape_peer_url` zusätzlich in `standURLKeys`; nicht in `TransportableConfig`, der Plan zeigt sie also als Hinweis `config` („instance value“).
- **Recht** `core.landscape.switch` (Kern-Rechtekatalog `core/internal/access`, Muster wie `access.MCPUse`, ab Werk bei `admin`, Beschreibung de/en in i18n): darf den Umschalter sehen.
- **API und Durchleitung:**
  - `GET /api/v1/topbar` bekommt additiv `landscape: {"role": "production"|"test", "peer_url"?: …}`; `landscape` fehlt beim Einzelsystem, `peer_url` nur mit `core.landscape.switch`. Neues Feld `topbar.Options.Landscape` (Rolle, Peer-Adresse), gesetzt in `core/cmd/vos-core/main.go` beim Aufruf `topbar.NewHandler`. Vertrag `sdk/contracts/topbar.v1.json` und `sdk/topbar.md` additiv ergänzen.
  - `GET /api/v1/auth/status` (öffentlich, für Anmelde- und Einrichtungsseite) bekommt nur `landscape_role` (`"test"`/`"production"`, fehlt beim Einzelsystem), nie die Peer-Adresse. Neues Feld `auth.Options.LandscapeRole`, gesetzt in `main.go` beim Aufruf `auth.New`; der Handler `status` in `core/internal/auth/http.go` schreibt es in `statusJSON`.
- **Leiste** `web/topbar` (gilt damit in Kern und allen Modulen):
  - Rolle `test`: dauerhaftes Band „Testsystem – Änderungen hier wirken nicht im Verein“ über der Leiste, Farben nur aus Material-Tokens (Fehler-/Warn-Container), nicht schließbar; Präfix „[Test] “ vor `document.title` (auch bei späteren Titelwechseln).
  - Umschalter „Produktion | Test“ (segmentiert, aktuelles System gewählt) nur mit `peer_url`. Ziel: nur `location.pathname` (nie `search` oder `hash` – dort stehen Einladungs- und Wiederherstellungs-Token); `target = new URL(pathname, peer_url)`, gültig nur wenn `target.origin === new URL(peer_url).origin`, sonst `peer_url` + `/verwaltung`. Auf Modul-Hosts immer `peer_url` + `/verwaltung` (Modul-Hosts sind je System verschieden). Normaler Link im selben Tab mit `rel="noreferrer"` und `referrerpolicy="no-referrer"`.
  - Rolle `production` ohne Band; nur der Umschalter zeigt „Produktion“.
- **Kern-Oberfläche** `web/app`: Anmelde-, Einladungs-, Wiederherstellungs- und Einrichtungsseite zeigen dasselbe Band anhand von `auth/status`.
- **Texte** de + en in `web/topbar/src/locales`, `web/app/src/locales`; Hilfe `docs/hilfe/{de,en}/systemlandschaft.md`: was die Rolle bedeutet, wie root sie setzt, dass Kopplung und Sperre folgen, und dass das Band **nur vor Verwechslung schützt, keine Sicherheitsgrenze ist** (ein Modul kann es verdecken) – verlässlich sind Adresse und Anmeldeseite des Kerns. Verweis in `docs/installation.md`, Abschnitt „Test- und Produktionsinstanz“.
- Annahme: Variante „ein Server“ gibt es noch nicht; dieser Job gilt für zwei getrennte Installationen. Die Rolle `production` sperrt in diesem Job noch nichts.

## Nicht im Umfang
Kopplung und Schlüssel, Anmeldung am Test über die Produktion (der Umschalter ist nur ein Link, man meldet sich ggf. neu an), Transportaufträge, Sperre und `landscape_lock`, Notfall-Änderung, Systemkopie, zweite Instanz auf einem Server, `install.sh --test`, Favicon für den Test, Seite *Verwaltung → Systemlandschaft*.

## Akzeptanzkriterien
1. Tabellentest `config`: gültige Rollen und Adressen werden angenommen und normalisiert; ungültige Rolle, `peer_url` mit Pfad/Query/Fragment/Zugangsdaten/IP, `http` auf anderem Host als `localhost`, `peer_url` ohne Rolle und `peer_url` gleich `public_url` (auch in anderer Schreibweise, z. B. `HTTPS://Verein.example:443`) enden mit Exit-Code 2 und nennen den Schlüssel.
2. `TestStandConfigKeys` ist grün; `vos stand plan` zweier Stände mit verschiedener Rolle meldet nur `note: config.landscape_role: instance value; not transported`.
3. Go-Test `topbar`: Einzelsystem ohne `landscape`; Test mit `role`; `peer_url` nur für Konten mit `core.landscape.switch`; JSON gegen `topbar.v1.json` gültig.
4. Go-Test `auth/status`: anonym enthält `landscape_role` bei Test/Produktion, fehlt beim Einzelsystem und enthält nie `peer_url`.
5. Vitest `web/topbar`: Band und „[Test]“-Titel nur bei Rolle `test`; Umschalter nur mit `peer_url`; Ziel übernimmt den Pfad, **Query und Fragment werden nicht übernommen** (`/einladung#tok` → `peer_url/einladung`, `/verbinden?x=1` → `peer_url/verbinden`); `//evil.example/x`, `/\evil.example` und Modul-Host fallen auf `/verwaltung` zurück; der Link hat `referrerpolicy="no-referrer"`.
6. Vitest `web/app`: Anmeldeseite zeigt das Band bei `landscape_role: "test"`.
7. `no-fixed-colors`-Tests und `scripts/i18ncheck` grün; `./scripts/check` grün.
8. `./scripts/browsercheck --core` mit `VOS_LANDSCAPE_ROLE=test`: Band bei 360 px und Desktop, hell/dunkel sichtbar, axe ohne Fehler (Kontrast), CSP ohne Verstöße.
9. Handprüfung: Kern mit `landscape_role: test`, `landscape_peer_url` auf zweite Instanz; Umschalter führt auf dieselbe Seite der anderen Instanz.

## Sicherheit & Datenschutz
- Rolle und Peer-Adresse nur durch root änderbar; keine Schreib-API. Änderung wirkt erst nach Neustart (wie alle Werte aus `core.json`). Die Rolle ist später die Grundlage der Sperre; sie darf deshalb nie in `TransportableConfig` oder eine Datenbank-Einstellung wandern.
- Umschalter baut die Zieladresse nur aus der geprüften `peer_url` und `location.pathname` über die URL-API mit Origin-Prüfung (kein offener Redirect, kein `javascript:`, keine Token aus Query/Fragment), ohne Referrer, ohne Token oder Sitzung.
- Peer-Adresse erscheint nicht anonym; die Rolle anonym preiszugeben ist gewollt (Warnung vor Verwechslung) und nicht personenbezogen.
- Keine neuen personenbezogenen Daten, keine Migration, keine Logs mit Personenbezug; Modulgrenzen unverändert (Module erhalten die Markierung nur über die bestehende Leiste).

## Bedienung
Kein Assistent nötig (reine Anzeige). Band und Umschalter sind per Tastatur erreichbar, Umschalter mit `aria-current`, Band als `role="note"` (keine Live-Region). Alle Texte über i18n, Quelle de + en.

## Vorbild
SAP: Systemkennung im Kopf und farbige Markierung des Nicht-Produktivsystems; Home Assistant zeigt Entwicklungs-Builds ebenfalls mit Kennzeichen in der Seitenleiste.

## Später
Siehe `konzept.md`, Abschnitt 14: Kopplung (Job 2), Anmeldung am Test über die Produktion (3), Aufträge (4, 5), Systemkopie (6), Sperre und Notfall (7), Kern-Update (8), ein Server (9a–9d), `install.sh` und Migration (10), Struktur nach E7 (11). Favicon des Tests; Rolle in `vos stand show`-Kopfzeile.
