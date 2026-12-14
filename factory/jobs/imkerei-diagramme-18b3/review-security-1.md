# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Lieferkette (CRA): `date-fns` 4.4.0 exakt gepinnt in `web/imkerei/package.json`; `web/pnpm-lock.yaml` fügt nur `date-fns@4.4.0` mit `sha512`-Integrität und leerem Snapshot (`{}`) hinzu, also keine transitiven Pakete. Installiertes Paket: Lizenz MIT (EUPL-kompatibel), keine `dependencies`/`peerDependencies`, keine Install-Skripte. Lizenztext in `modules/imkerei/NOTICE`, Begründung in der Commit-Nachricht. Kein `recharts`/d3.
- SVG-Ausgabe (`line-chart.tsx`, `hive-charts.tsx`): reine React-Elemente, kein `innerHTML`/`dangerouslySetInnerHTML`, kein `style`-Attribut. In Koordinaten und Text landen nur Zahlen, über `date-fns` formatierte Daten und i18n-Texte (Interpolation wird von React als Text gerendert). Notizen, Namen und `createdByUserName` werden nicht verwendet, also keine Injection über Freitext und keine Personennamen in Diagramm oder Tabelle.
- Browser-Speicher: keine Zugriffe auf `localStorage`/IndexedDB in den neuen Dateien. Der Test prüft, dass Schnappschuss-Schlüssel und `localStorage` ohne Netz unverändert bleiben. Der Schnappschuss `insp:` wird nicht erweitert.
- Zugriff: kein neuer Endpunkt, kein neuer Request, kein neuer Query-Schlüssel. Die Diagramme nutzen `inspections.data` aus dem bestehenden `useInspections(id)`, die Rechte prüft weiter der Server über `GET /api/inspections?hiveId=`.
- CSP und Härtung: keine Änderung an `index.html`, Vite-Konfiguration, Headern oder Go-Code; Farben nur über Token-Klassen.
- DSGVO: keine neue Datenart, nichts Neues in Logs, kein KI-Aufruf.
Urteil: OK
