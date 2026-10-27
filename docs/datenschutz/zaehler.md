# Verarbeitungsverzeichnis: Zähler der oberen Leiste aus Modulen (Kern)

**Zweck:** Anzeige in der oberen Leiste auf allen Seiten von Kern und Modulen, wie viele ungelesene Einträge ein Modul für das Konto hat (zurzeit der Knopf „Chat“ mit der Summe der ungelesenen Nachrichten), ohne dass das Konto das Modul erst öffnen muss. Siehe [sdk/counters.md](../../sdk/counters.md) und [sdk/topbar.md](../../sdk/topbar.md).

**Betroffene:** Personen mit einem Konto in VereinOS, die ein Modul mit Zähler sehen dürfen.

**Datenarten:**

| Daten | Zweck | Frist |
| --- | --- | --- |
| Zähler (Tabelle `module_counters`, Migration `0027_counters.sql`): Konto-Kennung, Modul-ID, Schlüssel (`chat`), Zahl (1 bis 1 000 000), Zeitpunkt der letzten Meldung und Ablaufzeit | Abzeichen am Knopf der Leiste | **höchstens 7 Tage nach der letzten Meldung**; danach liest der Kern die Zahl als 0, die tägliche Bereinigung löscht die Zeile. Eine neue Meldung ersetzt sie, eine Meldung von `0` löscht sie sofort. Mit dem Konto und mit dem OIDC-Client des Moduls sofort (Löschweitergabe). |

Gespeichert wird nur eine Zahl größer 0 (Datensparsamkeit): Wer nichts Ungelesenes hat, hat keine Zeile. Die Zahl ist personenbezogen, sobald sie einem Konto zugeordnet ist, sagt aber nichts über Gespräche, Personen oder Inhalte: Der Chat meldet keine Gesprächs-IDs, keine Namen, keine Texte und nicht, wer mit wem schreibt; stummgeschaltete Gespräche zählen nicht mit.

**Herkunft:** Module, die die Administration als OIDC-Client registriert hat und deren Manifest `core.counters.write` und den Schlüssel in `provides.counters` enthält. Je Schlüssel darf ein Modul melden; ein zweites lehnt der Kern bei der Registrierung ab. Ein Modul schreibt nur unter seiner eigenen ID (aus der Anmeldung) und nur für Konten, die es sehen dürfen. Der Kern ruft das Modul nie auf; es erfährt also nicht, wann jemand eine Seite öffnet.

**Empfänger:** nur das Konto selbst, in seiner Leiste. Ob es das Modul (noch) sehen darf, prüft der Kern bei jedem Lesen; ein entfernter Client, eine fehlende Adresse des Moduls oder ein verlorenes Recht blendet den Knopf sofort aus. Da die Leiste auch auf Modul-Seiten läuft, sieht jedes Modul, das das Konto geöffnet hat, über `GET /api/v1/topbar` die Zahl ([sdk/topbar.md](../../sdk/topbar.md#datenschutz-und-sicherheit), bewusst in Kauf genommen). Module bekommen auf jede Meldung dieselbe Antwort `202 {}` frühestens nach 50 ms: Sie erfahren nicht, ob ein Konto existiert, gesperrt ist oder das Modul sehen darf.

**Nicht** gespeichert oder protokolliert: das Pseudonym (`sub`), mit dem das Modul das Konto adressiert (der Kern berechnet es bei jeder Meldung einmal je aktivem Konto neu und speichert nur die Konto-Kennung); Meldungen, die nichts speichern; das Secret des Moduls im Klartext. Logs nennen nur Modul-ID bzw. die angegebene `client_id`, Grund und Anzahl der Einträge oder fehlerhaften Felder, nie `subject`, Konto-ID oder Zahlen je Konto. Schreiben und Lesen kommen nicht ins Prüfprotokoll: Es sind Anzeigedaten des Kontos, keine Aktion der Administration.

**Auskunft (Art. 15):** `GET /api/v1/topbar` liefert unter `counters.chat` die gültige Zahl des Kontos, sofern es das Modul gerade sehen darf. Eine Zeile, die wegen eines verlorenen Rechts gerade nicht gelesen wird, bleibt bis zu ihrer Ablaufzeit gespeichert (höchstens 7 Tage); eine vollständige Auskunft in dieser Zeit erteilt die Administration aus der Datenbank (Tabelle `module_counters`, Konto-Kennung).

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. b DSGVO (Mitgliedschaft: Information über Vereinsangelegenheiten) bzw. lit. f (berechtigtes Interesse des Vereins an einer schnellen Abstimmung). Die Person kann im Chat jedes Gespräch stummschalten; es zählt dann nicht mehr.

**Löschung:** automatisch nach der Ablaufzeit (tägliche Bereinigung, Job `counters`, also spätestens etwa einen Tag danach); bei Meldung 0 sofort; mit dem Konto und mit dem OIDC-Client des Moduls sofort und vollständig (Fremdschlüssel mit `ON DELETE CASCADE`). `secure_delete` der Datenbank überschreibt gelöschte Inhalte.
