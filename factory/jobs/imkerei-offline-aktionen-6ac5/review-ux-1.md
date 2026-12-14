# UX-Review Runde 1
## Befunde
Gesamteindruck: Der Ablauf passt zur Spec. „Speichern – wird übertragen, sobald Netz da ist“ steht direkt am Knopf. Es gibt kein Bestätigungsfenster. Wartende Aktionen und Ernten sind in der Liste markiert. Die Konflikttexte in /queue sagen, was zu tun ist, und bieten „Bearbeiten“ und „Verwerfen“. de und en sind vollständig, alle Texte laufen über i18n. Die Behandlung in der Durchsicht bleibt online-only, mit dem bekannten Hinweis.

1. [niedrig] de.json `hive.offline`/`actionList.onlyOnline` – „Die gespeicherten Aktionen gibt es nur mit Netz.“ klingt, als sei die Aktion verloren. → „Frühere Aktionen siehst du nur mit Netz. Neue kannst du jetzt schon erfassen.“
2. [niedrig] de.json `queue.reason.clientIdReused` – „anderem Inhalt übertragen“ ist technisch und für Laien kaum verständlich. → „Dieser Eintrag wurde schon einmal gesendet, inzwischen aber geändert. Bitte neu erfassen oder verwerfen.“
3. [niedrig] de.json `queue.reason.unknownHive` – „Ein Volk gehört nicht mehr zu diesem Stand“ nennt kein Volk. → Den Volksnamen aus dem Eintrag einsetzen, sofern er vorhanden ist.
4. [niedrig] Ablauf „Bearbeiten“ (queue.tsx, hive-actions.tsx) – Der Dialog öffnet sich mit dem Inhalt des Eintrags und der alte Eintrag wird beim Speichern ersetzt. Bricht jemand ab, bleibt der Konflikt stehen. Das ist in Ordnung. → Dem Dialog einen kurzen Hinweis geben, z. B. „Du bearbeitest einen Eintrag, der nicht übertragen werden konnte“.
5. [niedrig] Zustand „ohne Snapshot `treat:`“ – Ohne Netz und ohne gespeicherte Mittel ist die Mittelauswahl leer oder liefert null. Im Diff habe ich keinen eigenen, freundlichen Text dafür gefunden (bei der Ernte gibt es `noSnapshot`). → Einen Text ergänzen, z. B. „Die Mittel dieses Stands sind noch nicht auf dem Gerät. Öffne den Stand einmal mit Netz.“ Das ist nur ein Vorschlag. Bitte prüfen, ob der Fall schon abgedeckt ist.
6. [niedrig] Ernte-Assistent offline – `offlineHint` ist gut. Die Hinweise sind lang für 360 px. → Falls der Browsercheck keinen Umbruch-Fehler zeigt, ist es so in Ordnung.

Keine Befunde der Stufe hoch oder mittel.
Urteil: OK
