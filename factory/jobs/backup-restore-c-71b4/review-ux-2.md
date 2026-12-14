# UX-Review Runde 2
Geprüft: Commit b315fb0ef gegen die Befunde aus review-ux-1.md. Keine Browserchecks.

## Befunde
1. [behoben] Befund 1 (mittel), `HELP_FOR` in `backup-restore-dialog.tsx` – `schema_too_new` verlinkt wieder direkt auf `/hilfe/kern-update`, der Linktext „So wird VereinOS aktualisiert“ passt. `other_installation` bleibt bei `#probleme`, aber der Absatz „Anderer Server“ nennt jetzt den Weg: frisch einrichten oder das Backup nach der Anleitung einspielen lassen, und zwar durch die Person, die den Server betreut. Der Test prüft beide Ziele.
2. [behoben] Befund 2 (niedrig), Identität – Der Abschnitt hat jetzt „Identität verloren?“ mit dem Link zu „Backup einrichten“, in de und en.
3. [behoben] Befund 3 (niedrig), Kartentitel – Die Hilfe zitiert die Titel wörtlich („Wiederherstellung zurückgenommen“, „Wiederherstellung gescheitert – VereinOS braucht Hilfe“), de und en parallel. Der Codeberg-Link ist als „(German)“ vermerkt, das ist für die betreuende Person vertretbar.
4. [niedrig] `docs/hilfe/de/backup-wiederherstellen.md`, „Wenn es nicht klappt“ – „‚Wiederherstellung abgelehnt, nichts geändert‘ sagt es schon“ ist knapp. Ein Hinweis, wo man den Titel sieht, wäre freundlicher. → Optional ergänzen, kein Handlungsbedarf.

Die e2e-Änderungen (kein Trace, keine Wiederholung, Feld vor dem Screenshot leeren) berühren keine Texte für Menschen. Sie halten die Identität aus Archiven fern und sind unter Datensparsamkeit zu begrüßen.

Urteil: OK
