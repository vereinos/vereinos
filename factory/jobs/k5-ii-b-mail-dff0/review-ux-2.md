# UX-Review Runde 2
## Befunde
Alle Befunde aus Runde 1 sind behoben (in de.json und Komponenten geprüft):
- Wiederholungstext nennt 1/5/15/60 Minuten, fünfter Versuch endgültig, passt zum Verhalten (Hold höchstens 5 Minuten, empfängerbezogene Fehler halten nichts auf).
- „abbestellt“ einheitlich in der Oberfläche; Artikelverweis aus dem Schalterhinweis entfernt („denn die Satzung verlangt sie“).
- `rate_limited` ohne feste Zahlen; `limit.*` deckt die Fälle mit Zahl ab. Begründung nachvollziehbar.
- Menüpfad im Einladungsdialog kommt aus i18n-Menünamen (`{{path}}`), bleibt also aktuell.
- „Erneut versuchen“ bei Ladefehler in `mail-objection.tsx`, mit Test.

1. [niedrig] Modul entfernt (`module_removed`) – Der neue Zustand wird nur in Doku und Status geführt. Im Oberflächentext ist er nicht zu sehen. → Falls Vorstände den Status je Mail sehen, einen verständlichen Satz ergänzen („Das Modul wurde entfernt, die E-Mail wurde nicht gesendet“).

Urteil: OK
