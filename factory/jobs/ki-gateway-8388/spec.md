# KI-Gateway Teil a: Kern-Paket, Einrichtung per CLI, OpenAI-kompatibler Anbieter, Aufgabe `import.mapping`

## Ziel
Assistenten wie der Import sollen KI nutzen können, ohne dass Kern oder Module Modelle, Anbieter oder Schlüssel kennen. Heute gibt es dafür keine Stelle, also auch keine Garantie für Pseudonymisierung, Zeitlimits und Protokoll. Danach gibt es im Kern genau eine Stelle für KI-Aufrufe. Sie ist ab Werk aus, lässt sich nur durch den Admin einschalten, pseudonymisiert vor dem Versand, protokolliert jeden Aufruf ohne Inhalte und trägt den Anbieter ins Verarbeitungsverzeichnis ein.

## Umfang
- **Paket `core/internal/ai`** (nur Standardbibliothek): `Service.Run(ctx, actor audit.Actor, task string, input) (output, error)`. Aufgerufen wird eine *Aufgabe*, kein Modell. Die Aufgaben stehen fest im Code (`Task`: ID, Prompt bauen, Antwort streng prüfen). Fehler: `ErrDisabled` (kein Anbieter oder Aufgabe nicht freigegeben), `ErrProvider`, `ErrInvalidAnswer`, `ErrTooLarge`.
- **Anbieter-Typ `openai`**: `POST <base_url>/chat/completions` mit `model`, `messages`, `temperature: 0` und `response_format: {"type":"json_object"}`. Damit gehen llama.cpp-`server`, Ollama, vLLM, Mistral und andere kompatible Dienste. `Authorization: Bearer` wird nur gesendet, wenn ein Schlüssel gesetzt ist. Der Typ steckt hinter einem `provider`-Interface, damit weitere dazukommen können.
- **Grenzen** (Konstanten, testbar überschreibbar): Zeitlimit je Aufruf 60 s (llama.cpp auf CPU ist langsam), Anfrage höchstens 32 KiB, Antwortkörper höchstens 64 KiB (`io.LimitReader`, darüber `ErrTooLarge`), höchstens 2 gleichzeitige Aufrufe (Semaphor, sonst sofort `ErrBusy`). Weiterleitungen werden nicht verfolgt, `http.Client` ist eigen und nutzt keinen Proxy aus der Umgebung.
- **Adressregel:** `https://` ist immer erlaubt. `http://` nur für Loopback und private Adressen (RFC 1918/4193), z. B. ein lokales llama.cpp. Geprüft wird beim Setzen und beim Wählen der Verbindung (`net.Dialer.Control`), damit DNS-Rebinding nicht hilft.
- **Pseudonymisierung `core/internal/ai/pseudo`**: `Pseudonymizer` ersetzt E-Mail-Adressen, IBAN (mit Prüfziffer), Telefonnummern und vom Aufrufer übergebene bekannte Werte (Namen, Adressen) durch `⟨P1⟩`, `⟨P2⟩` … und mappt die Antwort zurück (`Restore`). Die Zuordnung liegt nur im Speicher des Aufrufs.
- **Aufgabe `import.mapping`**: Eingabe sind die Spaltenüberschriften und höchstens 5 Beispielzeilen sowie die Zielfelder aus `clubimport`. Beispielwerte gehen **nie im Klartext** hinaus, nur als Form (`Aaaa Aaaa`, `99.99.9999`, `⟨EMAIL⟩`, `⟨IBAN⟩`, leer). Die Überschriften laufen durch den Pseudonymizer. Ausgabe ist `clubimport.Mapping` (Zielfeld → Überschrift). Die Antwort wird verworfen (`ErrInvalidAnswer`), wenn sie unbekannte Felder, nicht vorhandene Überschriften oder eine Überschrift doppelt enthält oder kein JSON ist. Das Ergebnis ist nur ein Vorschlag, gespeichert wird nichts.
- **Speicher, Migration `0035_ai_settings.sql`**: Tabelle `ai_settings` mit einer Zeile (`id = 1`) und den Spalten `kind`, `base_url`, `model`, `api_key_enc` (NULL = kein Schlüssel), `tasks` (JSON-Liste der freigegebenen Aufgaben), `country` (ISO-3166-Code oder `local`), `recipient`, `safeguard` (`""`, `adequacy`, `scc`), `processor_contract` (0/1), `updated_at`. Fehlt die Zeile, ist die KI aus.
- **Schlüssel:** wie beim SMTP-Passwort und beim Client-Secret externer Anbieter mit AES-GCM versiegelt, Schlüssel per HKDF aus `core.key` (info `vereinos ai api key v1`, AAD `ai_settings`). Höchstens 1024 Zeichen. Lässt er sich nicht entschlüsseln, gibt es eine Warnung im Log ohne Inhalt, und die KI ist aus.
- **CLI `vos-core ai`** (Muster `external-login`): `set --base-url … --model … [--api-key-stdin] --tasks import.mapping --country <CC|local> [--recipient …] [--safeguard adequacy|scc] [--processor-contract]`, `show` (zeigt nie den Schlüssel, nur `api_key: set`), `remove`, `test` (sendet einen festen Text ohne Personenbezug und meldet Erfolg, Dauer und Modell). Für ein Land außerhalb von EU/EWR verweigert `set` die Einrichtung ohne `--safeguard`. Ohne `--processor-contract` gibt es für Nicht-`local` einen Hinweis auf den Auftragsverarbeitungsvertrag (Art. 28 DSGVO). Diesen Satz hält ein Test fest.
- **Prüfprotokoll:** `ai.settings.set`, `ai.settings.remove` (Details: kind, Host, Modell, country, Aufgaben, ob ein Schlüssel gesetzt ist) und `ai.call` je Aufruf mit `task`, `kind`, `outcome` (ok/timeout/provider_error/invalid/too_large/busy), `duration_ms`, `bytes_out`, `bytes_in`, `pseudonyms` (Anzahl). Kein Prompt, keine Antwort, keine Werte.
- **Verarbeitungsverzeichnis:** neuer Kern-Record `ai_requests` am Ende von `records.Core`. Zweck: Vorschläge für Assistenten. Daten: Spaltenüberschriften und Formen, pseudonymisiert; der Kern speichert keine Inhalte. Empfänger: der eingerichtete Anbieter. `ropa.Options` bekommt ein optionales `AI func(ctx) (records.Record, bool, error)`. `build` setzt dann eine **Kopie** von `records.Core` zusammen (die geteilte Variable bleibt unverändert), mit Empfänger, Kategorie (`processor` bzw. `internal` bei `local`) und `ThirdCountryTransfers` aus der Einrichtung. Ohne Einrichtung steht im Record „nicht eingerichtet“ und es gibt keine Übermittlung.
- **Doku:** `docs/datenschutz/ki.md` (neu), Abschnitt 6 in `docs/architektur.md` (Kern-Paket statt eigenem Container `vos-ai` für den Anfang) und `docs/datenschutz/verzeichnis.md` nachziehen.

## Nicht im Umfang
Admin-Oberfläche, Modul-API (`/vos/ai/...` mit Recht im Manifest), Anbindung im Import-Assistenten, MCP, weitere Aufgaben, Streaming und mehrere Anbieter oder ein Anbieter je Aufgabe. Ebenso kein eigener Container `vos-ai` und kein Mitliefern von llama.cpp oder Modellen.

## Akzeptanzkriterien
1. Ohne Zeile in `ai_settings` liefert `Run` `ErrDisabled`, und es entsteht keine einzige Verbindung (Test mit einem Dialer, der jeden Aufruf zählt).
2. Eine Aufgabe, die nicht in `tasks` steht, liefert `ErrDisabled`, auch wenn ein Anbieter eingerichtet ist.
3. Gegen einen `httptest`-Fake (OpenAI-kompatibel) liefert `import.mapping` für Überschriften wie `Vorname;Nachname;E-Mail;Eintritt` das erwartete Mapping. Der Fake prüft dabei: Kein Beispielwert, keine E-Mail und keine IBAN aus der Eingabe kommt im Anfragekörper vor.
4. `pseudo`: Tabellentests für E-Mail, IBAN (gültig/ungültig), Telefon und bekannte Namen. `Restore(Pseudonymize(x))` ergibt x. Unbekannte Platzhalter in der Antwort bleiben stehen und werfen keinen Fehler.
5. Antworten mit unbekanntem Zielfeld, erfundener Überschrift, doppelter Überschrift, Nicht-JSON oder mehr als 64 KiB werden verworfen, mit dem passenden Fehler.
6. Ein Fake, der länger als das Zeitlimit braucht, ergibt `outcome=timeout`. Eine Weiterleitung (302) wird nicht verfolgt. `http://` auf eine öffentliche Adresse wird bei `set` und beim Wählen der Verbindung abgelehnt, `http://127.0.0.1` wird angenommen.
7. Jeder Aufruf schreibt genau einen `ai.call`-Eintrag. Ein Test sucht im Eintrag nach Prompt- und Antworttext und Beispielwerten und findet nichts.
8. Der Schlüssel steht in der Datenbank nur versiegelt (Test: Klartext kommt in der Zeile nicht vor). `ai show` gibt ihn nicht aus. Mit einem anderen `core.key` ist die KI aus und es gibt eine Warnung.
9. `ai set --country US` ohne `--safeguard` endet mit Exit-Code ≠ 0. Mit `--safeguard scc` erscheint im Verzeichnis (`ropa.Build`) unter `ai_requests` eine Übermittlung nach US. `records.Core` selbst bleibt dabei unverändert (Test).
10. `./scripts/check` ist grün. Es gibt keine neue Abhängigkeit in `go.mod`.

## Sicherheit & Datenschutz
- Ab Werk aus. Netzabrufe gibt es nur nach `vos-core ai set`, und das darf nur der Admin auf dem Server (wie `external-login`). Module haben in Teil a keinen Zugang.
- Pseudonymisierung ist Pflicht im Pfad, nicht dem Aufrufer überlassen. Jede Aufgabe baut ihre Eingabe selbst aus Typen, nicht aus freiem Text. Für `import.mapping` gehen nur Überschriften und Formen hinaus.
- Keine Inhalte in Logs oder im Prüfprotokoll. Fehlermeldungen des Anbieters werden nicht weitergereicht, nur HTTP-Status und Outcome.
- Der Kern speichert keine KI-Ein- oder -Ausgaben (Löschfrist entfällt). Die Einrichtung bleibt bis `ai remove`. Die Protokolleinträge folgen der Frist des Prüfprotokolls.
- AI Act: Ausgaben sind Vorschläge und werden erst nach menschlicher Bestätigung wirksam (gilt ab Teil c). Es gibt keine Entscheidung über Personen.

## Vorbild
Home Assistant `ai_task` (seit 2025.8): Integrationen fragen eine Aufgabe mit strukturierter Ausgabe an, der Nutzer wählt, welcher Anbieter dahinter steckt. Davon übernehmen wir „Aufgabe statt Modell“ und die Schema-Prüfung der Antwort. Stockkarte steuert das Muster für Pseudonymisierung und Zurückmappen beim KI-Diktat bei. Das CLI- und Versiegelungs-Muster stammt aus `external-login` und `mail`.

## Später
- b: Admin-Oberfläche (Assistent mit „Später“ und „Jetzt nicht“, Hinweise zu Drittland und Auftragsverarbeitung über i18n), Modul-API `POST /vos/ai/tasks/{task}` mit Recht `ai.use:<task>` im Manifest.
- c: Button „Vorschlag holen“ im Import-Assistenten, Ausgabe als KI-Vorschlag gekennzeichnet.
- Weitere Aufgaben (`dictation.structure`, Dubletten, Übersetzungsvorschläge), Anbieter je Aufgabe, Anbieter-Typ Anthropic, MCP-Gateway, eigener Container `vos-ai`.
