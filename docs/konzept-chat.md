# Konzept: Chat-Modul (Entwurf)

Stand 2026-10-26, alle offenen Fragen entschieden (siehe unten); Grundlage für den Fabrik-Job. Teil 1 steht: der Go-Server mit Anmeldung über den Kern, Gesprächen, Nachrichten (API und Server-Sent Events), Pflicht-Endpunkten und Löschfrist. Teil 2a steht: die Oberfläche (PWA mit Liste, Verlauf, Senden, live per Server-Sent Events, stiller Erneuerung der Sitzung), Anzeigenamen aus dem Mitgliederverzeichnis des Kerns und Gespräche zu zweit mit jedem aktiven Konto, siehe [Modul Chat](../modules/chat/README.md) und [Verarbeitungsverzeichnis](datenschutz/chat.md). Teil 3a steht: Dateien an Nachrichten (bis zu 10 je Nachricht, bis 25 MB je Datei, 5 GB je Verein über `VOS_CHAT_MAX_FILE_MB` und `VOS_CHAT_QUOTA_MB`), hochgeladen in Stücken von 2 MiB wegen der Grenzen des Ingress, abgelegt nach SHA-256, Bilder (JPEG, PNG, WebP) mit Vorschaubild aus dem Browser, alles andere als Datei-Karte; Einstellungen in der Verwaltung, kürzere Fristen je Gruppe und EXIF-Entfernen kommen später. Teil 3b-i steht: Benachrichtigungen über den Kern (Glocke, Web-Push) ohne Nachrichtentext, höchstens eine je Gespräch und 10 Minuten, nur für Abwesende (kein offener Ereignis-Stream in den letzten 30 Sekunden), bei Gesprächen zu zweit ohne Namen („Neue Direktnachricht“), und Stummschalten je Gespräch. Teil 3b-ii steht: die Ungelesen-Summe in der oberen Leiste über den neuen Kern-Vertrag [`counter.v1`](../sdk/counters.md) (der Chat meldet je Konto nur die Zahl, ohne stummgeschaltete Gespräche; der Kern speichert sie höchstens 7 Tage und ruft den Chat nie auf). Teil 3d-i steht (Server): das Rollenverzeichnis des Kerns für Module ([`GET /api/v1/module/roles`](../sdk/kern-erreichen.md#rollenverzeichnis), Berechtigung `core.roles.read`, ohne `admin`), Gruppen gebunden an eine Rolle (Mitglieder kommen und gehen mit der Rolle, hinzufügen, entfernen und verlassen von Hand gehen dort nicht) und der Abgleich alle 5 Minuten, der gesperrte und ausgetretene Konten aus allen Gruppen nimmt, erst nach zwei Abrufen mindestens 10 Minuten auseinander; die Oberfläche dazu folgt mit Teil 3d-ii. Entscheidungen des Maintainers: kleine, selbst programmierte Variante als eigenes, optionales Modul (statt Synapse + MAS); intern; Einzel- und Gruppenchats; Links und Dateien; **keine** Anrufe oder Videocalls; wenig Systemressourcen; vor allem eine einfache, schnelle Art, sich im Verein abzustimmen.

## Ziel und Grenzen

**Ziel:** „Kurz Bescheid sagen“ ohne WhatsApp-Gruppe – für Vorstand, Abteilungen, Helferteams. Wer ein Konto im Verein hat, kann schreiben; wer austritt, ist automatisch draußen.

**Bewusst nicht:** Anrufe und Video, Föderation mit anderen Servern, Brücken zu WhatsApp/Signal/Telegram, Bots, Threads, Umfragen, Ende-zu-Ende-Verschlüsselung in der ersten Fassung (siehe [Verschlüsselung](#verschlüsselung)).

**Ressourcen-Budget:** im Leerlauf unter 30 MB Arbeitsspeicher und praktisch 0 % CPU, unter Last (200 Mitglieder, 50 gleichzeitig verbunden) unter 80 MB. Keine eigene Datenbank-Instanz: SQLite im Volume des Moduls (`"database": "sqlite"`, gibt es im Manifest schon). Zum Vergleich: Synapse + MAS + PostgreSQL brauchen eher 500 MB und mehr.

## Funktionen der ersten Fassung

| Bereich | Umfang |
| --- | --- |
| Gespräche | **Zu zweit** (zwischen zwei Konten, höchstens eines je Paar) und **Gruppen** (Name, optional Beschreibung, Mitgliederliste). Wer neu in eine Gruppe kommt, sieht den ganzen bisherigen Verlauf (Entscheidung 2026-10-26). |
| Gruppen anlegen | Jedes Konto im Verein (Entscheidung 2026-10-26). Wer anlegt, ist Gruppenleitung und kann Mitglieder hinzufügen und entfernen. |
| Gruppen aus Rollen | Optional: eine Gruppe ist an eine Rolle gebunden („Alle mit Rolle Trainer“), die Mitglieder kommen und gehen mit der Rolle. Grundlage ist die Rollen-API des Kerns. |
| Nachrichten | Text bis 4 000 Zeichen, Zeilenumbrüche, einfache Hervorhebung (fett, kursiv, Code) ohne HTML. Eigene Nachrichten bearbeiten und löschen („Nachricht gelöscht“ bleibt als Platzhalter). Antworten mit Zitat einer früheren Nachricht. |
| Links | Werden klickbar gemacht und öffnen mit `noopener noreferrer`. **Keine Vorschau** vom Server: Der Server müsste dafür fremde Seiten abrufen (Datenabfluss, Missbrauch als Proxy) – das Modul läuft mit `"egress": false`. |
| Dateien | Bis 25 MB je Datei, 5 GB für den ganzen Verein (beides einstellbar, Entscheidung 2026-10-26). Bilder (JPEG, PNG, WebP) als Vorschau im Verlauf, alles andere als Datei-Karte zum Herunterladen. Ausgeliefert nur an Mitglieder des Gesprächs, mit `Content-Disposition: attachment` (Bilder inline) und eigener Prüfung des Dateityps. Vorschaubilder erzeugt der Browser beim Hochladen, nicht der Server. |
| Ungelesen | Je Gespräch Zähler und Markierung „neu ab hier“; Summe als Zähler in der [oberen Leiste](../sdk/topbar.md) (Chat-Symbol nur, wenn das Modul installiert ist). |
| Hinweise | Ist man nicht im Chat, kommt eine [Benachrichtigung](benachrichtigungen.md) über den Kern (Glocke, Web-Push) – höchstens eine je Gespräch und 10 Minuten, ohne Nachrichtentext im Push („Neue Nachricht in Vorstand“). Je Gespräch stummschaltbar. |
| Lesebestätigung | Keine „gelesen“-Häkchen für andere (Datensparsamkeit, kein Druck). Nur der eigene Ungelesen-Stand. |
| Suche | Einfache Suche in den eigenen Gesprächen (SQLite FTS5). |
| Oberfläche | Eigene PWA unter der Modul-Adresse mit der gemeinsamen oberen Leiste, Material-3-Tokens, für das Handy zuerst gebaut: links Gesprächsliste, rechts Verlauf (auf dem Handy nacheinander). |

## Technik

**Sprache und Laufzeit:** Go wie der Kern (Entscheidung 2026-10-26, begründete Ausnahme von „Module in TypeScript“): ein statisches Programm, etwa 10–20 MB im Leerlauf, mit Standardbibliothek und `modernc.org/sqlite`. Kern-Pakete importiert es nicht, es spricht nur über die Kern-API. Die Oberfläche ist TypeScript/React mit `web/ui`.

**Übertragung:** Senden per gewöhnlichem `POST`, Empfangen über **Server-Sent Events** (eine HTTP-Verbindung je offenem Tab, der Server schickt neue Nachrichten, Änderungen und Zähler). Einfacher als WebSocket, läuft unverändert durch den Ingress des Kerns, nutzt HTTP/2, und der Browser verbindet sich von selbst neu (mit `Last-Event-ID`, damit nichts verloren geht). Kein Polling.

**Speicherung:** eine SQLite-Datei im Modul-Volume (WAL), Dateien daneben in einem Ordner, benannt nach ihrem SHA-256 (doppelte Uploads liegen nur einmal da). Tabellen grob:

```
conversations(id, kind: direct|group, name, role_binding, created_at)
members(conversation_id, subject, role: lead|member, muted, last_read_message_id, joined_at)
messages(id, conversation_id, author_subject, body, reply_to, edited_at, deleted_at, created_at)
attachments(id, message_id, sha256, name, type, size)
```

`subject` ist die pseudonyme Kennung aus der [Anmeldung über den Kern](module-anmeldung.md); Namen holt das Modul beim Anzeigen über die Kern-API und speichert sie nicht.

**Anmeldung und Rechte:** OIDC-Client wie jedes Modul. Gesperrte und ausgetretene Konten bekommen kein Token mehr und verlieren damit sofort den Zugang; aus Gruppen fallen sie beim nächsten Abgleich heraus.

**Aufrufe des Kerns:** `/vos/export` (alle Nachrichten und Dateien einer Person, für Auskunft nach Art. 15), `/vos/erase` (Löschung nach Art. 17: eigene Nachrichten durch „Gelöschtes Mitglied“ ersetzen, Dateien löschen), `/vos/health`, `/vos/records` – jeweils mit dem [Aufruf-Token des Kerns](../sdk/pflicht-endpunkte.md).

## Datenschutz

- **Zweck:** interne Abstimmung im Verein. Rechtsgrundlage je nach Satzung Mitgliedschaft (Art. 6 Abs. 1 b) bzw. berechtigtes Interesse; Eintrag im Verarbeitungsverzeichnis über den Modulbeitrag.
- **Löschfrist:** Nachrichten und Dateien werden nach einer einstellbaren Frist gelöscht (12 Monate nach dem Senden, einstellbar; Gruppen können kürzer – Entscheidung 2026-10-26). Leere, verwaiste Gespräche werden entfernt.
- **Austritt:** Mit dem Austritt endet der Zugang. Die Nachrichten bleiben für die anderen sichtbar, der Name wird beim Anzeigen durch „Ehemaliges Mitglied“ ersetzt, sobald der Kern das Konto löscht.
- **Kein Mitlesen durch den Kern:** Der Kern sieht keine Inhalte, nur Zähler und Benachrichtigungen ohne Text.
- **Backups:** Das Modul-Volume ist Teil der Modul-Backups (Folgejob: Backup für SQLite-Module).

## Verschlüsselung

Transport immer über TLS. **In der ersten Fassung keine Ende-zu-Ende-Verschlüsselung:** Sie bräuchte Schlüssel je Gerät, Wiederherstellung bei Gerätewechsel und Schlüsselverteilung in Gruppen – das ist der größte Teil der Komplexität von Matrix und Signal und passt nicht zu „klein und einfach“. Folge: Wer Root-Zugriff auf den Server hat, kann mitlesen. Das steht ehrlich in der Hilfe; für Vertrauliches (Personalfragen, Gesundheitsdaten) bleibt das [Postfach](postfach.md) bzw. ein persönliches Gespräch. Optional später: Verschlüsselung der Dateien im Ruhezustand mit einem Modul-Schlüssel.

## Später

Reaktionen (Daumen), Nachrichten anheften, Erwähnungen mit @, Weiterleiten, Sprachnachrichten, Gruppen-Ankündigungskanäle (nur Leitung schreibt), Export eines Gesprächs als PDF, Ende-zu-Ende-Verschlüsselung für Gespräche zu zweit.

## Offene Fragen

1. ~~Laufzeit~~ – entschieden 2026-10-26: **Go**.
2. ~~Löschfrist~~ – entschieden 2026-10-26: **12 Monate**, einstellbar.
3. ~~Dateigröße~~ – entschieden 2026-10-26: **25 MB je Datei, 5 GB je Verein**, einstellbar.
4. ~~Wer darf Gruppen anlegen~~ – entschieden 2026-10-26: **alle Mitglieder** (alle Konten im Verein).
5. ~~Neue Gruppenmitglieder~~ – entschieden 2026-10-26: sehen den **ganzen Verlauf** der Gruppe.
6. ~~Gespräche zu zweit~~ – entschieden 2026-10-26: **mit allen Konten im Verein**.
