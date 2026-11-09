# Verarbeitungsverzeichnis: Export der Mitgliederliste (Kern)

**Zweck:** Vorstand und Verwaltung laden die Mitgliederliste als Datei herunter (CSV, JSON, vCard), etwa für die Tabellenkalkulation, das Adressbuch oder die Übergabe an den Kassenwart. Der Assistent kann seinen Stand für „Später“ merken, damit das Konto dort weitermacht. Bedienung und Formate: [Export](../export.md).

**Betroffene:** die Mitglieder in der exportierten Liste; für den Assistenten-Stand Personen mit einem Konto und dem Recht `core.members.read`.

**Datenarten:**

| Daten | Zweck | Frist |
| --- | --- | --- |
| Die exportierte Datei: die gewählten Spalten (Vorname, Nachname, Ein- und Austrittsdatum, Status, Mitglieds-ID) der gefilterten Mitglieder | Verwendung außerhalb von VereinOS durch die Person, die exportiert | **Im Kern nicht gespeichert:** Sie wird beim Lesen direkt in die Antwort geschrieben (`Cache-Control: no-store`). Für die heruntergeladene Datei ist ab dann der Verein über die Person verantwortlich, die sie hat; sie löscht sie, wenn der Zweck erfüllt ist. |
| Assistenten-Stand (Tabelle `export_wizard`, Migration `0032_export_wizard.sql`): Konto-Kennung, Datenart, Schritt, Spalten, Filter, Format, Trennzeichen, Zeitpunkt der letzten Speicherung | Den Assistenten fortsetzen („Später“) und auf dem Schreibtisch daran erinnern | **90 Tage** nach der letzten Speicherung; ältere Stände löscht der Kern beim Lesen und mit der Bereinigung, die bei jedem Start und dann täglich läuft. **Sofort** nach dem Herunterladen, mit „Jetzt nicht“ und mit dem Konto (Fremdschlüssel mit `ON DELETE CASCADE`). |

Der Assistenten-Stand enthält nur Schlüssel (etwa `"columns":["given_name","family_name"]`), keine Namen und keine Kennungen von Mitgliedern; der Kern prüft ihn streng (bekannte Felder und Werte, höchstens 2 KB). Personenbezogen ist er nur, weil er einem Konto gehört.

**Datensparsamkeit:** Vorausgewählt sind nur Vorname, Nachname und Status, der Filter steht auf aktiven Mitgliedern; die Mitglieds-ID nur auf Wunsch. Schritt 2 weist darauf hin, dass jede Spalte personenbezogen ist. Die vCard enthält nur den Namen.

**Zugriff:** nur mit `core.members.read`, das dieselben Daten schon in der Mitgliederliste zeigt, und für jeden Download mit einer frisch bestätigten Sitzung, weil ein Massenexport personenbezogener Daten das Haus verlässt. Module sehen weder den Export noch den Stand; der Kern ruft kein Modul auf.

**Prüfprotokoll:** Jeder Download schreibt vor der Auslieferung `export.members` (Auslöser `user/<konto-id>`, Details `format`, `columns`, `status`, `count`), nie Namen oder Mitglieds-IDs. Speichern und Löschen des Assistenten-Stands sind persönliche Einstellungen des Kontos und kommen nicht ins Prüfprotokoll. Siehe [Prüfprotokoll](pruefprotokoll.md).

**Logs:** keine Namen, keine Mitglieds-IDs, keine Dateiinhalte, keine Inhalte des Assistenten-Stands.

**Empfänger:** keine. Die Datei bekommt nur die Person, die exportiert; den Stand sieht nur das Konto selbst.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. b DSGVO (Mitgliederverwaltung nach der Satzung) für den Export, Art. 6 Abs. 1 lit. f DSGVO für den Assistenten-Stand.

**Auskunft (Art. 15):** `GET /api/v1/club-export/wizard` zeigt dem Konto seinen Stand; die [DSGVO-Auskunft](auskunft.md) enthält ihn in `core/desk.json` unter `export_wizard` (Stand und Zeitpunkt), auch einen, der wegen seines Alters beim nächsten Lesen gelöscht würde. Eintrag im Verarbeitungsverzeichnis des Kerns: `export_wizard` in `records.Core`.
