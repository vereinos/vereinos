# Code-Review Runde 1
Prüfungen: ./scripts/check – grün

Geprüft: Diff `main...HEAD` (21 Dateien) gegen spec.md, build.md, die Reviews aus Etappe a und den Code.

## Befunde
1. [niedrig] web/app/src/pages/security.tsx:283 – `opacity-38` dämpft auch den Fokusring des gesperrten Passkey-Knopfs (gleiches Muster wie in member-form.tsx, schon im UI-Review genannt). → Als bekanntes Muster akzeptieren oder bei Gelegenheit gemeinsam lösen.
2. [niedrig] web/app/src/security.test.tsx – Der gesperrte Knopf wird per `remove.nextElementSibling` zur Kurzhilfe gefunden. Das hängt am DOM-Aufbau von `Tooltip`. → Optional über `aria-describedby`/`role="tooltip"` im Container suchen. Kein Handlungsbedarf.
3. [niedrig] web/app/src/components/member-form.tsx – Der Diff wirkt groß, weil der Abbrechen-Knopf eingerückt wurde. Inhaltlich unverändert (`cancelBlocked` und Handler gleich). Kein Handlungsbedarf.

## Geprüft ohne Befund
- Hint-Hüllen: Alle 20 Schlüssel stehen in `HintName`, `de.json` und `en.json` (Tests `hint.test.ts` und `vocabulary.test.ts` laufen im grünen Check). Komponente und Regel aus Etappe a sind unverändert. `Tooltip` klont das Kind und fügt ein `hidden`-Geschwister ein, es gibt also keine Layoutverschiebung. Bei Dopplungen (Abteilungs- und Gruppenname) wird die ID an ein vorhandenes `aria-describedby` angehängt, beide Tests prüfen das.
- security.tsx, `disabled` → `aria-disabled`: Der Handler prüft `if (!last)`, bei `last` gibt es also weder Dialog noch DELETE (Test belegt beides). Der Knopf bleibt fokussierbar, deshalb funktioniert die Kurzhilfe. Der Grund bleibt über `aria-describedby="last-passkey-reason"` für Screenreader erhalten. Im Modus `label` ist die Kurzhilfe `aria-hidden` und ohne Verweis, also wird nichts doppelt vorgelesen. Eine Regression ist nicht erkennbar. Mit Enter/Leertaste auf einem `aria-disabled`-Knopf geschieht nichts, und das Verhalten entspricht dem anderer gesperrter Knöpfe im Projekt.
- Texte gegen den Code:
  - `notifications.signOff`: Die Spec sagte „Benachrichtigungen“, aber `push.tsx` meldet nur das Push-Gerät ab. „Mitteilungen“ mit Hinweis „dort einschalten“ stimmt mit `consentElsewhere` überein.
  - `broadcast.send`: Der Knopf steht in der Vorschau, danach kommt `broadcast.confirm.*` („nur noch nicht verschickte E-Mails lassen sich abbrechen“). Der Text stimmt.
  - `members.erase`: Der Löschvorgang ist sofort und endgültig (`members.erase.final`, `intro`). Der Text stimmt.
  - `calendar.deleteEvent`: Stimmt mit `deleteText` überein (auch aus Kalender-Abos, nicht rückgängig).
  - `dataExport.delete`: `dataexport.TTL = 24h`, der Text stimmt.
  - `calendar.renewFeed` und `calendar.stopFeed` stimmen mit `renewText` und `stopText` überein.
  - `departments.removeMembership` stimmt mit `removeText` überein. `members.cancelLeave` stimmt mit `cancelText` überein.
  - Die Abweichungen von der Spec sind in build.md begründet, und die UX-Prüfung hat sie freigegeben.
- Tests: Die Kurzhilfen der Etappe sind durch Komponententests (security, departments, groups), die Textprüfungen und die E2E-Datei `kurzhilfe.spec.ts` abgedeckt (Hover auf gesperrten Knopf, Tastaturfokus, Beschreibung, Esc, Viewport). Die Tests prüfen Verhalten und kaum Implementierung. Der E2E-Ablauf ist nur lesend.
- Stabilität und Ressourcen: Keine neue Abhängigkeit, kein Polling, keine zusätzlichen Abfragen. Es gibt keine Inline-Styles und keine festen Farben.
- Konventionen: Englische Bezeichner und Kommentare, Texte über i18n (de + en).

Urteil: OK
