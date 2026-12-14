# UX-Review Runde 1

## Befunde
1. [niedrig] Volk-Seite ohne Netz, Knopf „Durchsicht erfassen“ – Spec nennt „Durchsicht anlegen“, umgesetzt ist derselbe Text wie online („Durchsicht erfassen“). Das ist konsistenter mit der Oberfläche (gleiche Begriffe wie online/CLI-Grundsatz) und für die Nutzerin klarer als zwei verschiedene Formulierungen für dieselbe Aktion → keine Änderung nötig, bewusst so lassen; Abweichung ist im build.md dokumentiert.
2. [niedrig] Ansage Schnellkontrolle weicht im Wortlaut leicht vom Runden-Text ab („Schnellkontrolle für <Volk> ohne Netz gespeichert – wird später übertragen.“ statt „Ohne Netz gespeichert: Schnellkontrolle …“), ist aber wortgleich zur neuen Durchsicht-Ansage und damit innerhalb der Volk-Seite konsistent → unkritisch.

Die Screenshots (mobil hell, Ablauf Stand → Volk → Durchsicht erfassen → Ansage → Schnellkontrolle → „2 warten“ → wieder mit Netz) zeigen einen klaren, kurzen Ablauf: Offline-Banner ist verständlich, der Status „Ohne Netz – Stand vom …“ ist sichtbar, die beiden Knöpfe sind eindeutig beschriftet und über 48 px hoch, die Ansagen erscheinen in normalem Fließtext mit `role="status"` und bleiben nach Reload/Zurück nicht hängen (Router-State wird gelöscht). Der Link „n Einträge … warten auf Übertragung“ führt direkt zur Warteschlange, der Hinweis „Weitere Angaben zum Volk gibt es nur mit Netz“ setzt die Erwartung korrekt. Die schlanke Offline-Ansicht lässt alle nicht-offline-fähigen Abschnitte (Bewertung, Zargen, Durchsichten-Liste, Planung, Abstammung, Ableger, Bearbeiten, Archivieren) konsequent weg, das vermeidet Fehlbedienung.

Texte sind durchgehend über i18n (de/en), klar formuliert, ohne Fachjargon, mit Plural-Form für die Warteschlangen-Anzahl (`waiting_one`/`waiting_other`). Fehler-/Leer-/Lade-Zustände (unbekanntes Volk → Fehleransicht, kein Schnappschuss/keine Rechte → keine Völker-Liste auf der Stand-Seite, keine Knöpfe ohne `editHives`) sind laut Build-Bericht per Test abgedeckt. Kein neuer Assistent nötig, „Abbrechen“ führt zur Volk-Seite wie gefordert; „Später“/„Jetzt nicht“ sind hier nicht einschlägig, da kein mehrstufiger Assistent eingeführt wird.

Urteil: OK
