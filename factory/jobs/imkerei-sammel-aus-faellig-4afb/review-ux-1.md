# UX-Review Runde 1
## Befunde
1. [niedrig] `planning.tsx` – Der zugängliche Name des Knopfs weicht vom Beispiel der Spec ab („Sammel-Durchsicht starten mit den Völkern unter ‚Heute‘“ statt „Sammel-Durchsicht mit den Völkern unter ‚Heute‘ starten“). Die Begründung (WCAG 2.5.3, Name beginnt mit sichtbarem Text, Modul-Konvention) ist nachvollziehbar und die Gruppe wird weiterhin genannt → kein Änderungsbedarf, nur zur Kenntnis.
2. [niedrig] `batch-new.tsx` – Der Hinweis `batch.preselectedDue` steht unter der Liste, nicht direkt neben der Auswahl; bei vielen Völkern könnte er beim Scrollen aus dem Blick geraten. Da er zusätzlich per `aria-describedby` an das Fieldset gebunden ist, wird er auch vorgelesen bleibt. Kein Handlungsbedarf.

## Prüfung im Einzelnen
- **Knopf an der Gruppe:** Erscheint korrekt nur bei `overdue`/`today`, nicht bei `upcoming`, nicht auf der Volk-Seite (`PlannedInspections`/`OfflinePlanned` unverändert). Sichtbarer Text „Sammel-Durchsicht starten“ ist kurz und verständlich, Icon `ClipboardList` passend. Mindestens 48 px durch `Button`-Standardgröße (`min-h-12`) erfüllt, kein separater Fehler im Browserbericht für den neuen Knopf.
- **Layout bei 360 px:** Überschrift und Knopf stehen in `flex flex-wrap`, der Screenshot (`09-vorauswahl-der-falligen-volker.png`, mobil) sowie `08-stand-sammel-durchsicht-an-heute.png` zeigen eine saubere, verständliche Darstellung ohne Überlappung.
- **Vorauswahl:** Screenshot bestätigt genau das in AK 1/6 geforderte Verhalten – Volk 1 (fällig) angekreuzt, Volk 2 nicht, Hinweistext sichtbar und klar formuliert („Vorausgewählt sind die fälligen Völker. Du kannst die Auswahl ändern.“). Text ist freundlich, ohne Fachjargon, sagt klar was zu tun ist.
- **Ohne Netz:** Knopf erscheint nur mit frischen Schnappschüssen (`useOfflineBatchReady`), kein toter Link möglich. Im Offline-Screenshot (`08-ohne-netz-ubersicht-mit-sammel-durchsicht.png`) ist der Ablauf nachvollziehbar, Warteschlange/Chip wird wie beim bestehenden Muster gehandhabt.
- **Rechte:** Knopf nur bei `canEdit`; laut Tests bei VIEWER kein Knopf, direkter Aufruf zeigt weiter `ForbiddenPage` – konsistent mit dem Rest der Oberfläche, keine neue Fehlermeldung nötig.
- **Texte/i18n:** Neue Schlüssel (`planning.batchStart`, `planning.batchFromGroup`, `batch.preselectedDue`) sind in de und en vorhanden, klar und ohne feste Farben im Markup.
- **Zustände:** Leer (keine fälligen Völker → kein Knopf, da Gruppe dann leer), ohne Rechte (kein Knopf), ohne Netz ohne Schnappschuss (kein Knopf), mit Netz (immer da) – alle in Spec/Build/Tests abgedeckt und durch Browserbericht (grün, 0 Befunde, axe ohne Fehler) bestätigt.
- **Assistent/Später/Jetzt nicht:** Nicht einschlägig – kein neuer Assistent, „Abbrechen“ bleibt der bestehende Rückweg, wie in der Spec vorgesehen.
- **CLI:** Nicht betroffen, reine Oberflächenänderung.

Urteil: OK
