# Modul Chat

Kurz Bescheid sagen im Verein, ohne WhatsApp-Gruppe: Gespräche zu zweit und in Gruppen zwischen Konten des Vereins. Grundlage ist das [Konzept](../../docs/konzept-chat.md), der Datenschutz steht im [Verarbeitungsverzeichnis](../../docs/datenschutz/chat.md).

**Stand: Version 2026.11.11, Wortwahl Etappe 3** (Oberfläche und Verarbeitungsverzeichnis sagen wie der Kern „Funktion“ statt „Rolle“, „Gruppe für eine Funktion“ statt „Rollengruppe“ und „Zugang“ statt „Konto“; nur Texte, keine Migration, keine Änderung an Daten, Rechten oder Schnittstelle), **Teil 3e.** Ein Go-Server mit Oberfläche (PWA): Anmeldung über den Kern, Gespräche zu zweit mit jedem aktiven Konto, Nachrichten live über eine JSON-API und Server-Sent Events, Anzeigenamen aus dem Mitgliederverzeichnis des Kerns, Dateien an Nachrichten (bis zu 10 je Nachricht, Bilder mit Vorschau), Benachrichtigungen über den Kern ohne Nachrichtentext und Stummschalten je Gespräch (siehe [Benachrichtigungen](#benachrichtigungen)), **die Summe der ungelesenen Nachrichten als Abzeichen in der oberen Leiste** (siehe [Zähler in der Leiste](#zähler-in-der-leiste)), **die Suche in den eigenen Gesprächen mit Sprung zur Nachricht** (siehe [Suche](#suche)), **Gruppen aus Rollen des Kerns und der Abgleich bei Austritt und Sperre** (siehe [Rollengruppen und Abgleich](#rollengruppen-und-abgleich); in der Oberfläche anlegen und als Gruppeninfo ansehen), **normale Gruppen in der Oberfläche anlegen und in der Gruppeninfo verwalten** (Name und Beschreibung ändern, Mitglieder hinzufügen und entfernen, Leitung übergeben, verlassen), die Pflicht-Endpunkte `/vos/*` und die Löschfrist. Eigene Nachrichten bearbeiten und löschen kann bisher nur die API, die Oberfläche noch nicht.

> **Nach dem Update auf 2026.11.2:** Für Rollengruppen braucht das Modul die Berechtigung `core.roles.read` („Rollen und ihre Vergabe sehen“); sie gilt erst nach Entfernen und neu Installieren. Bis dahin lehnt der Kern das Rollenverzeichnis ab (`403`): Rollengruppen lassen sich nicht anlegen (`503 roles_unavailable`), alles andere läuft unverändert, auch der Abgleich bei Austritt und Sperre.

> **Nach dem Update auf 2026.10.4:** Entfernen und neu installieren, dabei „Zähler der oberen Leiste melden“ bestätigen. Das Modul braucht dafür die Berechtigung `core.counters.write` und meldet den Schlüssel `chat` an (`provides.counters`). Bis dahin lehnt der Kern die Meldungen ab (`403`); der Chat pausiert das Melden dann jeweils eine Stunde und meldet das einmal im Log, sonst läuft er unverändert. Die Leiste zeigt den Knopf „Chat“ erst nach der neuen Registrierung.

> **Nach dem Update auf 2026.10.3:** Entfernen und neu installieren, dabei „Benachrichtigungen senden“ bestätigen. Das Modul braucht dafür die Berechtigung `core.notifications.send` und meldet die Art „Neue Nachrichten“ (`message`) an. Bis dahin lehnt der Kern die Benachrichtigungen ab (`403`); der Chat pausiert das Senden dann jeweils eine Stunde und meldet das einmal im Log, sonst läuft er unverändert.

> **Nach dem Update auf 2026.10.1:** Das Modul braucht jetzt die Berechtigung `core.members.read` (Namen, Gespräche mit Konten, die den Chat noch nie geöffnet haben). Sie gilt erst, wenn die Administration den Chat entfernt und neu installiert und dabei „Mitglieder lesen“ bestätigt. Bis dahin läuft der Chat wie in Teil 1: ohne Namen („Name nicht verfügbar“), Gespräche nur mit Konten, die sich schon angemeldet haben.

## Aufbau

Go wie der Kern, im Go-Modul des Repositorys (kein eigenes `go.mod`), nur Standardbibliothek, `modernc.org/sqlite` und die Go-Pakete aus `sdk/`. Aus `core/` importiert der Chat nichts (ein Test prüft das); mit dem Kern spricht er nur über `VOS_CORE_URL`. Die Oberfläche ist das Paket `web/chat` (`@vereinos/chat`) im pnpm-Workspace unter `web/`, React mit `web/ui` wie die Oberfläche des Kerns; ihr Build wird ins Programm eingebettet.

| Paket | Aufgabe |
| --- | --- |
| `cmd/vos-chat` | Programm: Konfiguration, Server, Herunterfahren |
| `internal/config` | Umgebungsvariablen |
| `internal/login` | Anmeldung (OIDC Code-Flow mit PKCE), Sitzungen, Abmelden; Prüfung der ID-Tokens, JWKS-Cache, Issuer aus dem Discovery-Dokument und Code-Flow kommen aus [`sdk/vosauth`](../../sdk/vosauth) |
| `internal/subject` | Regel für das Subject eines Kontos (1–255 druckbare ASCII-Zeichen) |
| `internal/directory` | Mitgliederverzeichnis des Kerns (Anzeigenamen), nur im Arbeitsspeicher |
| `internal/roles` | Rollenverzeichnis des Kerns (Rollen und ihre aktiven Inhaber), nur im Arbeitsspeicher |
| `internal/reconcile` | Abgleich der Gruppen mit Mitglieder- und Rollenverzeichnis |
| `internal/webui` | eingebettete Oberfläche aus `static/` (Build von `web/chat`) |
| `internal/store` | SQLite mit Migrationen (`migrations/NNNN_*.sql`) |
| `internal/files` | Ablage der Dateien im Volume, Typprüfung, Auslieferung, Aufräumen |
| `internal/api` | JSON-API unter `/api/v1` |
| `internal/events` | Server-Sent Events, Anwesenheit (nur im Arbeitsspeicher) |
| `internal/notify` | Benachrichtigungen an den Kern: Warteschlange, Arbeiter, Wiederholungen |
| `internal/counter` | Summe der ungelesenen Nachrichten je Konto an den Kern, für die obere Leiste |
| `internal/vos` | Pflicht-Endpunkte; prüft die Aufruf-Tokens des Kerns (`/vos/*`) mit [`sdk/vosauth`](../../sdk/vosauth) |
| `internal/retention` | Löschfrist |
| `internal/fakecore` | nachgebauter Kern für Tests, mit Schlüsseln und Signaturen aus `sdk/vosauth/vosauthtest`; nie im Programm oder Image |

## Bauen

```sh
docker build -f modules/chat/Dockerfile -t codeberg.org/oerm/vereinos-chat:2026.11.7 .
```

Build-Kontext ist die Wurzel des Repositorys; `Dockerfile.dockerignore` lässt nur durch, was der Bau braucht (`go.mod`, `go.sum`, `modules/chat`, die Workspace-Dateien unter `web/`, `web/*/package.json`, `web/ui/src`, `web/chat`, ohne `node_modules` und Tests). Zwei Bau-Stufen, beide per Digest gepinnt: `node:22-alpine` installiert mit Corepack und `pnpm install --frozen-lockfile --filter @vereinos/chat...` nur, was die Oberfläche braucht, und baut sie; `golang:1.27` übersetzt das Programm mit der eingebetteten Oberfläche. Das Image ist `scratch` mit einem statischen Programm (etwa 5,5 MB), läuft als `65532:65532` und hat `GOMEMLIMIT=64MiB`. `/data` gehört 65532; ein neues Volume übernimmt das.

Tests: `./scripts/check` prüft den Chat mit (gofmt, vet, Go-Tests, Manifest und über `pnpm -r` Typen und Tests von `web/chat`). Den Bau des Images prüft ein Test nur auf Wunsch, weil sonst jeder Lauf ein Image baut; er startet das Image auch, ruft `/` ab und lädt danach mit einem nachgebauten Kern eine Datei in ein frisches Volume hoch (als Nutzer `65532`, Rechte `0700`/`0600`; dafür `--network host`, also Linux):

```sh
VOS_CHAT_IMAGE_TEST=1 go test ./modules/chat/cmd/vos-chat -run TestImage   # braucht lokales Go und Docker
```

## Oberfläche

Eine PWA (Manifest und Symbol, **kein Service Worker**: nichts wird offline gespeichert, Push kommt über die [Benachrichtigungen](#benachrichtigungen) des Kerns) mit der gemeinsamen [oberen Leiste](../../sdk/topbar.md): Die Seite lädt `<core_url>/sdk/topbar.v1.js`, sobald `GET /api/v1/me` die Adresse des Kerns geliefert hat, und nur, wenn sie eine absolute `http(s)`-Adresse ist. Eine eigene CSP setzt der Chat nicht; die Standard-CSP des Ingress erlaubt Skripte vom Kern. Farben kommen aus den Material-3-Tokens von `web/ui` mit der Standardfarbe, hell oder dunkel nach dem System; die Sprache (de, en) nach dem Browser.

| Weg | Inhalt |
| --- | --- |
| `/` | Gesprächsliste: Gruppenname (mit Symbol „Gruppe“ bzw. „Rollengruppe“) oder Name der anderen Person, Zeit der letzten Nachricht, Zahl der ungelesenen; die neueste zuerst. Leer: „Neues Gespräch“ und ein Satz zu Verschlüsselung und Löschfrist |
| `/c/:id` | Verlauf: die neuesten 50 Nachrichten, ältere beim Hochscrollen (oder mit „Ältere Nachrichten laden“); mit `?m=<Nachricht>` an dieser Nachricht (aus der [Suche](#suche)). Eigene rechts, in Gruppen der Name über fremden Nachrichten, Tagestrenner, „(bearbeitet)“, „Nachricht gelöscht“. Text erscheint nur als Text; nur `http(s)`-Adressen werden zu Links (`target="_blank"`, `rel="noopener noreferrer"`). Der Kopf einer Rollengruppe zeigt unter dem Namen „Rolle: <Name>“ (Name aus den eigenen Rollen, nur im Arbeitsspeicher; ohne ihn „Rollengruppe“) |
| `/suche?q=` | Suche in den eigenen Gesprächen anstelle der Liste, siehe [Suche](#suche) |
| `/c/:id/info` | Gruppeninfo (über ⋮ „Gruppeninfo“, nur bei Gruppen): Name, Beschreibung, Mitglieder mit Namen aus dem Verzeichnis (die eigene Person als „Du“, Leitung markiert). Die Leitung ändert mit „Bearbeiten“ an Ort und Stelle Name und Beschreibung (`PATCH` nur mit dem Geänderten; `nothing_to_change` gilt als gespeichert), auch in Rollengruppen. Jede fremde Mitgliedszeile hat für die Leitung ein Menü ⋮ („Aktionen für {Name}“) mit „Leitung übergeben“ (Rückfrage, dann `PUT …/lead`, Meldung über die Liveregion; danach fehlt „Bearbeiten“) und, nur in normalen Gruppen, „Entfernen“ nach Rückfrage. In normalen Gruppen kommt die Leitung über „Mitglieder hinzufügen“ zur Unterseite; alle können die Gruppe nach Rückfrage verlassen (als letztes Mitglied sagt der Dialog, dass die Gruppe mit allen Nachrichten gelöscht wird, als einzige Leitung, dass die Leitung an das am längsten anwesende Mitglied geht). Die Rückfrage ist ein natives `<dialog>` mit Fokus auf „Abbrechen“; Escape schließt, der Fokus geht zurück auf den Auslöser. `403 forbidden` (Leitung inzwischen verloren) sagt das und lädt die Liste neu. Bei Rollengruppen dazu der Hinweis, dass die Mitglieder mit der Rolle kommen und gehen; Hinzufügen, Entfernen und Verlassen gibt es dort nicht. Am Handy eine eigene Ansicht, am Rechner anstelle des Verlaufs, jeweils mit Zurück zum Gespräch |
| `/c/:id/info/neu` | Mitglieder hinzufügen (nur Leitung einer normalen Gruppe): die Personensuche von `/neu` ohne einen selbst und ohne die Mitglieder, der Hinweis, dass neue Mitglieder den ganzen Verlauf sehen; ein Klick fügt hinzu, die Bestätigung steht als Text unter der Suche (zugleich Liveregion) bis zur nächsten Aktion. Zurück zur Gruppeninfo |
| `/neu` | Person wählen (ohne einen selbst), Suche ohne Rücksicht auf Groß- und Kleinschreibung und Akzente; ein Klick öffnet das Gespräch zu zweit. Darüber „Neue Gruppe“ und, wer mindestens eine Rolle hat, „Gruppe für eine Rolle“; Einträge und Personen erscheinen zusammen, sobald Rollen und Personen geladen sind, damit nichts verrutscht |
| `/neu/gruppe` | Gruppe von Hand anlegen (ein Formular, kein Assistent): Name (1–80 Zeichen), Beschreibung (bis 500), Personen aus dem Verzeichnis mit der Suche von `/neu` als Kästchen, die gewählten als entfernbare Chips darüber; niemand sonst ist Pflicht. Hinweis, dass neue Mitglieder den ganzen Verlauf sehen. Während der Anfrage ist „Gruppe anlegen“ gesperrt („Wird angelegt …“). Nach `unknown_subject` lädt die Seite das Verzeichnis neu und bereinigt die Auswahl; Eingaben bleiben bei Fehlern stehen. Entwurf und Auswahl nur im Arbeitsspeicher |
| `/neu/rolle` | Gruppe für eine Rolle anlegen (ein Formular, kein Assistent): die eigenen Rollen aus `GET /api/v1/roles` nach Name; eine Rolle mit Gruppe bietet „Gruppe öffnen“. Nach der Wahl Name (vorbelegt mit dem Rollennamen, der einer anderen Rolle folgt, solange die Person ihn nicht geändert hat; 1–80 Zeichen), Beschreibung (bis 500) und der Hinweis, dass alle mit der Rolle Mitglied sind, auch künftige. `role_taken` mit Kennung öffnet die vorhandene Gruppe; nach `not_in_role` und `invalid_role` lädt die Seite die Rollen neu |

Ab 840 px Breite (Material 3 „expanded“) stehen Liste (360 px) und Verlauf nebeneinander, darunter nur eines von beiden, im Verlauf mit Zurück-Knopf. Am Rechner sendet Enter, Umschalt+Enter macht eine neue Zeile; auf Touch-Geräten sendet nur der Knopf. Ab 3800 Zeichen zeigt das Feld einen Zähler, über 4000 ist Senden gesperrt; schlägt Senden fehl, bleibt der Text im Feld.

**Live:** `EventSource('/api/v1/events')` pflegt neue, geänderte und gelöschte Nachrichten, Gespräche, Lesezeiger und Stummschaltungen ein; `reset` lädt Liste und offenen Verlauf neu. Solange der Tab sichtbar ist, meldet die Seite alle 25 Sekunden ein Lebenszeichen (`POST /api/v1/presence`, siehe [Anwesenheit](#benachrichtigungen)), beim Sichtbarwerden sofort; Fehler zeigt sie nicht an, `401` erneuert die Sitzung. Ist der Tab 60 Sekunden lang verborgen, schließt die Seite den Stream (spart Verbindungen); wird er wieder sichtbar, öffnet sie einen neuen und lädt die Liste neu. Den offenen Verlauf holt sie ab seiner ältesten geladenen Nachricht nach (`?after=`, höchstens eine Seite mehr als geladen), so bleiben Nachrichten und Scrollposition stehen; fehlt mehr, lädt sie die neueste Seite wie bei `reset`. Gibt der Browser den Stream auf, fragt die Seite `GET /api/v1/me`: bei `401` erneuert sie die Sitzung, sonst verbindet sie neu nach 2 s, dann doppelt so lange bis höchstens 60 s; die Wartezeit liegt jeweils zufällig zwischen 50 und 100 % davon, damit nach einem Ausfall nicht alle Tabs gleichzeitig kommen. Der Lesezeiger wandert, wenn der Tab sichtbar ist und die neueste Nachricht im Blick, höchstens einmal je Sekunde und Gespräch.

**Stille Erneuerung:** Eine Sitzung gilt genau 1 Stunde. Bei `401` merkt sich die Seite Route und Entwurf des offenen Gesprächs in `sessionStorage` und geht nach `/login?silent=1` (nur bei sichtbarem Tab, sonst sobald er sichtbar wird); nach der Rückkehr stellt sie beides wieder her und löscht die Einträge sofort. Der Entwurf ist an die Kennung des Kontos gebunden: Die Seite übernimmt ihn erst, wenn `/api/v1/me` dieselbe `subject` liefert, sonst (anderes Konto, keine Sitzung, alte Form ohne Kennung) verwirft sie ihn. Höchstens ein Versuch je 2 Minuten und Tab (die Zeit des Versuchs bleibt dafür in `sessionStorage`), danach die Seite „Sitzung abgelaufen“ mit „Anmelden“. Sonst speichert die Seite nichts im Browser: keine Nachrichten, keine Namen.

**Dateien:** Die Büroklammer neben dem Eingabefeld wählt bis zu 10 Dateien. Je Datei erscheint ein Chip mit Name, Größe, Fortschritt (`role="progressbar"`) und „Entfernen“; Dateien über der Grenze aus `GET /me` lehnt schon die Seite ab. Die Seite lädt eine Datei nach der anderen in Stücken hoch (siehe [Dateien](#dateien)) und setzt nach `409` beim Stand des Servers fort; bei `429` oder abgebrochener Verbindung versucht sie es bis zu fünfmal. „Senden“ ist gesperrt, bis alle Dateien oben sind und keine mehr einen Fehler hat (ein Hinweis sagt, die Datei zu entfernen oder noch einmal hochzuladen), damit keine Datei unbemerkt wegfällt; mit Dateien darf der Text leer sein. Von Bildern macht der Browser ein Vorschaubild (`createImageBitmap`, Canvas, längste Seite 480 px, WebP, sonst JPEG) und lädt es nach. Im Verlauf erscheint ein Bild mit Vorschaubild als `<img loading="lazy" alt="Dateiname">`; ein Klick öffnet das Original in einem neuen Tab (`rel="noopener"`). Bilder ohne Vorschaubild und alle anderen Dateien erscheinen als Karte mit Symbol, Name und Größe, die die Datei herunterlädt (`download`). Fehlertexte gibt es für „zu groß“, „Speicher des Vereins voll“ und „keine Verbindung“. Nach Fehlern, die ein neuer Versuch beheben kann (keine Verbindung, zu viele Uploads, sonstige), bietet der Chip „Noch einmal hochladen“, ohne die Datei neu zu wählen. Passen nicht alle gewählten Dateien in die 10, kommen die ersten dazu, und ein Hinweis nennt, wie viele nicht angehängt wurden. Der Hinweis zu EXIF-Daten erscheint nur, wenn ein Bild dabei ist: am Typ, den der Browser meldet (`image/*`), oder, wenn er keinen oder nur `application/octet-stream` meldet (manche Handys bei HEIC), an der Endung (`.heic`, `.heif`, `.jpg`, `.jpeg`, `.png`, `.webp`, `.avif`, `.tif`, `.tiff`). Endet die Sitzung während des Hochladens, zeigt der Chip das an. Das Bild im Verlauf hat Breite und Höhe des Vorschaubilds (höchstens 288 px hoch), so springt der Verlauf beim Laden nicht. Eine Bildvorschau vor dem Senden gibt es nicht: Sie bräuchte `img-src blob:` und damit eine eigene CSP.

**Stummschalten:** Das Menü ⋮ im Kopf des Verlaufs („Optionen zum Gespräch“) hat „Stummschalten“ bzw. „Stummschaltung aufheben“; eine Liveregion bestätigt mit „Keine Hinweise mehr zu diesem Gespräch“ bzw. „Hinweise zu diesem Gespräch sind wieder an“. Ein stummgeschaltetes Gespräch trägt in Liste und Kopf ein Glocke-aus-Symbol mit dem Namen „Stummgeschaltet“; sein Ungelesen-Abzeichen bleibt, aber gedämpft (`surface-container-highest` statt `primary`), der Name nicht fett. Push auf dem Gerät schaltet die Person im Kern ein (`/benachrichtigungen`).

**Abmelden** (Menü ⋮ über der Liste) schließt den Stream, setzt `chat.signedOut` in `localStorage` und ruft `POST /logout`. Danach erneuert kein Tab die Sitzung still, bis `/api/v1/me` wieder klappt; offene Tabs zeigen sofort „Abgemeldet aus dem Chat. Im Verein bist du weiter angemeldet.“ mit „Wieder anmelden“. Scheitert `POST /logout` (Netz oder kein `2xx`), zeigt die Seite zusätzlich einen Hinweis, dass die Sitzung auf diesem Gerät bis zu einer Stunde gültig bleiben kann, mit „Erneut versuchen“ (wiederholt nur `POST /logout`).

## Entwicklung der Oberfläche

```sh
cd web && pnpm install                    # einmalig, Workspace mit web/chat
cd web/chat && pnpm dev                   # Vite auf http://localhost:5174, /api, /login, /callback, /logout an den Chat
cd web/chat && pnpm test                  # vitest; pnpm typecheck für TypeScript
cd web && pnpm build                      # baut auch nach modules/chat/internal/webui/static/ (nicht in Git)
```

Der Vite-Server leitet an den Chat auf `127.0.0.1:8080` weiter (`VOS_CHAT_DEV_SERVER` ändert das). Die Anmeldung braucht die Adresse, die der Kern für den Chat kennt; für Änderungen an der Oberfläche ist es meist einfacher, nach `pnpm build` den Chat neu zu starten und ihn über den Kern zu öffnen (siehe „Lokal ausprobieren“). Ohne Build übersetzt Go trotzdem, `/` antwortet dann `404 {"error":"ui_not_built"}`.

## Umgebung

Vom Supervisor (siehe [Anmeldung an Modulen](../../docs/module-anmeldung.md#was-ein-modul-bekommt)):

| Variable | Bedeutung |
| --- | --- |
| `VOS_MODULE_ID` | Modul-ID, `chat` (auch ohne Variable) |
| `VOS_CORE_URL` | Rückweg zum Kern, `http://core:8080`: JWKS, Token-Endpunkt, Discovery |
| `VOS_MODULE_URL` | eigene Adresse, etwa `https://chat-k7m2qx9a.verein.example`; nur diese `Origin` darf schreiben |
| `VOS_OIDC_ISSUER` | Aussteller der Tokens (`public_url` des Kerns) |
| `VOS_OIDC_CLIENT_ID` | gleich `VOS_MODULE_ID` |
| `VOS_OIDC_CLIENT_SECRET_FILE` | Datei mit dem Client-Secret; das Secret steht nie in der Umgebung |

Fehlen `VOS_MODULE_URL` und alle `VOS_OIDC_*`, startet der Chat ohne Anmeldung: `/vos/*` funktioniert (den Aussteller holt er dann aus der Discovery des Kerns), alles für Nutzer antwortet `503 {"error":"sign_in_not_configured"}`. Ist nur ein Teil gesetzt, die Secret-Datei nicht lesbar oder `VOS_OIDC_CLIENT_ID` ≠ `VOS_MODULE_ID`, endet der Start mit einem Fehler.

Eigene Variablen, nur für Entwicklung und Tests (der Supervisor reicht keine durch):

| Variable | Standard | Bedeutung |
| --- | --- | --- |
| `VOS_CHAT_ADDR` | `:8080` | Adresse des Servers |
| `VOS_CHAT_DATA_DIR` | `/data` | Ordner der Datenbank `chat.db` und der Dateien unter `files/` (Ordner `0700`, Dateien `0600`) |
| `VOS_CHAT_RETENTION_DAYS` | `365` | Löschfrist in Tagen, 1 bis 3650 |
| `VOS_CHAT_MAX_FILE_MB` | `25` | größte Datei in MiB, 1 bis 100 |
| `VOS_CHAT_QUOTA_MB` | `5120` | Kontingent aller Dateien des Vereins in MiB, 100 bis 1 048 576 |

Einstellungen für Dateien in der Verwaltung kommen später.

Logs gehen als JSON (`slog`) auf stdout, ohne Kennungen, Nachrichtentexte, Dateinamen, Hashes, Tokens, Cookies, Secret und Query-Strings; Fehler aus dem Dateisystem verlieren vor dem Loggen den Pfad (er enthält den Hash). Nach SIGTERM beendet sich der Server in höchstens 10 Sekunden; offene Event-Streams enden sofort.

## Anmeldung

| Weg | Was passiert |
| --- | --- |
| `GET /login` | startet die Anmeldung am Kern (Code-Flow, PKCE `S256`, `state`, `nonce`; 10 Minuten gültig, nur einmal nutzbar; an den Browser gebunden über das Cookie `__Host-chat_login`). `?silent=1` fragt mit `prompt=none` |
| `GET /callback` | prüft `state`, Browser-Bindung und `iss`, löst den Code am Kern ein (`client_secret_basic`), prüft das ID-Token (ES256, `iss`, `aud` = Modul-ID, `exp`/`iat` mit 30 s Toleranz, `nonce`), legt Konto und Sitzung an und leitet auf `/`. `login_required` bei `silent` leitet auf `/login`, andere Fehler ergeben `400 {"error":"…"}` |
| `POST /logout` | nur mit `Origin` = `VOS_MODULE_URL` (sonst `403`): löscht die Sitzung zum Cookie, setzt das Cookie mit `Max-Age=0` und antwortet `204`, auch ohne oder mit ungültigem Cookie. Die Anmeldung am Kern bleibt |
| `GET /`, `/c/…`, `/neu…` | die Oberfläche (`index.html`, `Cache-Control: no-store`), auch ohne Sitzung: Die Hülle enthält keine Daten. Dateien unter `/assets/` sind `immutable`. `/api`, `/vos`, `/login`, `/callback`, `/logout` und Punkt-Dateien bekommen nie die Oberfläche |

Die Sitzung ist das Cookie `__Host-chat_session` (unter `http://` ohne Präfix), `HttpOnly`, `SameSite=Lax`, `Path=/`, `Secure` unter https. Sie gilt **genau 1 Stunde** ab der Anmeldung und wird nicht verlängert; die Oberfläche erneuert sie still mit `/login?silent=1`. In der Datenbank steht nur der SHA-256 des Cookie-Werts. Bei einem unbekannten `kid` lädt der Chat den JWKS höchstens einmal je 60 Sekunden neu.

## API

JSON unter `/api/v1`, nur mit Sitzung (`401 not_signed_in`). **Schreibende Aufrufe** (`POST`, `PUT`, `PATCH`, `DELETE`) brauchen `Content-Type: application/json` und `Origin` = `VOS_MODULE_URL` (sonst `403`), höchstens 16 KiB Body (`413`) und höchstens 10 je Sekunde und Konto, kurzzeitig 30 (`429` mit `Retry-After: 1`). Die Stücke eines Uploads (`PUT`) kommen als `application/octet-stream`, sonst gelten dieselben Regeln. Wer nicht Mitglied eines Gesprächs ist, bekommt dafür `404`. Fehler kommen als `{"error":"<code>"}`, ohne Texte.

| Aufruf | Wirkung |
| --- | --- |
| `GET /me` | `{"subject":"…","name":"…","core_url":"…","files":{"max_bytes":…,"chunk_bytes":…}}`: `name` aus dem Mitgliederverzeichnis, `null` ohne Treffer; `core_url` ist `VOS_OIDC_ISSUER` (für die obere Leiste); `files` die größte Datei und die Stückgröße der Uploads |
| `GET /people` | `{"people":[{"subject","name"}]}`: alle aktiven Konten des Vereins mit Anzeigenamen, sortiert nach Kennung; `503 {"error":"directory_unavailable"}`, wenn das Verzeichnis nicht verfügbar ist |
| `GET /conversations` | `{"conversations":[…]}`: je Gespräch `id`, `kind` (`direct`, `group`), `name`, `description`, `members` (`subject`, `role`), `last_message` (`id`, `created_at`) oder `null`, `last_read_message_id`, `unread`, `muted`, `role` (Kennung der Rolle einer Rollengruppe, sonst `null`; steht auch in Antworten und Ereignissen mit einem Gespräch) |
| `GET /roles` | `{"roles":[{"id","name","conversation"}]}`: die Rollen der angemeldeten Person (ohne `admin`), sortiert nach `id`; `conversation` die schon an die Rolle gebundene Gruppe, sonst `null`. `503 roles_unavailable` ohne Rollenverzeichnis |
| `POST /conversations/direct {subject}` | Gespräch zu zweit: `201` neu, `200` vorhanden (höchstens eines je Paar; wer es verlassen hatte, ist wieder drin). Wen man hinzufügen darf, siehe unten (sonst `400 unknown_subject`), nicht sich selbst (`400 self`) |
| `POST /conversations/groups {name, description?, members?}` | Gruppe, `name` 1–80 Zeichen, `description` bis 500, `members` bis 1000 Kennungen; wer anlegt, ist Leitung. `201` |
| `POST /conversations/groups {name, description?, role}` | Rollengruppe (ohne `members`, sonst `400 members_with_role`): Mitglieder sind alle aktiven Inhaber der Rolle, ohne Obergrenze; wer anlegt, muss die Rolle haben (`403 not_in_role`) und ist Leitung. Unbekannte oder falsch geformte Rolle `400 invalid_role`; schon gebunden `409 {"error":"role_taken","conversation":<id>}` (die Kennung nur für Mitglieder dieser Gruppe); Rollenverzeichnis nicht verfügbar `503 roles_unavailable`. `201` |
| `PATCH /conversations/{id} {name?, description?}` | nur Leitung, auch in Rollengruppen |
| `POST /conversations/{id}/members {subject}` | nur Leitung; neue Mitglieder sehen den ganzen Verlauf. In Rollengruppen `409 role_bound` |
| `PUT /conversations/{id}/lead {subject}` | übergibt die Leitung an ein anderes Mitglied, nur Leitung (`403 forbidden`), auch in Rollengruppen. Ziel kein Mitglied `400 not_member`, sich selbst `400 self`, Gespräch zu zweit `400 not_a_group`. In einer Transaktion wird das Ziel Leitung und die bisherige Leitung Mitglied (genau eine Leitung); `conversation.updated` an alle Mitglieder, `200` mit dem Gespräch |
| `DELETE /conversations/{id}/members/{subject}` | Leitung entfernt, jede Person kann sich selbst entfernen (Verlassen). Geht die letzte Leitung, wird das am längsten anwesende Mitglied Leitung; ohne Mitglieder verschwindet das Gespräch. `204`. In Rollengruppen `409 role_bound`, auch beim Verlassen (Stummschalten geht) |
| `GET /conversations/{id}/messages?before=&after=&limit=` | `{"messages":[…]}`, älteste zuerst. Ohne `before`/`after` die neuesten; `after=0` von Anfang an; `limit` Standard 50, höchstens 200 |
| `POST /conversations/{id}/messages {body, reply_to?, attachments?}` | `body` 1–4000 Zeichen, gültiges UTF-8, keine Steuerzeichen außer Zeilenumbruch und Tab, nicht nur Leerraum; mit Anhängen darf er leer sein. `reply_to` aus demselben Gespräch. `attachments`: höchstens 10 Upload-IDs (`400 too_many_attachments`), jede eigen, fertig, nicht gesendet, aus diesem Gespräch und nur einmal (sonst `400 invalid_attachments`). `201` |
| `PATCH /messages/{id} {body}` | nur eigene, nicht gelöschte (`409 message_deleted`) |
| `DELETE /messages/{id}` | nur eigene; leert `body`, setzt `deleted_at`, die Nachricht bleibt als Platzhalter; ihre Anhänge sind sofort weg |
| `POST /conversations/{id}/read {message_id}` | Lesezeiger, geht nur vorwärts und höchstens bis zur neuesten Nachricht; Antwort `conversation_id`, `last_read_message_id`, `unread` |
| `PUT /conversations/{id}/mute {muted}` | schaltet das Gespräch für sich selbst stumm (`true`) oder wieder laut (`false`): `200 {"conversation_id","muted"}`. Ohne `muted` als Wahrheitswert `400`; Regeln wie bei schreibenden Aufrufen (`Origin`, 16 KiB, Rate-Limit) |
| `POST /conversations/{id}/uploads {name, size}` | beginnt einen Upload und reserviert `size` Byte: `201 {"id":…,"chunk_bytes":2097152}`. `413 file_too_large` über `VOS_CHAT_MAX_FILE_MB`, `507 quota_exceeded` über dem Kontingent, `429 too_many_uploads` ab 3 offenen (unfertigen) oder 20 nicht gesendeten (offen oder fertig) Uploads des Kontos |
| `PUT /uploads/{id}?offset=N` | ein Stück, `application/octet-stream`, höchstens 4 MiB und nie über `size` hinaus (sonst `413`, der Upload ist verworfen). `200 {"received":…}`, beim letzten Stück `200 {"attachment":{…}}`. Falscher `offset` → `409 {"error":"offset_mismatch","received":…}`, danach geht es ab `received` weiter. Volle Platte → `507 storage_full`, der Upload ist verworfen |
| `PUT /uploads/{id}/thumbnail` | Vorschaubild eines fertigen, nicht gesendeten Bildes: höchstens 256 KiB, JPEG, PNG oder WebP, dessen Größe der Kopf des Bildes nennt (PNG IHDR, JPEG SOF, WebP VP8/VP8L/VP8X; beide Seiten 1–2048 px), sonst `415 unsupported_type`. Passt es nicht mehr ins Kontingent, `507 quota_exceeded`, auch wenn der Inhalt schon gespeichert ist (die Antwort verrät nicht, ob es ihn gibt). `204` |
| `DELETE /uploads/{id}` | bricht einen eigenen, nicht gesendeten Upload ab. `204` |
| `GET /files/{id}`, `GET /files/{id}/thumbnail` | Inhalt bzw. Vorschaubild, siehe [Dateien](#dateien) |
| `GET /search?q=&before=&limit=` | Suche in den Gesprächen, in denen man Mitglied ist: `{"hits":[{"message_id","conversation_id","author_subject","created_at","snippet"}],"next_before":<id>\|null}`, neueste zuerst; `limit` Standard 20, höchstens 50; `before` die Nachricht, vor der die nächste Seite beginnt. `q` 2–200 Zeichen mit mindestens einem Wort (sonst `400 bad_query`), länger als 2 s: `503 search_timeout`. Siehe [Suche](#suche) |
| `POST /presence {}` | Lebenszeichen des Geräts für die [Anwesenheit](#benachrichtigungen): `204`, kein Datenbankzugriff außer der Sitzung. Regeln wie bei schreibenden Aufrufen |
| `GET /events` | Server-Sent Events, siehe unten |

**Wen man hinzufügen darf** (Gespräch zu zweit, `members` einer neuen Gruppe, neues Mitglied): Ist das Mitgliederverzeichnis verfügbar, muss die Kennung dort stehen, also ein aktives Konto sein; fehlt ihr noch die Zeile in `accounts` (die Person hat den Chat nie geöffnet), legt der Chat sie an (`first_seen` = `last_seen` = jetzt). Eine Kennung nur in `accounts` (etwa ein gesperrtes Konto) ergibt dann `400 unknown_subject`. Ohne Verzeichnis gilt die Regel aus Teil 1: nur Konten, die sich schon angemeldet haben.

### Mitgliederverzeichnis

Mit der Berechtigung `core.members.read` holt der Chat `GET <VOS_CORE_URL>/api/v1/module/members` (Basic Auth mit Client-ID und Secret, siehe [Den Kern erreichen](../../sdk/kern-erreichen.md#mitgliederverzeichnis)): nur bei Bedarf (`/me`, `/people`, Hinzufügen) und höchstens alle 5 Minuten, mit `If-None-Match`; `304` behält die Daten. Eine Kennung, die beim Hinzufügen fehlt, erzwingt höchstens alle 30 Sekunden einen neuen Abruf (das Konto kann ganz neu sein). Gleichzeitige Abrufe werden zusammengefasst, jeder hat 5 Sekunden Zeit und höchstens 4 MiB. Die Namen liegen **nur im Arbeitsspeicher**; ist der letzte erfolgreiche Abruf älter als 15 Minuten, gilt das Verzeichnis als nicht verfügbar und die Namen werden verworfen. `/vos/erase` verwirft die Namen sofort; der nächste Zugriff holt das Verzeichnis einmal neu (ohne `If-None-Match`, auch vor Ablauf der 5 Minuten), danach gilt die Drosselung wie zuvor. Ohne Berechtigung (`403` vom Kern) läuft der Chat wie in Teil 1.

### Rollengruppen und Abgleich

Mit der Berechtigung `core.roles.read` holt der Chat `GET <VOS_CORE_URL>/api/v1/module/roles` ([Den Kern erreichen](../../sdk/kern-erreichen.md#rollenverzeichnis)) wie das Mitgliederverzeichnis: bei Bedarf und höchstens alle 5 Minuten mit `If-None-Match`, eine fehlende Rolle oder Inhaberschaft beim Anlegen erzwingt höchstens alle 30 Sekunden einen neuen Abruf, 5 Sekunden und 4 MiB je Abruf, nach 15 Minuten ohne Erfolg nicht verfügbar. Rollennamen und Inhaber liegen **nur im Arbeitsspeicher**; gespeichert wird nur die Kennung der Rolle an der Gruppe (`conversations.role_id`, Migration `0005`, höchstens eine Gruppe je Rolle). `/vos/erase` verwirft auch die Rollen. Ein dauerhafter Fehler (etwa `403` ohne Berechtigung) steht einmal im Log.

Der **Abgleich** (`internal/reconcile`) läuft 30 Sekunden nach dem Start und dann alle 5 Minuten:

- **Austritt und Sperre:** Eine Kennung, die in einer Gruppe steht, aber im Mitgliederverzeichnis fehlt, verlässt alle Gruppen nach den Regeln des Verlassens (die Leitung geht an das am längsten anwesende Mitglied, leere Gruppen verschwinden mit ihren Nachrichten). Gespräche zu zweit bleiben („Ehemaliges Mitglied“). Hat eine fehlende Kennung eine gültige Sitzung, löscht der Abgleich unter demselben Schutz alle ihre Sitzungen und beendet ihre Ereignis-Streams. Taucht die Kennung wieder auf, kommt sie in Rollengruppen zurück, in normale Gruppen nicht.
- **Rollengruppen:** Mitglieder sind die aktiven Inhaber der Rolle. Neue Inhaber kommen sofort dazu und sehen den ganzen Verlauf (Entscheidung 2026-10-26), wer die Rolle nicht mehr hat, geht. Dazukommen setzt voraus, dass das Mitgliederverzeichnis verfügbar ist und die Kennung enthält, damit eine veraltete Rollenliste niemanden zurückholt, der gelöscht wurde. Löscht der Verein die Rolle, bleibt die Gruppe mit allen Mitgliedern und Nachrichten als normale Gruppe (`role` wird `null`).
- **Schutz vor Fehlabgleich:** Entfernt wird erst, wenn eine Kennung (bzw. eine Rolle) in zwei erfolgreichen Abrufen fehlte, die mindestens 10 Minuten auseinander liegen, und zwischendurch nicht wieder da war. Ein leeres Mitgliederverzeichnis, eine leere Rollenliste, Fehler, Zeitüberschreitung oder `403` entfernen niemanden. Die Merkliste („fehlt seit Abruf …“) liegt nur im Arbeitsspeicher; nach einem Neustart beginnt sie von vorn.
- **Folgen** wie bei Änderungen von Hand: `conversation.removed` an wen es betrifft, `conversation.updated` an die übrigen Mitglieder, der Zähler der Leiste wird neu gemeldet. Kein Systemtext im Verlauf. Das Log nennt nur Anzahlen (`left`, `joined`, `unbound`, `deleted`, `signed_out`).

Eine Nachricht hat `id`, `conversation_id`, `author` (Kennung, `null` nach einer Löschung der Person), `body`, `reply_to`, `edited_at`, `deleted_at`, `created_at` und `attachments` (je Datei `id`, `name`, `type`, `size`, `image`, `thumbnail` und mit Vorschaubild dessen Größe `thumbnail_width`, `thumbnail_height` in Pixeln; `[]` ohne Dateien). `unread` zählt fremde, nicht gelöschte Nachrichten hinter dem Lesezeiger.

### Ereignisse (`GET /api/v1/events`)

`text/event-stream`, je Ereignis `id`, `event` und `data` (JSON). Jedes geht nur an die Mitglieder des Gesprächs in diesem Moment.

| `event` | `data` | an |
| --- | --- | --- |
| `message.created`, `message.updated`, `message.deleted` | die Nachricht | Mitglieder |
| `conversation.updated` | das Gespräch mit Mitgliedern (angelegt, umbenannt, Mitglieder geändert) | Mitglieder |
| `conversation.removed` | `{"id":…}` | wer entfernt wurde oder gegangen ist |
| `read` | Lesezeiger wie bei `POST …/read` | die lesende Person (andere Tabs) |
| `muted` | `{"conversation_id","muted"}` wie bei `PUT …/mute` | die Person selbst (andere Tabs) |
| `reset` | `{}` | der Client hat zu viel verpasst und lädt neu |

- Die `id` ist `<boot>.<seq>`. Mit `Last-Event-ID` liefert der Server, was seit dieser ID kam, aus einem Puffer der letzten 1024 Ereignisse, höchstens 8 MiB (Daten und Empfänger). Ist die ID von einem früheren Start oder zu alt, kommt `reset` (Vorbild: Zulip). Nach dem Bearbeiten oder Löschen einer Nachricht, einer Löschung nach Art. 17 und einer Löschfrist, die Nachrichten oder Gespräche gelöscht hat, leert der Server den Puffer: Wer mit einer älteren ID kommt, bekommt `reset` und lädt neu, aber nie einen gelöschten oder alten Text. Der Stream beginnt mit `retry: 1000` und einer `id` ohne Daten, damit auch ein ruhiger Stream die Position weitergibt.
- **Jeder Stream endet nach 18 bis 20 Minuten** von selbst, der Browser verbindet sich nach 1 Sekunde mit `Last-Event-ID` neu. Die Dauer wird je Stream zufällig gezogen, damit nach einem Neustart nicht alle Tabs gleichzeitig neu verbinden. Der Ingress des Kerns erlaubt Streams höchstens 30 Minuten, bricht nach 60 Sekunden ohne Daten ab und lässt je Modul höchstens 256 gleichzeitig zu (Empfehlung in `sdk/ingress.md`: selbst vor 25 Minuten enden, spätestens alle 30 Sekunden ein Lebenszeichen).
- **Lebenszeichen:** Alle 20 Sekunden schreibt der Server die Kommentarzeile `:` (ohne Kennung, ohne Zeitstempel, ohne Daten); sie ändert weder `id` noch Ereignisse. Vor jedem Lebenszeichen prüft er die Sitzung erneut (eine indizierte Abfrage auf `sessions`, einschließlich Ablauf): Nach dem Abmelden oder dem Ablauf der Sitzung (1 Stunde) endet der Stream spätestens 20 Sekunden später ohne weiteres Ereignis, ein neuer bekommt `401`. Die Löschung nach Art. 17 und das Herunterfahren beenden offene Streams sofort.
- **Schreibfrist:** Jeder Schreibvorgang hat 30 Sekunden. Sie greift erst, wenn die Sendepuffer voll sind, schützt also vor einem Client, der viele Ereignisse nicht abnimmt. Ein Gerät, das ohne Abbau der Verbindung verschwindet, erkennt sie nicht: Die kleinen Lebenszeichen landen im Puffer, und der Kern zählt jedes Schreiben als Fortschritt. Ein solcher Stream bleibt offen, bis TCP aufgibt (unter Linux etwa 15 Minuten) oder er nach 18 bis 20 Minuten von selbst endet. Der Speicher je Stream ist fest (eine Goroutine und eine Warteschlange von 64 Verweisen auf geteilte Ereignisse) und hängt nicht von der Dauer ab.
- Höchstens 8 Streams je Konto und 256 insgesamt (gleich der Grenze des Kerns je Modul), sonst `503 too_many_streams` mit `Retry-After: 5`. Dieselbe `503` kann auch vom Kern kommen. Der Browser gibt den Stream dann auf, die Seite fragt `GET /api/v1/me` und verbindet nach 2 s, 4 s … höchstens 60 s neu (jeweils zufällig 50 bis 100 % davon) (`Retry-After` kann `EventSource` nicht lesen). Kommt ein Stream mit dem Lesen nicht nach, bekommt er `reset` und endet.

## Benachrichtigungen

Wer gerade nicht im Chat ist, erfährt über den Kern von neuen Nachrichten: in der Glocke der oberen Leiste und, wenn im Kern eingeschaltet, per Web-Push ([Benachrichtigungen senden](../../sdk/notifications.md)). Vorbilder: Zulip und Slack (nichts, solange man aktiv ist; gebündelt je Gespräch), Matrix/Element (Raum stummschalten, Ungelesenes bleibt gedämpft sichtbar).

- **Wann:** Nach dem Commit von `POST /conversations/{id}/messages`, und nur dann (nicht beim Bearbeiten, Löschen, Beitreten, bei der Löschung nach Art. 17 oder der Löschfrist), bekommt jedes Mitglied außer der Autorin eine Benachrichtigung, wenn es (a) das Gespräch nicht stummgeschaltet hat, (b) nicht anwesend ist und (c) zu diesem Gespräch noch nie oder vor mindestens 10 Minuten benachrichtigt wurde (`members.notified_at`). Prüfen und Setzen von `notified_at` sind eine Schreibtransaktion (`UPDATE … RETURNING subject`); gleichzeitige Nachrichten lösen also keine doppelte Benachrichtigung aus. Die Transaktion läuft auch, wenn niemand in Frage kommt, damit die Antwortzeit kaum davon abhängt (Restunterschied von Mikrosekunden, siehe Verarbeitungsverzeichnis).
- **Anwesend** ist, wessen Gerät vor höchstens 60 Sekunden ein Lebenszeichen gab (Vorbild: Zulip, ohne „untätig“ und ohne Speicherung). Lebenszeichen sind das Öffnen eines Ereignis-Streams, `POST /presence`, `POST …/read` und `POST …/messages`; die Kommentarzeilen des Streams zählen nicht, ein offener Stream allein auch nicht. Die Oberfläche sendet `POST /presence` sofort und dann alle 25 Sekunden, solange der Tab sichtbar ist, und sofort, wenn er wieder sichtbar wird; im verborgenen Tab nichts. Der Hub hält dafür nur Kennung → Zeitpunkt des letzten Lebenszeichens im Arbeitsspeicher und räumt das nach 60 Sekunden auf, bei der Löschung einer Person oder ihrer Abmeldung durch den Abgleich sofort. Danach merkt er sich die Kennung 60 Sekunden lang ohne Zeitpunkt des Lebenszeichens und übergeht in dieser Zeit ihre Lebenszeichen: Eine Anfrage, die die Sitzung noch vor der Löschung geprüft hat, macht die Person so nicht wieder anwesend. Ein Gerät, das ohne Abbau der Verbindung verschwindet (Funkloch, Akku leer), gilt so höchstens 60 Sekunden nach seinem letzten Lebenszeichen als abwesend und bekommt dann wieder Benachrichtigungen, auch wenn sein Stream am Server noch offen ist.
- **Inhalt** (`notification.v1`): `to.subject`, `kind: "message"`, `importance: "normal"`, **kein `text`**. `title` in Gruppen „Neue Nachricht in {Gruppenname}“ / „New message in {name}“, bei Gesprächen zu zweit „Neue Direktnachricht“ / „New direct message“ **ohne Namen**: Wer mit wem schreibt, stünde sonst im Kern und ginge über die Push-Dienste. `url` ist `<VOS_MODULE_URL>/c/<id>`. `key` ist `n-` und 128 Bit Zufall in Hex, für jede Benachrichtigung neu und nur bei ihren Wiederholungen gleich; er enthält weder Kennung noch Gesprächs-ID.
- **Absender** (`internal/notify`): `POST <VOS_CORE_URL>/api/v1/module/notifications` mit Basic-Auth wie beim Mitgliederverzeichnis. Eine Warteschlange mit höchstens 1000 Einträgen; ist sie voll, werden neue verworfen und ihre Anzahl höchstens einmal je Minute geloggt. 4 Arbeiter (der Rückweg erlaubt 16 Verbindungen und 20 Anfragen je Sekunde), 5 Sekunden je Aufruf. Netzfehler, `5xx` und `429` bis zu dreimal wiederholt, mit demselben `key`, nach 1, 4 und 16 Sekunden (bei `429` nach `Retry-After`, höchstens 60 Sekunden). Andere `4xx` nicht. Bei `401` und `403` pausiert das Senden eine Stunde, das Log meldet das einmal. Ohne Anmeldung (`VOS_OIDC_*`) ist der Absender aus; beim Herunterfahren wird verworfen, was noch wartet. `POST …/messages` wartet nie auf den Kern.
- **Logs** des Absenders nennen nur Statuscodes und Anzahlen: keine Kennung, keinen Titel, keinen Gruppennamen, keinen `key`, keine URL.
- **Abschalten:** In den Einstellungen des Kerns kann jedes Konto die Art „Neue Nachrichten“ des Chats ganz abschalten, im Chat jedes Gespräch einzeln stummschalten. Für Konten ohne Sicht auf das Modul verwirft der Kern die Benachrichtigung selbst.
- **Tabelle** (Migration `0003_notify.sql`): `members.muted` (0/1) und `members.notified_at` (RFC 3339 UTC oder `NULL`); beides geht mit der Mitgliedschaft.

## Zähler in der Leiste

Die [obere Leiste](../../sdk/topbar.md) zeigt am Knopf „Chat“ die Summe der ungelesenen Nachrichten, auf allen Seiten von Kern und Modulen. Der Chat meldet sie dem Kern ([Zähler melden](../../sdk/counters.md), `counter.v1`); der Kern speichert je Konto nur die Zahl und zeigt sie an, ohne den Chat je aufzurufen. Vorbild: Matrix/Element zählt stummgeschaltete Räume nicht zur Gesamtzahl.

- **Was zählt:** je Konto die Summe über alle Gespräche, die es **nicht stummgeschaltet** hat, nach der Regel der Gesprächsliste (Nachrichten nach dem Lesezeiger, nicht gelöscht, nicht die eigenen), begrenzt auf 1 000 000 (`store.UnreadTotals`, in Blöcken zu 500 Kennungen). Ein stummgeschaltetes Gespräch zeigt sein Abzeichen weiter gedämpft in der Liste, zählt aber nicht in der Leiste.
- **Wann** (`internal/counter`): Jede Änderung merkt die betroffenen Kennungen im Arbeitsspeicher vor (`Touch`): eine neue Nachricht alle Mitglieder außer der Autorin, eine gelöschte alle Mitglieder, Gelesen-Markieren und Stummschalten die Person selbst, Hinzufügen oder Entfernen die betroffene Person (wird das Gespräch dabei gelöscht, alle bisherigen Mitglieder), die Löschung nach Art. 17 die gelöschte Person und die Mitglieder der Gespräche, in denen ihre Nachrichten standen. Alle 5 Sekunden rechnet der Chat nur die vorgemerkten Kennungen neu und sendet, was sich gegenüber dem zuletzt vom Kern bestätigten Wert geändert hat, in Aufrufen zu höchstens 500 Einträgen, nacheinander, 5 Sekunden je Aufruf. `POST …/messages` wartet nie auf den Kern.
- **Voller Durchlauf** (alle Kennungen aus `accounts`, auch mit 0): mit dem ersten Takt nach dem Start, alle 24 Stunden, nach jedem Lauf der Löschfrist, der etwas gelöscht hat, und wenn mehr als 10 000 Kennungen vorgemerkt sind. Er erneuert die Frist im Kern (7 Tage je Meldung).
- **Fehler:** Netzfehler, `5xx` und `429` lassen die Kennungen vorgemerkt (bei `429` gilt `Retry-After` in Sekunden oder als HTTP-Datum, höchstens 1 Minute); `400` verwirft sie und steht höchstens einmal je Stunde im Log; bei `401` und `403` pausiert das Melden eine Stunde, das Log meldet das einmal. Ohne Anmeldung (`VOS_OIDC_*`) ist das Melden aus; beim Herunterfahren wird alles verworfen.
- **Was der Kern erfährt:** je Konto eine Zahl. Keine Gesprächs-IDs, keine Namen, keine Inhalte, nicht wer mit wem schreibt. Er speichert nur Zahlen größer 0, höchstens 7 Tage, und löscht sie mit dem Konto, mit dem Client oder bei Meldung 0 ([Verarbeitungsverzeichnis des Kerns](../../docs/datenschutz/zaehler.md)). Die zuletzt bestätigten Werte (nur solche ungleich 0; nach einem vollständigen Lauf nur noch Konten aus `accounts`) und die vorgemerkten Kennungen liegen nur im Arbeitsspeicher des Chats. Beim Herunterfahren steht kein Fehler im Log.
- **Logs** nennen nur Statuscodes und Anzahlen: keine Kennung, keine Zahl je Konto.
- **Leiste:** Sie lädt beim Laden der Seite und wenn der Tab wieder sichtbar wird, höchstens einmal je Minute; nach einer neuen Nachricht zeigt sie das Abzeichen also nach höchstens 5 Sekunden und einem Tab-Wechsel. Eine Live-Aktualisierung innerhalb des Chats kommt später.

## Dateien

Vorbilder: Ablage nach Inhalt, `inline` nur für wenige Bildtypen, Sandbox-CSP und `nosniff` wie im Media-Repository von Matrix/Synapse; Upload in Stücken mit Offset und Fortsetzen nach `409` wie bei tus.

- **In Stücken:** Der Ingress des Kerns lässt höchstens 10 MiB und 30 Sekunden je Anfrage zu ([Ingress](../../docs/ingress.md)). Die Oberfläche schickt deshalb 2 MiB je Stück (geht auch noch mit etwa 1 Mbit/s), der Server nimmt höchstens 4 MiB. Er streamt jedes Stück mit `io.CopyBuffer` (32 KiB, aus einem Pool) und `http.MaxBytesReader` in die Zwischendatei, synchronisiert sie und merkt sich erst danach, wie viel da ist. Ein Upload von 25 MB kostet den Server weniger als 8 MiB Allokationen (Test). Höchstens 16 Upload-Anfragen gleichzeitig im ganzen Modul, 2 je Konto und eine je Upload (sonst `429 too_many_requests` mit `Retry-After: 1`).
- **Ablage:** `<data>/files/<ab>/<sha256>` (Ordner `0700`, Dateien `0600`), jeder Inhalt einmal; Zwischendateien unter `<data>/files/tmp/` (das Image hat kein `/tmp`). Fertig wird ein Upload so: Hash und Typ aus der Zwischendatei, dann `rename` an den Platz (gibt es den Inhalt schon, fällt die Zwischendatei weg), `fsync` des Ordners, dann erst die Transaktion. Einlagern und Löschen von Inhalten schützt eine Sperre im Prozess: Ohne sie könnte eine Dublette den Inhalt vorfinden und die Bereinigung ihn vor dem Commit der Dublette löschen (Test mit Wettlauf). Gelöscht wird eine Datei erst nach dem Commit, der ihre Zeile entfernt hat.
- **Tabellen** (Migration `0002_files.sql`): `attachments` (Upload und später Anhang: Gespräch, hochladende Kennung, Nachricht oder `NULL`, Name, angemeldete Größe, angekommene Bytes, SHA-256 oder `NULL` bis fertig, Typ, Bild ja/nein, Vorschaubild mit Breite und Höhe, Zeit) und `blobs` (SHA-256, Größe, Zeit).
- **Kontingent** (`VOS_CHAT_QUOTA_MB`): jeder gespeicherte Inhalt einmal (auch Vorschaubilder) plus die angemeldete Größe aller unfertigen Uploads, gezählt über Abfragen, nicht über einen Zähler. Prüfen und Reservieren geschehen in derselben Schreibtransaktion; gleichzeitige Uploads überbuchen nie. Ein Vorschaubild wird in der Transaktion geprüft, die es einträgt, und zwar immer: Eine Ausnahme für schon gespeicherte Inhalte wäre bei vollem Kontingent ein Orakel dafür, ob es einen Inhalt im Verein gibt. Je Konto warten höchstens 20 nicht gesendete Uploads. Nach Abbruch oder Ablauf ist der Platz wieder frei.
- **Größe der Vorschaubilder:** Breite und Höhe liest der Server nur aus dem Kopf des Bildes (`png.DecodeConfig`, `jpeg.DecodeConfig`, für WebP die ersten Bytes des Chunks `VP8 `, `VP8L` oder `VP8X`), ohne die Pixel zu dekodieren. Die Oberfläche hält damit den Platz frei, bevor das Bild geladen ist; der Verlauf springt nicht.
- **Dubletten verraten nichts:** Kein Hash verlässt das Modul, die Antworten sind gleich, ob es den Inhalt schon gab oder nicht; das Kontingent bleibt intern. Auch eine Dublette synchronisiert den Ordner, damit die Antwortzeit kaum abweicht (Restrisiko im Verarbeitungsverzeichnis). Scheitert die Transaktion nach dem `rename`, wird ein neuer Inhalt sofort wieder gelöscht, falls keine Zeile auf ihn zeigt.
- **Typ:** nur aus dem Inhalt (`http.DetectContentType` auf den ersten 512 Byte); Endung und vom Browser genannter Typ zählen nicht. **Nur JPEG, PNG und WebP** sind Bilder; alles andere, auch SVG, HTML und PDF, ist eine Datei.
- **Dateiname:** gültiges UTF-8 ohne Steuerzeichen (sonst `400 invalid_name`), `/`, `\` und Steuerzeichen der Schreibrichtung werden zu `_`, höchstens 255 Byte (gekürzt vor der Endung), leer wird `datei`.
- **Auslieferung** (`GET /files/{id}`, `/files/{id}/thumbnail`, `/vos/export/files/{id}`): `http.ServeContent` direkt aus der Datei (Range, nichts im Arbeitsspeicher), dazu `X-Content-Type-Options: nosniff`, `Content-Security-Policy: default-src 'none'; sandbox`, `Cross-Origin-Resource-Policy: same-origin`, `Cache-Control: private, no-cache`, `ETag` aus der Anhang-ID (nie aus dem Hash) und `Content-Disposition` über `mime.FormatMediaType` (RFC 2231 für Umlaute). Bilder kommen mit ihrem Typ und `inline`, alles andere als `application/octet-stream` und `attachment`; so läuft kein hochgeladenes HTML oder SVG im Origin des Chats. Gesendete Dateien sehen nur die Mitglieder des Gesprächs, solange sie Mitglied sind; nicht gesendete nur, wer sie hochlädt. Alle anderen bekommen `404`.
- **Fristen:** Nicht gesendete Uploads (offen oder fertig) gehen nach **1 Stunde**, gesendete mit ihrer Nachricht (Löschfrist) oder sofort, wenn die Autorin sie löscht. Ein Inhalt verschwindet erst mit seinem letzten Verweis.
- **Backup:** `files/` liegt im selben Volume wie `chat.db`. Beim Sichern erst die Datenbank, dann `files/` kopieren: Inhalte ändern sich nie, und was dann zu viel da ist, räumt die Bereinigung auf.
- **Downloads über 30 Sekunden** bricht der Ingress ab; mit Range lässt sich ein Download fortsetzen.

## Suche

Vorbild: SQLite-Doku „External Content Tables“ (FTS5, Abschnitt 4.4.3) mit Triggern; Suche nur in eigenen Räumen und Sprung mit Kontext wie bei Matrix/Element.

- **Index** (Migration `0004_search.sql`): `messages_fts` ist eine FTS5-Tabelle mit externem Inhalt (`content='messages'`, Tokenizer `unicode61 remove_diacritics 2`, `columnsize=0`). Der Text liegt nur in `messages`, der Index hält die Wörter. Trigger nach `INSERT`, `DELETE` und `UPDATE OF body` auf `messages` halten ihn in derselben Transaktion gleich: Bearbeiten, Löschen durch die Person (`body = ''`), `/vos/erase`, die Löschfrist und das Löschen eines Gesprächs (Kaskade; SQLite löst die Trigger auch dafür aus, ein Test prüft es) erreichen den Index, ohne dass der Go-Code daran denken muss. Nur Nachrichten mit Text stehen im Index. `secure-delete` von FTS5 und `secure_delete(1)` der Datenbank überschreiben gelöschte Einträge; ein Test sucht nach einer Löschung byteweise in `chat.db` und WAL. Die Migration nimmt die vorhandenen Nachrichten mit Text auf (nicht `rebuild`, das auch die leeren aufnähme). Ein Modul-Image mit 0004 lässt sich nicht auf eine ältere Version zurücksetzen (`ErrSchemaTooNew`).
- **Abfrage:** Die Eingabe wird nie als FTS5-Syntax weitergereicht: Sie wird in Wörter aus Buchstaben, Ziffern und Akzentzeichen zerlegt, jedes als Präfix gequotet (`"wort"*`), alle müssen vorkommen; höchstens die ersten 8 Wörter zählen. „arbeit“ findet „Arbeitseinsatz“, „Muller“ findet „Müller“; `"`, `*`, `NEAR`, `OR`, `body:`, `(`, `-` sind gewöhnliche Wörter bzw. Trennzeichen. Die Mitgliedschaft steht im SQL selbst (Verbindung mit `members`), nicht in einem Filter danach; wer ein Gespräch verlässt, findet daraus nichts mehr, wer neu dazukommt, findet den ganzen Verlauf (wie beim Lesen). Seiten gehen über `rowid < before` (Keyset, keine Gesamtzahl), die neuesten zuerst. Der Auszug kommt aus `snippet()` (12 Wörter) mit den Zeichen U+E000 und U+E001 um die Treffer; die Oberfläche macht daraus `<mark>` und zeigt alles andere als Text.
- **Kein Protokoll:** Suchbegriffe werden weder gespeichert noch geloggt (ein Test prüft das Log bei `200`, `400`, `503` und `500`; bei Fehlern der Datenbank loggt der Server nur, dass die Suche scheiterte, weil der Fehlertext des Treibers die Abfrage zitieren kann). `q` steht nur in der URL der eigenen Seite, nicht in `sessionStorage`.
- **Messwerte** (`TestSearchResources`, 20 000 Nachrichten mit 3–15 Wörtern in 50 Gesprächen, je Nachricht eine Transaktion, Wortschatz aus 130 häufigen und 5000 seltenen Wörtern; Go 1.27, modernc.org/sqlite v1.61.0, x86-64): Eine Abfrage mit 20 Treffern dauert im Median 0,2–0,3 ms (Grenze im Test: 50 ms), auch für sehr häufige Wörter wie „der“ oder kurze Präfixe wie „sa“. Der Index vergrößert die Datenbank (nach `VACUUM`) um 58 % der Textgröße (1,23 MB Text, 0,72 MB Index; Grenze im Test: 60 %). Ohne `columnsize=0` wären es 74 %: Die Größen je Zeile braucht nur `bm25`, und die Suche sortiert nach Zeit. Mit nur häufigen Wörtern sind es 48 %, mit lauter verschiedenen seltenen Wörtern bis 75 %.
- **Oberfläche:** Die Lupe über der Liste, `/` (außerhalb von Eingabefeldern) und Strg/Cmd+K öffnen `/suche`; das Suchfeld ersetzt den Kopf der Liste. Die Seite sucht 300 ms nach der letzten Eingabe oder sofort mit Enter, ab 2 Zeichen; eine laufende Anfrage bricht eine neue Eingabe ab (`AbortController`). Treffer zeigen Gespräch, Autorin oder Autor (aus dem Verzeichnis, sonst „Name nicht verfügbar“), Datum und Auszug; „Weitere Treffer laden“ holt die nächste Seite. Zustände: leer („Suche in deinen Gesprächen“ mit einem Satz, was durchsucht wird), zu kurz, lädt, keine Treffer, Fehler bzw. Zeitlimit mit „Erneut versuchen“. Escape leert das Feld, ein zweites schließt die Suche; Pfeil runter springt vom Feld zum ersten Treffer, Pfeil hoch zum letzten, Pfeil hoch und runter zwischen Treffern, Enter öffnet; eine Liveregion meldet „N Treffer“ bzw. „Keine Treffer“.
- **Sprung zur Nachricht:** Ein Treffer öffnet `/c/:id?m=<Nachricht>`. Ist die Nachricht schon geladen, scrollt der Verlauf nur hin; sonst lädt er `before=m+1` und `after=m` (je 25). Die Nachricht steht in der Mitte, bekommt den Fokus und bleibt hervorgehoben, bis sie den Fokus verliert, der nächste Sprung kommt oder das Gespräch wechselt. Gibt es sie nicht mehr (gelöscht oder Frist abgelaufen), sagt das ein Hinweis (`role="status"`) über dem Verlauf. Reicht der Verlauf nicht bis zur neuesten Nachricht, lädt Scrollen nach unten neuere nach, „Zu den neuesten“ lädt die neueste Seite; neue Nachrichten aus dem Stream erscheinen erst, wenn der Verlauf die neueste erreicht hat, und der Lesezeiger wandert erst dann. Eine eigene Nachricht in diesem Zustand lädt die neueste Seite.

## Pflicht-Endpunkte

Nur für den Kern, jeweils mit [Aufruf-Token](../../sdk/pflicht-endpunkte.md), geprüft vor jedem Datenzugriff. Ohne gültiges Token gibt es für jeden Pfad unter `/vos` dieselbe `401`-Antwort. Export, Löschung, Verzeichnis und Fehler haben die [Formen des SDK](../../sdk/pflicht-endpunkte.md#formen-der-antworten) (`vos-*.v1`); `TestConformance` lässt `sdk/vosconform/conformtest.Run` darüber laufen.

| Aufruf | Antwort |
| --- | --- |
| `GET /vos/health` | `200 {"status":"ok"}`, `503`, wenn die Datenbank nicht antwortet |
| `GET /vos/export?subject=` | `{"contract":"vos-export.v1","module":"chat","data":{"account":…,"memberships":[…],"messages":[…],"sessions":[…],"attachments":[…]},"files":[{"id":"7","name":…,"type":…,"size":…,"sha256":…}]}`: Konto, Mitgliedschaften (Gespräch, Art, Gruppenname, Rolle, `group_role` (Kennung der Rolle einer Rollengruppe, sonst `null`), Beitritt, Lesezeiger, `muted`, `notified_at`), eigene Nachrichten mit Zeiten, laufende Sitzungen (Beginn, Ende; ohne Hash), Metadaten der eigenen Uploads (`id`, Gespräch, Nachricht, Name, Typ, Größe, Bild, fertig, Zeit); `files` die fertigen eigenen Uploads mit ID als String und SHA-256, immer da (sonst `[]`). Ein unbekanntes Subject bekommt dieselbe Form mit leeren Listen |
| `GET /vos/export/files/{id}?subject=` | Inhalt einer Datei aus `files` (Header wie unter [Dateien](#dateien), aber `Cache-Control: no-store`); jede andere `404 {"error":"not_found"}` |
| `POST /vos/erase?subject=` | `200 {"contract":"vos-erase.v1","module":"chat","status":"erased","retained":[]}`, gleich für unbekannte Kennungen und bei Wiederholung. Eigene Uploads und Anhänge gehen samt Zwischendateien, eigene Nachrichten verlieren Text und Autor (der Suchindex über die Trigger mit), Mitgliedschaften, Konto und alle Sitzungen gehen (die Person ist sofort überall abgemeldet, offene Streams enden). Danach werden Inhalte ohne Verweis gelöscht (eine Dublette, die auch jemand anderes hochgeladen hat, bleibt), `wal_checkpoint(TRUNCATE)`, ein leerer Ereignis-Puffer, und die Anzeigenamen im Arbeitsspeicher werden verworfen. Ein Test sucht danach byteweise in `chat.db`, WAL und `files/` |
| `GET /vos/records` | `{"contract":"vos-records.v2","module":"chat","records":[…]}`: je Datenart ein Eintrag (`messages`, `messages.search` (Suchindex, Tabelle `messages_fts`, gleiche Frist wie `messages`), `attachments`, `attachments.unsent`, `members`, `accounts`, `directory`, `presence`, `sessions`) mit `storage` (Tabelle oder `memory`), Zweck, Datenkategorien, Betroffenen, Rechtsgrundlage, Frist und Empfängern auf Deutsch und Englisch und `retention_days` (die Löschfrist, `0` für weniger als einen Tag). Empfänger sind die Mitglieder des Gesprächs und der Kern (Benachrichtigungen mit Gruppenname bzw. „Neue Direktnachricht“ und Link, nie Inhalte; Summe der ungelesenen Nachrichten) |

Falsche Methode: `405 {"error":"method_not_allowed"}` mit `Allow`; `subject` fehlt, mehrfach oder länger als 256 Zeichen: `400 {"error":"subject_required"}`; Fehler der Datenbank: `500 {"error":"internal"}`.

## Löschfrist

Beim Start und dann stündlich, in Stapeln zu 1000 Zeilen: Nachrichten älter als die Frist mit ihren Anhängen (ein `reply_to` darf danach ins Leere zeigen), Uploads, die seit 1 Stunde nicht gesendet wurden, Gespräche ohne Mitglieder und Gespräche ohne Nachrichten, die älter als die Frist sind, abgelaufene Sitzungen und begonnene Anmeldungen, Konten ohne Gespräch, deren letzte Anmeldung älter als die Frist ist. Danach die Dateien: Inhalte ohne Verweis (Zeile und Datei), Zwischendateien ohne offenen Upload und Dateien ohne Zeile, die älter als 1 Stunde sind (Reste nach einem Absturz). Wurde etwas gelöscht, folgt `wal_checkpoint(TRUNCATE)`; gingen Nachrichten oder Gespräche, leert der Server auch den Ereignis-Puffer. Offene Clients erfahren davon nichts, bis sie neu laden.

## Lokal ausprobieren

**Ohne Container**, Kern lokal auf `127.0.0.1:8300` (`public_url` `http://localhost:8300`):

```sh
(umask 077; go run ./core/cmd/vos-core oidc-client set --manifest modules/chat/module.json \
  --redirect-uri /callback > /tmp/chat-secret)     # Secret auf stdout (Datei nur für dich lesbar), module_url auf stderr
go run ./core/cmd/vos-core ingress set chat --upstream http://127.0.0.1:8080
# Kern neu starten, dann:
VOS_MODULE_URL=http://chat-<zufall>.localhost:8300 VOS_OIDC_ISSUER=http://localhost:8300 \
VOS_OIDC_CLIENT_ID=chat VOS_OIDC_CLIENT_SECRET_FILE=/tmp/chat-secret VOS_CORE_URL=http://127.0.0.1:8300 \
VOS_CHAT_ADDR=127.0.0.1:8080 VOS_CHAT_DATA_DIR=/tmp/chat-data go run ./modules/chat/cmd/vos-chat
```

Vorher einmal `cd web && pnpm build`, dann `http://chat-<zufall>.localhost:8300/` im Browser öffnen: Anmeldung am Kern, dann die Gesprächsliste. Für Namen und Gespräche mit Konten, die den Chat noch nie geöffnet haben, muss `oidc-client set` die Berechtigung `core.members.read` aus dem Manifest übernehmen, für Benachrichtigungen `core.notifications.send`. `vos-core module-health chat` muss `200` ergeben. Benachrichtigungen ausprobieren: mit zwei Konten anmelden (zweites Konto in einem privaten Fenster), das Fenster von B schließen oder den Tab 60 Sekunden verbergen, dann schreibt A an B; in der Glocke von B steht „Neue Direktnachricht“, ein Klick öffnet das Gespräch.

**Im Container über den Supervisor:** Image wie oben bauen, dann

```sh
vos-supervisor serve --socket /tmp/vs/s.sock --dir ./.supervisor --catalog modules --no-pull --allow-rootful
```

und den Kern mit `VOS_SUPERVISOR_SOCKET=/tmp/vs/s.sock` starten (siehe [Supervisor](../../docs/supervisor.md)). Unter **Verwaltung → Module** „Chat“ hinzufügen: Der Kern registriert den Client, der Supervisor gibt dem Modul Adresse und Secret. `vos-core module-health chat` ergibt `200`, die Modul-Adresse führt zur Anmeldung. `vos-supervisor install --manifest modules/chat/module.json --no-pull` auf der Kommandozeile startet den Chat ohne Anmeldung (nur `/vos/*`).

`docker stats` zeigt im Leerlauf etwa 5 MB.

## Grenzen

- Die Oberfläche kann eigene Nachrichten noch nicht bearbeiten oder löschen (die API kann es). Es gibt nur eine Leitung je Gruppe.
- Jedes angemeldete Konto sieht die Namen aller aktiven Konten (`/people`); das folgt aus „Gespräche zu zweit mit allen Konten“ (Entscheidung 2026-10-26).
- Ohne `core.members.read` keine Namen und Gespräche zu zweit nur mit Konten, die sich schon einmal am Chat angemeldet haben.
- Wer im Kern austritt oder gesperrt wird, verliert Sitzungen und Mitgliedschaften in Gruppen durch den Abgleich nach 10 bis etwa 20 Minuten, spätestens nach einer Stunde läuft die Sitzung ohnehin ab.
- Rollengruppen: eine Rolle je Gruppe, keine Ausnahmen („Trainer ohne Person X“), kein Verlassen; der Kern meldet Änderungen nicht von selbst, der Chat fragt alle 5 Minuten.
- Keine Ende-zu-Ende-Verschlüsselung (siehe Konzept), auch keine Verschlüsselung der Dateien im Ruhezustand.
- Benachrichtigungen: kein Stummschalten auf Zeit, keine Hinweise bei Erwähnungen mit @, keine E-Mail-Hinweise. Ein sichtbarer Tab gilt als anwesend, auch wenn niemand davor sitzt (keine Erkennung von Untätigkeit). Ein verborgener Tab sendet nichts mehr, gilt aber bis zu 60 Sekunden nach dem letzten Lebenszeichen noch als anwesend. Nach dem Abmelden endet ein offener Stream erst beim nächsten Herzschlag (höchstens 20 Sekunden), zählt aber nicht mehr als anwesend.
- Fotos behalten ihre EXIF-Daten (Ort, Gerät); der Server verkleinert nichts und sucht nicht nach Viren. Keine Vorschau vor dem Senden, kein Drag & Drop oder Einfügen, keine Galerie.
- Suche: nur in Nachrichtentexten (nicht in Dateinamen, Personen oder Gruppennamen), ohne Filter nach Gespräch, Person oder Zeitraum, ohne Sortierung nach Relevanz, Gesamtzahl oder Wortstämme. Ein Text, der selbst U+E000 oder U+E001 enthält, erscheint im Auszug an dieser Stelle hervorgehoben (nur als `<mark>`, nie als HTML).
- Uploads und Downloads, die länger als 30 Sekunden je Anfrage brauchen, bricht der Ingress ab (Stücke von 2 MiB halten das bis etwa 1 Mbit/s ein; Downloads lassen sich mit Range fortsetzen).
