# KI-Gateway (Kern)

Assistenten des Kerns können eine KI um einen **Vorschlag** bitten, zuerst die Zuordnung der Spalten beim [Import](../import.md) der Mitgliederliste. Dafür gibt es im Kern genau eine Stelle: das Paket `core/internal/ai`. Kern und Module kennen weder Modell noch Anbieter noch Schlüssel; sie fragen eine *Aufgabe* an (z. B. `import.mapping`), nie ein Modell.

## Ab Werk aus

- Ohne Einrichtung gibt es keine Verbindung zu einem KI-Dienst. Die Assistenten arbeiten dann ohne Vorschlag.
- Einschalten kann die Administration in der Oberfläche unter *Verwaltung → Verein → KI* (`/verwaltung/verein/ki`) mit dem eigenen Recht `core.ai.manage` („KI einrichten“, siehe [Rollen](../rollen.md)) oder auf dem Server mit `vos-core ai set` (siehe [Kommandozeile](../cli.md#server-befehl-ki-anbieter)), als Besitzer der Datenbank. `core.club.write` genügt nicht: Die Einrichtung legt fest, wohin Daten des Vereins gehen. Speichern, Testen und Entfernen in der Oberfläche brauchen eine frische Bestätigung mit Passkey oder Code (ein Test ist ein Netzabruf und kann Kosten verursachen). Hilfe für den Vorstand: `/hilfe/ki`.
- Die Einrichtung nennt den Anbieter (eine OpenAI-kompatible API: llama.cpp `server`, Ollama, vLLM, Mistral und andere), das Modell, die freigegebenen Aufgaben, das Land der Verarbeitung (`local` für einen Dienst im eigenen Netz; nur erlaubt, wenn die Adresse des Anbieters Loopback oder privat ist, wie bei `http://`) und für ein Land außerhalb von EU/EWR die Garantie der Übermittlung. Eine Aufgabe, die nicht freigegeben ist, geht nicht hinaus.
- `vos-core ai remove` oder „Einrichtung entfernen“ in der Oberfläche löscht die Einrichtung samt Schlüssel sofort; danach ist die KI wieder aus.

## Was hinausgeht

Jede Aufgabe baut ihre Anfrage selbst aus Typen, nie aus freiem Text des Aufrufers, und pseudonymisiert sie vor dem Versand. Das ist im Pfad fest eingebaut, nicht dem Aufrufer überlassen.

**`import.mapping`** (Zuordnung der Spalten): Es gehen hinaus

- die Zielfelder des Imports (Vorname, Nachname, Eintritt, Austritt, Status, ID aus einem Export von VereinOS) mit einer kurzen Beschreibung,
- die Spaltenüberschriften der Datei, durch die Pseudonymisierung (siehe unten). **Bestätigung der Kopfzeile:** Hat ein Mensch im Assistenten nicht bestätigt, dass die erste Zeile Spaltenüberschriften enthält (`MappingInput.HeaderConfirmed`, Kontrollkästchen „Die erste Zeile enthält Spaltenüberschriften“, ab Werk aus), geht jede Überschrift außer den bekannten (`Vorname`, `Eintritt`, `Status` …) als Ganzes als Platzhalter `⟨Pn⟩` hinaus; die KI ordnet dann nur nach der Form der Werte zu. Mit Bestätigung bleibt die folgende Prüfung als zweite Absicherung aktiv. Ob die erste Zeile ein Datensatz statt einer Kopfzeile ist, wird für die ganze Zeile entschieden: Sie gilt als Datensatz, wenn es keine Beispielzeilen gibt (einzeilige Datei), wenn eine Spalte nur leere Beispielwerte hat oder wenn auch nur eine Überschrift, die keine bekannte Überschrift des Imports ist (`Vorname`, `Eintritt`, `Status` …), Ziffern enthält oder in ihrer verdichteten Form (gleiche Zeichenklassen in Folge zusammengefasst, „Anna“ → `Aa`, „01.02.1980“ → `9.9.9`) einem Beispielwert ihrer Spalte gleicht. Dann geht jede Überschrift außer den bekannten als Ganzes als Platzhalter `⟨Pn⟩` hinaus, nie im Klartext: In `Anna-Lena;von Müller;01.02.1980;aktiv` macht das Datum die Zeile zum Datensatz, und auch „Anna-Lena“ und „von Müller“ werden Platzhalter, obwohl ihre Form keinem Beispielwert gleicht. Im Zweifel wird pseudonymisiert, auch harmlose Überschriften einer echten Kopfzeile wie „Ort“ über Ortsnamen; solche Spalten kann die KI dann nur über die Form ihrer Werte zuordnen.
- von höchstens 5 Zeilen je Spalte nur die **Form** der Werte, nie die Werte: Großbuchstaben werden zu `A`, Kleinbuchstaben zu `a`, Ziffern zu `9`, Satzzeichen bleiben, anderes wird `_`; aus „Anna Maria“ wird `Aaaa Aaaaa`, aus „01.02.2020“ `99.99.9999`. E-Mail-Adressen werden zu `⟨EMAIL⟩`, IBAN zu `⟨IBAN⟩`, leere Werte bleiben leer. Formen sind nach 32 Zeichen abgeschnitten.

Die Antwort ist nur ein Vorschlag (Zielfeld → Überschrift). Sie wird verworfen, wenn sie kein JSON-Objekt ist, ein unbekanntes Zielfeld, eine Überschrift, die es in der Datei nicht gibt, oder eine Überschrift doppelt nennt. Gespeichert wird nichts; wirksam wird ein Vorschlag erst, wenn ein Mensch ihn im [Import-Assistenten](../import.md#ki-vorschlag) bestätigt: Er belegt die Auswahl nur vor, bestätigt wird wie bisher über „Weiter“, die Vorschau und den Import.

**Pseudonymisierung** (`core/internal/ai/pseudo`): ersetzt E-Mail-Adressen, IBAN mit gültiger Prüfziffer, Telefonnummern (7 bis 15 Ziffern, beginnend mit `+`, `0` oder `(0`) und vom Aufrufer übergebene bekannte Werte (Namen, Adressen) durch Platzhalter `⟨P1⟩`, `⟨P2⟩` … Die Antwort wird zurückgemappt. Die Zuordnung liegt nur im Arbeitsspeicher des einen Aufrufs. Bekannte Werte übergibt der Aufrufer von `import.mapping` in `MappingInput.Known`. Der Import-Assistent füllt `Known` mit `members.Service.NamesIn`: den Vor- und Nachnamen aller Mitglieder (auch ausgetretener), die ohne Rücksicht auf Groß- und Kleinschreibung in einer Überschrift der Datei vorkommen. Die Liste aller Namen entsteht nur im Arbeitsspeicher der Anfrage; weitergegeben werden nur die Namen, die in einer Überschrift stehen, und auch diese nur an die Pseudonymisierung. Sie werden nie gesendet, geloggt oder gespeichert. Grenze: Hat ein Mensch die Kopfzeile bestätigt und ist die erste Zeile doch ein Datensatz ganz ohne Ziffern, ohne leere Spalte und ohne eine Überschrift, die in ihrer verdichteten Form einem Beispielwert ihrer Spalte gleicht (etwa `Anna-Lena;von Müller` über `Peter;Schmidt`), gilt sie als Kopfzeile, und Namen darin gehen im Klartext hinaus, sofern sie nicht in `Known` stehen, also nicht schon Mitglieder sind. Ohne Bestätigung gehen sie als Platzhalter hinaus. Zweite Grenze: `NamesIn` und die Pseudonymisierung vergleichen ohne Unicode-Normalisierung (dafür bräuchte es die Abhängigkeit `golang.org/x/text`). Steht ein Name im Mitgliederbestand zusammengesetzt (NFC, `ü` als ein Zeichen) und in der Kopfzeile zerlegt (NFD, `u` plus Trema, wie in manchen Exporten unter macOS), wird er nicht erkannt; bei bestätigter Kopfzeile geht er dann im Klartext hinaus, sofern die Zeile nicht als Datensatz gilt. Ohne Bestätigung geht auch er als Platzhalter hinaus. Die Werte selbst gehen nie im Klartext hinaus, nur ihre Form.

**`vos-core ai test`** und „Verbindung testen“ in der Oberfläche senden einen festen Text ohne Personenbezug an die *gespeicherte* Einrichtung.

## Verbindung

- Zeitlimit 60 Sekunden je Aufruf (ein kleines Modell unter llama.cpp auf der CPU ist langsam), Anfrage höchstens 32 KiB, Antwort höchstens 64 KiB, höchstens 2 Aufrufe gleichzeitig; ein dritter wird sofort abgewiesen.
- `https://` ist erlaubt; `http://` nur zu Loopback- und privaten Adressen (`127.0.0.0/8`, `::1`, `10/8`, `172.16/12`, `192.168/16`, `fc00::/7`), etwa für ein llama.cpp im eigenen Netz. Link-lokale (z. B. `169.254.169.254`), Multicast- und unspezifizierte Adressen sind nie erlaubt. Bei `local` gilt dieselbe Regel auch für `https://`, weil das Verzeichnis dann keinen Dritten nennt. Geprüft wird bei `set` und bei jedem Verbindungsaufbau mit der tatsächlich verwendeten Adresse, also auch bei wechselnden DNS-Antworten (DNS-Rebinding).
- Weiterleitungen werden nicht verfolgt, ein Proxy aus der Umgebung (`HTTPS_PROXY`) wird nicht genutzt.
- Der API-Schlüssel geht nur als `Authorization: Bearer` und nur, wenn einer eingerichtet ist.
- Fehlermeldungen des Anbieters werden nicht weitergereicht, nur der HTTP-Status und das Ergebnis.

## Gespeichert

- **Einrichtung** in der Tabelle `ai_settings` (Migration 0035, höchstens eine Zeile): Typ, Basis-URL, Modell, Schlüssel, freigegebene Aufgaben, Land, Name des Anbieters, Garantie, ob ein Auftragsverarbeitungsvertrag vorliegt, Änderungszeitpunkt. Fehlt die Zeile, ist die KI aus. Frist: bis zum Entfernen (`vos-core ai remove` oder in der Oberfläche).
- **Schlüssel** nur versiegelt (AES-GCM, Schlüssel per HKDF aus `core.key`, wie das SMTP-Passwort), höchstens 1024 Zeichen, nie in Ausgaben, Logs oder dem Prüfprotokoll; `vos-core ai show` zeigt nur `api_key: set`. Lässt er sich nicht entschlüsseln (andere `core.key`), steht eine Warnung ohne Inhalt im Log, die Oberfläche zeigt eine Warnung (`key_unreadable`) und die KI ist aus, bis er neu gesetzt wird.
- **Schlüssel nur schreibbar:** Die Oberfläche bekommt nur `api_key_set`, nie den Schlüssel oder sein Siegel; das Feld bleibt nach dem Laden leer. Beim Speichern ohne Schlüssel bleibt der gespeicherte, aber nur, solange Schema, Host und Port der Basis-URL gleich bleiben (ohne Port zählt der des Schemas, Groß- und Kleinschreibung des Hosts zählt nicht, ein abschließender Punkt schon). Der Host muss ASCII sein, ein internationaler Name als Punycode `xn--…` (sonst `base_url: invalid_chars`): Go faltet etwa `İ` beim Kleinschreiben zu `i`, der Verbindungsaufbau wählt aber den Punycode-Namen an, also einen anderen Dienst. Eine früher per CLI gespeicherte Einrichtung mit Nicht-ASCII-Host nutzt der Kern nicht (KI aus, Test `409 base_url_invalid`, Warnung im Log) und nimmt ihren Schlüssel nie mit. Zeigt die neue Adresse auf einen anderen Dienst, nimmt der Kern den Schlüssel nicht mit und antwortet `400` mit `fields.api_key = rehost`, bis ein neuer Schlüssel oder ausdrücklich keiner (`null`) angegeben ist. So geht ein Schlüssel nie an einen Dienst, für den er nicht gedacht war. Die CLI ersetzt die Einrichtung immer ganz und ist davon nicht betroffen.
- **Keine Ein- und Ausgaben:** Der Kern speichert weder Anfragen noch Antworten noch die Zuordnung der Platzhalter. Eine Löschfrist entfällt.

## Prüfprotokoll

- `ai.settings.set` und `ai.settings.remove` (Auslöser `system/cli` aus der CLI, `user/<konto>` aus der Oberfläche; Ziel `ai/ai`), Details `kind`, `host`, `model`, `country`, `tasks` und `api_key` (`yes`/`no`), nie der Schlüssel.
- `ai.call` genau einmal je Aufruf (Ziel `ai_task/<aufgabe>`, beim Test `ai_task/test`; Auslöser wie oben, beim Vorschlag im Import-Assistenten `user/<konto>`), Details `task`, `kind`, `outcome` (`ok`, `timeout`, `provider_error`, `invalid`, `too_large`, `busy`), `duration_ms`, `bytes_out`, `bytes_in` und `pseudonyms` (Zahl der Platzhalter). Kein Prompt, keine Antwort, keine Werte. Ohne Einrichtung oder für eine nicht freigegebene Aufgabe gibt es keinen Aufruf und keinen Eintrag.
- Die Einträge folgen Zweck und Frist des [Prüfprotokolls](pruefprotokoll.md).

## Verzeichnis von Verarbeitungstätigkeiten

Kern-Record `ai_requests` (siehe [Verzeichnis](verzeichnis.md)):

- **Zweck:** Vorschläge für Assistenten; wirksam erst nach Bestätigung durch einen Menschen.
- **Daten:** Spaltenüberschriften und Formen von Beispielwerten, pseudonymisiert; der Kern speichert keine Inhalte.
- **Betroffene:** Mitglieder in einer Liste, die importiert wird, nur mittelbar.
- **Rechtsgrundlage:** Art. 6 Abs. 1 lit. f DSGVO.
- **Empfänger:** ohne Einrichtung „nicht eingerichtet“, ohne Übermittlung. Mit Einrichtung der eingerichtete Anbieter als Auftragsverarbeiter (`processor`) mit Host, Modell und Land und dem Vermerk, ob ein Vertrag nach Art. 28 DSGVO vorliegt; bei `local` der eigene Dienst (`internal`). Für ein Land außerhalb von EU/EWR eine Übermittlung mit der angegebenen Garantie (`adequacy` oder `scc`).

`vos-core ai set` und die Oberfläche verweigern ein Land außerhalb von EU/EWR ohne Garantie (`safeguard_required`); die Oberfläche zeigt dann ein Pflichtfeld mit einem Hinweis zur Drittlandübermittlung. Ohne Vermerk eines Auftragsverarbeitungsvertrags weisen beide bei einem Anbieter außerhalb des Vereins auf Art. 28 DSGVO hin. Die Länder von EU/EWR liefert der Kern der Oberfläche mit (`eea_countries`), die Namen der Länder kommen aus dem Browser (`Intl.DisplayNames`). Ob die angegebene Garantie trägt, prüft der Verein; der Kern übernimmt die Angabe.

## HTTP-API

Unter `/api/v1/ai`, nur für die Oberfläche des Kerns (über den Weg der Module, siehe [Den Kern erreichen](../../sdk/kern-erreichen.md), gibt es `404`). Alle Endpunkte verlangen `core.ai.manage` (ohne Anmeldung `401 unauthenticated`, ohne Recht `403 forbidden`), Änderungen, Entfernen und Test zusätzlich eine frisch bestätigte Sitzung (`403 reauth_required`); beides wird vor dem Lesen des Bodys geprüft. Bodys höchstens 4 KiB, Antworten mit `Cache-Control: no-store`.

| Methode und Pfad | Wirkung |
| --- | --- |
| `GET /api/v1/ai` | `{configured:false}` oder `kind`, `base_url`, `model`, `tasks`, `country`, `recipient`, `safeguard`, `processor_contract`, `api_key_set`, `key_unreadable`, `updated_at`; immer `available_tasks` und `eea_countries` |
| `PUT /api/v1/ai` | ersetzt die Einrichtung; `api_key` fehlt = behalten (nur bei gleichem Schema, Host und Port, sonst `400 api_key: rehost`), Text = ersetzen, `null` = löschen. Feldfehler als `400 {"error":"invalid","fields":{…}}` mit den Codes der CLI (`required`, `too_long`, `invalid`, `invalid_chars`, `unknown`, `plain_http_public`, `safeguard_required`, `not_a_third_country`, `local_public_host`, `rehost`) |
| `DELETE /api/v1/ai` | entfernt die Einrichtung samt Schlüssel; `204`, auch ohne Einrichtung |
| `POST /api/v1/ai/test` | testet die gespeicherte Einrichtung: `200 {ok, model, duration_ms}`, `502 {error}` mit `timeout`, `provider_error`, `invalid`, `too_large` oder `busy`; `409 not_configured` ohne Einrichtung, `409 key_unreadable` mit unlesbarem Schlüssel, `409 base_url_invalid` mit einem gespeicherten Nicht-ASCII-Host (dann geht nichts hinaus) |

Die Adressregel (SSRF, DNS-Rebinding) prüft allein der Kern; die Oberfläche zeigt nur die Codes am Feld.

## AI Act

Die KI macht nur Vorschläge, über Personen entscheidet sie nicht. Im Import-Assistenten trägt jedes Feld, das die KI vorbelegt hat, die Kennzeichnung „Vorschlag der KI“, bis es geändert wird; wirksam wird die Zuordnung erst nach menschlicher Bestätigung (Vorschau und Import).

## Technik

Paket `core/internal/ai` (`ai.go` Aufruf, Grenzen, Prüfprotokoll; `provider.go` Anbieter-Typ `openai` und Adressregel; `tasks.go` Aufgaben; `settings.go` Einrichtung; `http.go` HTTP-API; `record.go` Record für das Verzeichnis), `core/internal/ai/pseudo` (Pseudonymisierung), CLI `core/cmd/vos-core/aicmd.go`, Oberfläche `web/app/src/pages/admin-ai.tsx` mit `web/app/src/lib/ai.ts`, Migration 0035. Nur Standardbibliothek.

Vorerst ein Kern-Paket statt eines eigenen Containers `vos-ai` (siehe [Architektur](../architektur.md#6-ki)).

## Später

Modul-API `POST /api/v1/module/ai/tasks/{task}` mit Recht `core.ai.use` bzw. `ai.use:<task>` im Manifest, ungespeicherte Werte testen, Protokoll der KI-Aufrufe in der Oberfläche, KI-Vorschlag beim XLSX-Import und in `vos import members`, eigenes Recht „KI nutzen“, weitere Aufgaben (`dictation.structure`, Dubletten, Übersetzungsvorschläge), Anbieter je Aufgabe, Anbieter-Typ Anthropic, MCP-Gateway, eigener Container `vos-ai`.
