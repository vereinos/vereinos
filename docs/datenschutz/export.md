# Verarbeitungsverzeichnis: Export von Mitgliederliste, Rollen und Rollenzuordnungen (Kern)

**Zweck:** Vorstand und Verwaltung laden Vereinsdaten als Datei herunter (XLSX, CSV, JSON, bei Mitgliedern auch vCard), etwa für die Tabellenkalkulation, das Adressbuch, die Übergabe an den Kassenwart oder eine Prüfung, wer welche Rolle hat. Der Assistent kann seinen Stand für „Später“ merken, damit das Konto dort weitermacht. Bedienung und Formate: [Export](../export.md).

**Betroffene:** die Mitglieder in der exportierten Mitgliederliste; bei Rollenzuordnungen die Personen, die eine Rolle haben (über ihr Konto und das Mitglied dahinter); für den Assistenten-Stand Personen mit einem Konto und dem Recht `core.members.read` oder `core.roles.read`. Die Liste der Rollen selbst nennt keine Personen.

**Datenarten:**

| Daten | Zweck | Frist |
| --- | --- | --- |
| Die exportierte Datei: die gewählten Spalten der Mitgliederliste (Vorname, Nachname, Ein- und Austrittsdatum, Status, Mitglieds-ID) der gefilterten Mitglieder, der Rollen (ID, Name, eingebaut, Rechte) oder der Rollenzuordnungen (Rollen-ID und -Name, Vor- und Nachname, Mitglieds-ID, Konto-ID) | Verwendung außerhalb von VereinOS durch die Person, die exportiert | **Im Kern nicht gespeichert:** Sie wird beim Lesen direkt in die Antwort geschrieben (`Cache-Control: no-store`). Für die heruntergeladene Datei ist ab dann der Verein über die Person verantwortlich, die sie hat; sie löscht sie, wenn der Zweck erfüllt ist. |
| Assistenten-Stand (Tabelle `export_wizard`, Migration `0032_export_wizard.sql`): Konto-Kennung, Datenart, Schritt, Spalten, Filter, Format, Trennzeichen, Zeitpunkt der letzten Speicherung | Den Assistenten fortsetzen („Später“) und auf dem Schreibtisch daran erinnern | **90 Tage** nach der letzten Speicherung; ältere Stände löscht der Kern beim Lesen und mit der Bereinigung, die bei jedem Start und dann täglich läuft. **Sofort** nach dem Herunterladen, mit „Jetzt nicht“ und mit dem Konto (Fremdschlüssel mit `ON DELETE CASCADE`). |

Der Assistenten-Stand enthält nur Schlüssel (etwa `"columns":["role_name","given_name"]`), keine Namen und keine Kennungen von Personen; der Kern prüft ihn streng (bekannte Felder, Spalten und Formate der gewählten Art, höchstens 2 KB). Personenbezogen ist er nur, weil er einem Konto gehört.

**Rollenzuordnungen sind personenbezogen:** Sie zeigen, wer welche Funktion im Verein hat (Vorstand, Kasse, Jugendwart …). Schritt 2 des Assistenten sagt das ausdrücklich; vorausgewählt sind nur Rollenname, Vor- und Nachname, keine Mitglieds- oder Konto-ID.

**Datensparsamkeit:** Vorausgewählt ist je Art nur das Nötigste und nie eine ID: bei Mitgliedern Vorname, Nachname und Status (Filter auf aktive Mitglieder), bei Rollen Name und Rechte, bei Rollenzuordnungen Rollenname, Vor- und Nachname. Schritt 2 weist darauf hin, was personenbezogen ist. Die vCard enthält nur den Namen. XLSX-Dateien enthalten keine Dokumenteigenschaften (`docProps`), also weder Konto noch Zeitpunkt, keine Formeln, Makros oder externen Bezüge.

**Zugriff:** je Art nur mit dem Recht, das dieselben Daten schon in der Oberfläche zeigt: Mitgliederliste `core.members.read`, Rollen `core.roles.read`, Rollenzuordnungen beide (die Namen kommen aus der Mitgliederliste). Jeder Download braucht eine frisch bestätigte Sitzung, weil ein Massenexport das Haus verlässt. Module sehen weder den Export noch den Stand; der Kern ruft kein Modul auf.

**Prüfprotokoll:** Jeder Download schreibt vor der Auslieferung `export.members`, `export.roles` oder `export.role_assignments` (Auslöser `user/<konto-id>`, Details `format`, `columns`, `count`, bei Mitgliedern `status`), nie Namen, Mitglieds- oder Konto-IDs. Speichern und Löschen des Assistenten-Stands sind persönliche Einstellungen des Kontos und kommen nicht ins Prüfprotokoll. Siehe [Prüfprotokoll](pruefprotokoll.md).

**Logs:** keine Namen, keine Mitglieds- oder Konto-IDs, keine Dateiinhalte, keine Inhalte des Assistenten-Stands.

**Empfänger:** keine. Die Datei bekommt nur die Person, die exportiert; den Stand sieht nur das Konto selbst.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. b DSGVO (Mitgliederverwaltung nach der Satzung) für den Export der Mitgliederliste und der Rollenzuordnungen, Art. 6 Abs. 1 lit. f DSGVO für den Assistenten-Stand.

**Auskunft (Art. 15):** `GET /api/v1/club-export/wizard` zeigt dem Konto seinen Stand; die [DSGVO-Auskunft](auskunft.md) enthält ihn in `core/desk.json` unter `export_wizard` (Stand und Zeitpunkt), auch einen, der wegen seines Alters beim nächsten Lesen gelöscht würde. Eintrag im Verarbeitungsverzeichnis des Kerns: `export_wizard` in `records.Core`.
