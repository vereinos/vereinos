# UX-Review Runde 1

Geprüft: `JOB/spec.md`, `JOB/build.md`, Diff `main...HEAD` (20 Dateien, App-Menü `<vos-nav>`, Seite `/hives`), Screenshots `WT/.cache/browsercheck/nav-full/screenshots/imkerei/grundablauf/{mobile,desktop}-{hell,dunkel}`.

## Befunde

1. [niedrig] `hive-list.tsx` `groupHives` – Ist ein Stand in der Liste der Stände (noch) nicht bekannt, heißen alle betroffenen Gruppen gleich „Stand“ (`t('nav.apiary')`), bleiben aber technisch getrennte Abschnitte (je `apiaryId` eine `<section>`). Hat eine ehrenamtliche Person gerade zwei neue Stände schnell hintereinander angelegt (Handy, schwaches Netz), sieht sie kurzzeitig zwei gleich benannte Überschriften „Stand“ ohne Unterscheidungsmerkmal. Selten (Cache füllt sich nach einem Neuladen der Stände von selbst) und ohne Fehlerfolge, deshalb niedrig. → Könnte optional die Stand-ID oder „Stand (wird geladen …)“ anhängen, ist aber angesichts der Seltenheit kein Muss.

2. [niedrig] Löschdialog „Durchsicht löschen?“ (Screenshot `11-loschdialog.png`, Handy) – Das Overlay verdunkelt auch die Navigationsleiste am unteren Rand; die Menüziele sind währenddessen nicht erreichbar, was für einen modalen Dialog korrekt und erwartbar ist. Kein Problem, nur zur Doku notiert: Abbrechen/Löschen bleiben gut erreichbar, kein Überlappen mit dem Inhalt.

Positiv geprüft, keine Beanstandung:
- Assistent: Spec schließt einen Assistenten aus („Kein Assistent, deshalb kein „Später“ oder „Jetzt nicht““), passt zur Natur einer reinen Navigationsänderung. In Ordnung.
- Ablauf: Drei Einträge „Stände“, „Völker“, „Futtersorten“ in der geforderten Reihenfolge, aktiver Eintrag korrekt markiert (Screenshots `02`, `13`, `14`, `15`), Klick wechselt über den Router ohne Neuladen (Marke in e2e-Test, vitest Query-Cache-Prüfung). Keine Doppeleingaben, `/hives` ist bewusst nur lesend (Anlegen/Bearbeiten bleibt am Stand, vermeidet doppelte Formulare).
- Texte: „Noch keine Völker – lege sie an einem Stand an.“ mit Link „Zu den Ständen“ ist klar, freundlich, ohne Fachjargon, über i18n (de/en geprüft, Diff beider Locale-Dateien vollständig). Leere-Liste-Text auf `/hives` konsistent mit dem bestehenden Muster bei `/apiaries` („Noch keine Stände“, Screenshot `02` mobil).
- CLI: keine Änderung, nicht betroffen.
- Zustände: Lädt/Fehler/ohne Rechte/`SignInBlocked` sind laut Build-Bericht in `app-nav.test.tsx` abgedeckt (kein `<vos-nav>` vor `/api/me`, bei Fehler, bei 401, bei `SignInBlocked`); `/hives` behandelt `isPending`/`isError` für Stände und Völker eigenständig mit `Loading`/`ErrorView` inkl. Retry. Ohne Recht `imkerei.staende.lesen` setzt `AppNav` keine Kinder und reserviert keinen Platz (Akzeptanzkriterium 4, vitest). „Ohne KI“ nicht einschlägig, da kein KI-Bezug im Umfang.
- Barrierefreiheit/Bedienbarkeit: `aria-current="page"` korrekt je Route, Tab-Reihenfolge Sprunglink → Leiste → Menü → Inhalt laut Build-Bericht getestet, Menüziele ≥ 48×48 px laut e2e-Check. Screenshots zeigen am Handy die Bar unten, am Desktop die Rail links mit `h1` sichtbar rechts davon (keine Überlappung).

Urteil: OK
