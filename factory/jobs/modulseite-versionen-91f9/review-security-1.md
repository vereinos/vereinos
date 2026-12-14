# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Umfang: nur Oberfläche (`web/app`), keine Änderung an Kern, API, Migrationen, Modulgrenzen oder Containern; keine neuen Abhängigkeiten (Lieferkette unverändert).
- Zugriff: Update-Hinweis und Badge hängen weiter an den bisherigen Angebotsdaten (nur mit `core.modules.manage` berechnet); die Version auf der Karte stammt aus schon geladenem `ModuleInfo.version`, die die Detailseite bereits zeigt. Serverseitige Rechteprüfung unverändert, die Oberfläche öffnet keinen neuen Abruf.
- Eingaben/Injection: `m.version` (kommt aus dem Manifest, bei Fremdmodulen nicht vertrauenswürdig) und `p.offer` laufen über `t()` mit `escapeValue: false` in React-Textknoten, React escaped sie; kein `dangerouslySetInnerHTML`, kein `Trans`, keine Attribute oder URLs aus diesen Werten. Badge zeigt nur die lokal gezählte Zahl `due`.
- Zustand „Jetzt nicht“/Sperrgrund (`updateLock`, `aria-disabled`) unverändert; die Schaltfläche ändert nur die Variante.
- DSGVO: keine neuen Daten, keine personenbezogenen Daten, keine Logs.
- Locales: `modules.tabs.updatesDot` aus de/en entfernt, in keiner anderen Datei mehr verwendet; neuer Schlüssel `modules.hint.update` ohne HTML.
- Härtung: keine Inline-Styles oder -Skripte, CSP unberührt (Browsercheck laut build.md ohne CSP-Befund).
Urteil: OK
