# Verarbeitungsverzeichnis: Prüfprotokoll (Kern)

**Zweck:** Nachweis, wer wann welche Verwaltungsaktion ausgelöst hat (Rechenschaftspflicht, Art. 5 Abs. 2 DSGVO), und Erkennen von Missbrauch (Sicherheit der Verarbeitung, Art. 32 DSGVO).

**Betroffene:** Personen, die Verwaltungsaktionen auslösen (Vorstand, Admins), und Personen, die eine Aktion betrifft (z. B. Mitglieder).

**Datenarten:** Zeitpunkt (UTC, sekundengenau), Art und Kennung des Auslösers (Person, Modul, System), Aktionsname (z. B. `member.create`), Art und Kennung des Ziels, knappe Details (Feldnamen, Zähler, Kennungen). Kennungen sind Pseudonyme. **Nicht** gespeichert werden Namen, E-Mail- oder Postadressen, Bankdaten, alte oder neue Feldwerte, IP-Adressen.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. c DSGVO (Nachweispflicht aus Art. 5 Abs. 2 und Art. 32) und lit. f (berechtigtes Interesse des Vereins an sicherer, missbrauchsfreier Verwaltung).

**Frist:** Standard 365 Tage – Auswertungszyklus ist das Geschäftsjahr (Kassenprüfung, Entlastung des Vorstands). Einstellbar von 90 Tagen (Missbrauch muss nach Bemerken noch prüfbar sein) bis 3 Jahre (regelmäßige Verjährung, § 195 BGB). Ältere Einträge löscht der Kern automatisch; jede Bereinigung wird mit der Anzahl gelöschter Einträge protokolliert.

**Empfänger:** keine. Einsicht nur für berechtigte Personen im Verein (Vorstand, Datenschutzbeauftragte) über den Kern. Module schreiben nur über die Kern-Schnittstelle und lesen nicht.

**Schutz:** Einträge können nicht geändert oder überschrieben und vor Ablauf von 90 Tagen nicht gelöscht werden (Absicherung in der Datenbank gegen Fehler und versehentliche Befehle). Datenbankdatei nur für den Kern lesbar (0600).

**Auskunft (Art. 15):** Alle Einträge, in denen die Kennung einer Person Auslöser oder Ziel ist, werden vollständig ausgegeben (seitenweise abgerufen, ohne Obergrenze).

**Löschung (Art. 17):** Einträge bleiben bis Fristende bestehen (Art. 17 Abs. 3 lit. b und e: Nachweispflicht, Rechtsansprüche). Nach Löschung des Mitglieds kennt der Kern die Zuordnung Kennung → Person nicht mehr; die Einträge sind dann praktisch anonym. Die Löschung selbst wird protokolliert.

**Aktionen des Mitgliederbereichs:** Ziel ist immer `member/<id>`.

| Aktion | Auslöser | Details |
|--------|----------|---------|
| `member.create` | Person | keine |
| `member.update` | Person | `fields`: Namen der tatsächlich geänderten Felder, keine Werte |
| `member.leave` | Person | `replaced=true`, wenn ein Austrittsdatum ersetzt wird |
| `member.erase` | System `members` | `reason=retention` (Löschung nach Fristablauf), ein Eintrag je Mitglied |

Mitgliederänderungen und ihr Eintrag werden in einer Transaktion gespeichert: ohne Eintrag keine Änderung. Lesezugriffe werden nicht protokolliert. Einzelheiten unter [Mitglieder – Prüfprotokoll](../mitglieder.md#prüfprotokoll).

**Aktion der Vereinsdaten:** `club.update` (Auslöser: Person, Ziel `club/club`, Detail `fields` = Namen der geänderten Felder `name`/`color`, nie die Werte), in derselben Transaktion wie die Änderung; ein Aufruf ohne Änderung und der Stand des Einrichtungsassistenten erzeugen keinen Eintrag. Siehe [Verein](../verein.md).

Fehlgeschlagene Anmeldungen ohne Konto (`auth.login_failed`, Auslöser System `auth`) werden je Grund und Minute gezählt: der erste Fehlschlag sofort als eigener Eintrag (`count=1`), alle weiteren derselben Minute danach als ein Sammeleintrag mit `count` und `minute` (siehe [Anmeldung](anmeldung.md)). So kann niemand das Protokoll mit anonymen Anfragen fluten.

**Technik:** Tabelle `audit_log` in der Kern-Datenbank (Migration `0003_audit_log.sql`), Paket `core/internal/audit`.
