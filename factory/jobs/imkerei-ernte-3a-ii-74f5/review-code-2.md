# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (alle Tests bestanden, `# skipped 0`)

## Befunde
Keine Befunde mit hoher oder mittlerer Schwere.

## Geprüft
- Alle fünf aus Runde 1 offenen Punkte sind behoben und mit neuen Tests belegt (`web/imkerei/src/harvest.test.tsx`, `lib/harvests.test.ts`):
  - Assistent und Ernte-Seite unterscheiden jetzt fehlendes Recht (`ForbiddenPage`) von fehlendem Netz bei einem Stand, der nur aus dem Schnappschuss kommt (`may` vs. `canEdit`, `harvest-wizard.tsx:248-249`, `harvest-detail.tsx:562-563`); beide Fälle sind mit eigenen Tests abgedeckt, inkl. dass im Offline-Fall nichts gesendet wird (`writes(server)).toEqual([])`).
  - Erinnerung am Stand zählt weitere angefangene Ernten und verlinkt die Übersicht (`apiary-harvests.tsx:26-29,56-66`); Test deckt den Zähler über drei Entwürfe und das Verhalten von „Jetzt nicht“ ab.
  - „(gelöscht)“ läuft jetzt über einen eigenen i18n-Schlüssel mit Platzhalter (`harvest.deletedHive`) statt Template-String; `nameOf`-Hilfsfunktion entfällt, beide Aufrufstellen (`harvest-detail.tsx:97,187`) nutzen den Schlüssel einheitlich.
  - `toKg` gibt für unbekannte Einheiten `null` statt kg zurück; beide Aufrufstellen (`totalsByApiary`, `hiveYearKg`) fangen `null` mit `?? 0` ab, damit eine fremde Einheit nichts zur Summe beiträgt statt sie falsch zu zählen.
- UI-1 (eigener Ton für „über der Qualitätsgrenze“) bewusst nicht übernommen – nachvollziehbar begründet (Bedeutung steht schon über Symbol + Text, Farbe ist nicht die einzige Quelle).
- Pluralisierung der Erinnerung nutzt den i18next-Standard (`more_one`/`more_other` mit `t('harvest.reminder.more', { count })`), kein eigener Zählmechanismus.
- Merge-Commit `5a39114` bringt keine inhaltlichen Konflikte in den Imkerei-Dateien; `module.json`/`packaging/module-images.json` bleiben wie in Runde 1 beschrieben (2026.11.6, ohne Pin).
- Keine neuen Abhängigkeiten, keine Abweichung von den CLAUDE.md-Konventionen (Go nicht betroffen, i18n-Schlüssel in de/en ergänzt, keine festen Farben).

Urteil: OK
