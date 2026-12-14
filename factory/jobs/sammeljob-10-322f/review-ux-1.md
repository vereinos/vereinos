# UX-Review Runde 1

## Befunde
1. [niedrig] `web/app/src/locales/de.json` (`guestSignOut.pending`) – Der Satz ist mit zwei Nebensätzen und einer Klammer recht lang für ältere Nutzer am Handy. Inhaltlich korrekt und wie in der Spec vorgegeben übernommen → bei Gelegenheit in zwei kurze Sätze teilen, z. B. „... werden erst bei deiner nächsten Anmeldung auf diesem Gerät gesendet. Öffne das Modul vorher mit Netz, damit sie jetzt rausgehen." ist bereits zweigeteilt – nur der erste Satz ist mit Klammer-Einschub etwas dicht. Kein Blocker.
2. [niedrig] `web/app/src/components/push.tsx` – Im Brave-Fall stehen `blocked` und `blockedBrave` jetzt als zwei `<p>` in derselben `aria-live="assertive"`-Region; das entspricht der Vorgabe (getrennte Elemente, kein Template-String). Gut gelöst, keine Änderung nötig.

Weitere Prüfung:
- **Assistent** (`club-wizard.tsx`): Der neue Effekt überspringt den Mitglieder-Schritt nur, wenn die Rechte geladen sind und `members.write` fehlt; während des Ladens bleibt der Schritt stehen (kein Flackern). „Später“ und „Jetzt nicht“ bestehen unverändert und greifen weiterhin über `leave()`. Der Zurück-Knopf überspringt den Mitglieder-Schritt in beide Richtungen konsistent. Rechteprüfung bleibt serverseitig maßgeblich (laut Spec). Keine Befunde.
- **Push-Dialog**: `blockedBrave` ist nun ein eigener Satz statt Verkettung – für Screenreader klarer getrennt vorlesbar. Im `unsupported`-Zustand ist „Schließen“ jetzt Hauptknopf (`variant="default"`), das gibt Nutzern ohne Browser-Unterstützung eine klare, prominente Handlung statt eines unauffälligen Ghost-Knopfs. Beide Texte bleiben über i18n (de/en vorhanden laut Build-Protokoll).
- **Abmelde-Hinweis** (`guest-sign-out.tsx`): Ruhiger Fließtext unter dem Haupttext, kein Dialog, kein Fehlerstil (`text-on-surface-variant`) – passt zur Vorgabe „kein Fehler, kein Dialog“. Der Text nennt bewusst kein Modul (Kern kennt die Warteschlange nicht), das ist für Laien verständlich und vermeidet falsche Erwartungen an den Kern.
- **CLI/Epoch-Test, Browserprüfung-Skript**: Reine Entwickler-/Build-Werkzeuge ohne Text für Endnutzer – nicht betroffen.
- **Zustände**: Lade-Zustand des Assistenten (Rechte laden) bleibt unverändert sichtbar gleich wie bisher; Fehlerzustand (Rechte-Abruf schlägt fehl) hält laut Build-Protokoll den Schritt ebenfalls stehen, bis ein `visibilitychange` neu lädt – nachvollziehbar, kein Hängenbleiben ohne Reaktion.

Urteil: OK
