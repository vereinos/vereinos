# UX-Review Runde 2
Geprüft: Commit 7e839de6 gegen review-ux-1.md und build.md „Runde 2“.

## Befunde
1. [niedrig] `docs/hilfe/{de,en}/module.md`, Abschnitt „installieren“ – Der neue Text zu Anschriften und „Was tun, wenn die Zustimmung fehlt?“ hängt als eine lange Absatzwand an den Installieren-Absatz. Auf dem Handy ist das mühsam zu lesen. Die 60-Zeilen-Grenze erlaubt keinen eigenen Abschnitt, aber ein Absatzumbruch vor „Manche Module …“ kostet keine Zeile. → Mit Leerzeile in zwei bis drei Absätze teilen.
2. [niedrig] Hilfelink im Kasten – „Hilfe: Anschriften für Belege“ führt zu `/hilfe/module#installieren`, also zu einem Abschnitt, der vor allem das Installieren beschreibt. Der Weg ist brauchbar, die Beschriftung verspricht aber etwas Genaueres. → Bei Gelegenheit eigener Hilfeabschnitt oder Beschriftung „Hilfe: Modul installieren und Anschriften“.
3. [niedrig] „Einrichten“ – Ein umgezogenes Modul mit Anmeldung (`sign_in: true`) hat kein „Einrichten“. Der Fehlertext `consent_required` nennt „Einrichten“ trotzdem zuerst. Der Zusatz „oder beim nächsten Update“ trägt das, und der Fall ist laut build.md bekannt. Kein Handlungsbedarf, nur beobachten.

## Prüfung der Runde-1-Befunde
- #1 (mittel, Sackgasse beim Einrichten): behoben. „Einrichten“ zeigt den Kasten mit Häkchen und wartet darauf. `consent_required` sagt jetzt, dass das Modul ohne Anschriften weiterläuft, und nennt „Einrichten“ oder Update. Der Hinweis auf das Entfernen ist weg. Die Hilfe sagt ausdrücklich: „Entfernen musst du das Modul dafür nicht.“
- #2 (Hilfelink): behoben, siehe Befund 2 oben.
- #3 („vermerkt“): behoben, jetzt „festgehalten“ (de), Text und Doku angeglichen.
- #4 (sichtbarer Hinweis am wartenden Knopf): behoben. „Bitte zuerst das Häkchen setzen.“ steht unter dem Knopf (Installieren, Aktualisieren, Einrichten). `aria-describedby` zeigt darauf. `aria-required` ersetzt das wirkungslose `required`. Das Häkchen ist nicht vorangekreuzt.
- #5 („Neu in dieser Version:“): behoben, nur wenn das Update die Berechtigung neu bringt. de und en vorhanden.
- #6 (Doku für Vorstände): behoben, „Was tun, wenn die Zustimmung fehlt?“ in Hilfe und `rueckweg-mitglieder.md`. Der Text ist in du-Form, ohne Fachjargon, mit dem Beispiel „Spenden“ und dem Ausweg, die Anschrift von Hand zu tippen.

## Zustände und Texte
- Alle neuen Texte laufen über i18n (de und en). Neue Keys `addressConsentNeeded`, `addressHelp`, `update.addressNew` sind vorhanden.
- Laufender Zustand (Wartekreis am Knopf) und Fehler (per `aria-describedby` verknüpft) sind bedacht. Fokusrahmen und Umbruch langer Wörter im Kasten sind behoben, gut für schmale Handys.
- „Abbrechen“ bleibt möglich. Ohne Recht erscheint „Einrichten“ nicht, ohne KI ist nichts betroffen.

Urteil: OK
