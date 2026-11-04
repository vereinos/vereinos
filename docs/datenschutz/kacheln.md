# Verarbeitungsverzeichnis: Kachel-Daten des Schreibtischs (Kern)

**Zweck:** Anzeige auf dem eigenen Schreibtisch, was in einem Modul für das Konto ansteht (eine Zahl wie „3 offene Kontrollen“, eine kurze Liste oder der nächste Termin), ohne dass das Konto das Modul erst öffnen muss. Siehe [Schreibtisch](../schreibtisch.md#kacheln) und [sdk/tiles.md](../../sdk/tiles.md).

**Betroffene:** Personen mit einem Konto in VereinOS, die ein Modul mit Kachel-Daten sehen dürfen.

**Datenarten:**

| Daten | Zweck | Frist |
| --- | --- | --- |
| Kachel-Daten (Tabelle `module_tiles`, Migration `0022_tiles.sql`): Konto-Kennung, Modul-ID, Art (`count`, `list`, `event`), Inhalt als JSON (Titel je Sprache, Zahl, bis zu 5 Zeilen mit Titel und Link, Beginn eines Termins, Link; höchstens 8 KiB), Zeitpunkt des letzten Aufrufs und Ablaufzeit | Anzeige auf dem Schreibtisch des Kontos | **höchstens bis zur Ablaufzeit** (das Modul wählt 5 Minuten bis 7 Tage, Standard ein Tag); danach liest der Kern sie nicht mehr, die tägliche Bereinigung löscht sie. Ein neuer Aufruf des Moduls ersetzt sie, `"tile": null` löscht sie. Mit dem Konto sofort (Löschweitergabe). |

Die Inhalte sind personenbezogen, sobald sie einem Konto zugeordnet sind, und können Angaben über das Vereinsleben der Person enthalten. Module sollen nur schreiben, was für die Anzeige nötig ist; [sdk/tiles.md](../../sdk/tiles.md) bittet ausdrücklich darum.

**Herkunft:** Module, die die Administration als OIDC-Client registriert hat und deren Manifest `core.tiles.write` enthält. Ein Modul schreibt nur unter seiner eigenen ID (aus der Anmeldung), nur für Konten, die es sehen darf, und nur Links auf sich selbst oder den Kern.

**Empfänger:** nur das Konto selbst, auf seinem Schreibtisch. Ob es das Modul (noch) sehen darf, prüft der Kern bei jedem Lesen; ein entfernter Client oder ein verlorenes Recht blendet die Daten sofort aus. Module bekommen auf jeden Aufruf dieselbe Antwort `202 {}`: Sie erfahren nicht, ob das Konto existiert, gesperrt ist oder das Modul sehen darf. Der Kern ruft Module für den Schreibtisch nicht auf; sie erfahren also nicht, wann jemand den Schreibtisch öffnet.

**Nicht** gespeichert oder protokolliert: das Pseudonym (`sub`), mit dem das Modul das Konto adressiert (der Kern berechnet es bei jedem Aufruf neu und speichert nur die Konto-Kennung); Aufrufe, die nichts speichern; das Secret des Moduls im Klartext. Logs nennen nur Modul-ID bzw. die angegebene `client_id`, Grund und Anzahl der fehlerhaften Felder, nie `subject`, Konto-ID, Titel, Links oder Inhalt. Schreiben und Lesen kommen nicht ins Prüfprotokoll: Es sind Anzeigedaten des Kontos, keine Aktion der Administration.

**Auskunft (Art. 15):** `GET /api/v1/desk` liefert im Abschnitt `tiles` alle gültigen Kachel-Daten des Kontos (Quelle `core.tiles`), die das Konto gerade sehen darf. Die [DSGVO-Auskunft](auskunft.md) (`core/desk.json`) enthält alle gespeicherten Zeilen, auch ausgeblendete und abgelaufene, die noch nicht bereinigt sind, und die Anordnung des Schreibtischs.

**Ausgeblendete Zeilen:** Verliert das Konto das Recht auf ein Modul, entfernt die Administration den OIDC-Client oder nimmt das Manifest `core.tiles.write` bzw. die Art zurück, zeigt der Kern die Zeilen sofort nicht mehr an, löscht sie aber nicht sofort. Sie bleiben bis zu ihrer Ablaufzeit gespeichert (höchstens 7 Tage nach dem letzten Aufruf des Moduls) und werden dann von der täglichen Bereinigung gelöscht. In dieser Zeit stehen sie in keiner Auskunft über `GET /api/v1/desk`; niemand liest sie, auch das Modul nicht (es hat keinen Lesezugriff). Bekommt das Konto das Recht vor Ablauf zurück, erscheinen sie wieder. Die [DSGVO-Auskunft](auskunft.md) enthält sie trotzdem.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. b DSGVO (Mitgliedschaft: Information über Vereinsangelegenheiten) bzw. lit. f (berechtigtes Interesse des Vereins an einer übersichtlichen Startseite). Die Person kann die Kachel ausblenden („Kacheln anpassen“); die Daten laufen dann trotzdem nach ihrer Frist ab.

**Löschung:** automatisch nach der Ablaufzeit (tägliche Bereinigung, also spätestens etwa einen Tag danach), auch für ausgeblendete Zeilen (siehe oben); mit dem Konto sofort und vollständig (Fremdschlüssel mit `ON DELETE CASCADE`). `secure_delete` der Datenbank überschreibt gelöschte Inhalte.
