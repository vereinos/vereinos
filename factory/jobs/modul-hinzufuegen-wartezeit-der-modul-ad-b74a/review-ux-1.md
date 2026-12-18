# UX-Review Runde 1
## Befunde
1. [niedrig] Hilfe `#pausiert` (de/en) und Fertig-Dialog „paused“ – Der Dialog schickt die Vereinsleitung zu „Domain und Zertifikate“ und verspricht dort „was zu tun ist“. Der verlinkte Hilfeabschnitt `#pausiert` endet aber mit einem Terminal-Befehl (`vos-core tls retry`). Das ist bestehender Text und laut Spec nicht im Umfang („Erneut versuchen“ in der Oberfläche) → Als Folgeaufgabe vormerken: Knopf auf der Domain-Seite, danach den Befehl aus der Hilfe nehmen. Bis dahin ist der Ausweg für Nicht-ITler eine Sackgasse.
2. [niedrig] `modules.finish.address.slow` – Nach 10 Minuten sagt der Text nur „siehst du, woran es liegt“. Er sagt nicht, dass „Erneut prüfen“ auch später geht und dass das Modul trotzdem läuft → Optional ergänzen: „Das Modul läuft trotzdem. Du kannst später erneut prüfen.“
3. [niedrig] `modules.finish.address.paused`/`slow` – Wer nur `core.modules.manage` hat, landet bei „Zu Domain und Zertifikate“ auf „keine Berechtigung“ (laut build.md bekannt) → Ein Satz „Frage deine Administration“ wäre für diesen Fall freundlicher. Kein Blocker.

## Geprüft und in Ordnung
- Hinweis vor dem Hinzufügen: Titel und Text wörtlich nach `freigegebene-texte.md`. „Warum dauert das?“ ist ein aufklappbarer Knopf mit `aria-expanded`, kein Tooltip. Der Hilfelink ist da. Das Feld steht im Schritt „summary“ und nutzt Material-3-Container ohne feste Farben. „Später“ und „Jetzt nicht“ bleiben.
- Fertig-Dialog: Die Zustände waiting, ready, paused und Zeitende sind ehrlich benannt. Die Überschrift „läuft“ wird zu „ist bereit“. Die Live-Region ist `polite`, der Fokus springt nicht. Die gesperrten Knöpfe bleiben per Tastatur erreichbar (`aria-disabled`, `aria-describedby` auf sichtbaren Text) und öffnen nichts. „Erneut prüfen“ ist nur nach Zeitende sichtbar. Bei paused/Zeitende sagt der Erklärtext korrekt „noch nicht erreichbar“ statt „bis zu 5 Minuten“.
- Ohne acme (tls off): keine Wartetexte, keine Abfrage, Dialog unverändert. 403/404 zählt als bereit, Netzfehler laufen leise weiter. Alle genannten Zustände sind bedacht.
- Texte: de und en stimmig (en: „Check again“, „Administration → Club“). Alle Texte laufen über i18n. Der einzige Fachbegriff ist „Zertifikat“, und er wird erklärt. „Let's Encrypt“ wird als „anerkannte Stelle“ eingeführt. Die Oberfläche enthält keine Serverbefehle.
- Hilfeabschnitt `#modulseite` (de/en): verständlich und mit demselben Anker. Er erklärt Wartezeit, Fertig-Dialog und „später über die Karte öffnen“, und er verweist bei „pausiert“ auf `#pausiert`. Der Menüpfad „Verwaltung → Verein → Domain und Zertifikate“ stimmt mit dem Menütext in `de.json` überein.

Urteil: OK
