# Verarbeitungsverzeichnis: MCP-Gateway (Kern)

**Zweck:** KI-Anwendungen (z. B. Claude, ChatGPT, eine IDE), die eine Person **selbst** mit ihrem Konto verbindet, lesende Werkzeuge des Kerns und der aktiven Module mit den Rechten dieses Kontos nutzen lassen; Verbindungen anzeigen und trennen. Siehe [MCP-Gateway](../mcp.md).

**Betroffene:** Personen mit einem Konto in VereinOS, die eine KI-Anwendung verbinden. Mittelbar alle Mitglieder, soweit das Werkzeug `member_statistics` ihre **Anzahl** nennt (keine Einzelangaben). Über `my_events` Personen, die in Titel oder Ort eines Termins genannt sind, den das verbindende Konto im Kalender sieht. Bei Werkzeugen der Module mit `personal` (siehe unten) zusätzlich die Personen, deren Daten das Modul dem verbindenden Konto in seiner Oberfläche zeigt – etwa Mitglieder, die in Notizen eines Standes genannt sind.

**Datenarten:**

| Daten | Zweck | Frist |
| --- | --- | --- |
| Verbindung (Tabelle `mcp_grants`): zufällige ID, Konto-Kennung, Adresse (`client_id`) und Name der Anwendung, Umfang `mcp`, Zeitpunkt der Zustimmung und der letzten Nutzung, Zahl der Aufrufe | Zugang der Anwendung halten, Verbindungen anzeigen und trennen | bis die Person trennt oder die Anwendung ein Token widerruft; sonst **30 Tage nach der letzten Nutzung** (tägliche Bereinigung); **sofort mit dem Konto** |
| Token (Tabelle `mcp_tokens`): SHA-256 des Zugriffs- bzw. Refresh-Tokens, Verbindung, Ressource, Ablauf, Zeitpunkt der Ersetzung | Aufrufe zulassen, Wiederverwendung erkennen | Zugriffstoken 10 Minuten, Refresh-Token 30 Tage ab Ausgabe; mit der Verbindung |
| Code (Tabelle `mcp_codes`): SHA-256, Verbindung, Rücksprungadresse, PKCE-Prüfwert | Anmeldung abschließen | 60 Sekunden, einmal einlösbar |
| Anfrage (Tabelle `mcp_requests`): zufällige ID, Konto-Kennung, Adresse und Name der Anwendung, Rücksprungadresse, `state` der Anwendung, PKCE-Prüfwert | Zustimmungsseite | 10 Minuten oder bis zur Entscheidung |
| Zwischenspeicher (Tabelle `mcp_clients`): Adresse, Name und Rücksprungadressen der Anwendung aus ihrem Metadatendokument | Anwendung prüfen | 24 Stunden; keine personenbezogenen Daten |

**Was die Werkzeuge herausgeben:** Die Kern-Werkzeuge Daten der Person selbst (Anzeigename, eigene Rechte), Zahlen (Vereinsname, Version, Mitgliederzahl je Status; Zahl der eigenen ungelesenen Benachrichtigungen und ungeöffneten Dokumente über `my_unread`, ohne Titel und Absender) und mit `my_events` die Termine, die das Konto im [Kalender](kalender.md) sieht: Modul, Titel, Ort und Zeit, höchstens 31 Tage und 100 Termine je Aufruf, **ohne** Text, Link, Termin-ID und Zielgruppe. Weil Titel und Ort Namen oder Adressen enthalten können, ist `my_events` als personenbezogen gekennzeichnet (`personal_tools`), mit demselben Hinweis auf der Zustimmungsseite wie bei Modulwerkzeugen. Werkzeuge der Module (`provides.tools`) liefern, was das Modul dem Konto hinter dem paarweisen Subject auch in seiner Oberfläche zeigt, nie mehr; ein Werkzeug mit `"personal": true` gibt dabei personenbezogene Daten weiter, und die Zustimmungsseite sagt das bei diesem Werkzeug ausdrücklich („gibt personenbezogene Daten an die Anwendung weiter“). Die Person holt damit nur Daten, die sie selbst sehen darf, an eine selbst gewählte Anwendung (Entscheidung 2026-11-10); eine Pseudonymisierung der Ergebnisse gibt es nicht. Der Kern speichert weder Argumente noch Ergebnisse; eine neue Datenart entsteht nicht, die Löschfristen bleiben, wie sie sind. Neue Werkzeuge (später aktivierte Module, neu vergebene Rechte) kommen ohne neue Zustimmung hinzu – die Zustimmungsseite weist darauf hin, und Trennen ist jederzeit möglich.

**Empfänger:** die KI-Anwendung, die die Person **selbst wählt**, und deren Anbieter – auch für die Ergebnisse von `my_events` und von Modulwerkzeugen mit `personal` – möglicherweise in einem Drittland und **ohne Vertrag mit dem Verein**. Der Verein übermittelt nicht selbst; die Person veranlasst den Abruf wie beim Abo-Link des [Kalenders](kalender.md). Im Verzeichnis steht daher die Empfängerkategorie „Dritte in eigener Verantwortung“ ohne Eintrag zur Drittlandübermittlung. Die Zustimmungsseite sagt das ausdrücklich, bevor die Person „Erlauben“ wählt, und zeigt die **Adresse** der Anwendung, nicht nur ihren selbst gewählten Namen. Module erfahren von MCP nichts: Für sie ist ein Werkzeugaufruf ein Aufruf des Kerns mit Aufruf-Token und paarweisem Subject; Token und Name der Anwendung sehen sie nicht.

**Rechte:** `core.mcp.use` („KI-Anwendungen verbinden“) ab Werk bei niemandem, auch nicht bei `admin`; dazu das Recht des Werkzeugs (`member_statistics`: `core.members.read`; bei Modulwerkzeugen das `right` aus dem Manifest). Beides prüft der Kern bei jedem Aufruf; ein entzogenes Recht oder eine Kontosperre wirkt beim nächsten Aufruf, Token eines gesperrten Kontos gelten nicht mehr.

**Nicht** gespeichert oder protokolliert: Token im Klartext (nur SHA-256; nie in Logs, Fehlertexten oder im Prüfprotokoll), Argumente und Ergebnisse von Werkzeugen und das Subject eines Modulaufrufs (im Log stehen nur Werkzeug, Modul und ein Grund wie `unreachable`). Die Logs des SDK sind aus. Die Zähler der Ratenbegrenzung leben nur im Speicher.

**Prüfprotokoll:** `mcp.connect`, `mcp.disconnect` und `mcp.tool_call` (bei Modulwerkzeugen mit dem Modul; siehe [Prüfprotokoll](pruefprotokoll.md)); Frist des Prüfprotokolls.

**Auskunft:** Die [DSGVO-Auskunft](auskunft.md) enthält die Verbindungen des Kontos (`core/mcp.json`: Adresse, Name, Host, Zeitpunkte, Zahl der Aufrufe; ohne Token und Prüfwerte). Die Person sieht sie außerdem jederzeit unter „Sicherheit“.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. a DSGVO: Zustimmung auf der Seite „Verbinden“, jederzeit widerrufbar durch „Trennen“.

**Löschung:** automatisch nach den Fristen oben; mit dem Konto sofort und vollständig (Fremdschlüssel mit `ON DELETE CASCADE`). `secure_delete` der Datenbank überschreibt gelöschte Inhalte.
