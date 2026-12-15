# UX-Review Runde 1

Geprüft: alle zehn Seiten in `docs/wiki/`, `_Sidebar.md`, Abschnitt „Wiki pflegen“ in `CONTRIBUTING.md`, Meldungen von `scripts/wiki-sync`. Ton, Vokabular (Funktion/Zugang/Administration) und Länge passen zur Spec: kurze Sätze, offen und ermutigend, keine Serverbefehle außer dem einen Installationsbefehl. Navigation ist klar (Home führt über drei Wege zu allen Seiten, Sidebar in Spec-Reihenfolge). Der Link `#fehlersuche` existiert. Die Fehlermeldungen des Skripts sagen, was zu tun ist.

## Befunde
1. [niedrig] Installation.md – „DNS-Einträge“, „Domain“, „root“ und „Webkonsole“ werden kaum erklärt. Nur die Domain hat ein Beispiel → ein Halbsatz zu DNS („Hinweise beim Anbieter deiner Domain, die die Adresse mit deinem Server verbinden“). Dazu: „root ist der Hauptbenutzer des Servers; die Zugangsdaten stehen in der Bestellung des Anbieters.“
2. [niedrig] Installation.md – Die Seite sagt nicht, wie lange es dauert und dass man das Fenster nicht schließen soll, bevor der Einmal-Code notiert ist. „Lass das Fenster offen“ steht da, der Grund fehlt → Grund ergänzen („Der Einmal-Code erscheint nur hier“).
3. [niedrig] Was-ist-VereinOS.md, Funktionen-und-Rechte.md – „Passkey“ kommt mehrfach vor, ohne Erklärung → ein Halbsatz, z. B. „Passkey: Anmeldung per Fingerabdruck, Gesicht oder Bildschirmsperre des Handys“.
4. [niedrig] Architektur.md – „Container“ ist erklärt, „Tracker“ und „Anfrage“ sind eher Fachwörter → „Tracker“ durch „keine Werbe- oder Analyse-Dienste“ ersetzen.
5. [niedrig] Module-und-Store.md – „SEPA-Lastschrift“ und „Store“ im Titel. Die Seite sagt nicht, was der Store ist → ein Satz am Anfang („Der Store ist die Liste der Module, die du installieren kannst“).
6. [niedrig] Sicherung.md – Wiederherstellen wird nur genannt, nicht gezeigt, wo. Ein Verweis auf den Ort in der Oberfläche oder ein Satz „Frag im Zweifel vorher im Projekt nach“ würde Sicherheit geben → Ort ergänzen, falls es einen Assistenten gibt.
7. [niedrig] Hilfe-und-Fragen.md – „Issue“ wird erst auf der Seite Mitmachen erklärt. Wer direkt hier landet, kennt das Wort nicht → Erklärung auch hier kurz wiederholen („öffentliche Meldung im Projekt“).
8. [niedrig] Home.md – „Alle Seiten stehen auch in der Leiste rechts“ stimmt für das GitHub-Wiki. In der Vorschau auf GitHub (Datei im Repo) gibt es die Leiste nicht → in Ordnung, nur im Auge behalten.
9. [niedrig] CONTRIBUTING.md „Wiki pflegen“ – Schritt „Settings → Features → Wikis“ ist gut. Die Erklärung der Ausgabe nach dem zweiten Befehl ist ein langer Absatz mit Remote-Hinweis, Scan und Zugangsdaten → in zwei kurze Absätze teilen: Ablauf, danach „Anderes Ziel“. Das Wort „Remote“ bei der ersten Nennung kurz erklären („Adresse des Wikis“).
10. [niedrig] CONTRIBUTING.md – Die erwarteten Ausgaben stehen im Fließtext, nicht in eigenen Blöcken. Befehle haben eigene Blöcke → erwartete Ausgabe ebenfalls als kurzen Block zeigen.

Keine hohen oder mittleren Befunde. Die Texte sind für eine Vereinsleitung verständlich, das Vokabular wird durchgehend eingehalten (kein Rolle/Konto/Admin), und die Pflegeanleitung ist Schritt für Schritt nachvollziehbar.

Urteil: OK
