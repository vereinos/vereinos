# Verarbeitungsverzeichnis: Imkerei (Modul)

**Zweck:** Bestandsführung der eigenen Bienenhaltung: Stände, Völker, Zargen, Durchsichten, Aktionen (Fütterung, Behandlung, Rähmchen, Pflege, Statuswechsel, Ableger), Schnellkontrollen, eigene Futtersorten und Mittel, ein Lager für Tierarzneimittel und das Bestandsbuch nach Art. 108 VO (EU) 2019/6. Siehe [Modul Imkerei](../../modules/imkerei/README.md). Stand: Etappe 2d-iii.

**Betroffene:** Halterinnen und Halter von Bienenvölkern mit einem Konto in VereinOS; Helferinnen und Helfer, denen ein Stand freigegeben ist (als Verfasser von Durchsichten, Aktionen und Schnellkontrollen); für die Auswahl der Helfer alle aktiven Konten des Vereins (nur Anzeigename, nur im Arbeitsspeicher); Lieferanten von Tierarzneimitteln, wenn sie natürliche Personen sind (Name als Freitext).

**Datenarten:** Das Modul kennt Personen unter ihrer **pseudonymen Kennung** (`sub`, je Modul verschieden, nie Konto- oder Mitglieds-ID). Namen speichert es nicht; Anzeigenamen hält es nur im Arbeitsspeicher. Jede Tabelle mit Zweck, Rechtsgrundlage und Löschung steht im README unter [Datenarten](../../modules/imkerei/README.md#datenarten); hier die Übersicht.

| Daten | Zweck | Frist |
| --- | --- | --- |
| Stände (Name, Ort, Koordinaten), Völker, Zargen, Durchsichten mit Beobachtungen und Notizen, Aktionen, Sammel-Durchsichten, Schnellkontrollen; Verfasser als pseudonyme Kennung | Stockkarte der Völker | bis die Halterin oder der Halter sie löscht oder `/vos/erase`; die Verfasser-Kennung an fremden Ständen mit `/vos/erase` der Verfasserin oder des Verfassers oder 30 Tage nach dem Fehlen im Verzeichnis, sobald keine Freigabe mehr besteht |
| Freigaben (Kennung des Helfers, Stand, Rolle, Status) | Stand an Helfer freigeben | durch die Halterin oder den Halter, beim Verlassen, mit dem Stand, mit `/vos/erase` sofort, sonst **30 Tage** nach dem Fehlen im Verzeichnis |
| Grabsteine gelöschter Durchsichten (Kennung der Durchsicht und des Befehls, Stand, Zeitpunkt; kein Inhalt) | doppeltes Senden einer Löschung aus der Offline-Warteschlange erkennen | **30 Tage** nach der Löschung, früher mit dem Stand oder `/vos/erase` |
| Eigene Futtersorten und Mittel | Bestandsführung | durch die Person oder `/vos/erase`; Fütterungen und Behandlungen behalten ihre Kopie |
| Behandlungen, Lager (Erwerb mit Lieferant und Charge, Korrekturen, Verbrauch) | Bestandsbuch nach Art. 108 VO (EU) 2019/6 | mit dem Eintrag; Verbrauch folgt seiner Behandlung; Erwerb, Korrekturen und Behandlungen beim Löschen von Volk, Stand oder bei `/vos/erase` erst **gesperrt**: bis **fünf Jahre** nach dem Ende des Kalenderjahres des letzten Eintrags (1. Januar des sechsten Folgejahres, Zeitzone des Vereins), dann automatisch gelöscht |
| Betriebsdaten (Name, Anschrift, Registriernummer, freiwillig) | Kopf des Bestandsbuchs | durch die Person oder `/vos/erase`; nicht gesperrt |
| Sitzung (Kennung, Anzeigename, Rechte) | Anmeldung und Rechteprüfung | **nur im Arbeitsspeicher**, höchstens **60 Minuten**, bei Abmeldung, `/vos/erase` oder Neustart |
| Verzeichnis (Kennung und Anzeigename aktiver Konten) | Auswahl und Namen der Helfer, Ende von Freigaben | **nur im Arbeitsspeicher** bis zum nächsten Abruf; scheitern Abrufe, spätestens 16 Minuten nach dem letzten erfolgreichen |
| Browser: Offline-Warteschlange und Schnappschüsse in IndexedDB (Runde, Sammel-Durchsicht, Durchsichten, Planung, letzte Durchsichten, Futtersorten) | Arbeit ohne Netz | ein Befehl nach Übertragung oder Verwerfen, höchstens **14 Tage**; Schnappschüsse höchstens **7 Tage** und bei Kontowechsel |
| Browser: Cache `imkerei-<build>` des Service Workers (nur statische Dateien der Oberfläche, keine Antwort der API) und `sessionStorage` `imkerei.sign-in` (Zeitpunkt der letzten Umleitung zur Anmeldung) | Oberfläche ohne Netz starten; Anmeldung ohne Schleife | Cache beim nächsten Build; `sessionStorage` mit dem Tab oder nach erfolgreicher Anmeldung |
| Browser: Merker „Später“ des Ableger-Assistenten (`localStorage`, ohne Notiz und ohne Personen) | Assistent später fortsetzen | höchstens 7 Tage, nach Erfolg, „Jetzt nicht“ oder `401` |

**Herkunft:** die Personen selbst; der Kern (Kennung bei der Anmeldung; Kennungen und Anzeigenamen aktiver Konten aus dem Mitgliederverzeichnis, `core.members.read`).

**Empfänger:** Stände, Völker und ihre Einträge sehen die Halterin oder der Halter und die von ihr oder ihm freigegebenen Helfer; eigene Futtersorten und Mittel auch Helfer ab Rolle `EDITOR` an ihren Ständen (ohne Kennung); Betriebsdaten nur die Person selbst. Druckansicht und CSV des Bestandsbuchs erzeugt der Server nur für die Person selbst. Das Modul läuft ohne Internet (`"egress": false`). **Kachel-Host der Karte** (Standard: OpenStreetMap Foundation, UK; einstellbar über `IMKEREI_MAP_TILES`, abschaltbar mit `off`): Nur nach Klick auf „Karte anzeigen“ oder „Ort auf der Karte wählen“ lädt der Browser Kartenbilder und gibt dabei IP-Adresse, Browser, Origin der Modul-Subdomain und den Kartenausschnitt preis, also den ungefähren Ort des Stands (bei der Übersichtskarte aller sichtbaren Stände). Das Modul speichert dazu nichts; beim Kachel-Host gilt dessen Datenschutzerklärung. Die Ortssuche läuft im Modul selbst, ohne fremden Dienst.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. b und f DSGVO für die Bestandsführung; für das Bestandsbuch und seine Sperre lit. c i. V. m. Art. 108 VO (EU) 2019/6, die Löschung ist dann nach Art. 17 Abs. 3 lit. b ausgesetzt und die Verarbeitung eingeschränkt (Art. 18).

**Auskunft (Art. 15):** `GET /vos/export?subject=…` (nur der Kern) mit allen eigenen Ständen und ihren Einträgen, Freigaben, Futtersorten, Mitteln, Lager, gesperrten Einträgen und Betriebsdaten.

**Löschung (Art. 17):** `POST /vos/erase?subject=…` beendet die Sitzungen, sperrt Erwerb, Korrekturen und Behandlungen (Verbrauch folgt seiner Behandlung), solange das Bestandsbuch läuft, und löscht alles andere der Person; die Verfasser-Kennung an fremden Ständen wird gelöst. Den Browser erreicht `/vos/erase` nicht (Restrisiko siehe [Ohne Netz](../../modules/imkerei/README.md#ohne-netz)).

**Nicht** protokolliert: Logs nennen nur Methode, Routenmuster, Status und Dauer, beim Verzeichnis nur Status oder Fehler, beim Abgleich nur Anzahlen; kein Token, keine Kennung, kein Name, kein Inhalt (siehe README unter [Datenarten](../../modules/imkerei/README.md#datenarten)).

**Verarbeitungsverzeichnis im Kern:** `GET /vos/records` liefert je Verarbeitung Zweck, Datenarten, Betroffene, Rechtsgrundlage, Frist und Empfänger auf Deutsch und Englisch.
