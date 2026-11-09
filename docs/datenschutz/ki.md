# KI-Gateway (Kern)

Assistenten des Kerns können eine KI um einen **Vorschlag** bitten, zuerst die Zuordnung der Spalten beim [Import](../import.md) der Mitgliederliste. Dafür gibt es im Kern genau eine Stelle: das Paket `core/internal/ai`. Kern und Module kennen weder Modell noch Anbieter noch Schlüssel; sie fragen eine *Aufgabe* an (z. B. `import.mapping`), nie ein Modell.

## Ab Werk aus

- Ohne Einrichtung gibt es keine Verbindung zu einem KI-Dienst. Die Assistenten arbeiten dann ohne Vorschlag.
- Einschalten kann nur die Administration auf dem Server mit `vos-core ai set` (siehe [Kommandozeile](../cli.md#server-befehl-ki-anbieter)), als Besitzer der Datenbank. Eine Oberfläche dafür kommt später.
- Die Einrichtung nennt den Anbieter (eine OpenAI-kompatible API: llama.cpp `server`, Ollama, vLLM, Mistral und andere), das Modell, die freigegebenen Aufgaben, das Land der Verarbeitung (`local` für einen Dienst im eigenen Netz; nur erlaubt, wenn die Adresse des Anbieters Loopback oder privat ist, wie bei `http://`) und für ein Land außerhalb von EU/EWR die Garantie der Übermittlung. Eine Aufgabe, die nicht freigegeben ist, geht nicht hinaus.
- `vos-core ai remove` löscht die Einrichtung samt Schlüssel sofort; danach ist die KI wieder aus.

## Was hinausgeht

Jede Aufgabe baut ihre Anfrage selbst aus Typen, nie aus freiem Text des Aufrufers, und pseudonymisiert sie vor dem Versand. Das ist im Pfad fest eingebaut, nicht dem Aufrufer überlassen.

**`import.mapping`** (Zuordnung der Spalten): Es gehen hinaus

- die Zielfelder des Imports (Vorname, Nachname, Eintritt, Austritt, Status) mit einer kurzen Beschreibung,
- die Spaltenüberschriften der Datei, durch die Pseudonymisierung (siehe unten). Ob die erste Zeile ein Datensatz statt einer Kopfzeile ist, wird für die ganze Zeile entschieden: Sie gilt als Datensatz, wenn es keine Beispielzeilen gibt (einzeilige Datei), wenn eine Spalte nur leere Beispielwerte hat oder wenn auch nur eine Überschrift, die keine bekannte Überschrift des Imports ist (`Vorname`, `Eintritt`, `Status` …), Ziffern enthält oder in ihrer verdichteten Form (gleiche Zeichenklassen in Folge zusammengefasst, „Anna“ → `Aa`, „01.02.1980“ → `9.9.9`) einem Beispielwert ihrer Spalte gleicht. Dann geht jede Überschrift außer den bekannten als Ganzes als Platzhalter `⟨Pn⟩` hinaus, nie im Klartext: In `Anna-Lena;von Müller;01.02.1980;aktiv` macht das Datum die Zeile zum Datensatz, und auch „Anna-Lena“ und „von Müller“ werden Platzhalter, obwohl ihre Form keinem Beispielwert gleicht. Im Zweifel wird pseudonymisiert, auch harmlose Überschriften einer echten Kopfzeile wie „Ort“ über Ortsnamen; solche Spalten kann die KI dann nur über die Form ihrer Werte zuordnen.
- von höchstens 5 Zeilen je Spalte nur die **Form** der Werte, nie die Werte: Großbuchstaben werden zu `A`, Kleinbuchstaben zu `a`, Ziffern zu `9`, Satzzeichen bleiben, anderes wird `_`; aus „Anna Maria“ wird `Aaaa Aaaaa`, aus „01.02.2020“ `99.99.9999`. E-Mail-Adressen werden zu `⟨EMAIL⟩`, IBAN zu `⟨IBAN⟩`, leere Werte bleiben leer. Formen sind nach 32 Zeichen abgeschnitten.

Die Antwort ist nur ein Vorschlag (Zielfeld → Überschrift). Sie wird verworfen, wenn sie kein JSON-Objekt ist, ein unbekanntes Zielfeld, eine Überschrift, die es in der Datei nicht gibt, oder eine Überschrift doppelt nennt. Gespeichert wird nichts; wirksam wird ein Vorschlag erst, wenn ein Mensch ihn im Assistenten bestätigt (kommt mit dem Import-Assistenten).

**Pseudonymisierung** (`core/internal/ai/pseudo`): ersetzt E-Mail-Adressen, IBAN mit gültiger Prüfziffer, Telefonnummern (7 bis 15 Ziffern, beginnend mit `+`, `0` oder `(0`) und vom Aufrufer übergebene bekannte Werte (Namen, Adressen) durch Platzhalter `⟨P1⟩`, `⟨P2⟩` … Die Antwort wird zurückgemappt. Die Zuordnung liegt nur im Arbeitsspeicher des einen Aufrufs. Bekannte Werte übergibt der Aufrufer von `import.mapping` in `MappingInput.Known` (etwa die Namen der Mitglieder, sobald der Import-Assistent die KI nutzt). Grenze: Ist die erste Zeile ein Datensatz ganz ohne Ziffern, ohne leere Spalte und ohne eine Überschrift, die in ihrer verdichteten Form einem Beispielwert ihrer Spalte gleicht (etwa `Anna-Lena;von Müller;aktiv` über `Peter;Schmidt;ruhend`), gilt sie als Kopfzeile, und Namen darin gehen im Klartext hinaus, sofern der Aufrufer sie nicht in `Known` übergibt. Die Werte selbst gehen nie im Klartext hinaus, nur ihre Form.

**`vos-core ai test`** sendet einen festen Text ohne Personenbezug.

## Verbindung

- Zeitlimit 60 Sekunden je Aufruf (ein kleines Modell unter llama.cpp auf der CPU ist langsam), Anfrage höchstens 32 KiB, Antwort höchstens 64 KiB, höchstens 2 Aufrufe gleichzeitig; ein dritter wird sofort abgewiesen.
- `https://` ist erlaubt; `http://` nur zu Loopback- und privaten Adressen (`127.0.0.0/8`, `::1`, `10/8`, `172.16/12`, `192.168/16`, `fc00::/7`), etwa für ein llama.cpp im eigenen Netz. Link-lokale (z. B. `169.254.169.254`), Multicast- und unspezifizierte Adressen sind nie erlaubt. Bei `local` gilt dieselbe Regel auch für `https://`, weil das Verzeichnis dann keinen Dritten nennt. Geprüft wird bei `set` und bei jedem Verbindungsaufbau mit der tatsächlich verwendeten Adresse, also auch bei wechselnden DNS-Antworten (DNS-Rebinding).
- Weiterleitungen werden nicht verfolgt, ein Proxy aus der Umgebung (`HTTPS_PROXY`) wird nicht genutzt.
- Der API-Schlüssel geht nur als `Authorization: Bearer` und nur, wenn einer eingerichtet ist.
- Fehlermeldungen des Anbieters werden nicht weitergereicht, nur der HTTP-Status und das Ergebnis.

## Gespeichert

- **Einrichtung** in der Tabelle `ai_settings` (Migration 0035, höchstens eine Zeile): Typ, Basis-URL, Modell, Schlüssel, freigegebene Aufgaben, Land, Name des Anbieters, Garantie, ob ein Auftragsverarbeitungsvertrag vorliegt, Änderungszeitpunkt. Fehlt die Zeile, ist die KI aus. Frist: bis `vos-core ai remove`.
- **Schlüssel** nur versiegelt (AES-GCM, Schlüssel per HKDF aus `core.key`, wie das SMTP-Passwort), höchstens 1024 Zeichen, nie in Ausgaben, Logs oder dem Prüfprotokoll; `vos-core ai show` zeigt nur `api_key: set`. Lässt er sich nicht entschlüsseln (andere `core.key`), steht eine Warnung ohne Inhalt im Log und die KI ist aus, bis er neu gesetzt wird.
- **Keine Ein- und Ausgaben:** Der Kern speichert weder Anfragen noch Antworten noch die Zuordnung der Platzhalter. Eine Löschfrist entfällt.

## Prüfprotokoll

- `ai.settings.set` und `ai.settings.remove` (Auslöser `system/cli`, Ziel `ai/ai`), Details `kind`, `host`, `model`, `country`, `tasks` und `api_key` (`yes`/`no`), nie der Schlüssel.
- `ai.call` genau einmal je Aufruf (Ziel `ai_task/<aufgabe>`), Details `task`, `kind`, `outcome` (`ok`, `timeout`, `provider_error`, `invalid`, `too_large`, `busy`), `duration_ms`, `bytes_out`, `bytes_in` und `pseudonyms` (Zahl der Platzhalter). Kein Prompt, keine Antwort, keine Werte. Ohne Einrichtung oder für eine nicht freigegebene Aufgabe gibt es keinen Aufruf und keinen Eintrag.
- Die Einträge folgen Zweck und Frist des [Prüfprotokolls](pruefprotokoll.md).

## Verzeichnis von Verarbeitungstätigkeiten

Kern-Record `ai_requests` (siehe [Verzeichnis](verzeichnis.md)):

- **Zweck:** Vorschläge für Assistenten; wirksam erst nach Bestätigung durch einen Menschen.
- **Daten:** Spaltenüberschriften und Formen von Beispielwerten, pseudonymisiert; der Kern speichert keine Inhalte.
- **Betroffene:** Mitglieder in einer Liste, die importiert wird, nur mittelbar.
- **Rechtsgrundlage:** Art. 6 Abs. 1 lit. f DSGVO.
- **Empfänger:** ohne Einrichtung „nicht eingerichtet“, ohne Übermittlung. Mit Einrichtung der eingerichtete Anbieter als Auftragsverarbeiter (`processor`) mit Host, Modell und Land und dem Vermerk, ob ein Vertrag nach Art. 28 DSGVO vorliegt; bei `local` der eigene Dienst (`internal`). Für ein Land außerhalb von EU/EWR eine Übermittlung mit der angegebenen Garantie (`adequacy` oder `scc`).

`vos-core ai set` verweigert ein Land außerhalb von EU/EWR ohne `--safeguard`. Ohne `--processor-contract` weist es bei einem Anbieter außerhalb des Vereins auf den Auftragsverarbeitungsvertrag (Art. 28 DSGVO) hin. Ob die angegebene Garantie trägt, prüft der Verein; der Kern übernimmt die Angabe.

## AI Act

Die KI macht nur Vorschläge, über Personen entscheidet sie nicht. Ausgaben werden in der Oberfläche als KI-Vorschlag gekennzeichnet und erst nach menschlicher Bestätigung wirksam (mit dem Ausbau im Import-Assistenten).

## Technik

Paket `core/internal/ai` (`ai.go` Aufruf, Grenzen, Prüfprotokoll; `provider.go` Anbieter-Typ `openai` und Adressregel; `tasks.go` Aufgaben; `settings.go` Einrichtung; `record.go` Record für das Verzeichnis), `core/internal/ai/pseudo` (Pseudonymisierung), CLI `core/cmd/vos-core/aicmd.go`, Migration 0035. Nur Standardbibliothek.

Vorerst ein Kern-Paket statt eines eigenen Containers `vos-ai` (siehe [Architektur](../architektur.md#6-ki)).

## Später

Admin-Oberfläche (Assistent mit „Später“ und „Jetzt nicht“), Modul-API `POST /vos/ai/tasks/{task}` mit Recht `ai.use:<task>` im Manifest, Button „Vorschlag holen“ im Import-Assistenten, weitere Aufgaben (`dictation.structure`, Dubletten, Übersetzungsvorschläge), Anbieter je Aufgabe, Anbieter-Typ Anthropic, MCP-Gateway, eigener Container `vos-ai`.
