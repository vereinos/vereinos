# UX-Review Runde 2

Grundlage: review-ux-1.md, Commit ff6c9d23 (Diff), Screenshots `.cache/browsercheck/20261207T124854Z` (module-aktionen 12/13, modul-rollen 01; Desktop und 360 px). Browsercheck Exit 0.

Stand der Befunde aus Runde 1:
- 1 (mittel, Balken) – erledigt. `JobProgress` zeigt jetzt ein Drittel (`w-1/3`), das mit `motion-safe:animate-indeterminate` wandert (Keyframes `vos-indeterminate` in `index.css`, von -100 % bis 300 %). Ohne Bewegung steht das Drittel am Anfang. Der Balken ist also nie voll. Im Screenshot ist er kaum zu sehen, weil Playwright die Animation zurücksetzt. Im Code passt es.
- 2 (mittel, Fortschrittsschritt) – erledigt. Die Überschrift lautet „Mitfahrbörse wird hinzugefügt“. Darunter stehen Bestätigt ✓ · Hinzufügen (dreht sich) · Rollen anlegen (nur bei gewählten Rollen) · Fertig, mit `aria-current` und Text für Screenreader. Darunter folgt „Danach erscheinen hier die nächsten Schritte.“ Am Handy (360 px) ist alles gut lesbar.
- 3 (mittel, Kennung im Rollenschritt) – erledigt. Bei `ids={false}` steht als Ersatz `otherRight` bzw. das neue `otherRole`. Die Kennung kommt nur noch unter „Details“ vor. In der Zusammenfassung gilt das auch für Rollennamen.
- 4 (niedrig, afterSetup) – nicht umgesetzt. Das ist zulässig, der Befund bleibt als Hinweis stehen.
- 5 (niedrig, viewRole) – erledigt: „Zur Rolle „…““ / „Go to role “…””.
- 6 (niedrig, Karte nur mit „Öffnen“) – erledigt. Bestehen die Schritte nur aus `open`, gibt es keinen Hinweis auf der Karte.
- 7 (niedrig, slow) – erledigt. Der Text nennt die Viertelstunde und die Person, die den Server betreut. Der Hilfe-Link führt beim Aktualisieren zum passenden Abschnitt.
- 8 (niedrig, Knöpfe außer Sicht) – erledigt. Die Fußleiste bleibt fest unten (`sticky`), im Screenshot modul-rollen 01 sind Abbrechen/Zurück/Weiter bei 1280×800 zu sehen.

## Befunde
1. [niedrig] `module-install-wizard.tsx` Fortschrittsschritt (Screenshot 12/13) – Dialogtitel „Mitfahrbörse hinzufügen“ und Überschrift „Mitfahrbörse wird hinzugefügt“ stehen direkt untereinander und sagen fast dasselbe. Am Handy kostet das viel Platz. → Kann so bleiben. Wahlweise im laufenden Zustand nur die Überschrift „… wird hinzugefügt“ zeigen.
2. [niedrig] `JobProgress` bei „prefers-reduced-motion“ – Das stehende Drittel kann man als „ein Drittel geschafft“ lesen. Der Text daneben („seit 0:20 · meist 1–2 Minuten“, die Schrittliste) gleicht das aus. → Kein Handlungsbedarf, nur zur Kenntnis.
3. [niedrig] Zusammenfassung `afterSetup` (aus Runde 1, Befund 4) – Bleibt offen. Die Ankündigung „Einstellungen vornehmen …“ passt beim Abschluss nicht immer. → Wie in Runde 1 vorgeschlagen, in einem späteren Job.

Urteil: OK
