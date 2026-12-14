# UX-Review Runde 1
## Befunde
1. [niedrig] web/app/src/locales/de.json `members.erase.retained` – Der Hinweis „was ein Modul gesetzlich aufbewahren muss“ erscheint jetzt auch bei Mitgliedern ohne Konto, ist aber unverändert und passt weiterhin → kein Handlungsbedarf, nur beobachten.
2. [niedrig] Löschdialog, `members.erase.modules` – Der Dialog nennt Modul-IDs (z. B. „beitraege“), keine Anzeigenamen. Das war schon vorher so, fällt bei Mitgliedern ohne Konto aber stärker auf → Anzeigenamen aus dem Manifest verwenden (eigener Auftrag).
3. [niedrig] `dataExport.noAccount` / `dataExport.memberPart` – Verständlich und freundlich; „Daten zum Mitglied“ trennt den Teil klar vom Konto-Teil. „(etwa für Beiträge)“ nennt ein Modul, das es noch nicht gibt → bei Bedarf „etwa Beitragsverwaltung“ sagen.
4. [niedrig] Installationsdialog `core_memberships_read` / `core_register_read` – Texte sind klar, nennen Umfang („aller Mitglieder“) und sind in de/en vorhanden. Der Zusatz „keine Personendaten“ bei Abteilungen hilft bei der Einordnung. Der Satz zu Mitgliedschaften ist lang, für den Dialog aber vertretbar → ggf. kürzen.
5. [niedrig] CLI `vos members erase` – Die Rückfrage nennt jetzt Konto, Module und Mitglieder ohne Konto, die Hilfe nennt dasselbe, und der Hinweis „cannot be undone“ plus `--yes` steht klar da. Begriffe passen zur Oberfläche → OK.
6. [niedrig] docs/datenschutz/rueckweg-mitglieder.md – Verständlich aufgebaut (Zweck, Betroffene, Empfänger, Frist, Löschung, Auskunft). Enthält viel Technik (HMAC, Tabellennamen, Migrationsnummer); das ist ein Verarbeitungsverzeichnis für Fachleute, ein Vorstand findet Zweck und Frist aber oben → ggf. einen Zwei-Satz-Überblick für Vorstände voranstellen.
7. [niedrig] Zustände – Vorschau ohne Konto und ohne Module zeigt nur Mitglied und „bleibt erhalten“-Teil; „retained“ wird jetzt korrekt nur bei vorhandenen Modulen gezeigt. Fehler-, Lade- (busy) und Rechte-Zustände bleiben unverändert; „Später“/„Jetzt nicht“ nicht anwendbar (kein Assistent).

Alle neuen Texte laufen über i18n (de und en), Fehlerstatus der Auskunft zeigt den Mitglieds-Teil getrennt benannt. Keine Befunde mit Stufe hoch oder mittel.

Urteil: OK
