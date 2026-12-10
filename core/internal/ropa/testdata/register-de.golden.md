# Verzeichnis von Verarbeitungstätigkeiten (Art. 30 DSGVO)

- **Verantwortlicher:** \# TSV \<Beispiel> \| Imker
- **Anschrift:** Lindenweg 1\
  09111 Chemnitz
- **Vertretung (Vorstand nach § 26 BGB):** Erika Muster\
  Max Muster
- **Kontakt:** vorstand@example.org
- **Datenschutzbeauftragter:** Dr. Daten \<dsb@example.org>
- **Stand:** 2026-11-04 09:30 UTC

Diese Module haben keinen gültigen Beitrag geliefert; ihre Verarbeitungen fehlen:

- Chat (`chat`): nicht erreichbar
- \<Kaputt> (Bad ID\`): ungültige Antwort
- Huge \| # (`huge`): Antwort zu groß

## Kern

### inbox_deliveries

| Angabe | Inhalt |
| --- | --- |
| Zweck | Zweck \<Postfach> |
| Betroffene | Mitglieder |
| Datenarten | Datenarten |
| Rechtsgrundlage | Art. 6 Abs. 1 lit. b DSGVO |
| Empfänger | Vorstand |
| Frist | 1 Jahr |
| Empfängerkategorien | Berechtigte Personen im Verein, Kern von VereinOS, Auftragsverarbeiter, Dritte in eigener Verantwortung, Behörden, unknown_cat |
| Drittlandübermittlung | (1) Land: US; Empfänger: Empfänger A; Garantie: Angemessenheitsbeschluss (Art. 45 DSGVO); Details: Details A (2) Land: US; Empfänger: Empfänger B; Garantie: Standardvertragsklauseln (Art. 46 Abs. 2 lit. c DSGVO); Details: Details B (3) Land: CH; Empfänger: Empfänger C; Garantie: Verbindliche interne Datenschutzvorschriften (Art. 47 DSGVO); Details: Details C (4) Land: JP; Empfänger: Empfänger D; Garantie: Ausnahme für bestimmte Fälle (Art. 49 DSGVO); Details: Details D (5) Land: XX; Empfänger: Empfänger E; Garantie: unknown_sg; Details: Details E |
| Speicherort | `inbox_deliveries` |

### mail

| Angabe | Inhalt |
| --- | --- |
| Zweck | Zweck E-Mail |
|  | • Beiträge: Vorabankündigung, Zahlungserinnerung |
|  | • \# Chat \| \<Mail> |
| Betroffene | Vorstand |
| Datenarten | Postfach |
| Rechtsgrundlage | Art. 6 Abs. 1 lit. f DSGVO |
| Empfänger | niemand |
| Frist | bis zur Änderung |
| Empfängerkategorien | Keine |
| Drittlandübermittlung | Keine |
| Speicherort | `settings` |

### push

| Angabe | Inhalt |
| --- | --- |
| Zweck | Push |
| Betroffene | Mitglieder |
| Datenarten | Gerät |
| Rechtsgrundlage | Einwilligung |
| Empfänger | Push-Dienst |
| Frist | bis zum Abmelden |
| Empfängerkategorien | Auftragsverarbeiter |
| Drittlandübermittlung | Land: US; Empfänger: Dienst \| #1; Garantie: Angemessenheitsbeschluss (Art. 45 DSGVO); Details: DPF |
| Speicherort | `push_subscriptions` |

## Modul: Alpha \<v1> (`alpha`)

Angaben zu Empfängerkategorien, Drittlandübermittlung und Maßnahmen fehlen (Modul nutzt vos-records.v1).

### notes

| Angabe | Inhalt |
| --- | --- |
| Zweck | Zweck notes (de) |
| Betroffene | Mitglieder (de) |
| Datenarten | Daten (de) |
| Rechtsgrundlage | Art. 6 (de) |
| Empfänger | Niemand (de) |
| Frist | Bis gelöscht (de) |
| Speicherort | `notes` |

## Modul: \# Beta \| v2 (`beta`)

### tiles

| Angabe | Inhalt |
| --- | --- |
| Zweck | Zweck tiles (de) |
| Betroffene | Mitglieder (de) |
| Datenarten | Daten (de) |
| Rechtsgrundlage | Art. 6 (de) |
| Empfänger | Niemand (de) |
| Frist | Bis gelöscht (de) |
| Empfängerkategorien | Berechtigte Personen im Verein |
| Drittlandübermittlung | Keine |
| Speicherort | `tiles` |

**Maßnahmen des Moduls**

- Karte nur nach Klick (de)
- \# Eigene \| Maßnahme (de)

## Modul: Delta (`delta`)

Keine Verarbeitungen gemeldet.

**Maßnahmen des Moduls**

Keine eigenen; es gelten die Maßnahmen des Kerns (unten).

## Modul: Gamma (`gamma`)

### quiet

| Angabe | Inhalt |
| --- | --- |
| Zweck | Zweck quiet (de) |
| Betroffene | Mitglieder (de) |
| Datenarten | Daten (de) |
| Rechtsgrundlage | Art. 6 (de) |
| Empfänger | Niemand (de) |
| Frist | Bis gelöscht (de) |
| Empfängerkategorien | Berechtigte Personen im Verein |
| Drittlandübermittlung | Keine |
| Speicherort | `quiet` |

**Maßnahmen des Moduls**

Keine eigenen; es gelten die Maßnahmen des Kerns (unten).

## Technische und organisatorische Maßnahmen (Art. 32 DSGVO)

- Verschlüsselte Übertragung: Verbindungen zum Kern laufen über HTTPS (TLS), mit eigenem, automatisch erneuertem Zertifikat oder hinter einem Proxy des Vereins. Module erreicht der Kern nur intern, mit einem signierten Aufruf je Anfrage.
- Anmeldung: mit Passkey und Benutzerverifikation, ohne Passwort, oder über einen externen Anbieter, den der Verein freischaltet. Eine Authenticator-App dient als zweiter Faktor; heikle Änderungen verlangen eine frische Bestätigung mit Passkey oder Code.
- Funktionen und Rechte: Jede Verwaltungsfunktion verlangt ein eigenes Recht, das der Kern bei jeder Anfrage prüft. Module erhalten nur die Rechte aus ihrem Manifest und je Modul verschiedene pseudonyme Kennungen.
- Prüfprotokoll: Verwaltungsaktionen stehen mit Zeit, Auslöser und Ziel in einem verketteten, gegen Änderung gesicherten Protokoll, ohne Namen und Inhalte.
- Verschlüsselte Backups: Kern und Module werden nachts gesichert und mit age verschlüsselt; der geheime Schlüssel liegt nie auf dem Server. Alte Backups löscht der Kern nach der Frist.
- Container-Härtung: Module laufen rootless, mit schreibgeschütztem Dateisystem, ohne Capabilities, mit Speicher- und CPU-Grenzen und ohne Internet, sofern sie es nicht offen anfragen. Jedes Modul hat eine eigene Datenbank.
- Löschfristen: Der Kern löscht nach den Fristen dieses Verzeichnisses selbst und gibt endgültige Löschungen an alle Module weiter, bis sie bestätigt sind.
- Mehr dazu, auch was der Verein selbst ergänzen sollte, steht in der Hilfe unter /hilfe/verarbeitungsverzeichnis.
