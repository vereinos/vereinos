# UI-Review Runde 1
## Befunde
Nicht betroffen. Die einzige Änderung im Bereich der Oberfläche ist in `web/app/src/lib/publishers.ts:218`. Dort wird in `keyBlob` die Obergrenze von drei Feldern entfernt. Ein Kommentar im Schlüssel darf jetzt mehrere Wörter haben, Zeilenumbrüche werden weiter abgelehnt. Markup, CSS, Komponenten, Tokens und i18n-Texte bleiben unverändert. Im Assistenten „Anbieter hinzufügen“ ändert sich nur, welche Schlüssel angenommen werden. Layout, Fehlermeldungen und Bedienung bleiben gleich.

Urteil: OK
