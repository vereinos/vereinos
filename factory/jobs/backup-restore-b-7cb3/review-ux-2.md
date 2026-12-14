# UX-Review Runde 2

Geprüft: Commit 31d3bb9af, Texte `backup.restore.*` (de, en), `backup-restore-dialog.tsx`, `-section.tsx`, `-result.tsx`.

## Stand der Befunde aus Runde 1

1. Handy-Hinweis (hoch): behoben. Die Section zeigt bei gesperrter Breite `backup.restore.desktopOnly` („Die Wiederherstellung geht nur am Computer. Öffne VereinOS dort.“) mit Symbol statt des Knopfes. Der Dialog hat denselben Satz plus Hilfelink.
2. Serverbefehl (hoch): behoben. `journalctl` steht nicht mehr in der Wiederherstellung. `progress.lost` sagt „Bitte sag der Person Bescheid, die den Server betreut“ und verlinkt „Was sie dann tun kann“. Ein Test prüft, dass der Dialog kein `sudo` oder `journalctl` enthält.
3. Identität (mittel): behoben. `identity.what` erklärt sie, `identity.text` sagt, wo man sie findet (Passwortmanager, Ausdruck, gespeicherte Datei). `identity.lost` sagt, dass das Backup ohne sie niemand öffnen kann, und verlinkt die Hilfe. `no_identity_match` nennt „die andere“ Identität.
4. Versionen (mittel): behoben. Standardmäßig steht ein Satz mit Bewertung („Das ist in Ordnung“), die Zahlen sind unter „Einzelheiten zur Version“ eingeklappt. `schema_too_new` verlinkt „So wird VereinOS aktualisiert“.
5. „Kern“ und Jargon (mittel): behoben. „Kern“ kommt in den Texten nicht mehr vor, dafür „VereinOS“. „Rückweg“ heißt „zum vorigen Stand zurückkehren“, die Löschungen sind klar formuliert. Die Spalte „Gastlinks/Sperren“ ist entfallen.
6. `rollback_failed` (mittel): behoben. Der Titel nennt, dass VereinOS Hilfe braucht. Eine nummerierte Liste sagt: Protokoll laden, der betreuenden Person geben, der vorige Stand liegt 7 Tage gesichert. Das Protokoll ist der Hauptknopf und steht vor dem technischen Grund.
7. Warnkasten für fremdes Backup (mittel): behoben. Ein eigener roter Kasten (`preview.other.title/text`) steht über der Liste. Bei `other_installation` verlinkt die Meldung die Hilfe und sagt klar „Im Browser geht das nicht“.
8. `youMissing` (niedrig): behoben. Der Text sagt, was passiert, und was vorher zu tun ist. Der Passkey-Hinweis steht jetzt in der Vorschau.
9. Intro (niedrig): behoben. Der Löschungspunkt wanderte in die Vorschau, das Intro hat noch vier Punkte.
10. „Prüfsumme“ (niedrig): behoben. Das Wort ist entfallen, das neueste Backup ist als „neuestes“ markiert.
11. Zustände (niedrig): behoben. Die neue `rightsNote` erklärt, wer wiederherstellen darf.

Zusätzlich gut: Ansagen „Schritt n von m“ und Prozentangaben für Screenreader, Kurzhilfen an den Knöpfen mit Folgen, Hinweis beim Schließen während des Uploads, de und en sind deckungsgleich.

## Befunde

1. [niedrig] `backup.restore.outcome.rollback_failed.text` – „VereinOS ist deshalb vielleicht nicht erreichbar“ ist unscharf. Wer das liest, sitzt womöglich vor einer toten Seite und liest es gar nicht. → Optional: „VereinOS ist im Moment vermutlich nicht erreichbar.“ Außerdem sollte die Hilfe-Seite die Befehle für die betreuende Person tatsächlich enthalten (`backup`/`schluessel`, `am-computer`, `kern-update`). Das habe ich nicht geprüft.
2. [niedrig] `backup.restore.progress.lost` / `outcome.*` – „Server“ und „Person, die den Server betreut“ bleiben. Das ist verständlich und passt zur Zielgruppe. Bei Vereinen mit Hosting heißt die Rolle vielleicht anders („Hoster“). → Kein Muss.
3. [niedrig] `backup.restore.preview.passkeys` – „Alle melden sich danach neu an.“ Besser mit „müssen sich“, damit es nicht wie ein Versprechen klingt. → Kosmetik.

Keiner der Befunde aus Runde 1 mit „hoch“ oder „mittel“ ist offen. Vokabular (Zugang, Funktion, Administration) ist durchgehend gewahrt.

Urteil: OK
