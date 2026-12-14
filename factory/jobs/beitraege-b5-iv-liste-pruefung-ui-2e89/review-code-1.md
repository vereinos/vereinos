# Code-Review Runde 1
Prüfungen: ./scripts/check – grün

Geprüft: Diff main...HEAD gegen spec.md und build.md. Backend, API-Schicht, Liste, Kassenprüfung, B5-iii-Kleinkram, Hilfe (je 60 Zeilen) und Tests sind vorhanden und decken die Akzeptanzkriterien 1 bis 11 ab. Kriterium 12 (browsercheck, e2e) wird nach build.md als erfüllt gemeldet (Exit 0, 40/40) und wurde von mir nicht erneut ausgeführt.

Bewertung der Abweichung `requestFile`: vertretbar. Die Spec verlangt `requestBlob`, aber `requestBlob` liefert nur den Blob. Der CSV-Dateiname aus `Content-Disposition` ist laut Spec aber verlangt. `requestFile` und `getBlob` teilen `send` und `fileOf`, `requestBlob` behält Signatur und Verhalten. Es gibt keinen doppelten Code und keine Mehrfach-Fehlerbehandlung. Keine Änderung nötig.

## Befunde
1. [niedrig] modules/beitraege/internal/api/prenotices.go:20 – Der Doc-Kommentar ist durch das neue Feld unsauber umbrochen (eine überlange Zeile, danach kurze). → Beim nächsten Anfassen auf übliche Zeilenbreite umbrechen.
2. [niedrig] web/beitraege/src/pages/collection-new.tsx (`send`, Zeile `if (sending.current || !online || loading) return;`) – Ein Klick bei `loading` oder offline kehrt still zurück. Die Knöpfe sind in dem Fall gesperrt und nennen den Grund, deshalb nur eine Absicherung. → Kein Handlungsbedarf.
3. [niedrig] web/beitraege/src/pages/audit.tsx – Die Tabellenzeilen nutzen den Index als `key`. Die Liste ist statisch pro Antwort, daher unkritisch. → Optional.

Sicherheit und Datenschutz: Liste und CSV laufen nicht über den Query-Cache und stehen nicht in URLs. Nur der Bericht ohne Namen und IBAN liegt im Cache. Das Popup-Fenster wird vor dem await geöffnet und `opener` wird auf null gesetzt. Es geht genau eine Anfrage hinaus (`sending`-Ref). Die Backend-Erweiterung ist additiv und das Log enthält weiter nur die Zeilenzahl. `crypt` ist unberührt.

Urteil: OK
