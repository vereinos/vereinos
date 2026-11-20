# Verarbeitungsverzeichnis: Rollen mit Geltungsbereich (Kern)

**Zweck:** Rechteverwaltung (Art. 32 DSGVO). Eine Rolle gilt für ein Konto nur in einer Abteilung samt Unterabteilungen, etwa „Abteilungsleitung Fußball“: Die Person sieht die Mitglieder ihres Bereichs und keine anderen (siehe [Rollen mit Geltungsbereich](../rollen.md#rollen-mit-geltungsbereich)).

**Betroffene:** Personen mit einem Konto, denen die Verwaltung eine Rolle mit Geltungsbereich zugewiesen hat.

**Datenarten:**

| Daten | Zweck | Frist |
| --- | --- | --- |
| Zuweisungen (Tabelle `scoped_role_assignments`, Migration `0046_scoped_roles.sql`): pseudonyme Kennung des Kontos, Rolle, Abteilung, Zeitpunkt der Zuweisung (UTC) | wer welche Rolle für welche Abteilung hat | bis zum Entziehen, zur Sperre oder Löschung des Kontos, zur Löschung des Mitglieds oder der Rolle (`roles.Service.RemovePrincipal`, `DeleteRole`); eine Abteilung mit Zuweisung lässt sich nicht löschen |
| Einträge im [Prüfprotokoll](pruefprotokoll.md) `role.scope_assign`, `role.scope_unassign`: Konto, Kennungen von Rolle und Abteilung | Nachweis, wer wann was vergeben hat | Frist des Prüfprotokolls |

**Besondere Kategorien (Art. 9 DSGVO):** Der Name einer Abteilung (z. B. „Rehasport“) kann zusammen mit dem Konto auf besondere Kategorien hinweisen. Darum stehen in Logs weder Kennungen noch Namen, im Prüfprotokoll nur Kennungen, nie der Name der Abteilung. Wer die Rolle in der Abteilung hat, wird nicht an Module weitergegeben und nie transportiert ([Transport](../stand.md)); es gibt keinen Cache.

**Was die Person sieht:** Nur Mitglieder mit einer wirksamen oder künftigen Zugehörigkeit im Bereich, die nicht ausgetreten sind, deren Zugehörigkeiten im Bereich und die Abteilungen des Bereichs. Alles außerhalb antwortet wie „gibt es nicht“. Mit „Mitglieder ändern“ schreibt sie mit `core.members.write` im Bereich: neue Mitglieder nur mit einer Zugehörigkeit im Bereich, Änderungen nur an Mitgliedern, die ausschließlich im Bereich sind und kein Konto haben, und Zugehörigkeiten nur im Bereich ([Schreiben mit Geltungsbereich](../rollen.md#schreiben-mit-geltungsbereich)). Neue Datenarten entstehen dadurch nicht.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. b DSGVO (Amt nach Satzung) und lit. f (berechtigtes Interesse an einer auf das Nötige beschränkten Verwaltung), Art. 32 DSGVO.

**Auskunft:** Die [Auskunft](auskunft.md) eines Kontos enthält die Zuweisungen in `core/scoped_roles.json` mit Rolle, Name der Abteilung und Zeitpunkt.

**Empfänger:** keine. Sichtbar für Personen mit `core.roles.read` (`GET /api/v1/roles/{id}/scoped`, `vos roles list`).
