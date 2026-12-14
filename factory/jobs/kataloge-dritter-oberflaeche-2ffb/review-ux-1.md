# UX-Review Runde 1
## Befunde
1. [niedrig] `web/app/src/pages/admin-modules.tsx` (`ModuleCard`, `publisher={entry?.publisher}`) – Findet sich zur installierten Karte kein Katalog-Eintrag mehr (z. B. Katalog noch nicht geladen oder Modul aus dem Katalog entfernt), zeigt die Karte gar keinen Herausgeber mehr statt eines bekannten letzten Stands. Seltener Randfall, kein Rückfall auf falsche Angabe. → Nur beobachten, kein Pflichtbefund.
2. [niedrig] `module-publisher.tsx` (`PublisherInfo`) – Das Kennzeichen „Nicht von VereinOS“ nutzt `tertiary-container`, der Warnhinweis im Zustimmungsdialog `error-container`. Zwei unterschiedliche Signalfarben für denselben Sachverhalt (Karte vs. Dialog) könnten Vorstände leicht verwirren, warum die Karte „nur“ neutral, der Dialog aber alarmierend wirkt. → War wohl Absicht (Kennzeichnung vs. Warnung), aber eine Zeile dazu in `module-anbieter.md` oder ein Hinweis im Code wäre hilfreich; kein Blocker.

Verständlichkeit „Herausgeber“/„Nicht von VereinOS“: klar für Laien, Kurzname steht zusätzlich zur Erklärung in `module-anbieter.md` Abschnitt „Wer ein Modul herausgibt“. Die Karte zeigt es sowohl im Katalog als auch bei installierten Modulen.

Warnhinweis vor Installation: Text sagt konkret, was zu tun ist („Installiere es nur, wenn euer Verein {{name}} vertraut“, „lies die Rechte im Dialog genau“) und steht laut Diff vor der Rechteliste, ist nicht wegklickbar (eigene `<section>` ohne Schließen-Knopf), nutzt Symbol + Text (kein reines Farbsignal). Erfüllt die Vorgabe aus `spec.md` („Bedienung“) und folgt dem genannten Vorbild (YunoHost/HACS).

Fehlertext `publisher_differs`: sagt in de/en, was passiert ist („Das Modul oder seine behaltenen Daten gehören zu einem anderen Herausgeber …“) und dass nichts geändert wurde; zusätzlich verlinkt die Oberfläche (`JobOutcome`) auf die Hilfeseite, Abschnitt „Herausgeber wechseln“, der die konkrete Abhilfe mit Terminalbefehl nennt. CLI-Fehlertexte in `supervisor.go` nennen denselben Befehl (`vos-supervisor remove <id> --purge`) – Begriffe stimmen zwischen CLI und Oberfläche überein.

Neue Hilfeseite `module-anbieter.md` (de/en): klar aufgebaut (Herausgeber, „nicht von VereinOS“, Vertrauen/`allowed_signers`, Herausgeberwechsel), für Vorstände ohne Technikhintergrund verständlich, nennt am Ende jeweils den Terminalbefehl nur als letzten Ausweg, erklärt vorher den regulären Weg. Anker (`{#herausgeber}`, `{#nicht-von-vereinos}`, `{#vertrauen}`, `{#wechsel}`) sind in de/en identisch, wie von `help.ts`/Hilfe-Links benötigt.

Verweis aus `module.md`: ein kurzer, unaufdringlicher Link („und die [anderer Anbieter](/hilfe/module-anbieter)“) an der Stelle, wo „Modul hinzufügen“ beschrieben wird – passend und sparsam, Zeilengrenze bleibt laut `build.md` bei 60.

Texte über i18n: alle neuen Strings (`modules.publisher.*`, `jobCodes.publisher_differs`) liegen in `locales/de.json`/`en.json`, keine Hardcodierung im Diff gefunden.

Zustände: leer/lädt/Fehler des Katalogs unverändert; „ohne Rechte“ (`access.ModulesManage`) unverändert mit frischer Bestätigung laut `build.md`; „ohne KI“ nicht betroffen (Modul-Katalog hat keinen KI-Bezug).

Urteil: OK
