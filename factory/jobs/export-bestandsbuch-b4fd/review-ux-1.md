# UX-Review Runde 1

## Befunde
1. [niedrig] `web/app/src/locales/en.json` (`admin.home.export`) – „Download the member list, roles, club events and lists of modules …“: „lists of modules“ liest sich wie „Listen, die Module enthalten“, nicht wie die deutsche Vorlage „Listen aus Modulen“ (Listen, die von Modulen stammen) → besser „… and lists from modules …“ oder „… and module lists …“.
2. [niedrig] `clubExport.columns.hint.module` („Es kommen nur die Einträge, die du im Modul … auch siehst.“) gilt unverändert auch für das Bestandsbuch, obwohl dort unabhängig von Freigaben immer nur das eigene Buch kommt (keine geteilten Stände) – der Hinweis ist dadurch beim Bestandsbuch nicht falsch, aber ungenauer als bei der Völkerliste. Build.md nennt das bereits als bekannten, bewusst zurückgestellten Kompromiss (keine fest codierten Bestandsbuch-Texte in der Oberfläche) – aus UX-Sicht vertretbar, evtl. in einer späteren Runde präzisieren.

## Einordnung
- Assistent: Dreistufig mit „Später“/„Jetzt nicht“ unverändert, auch für das Bestandsbuch getestet (`export.spec.ts`); Zugang über Modulrecht korrekt in Übersicht/Kachel/Menü abgebildet, sonst „Kein Zugriff“ (fail closed) bzw. Lade-Hinweis während `/kinds` lädt.
- Ablauf: Keine doppelten Eingaben, sinnvolle Vorauswahl (keine IDs, keine personenbezogenen Spalten vorausgewählt), Rückwärtsnavigation vorhanden.
- Texte: Hinweise zu personenbezogenen Spalten (Lieferant/angewendet von) laufen über den vorhandenen generischen i18n-Baustein statt eigener Texte – passt zur Vorgabe, dass die Oberfläche keine Bestandsbuch-Spalten fest kennt; Codes (`PURCHASE`/`ADJUSTMENT`/`TREATMENT`) bewusst unübersetzt wie bei `status`, dokumentiert in `docs/export.md`.
- Zustände: leer/lädt/Fehler/ohne Rechte/ohne KI sind bedacht (`Forbidden`, Lade-Text, Fehler mit „Erneut versuchen“ in Schritt 1); kein KI-Bezug in diesem Umfang.
- CLI/Doku: `docs/export.md`, `modules/imkerei/README.md`, `docs/datenschutz/imkerei.md` erklären Bestandsbuch, fehlenden Zeitraum und Zugang über Modulrecht verständlich und konsistent mit der Oberfläche.

Urteil: OK
