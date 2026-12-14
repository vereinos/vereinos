# UX-Review Runde 1

Diese Änderung ist ein internes Refactoring der Offline-Warteschlange (ein zentraler Schreibzugang `withOwnQueue` statt vieler Einzelprüfungen). Laut Spec ändert sich an der Oberfläche nichts Neues; sichtbar wird nur, dass fremde Einträge keine Marken/Sperren mehr erzeugen. Trotzdem aus Sicht der Imkerin am Stand geprüft, da Verhalten bei fremden Einträgen und Fehlermeldung betroffen sind.

## Befunde

1. [niedrig] `components/states.tsx` (`SaveError`) – Die Meldung für `ForeignQueueError` nutzt den vorhandenen Schlüssel `inspection.offline.foreign` ("Die Einträge auf diesem Gerät gehören zu einem anderen Konto. Deine Änderung wurde nicht gespeichert. Mehr dazu in der Warteschlange."). Text ist klar, sagt was passiert ist und verweist auf die Warteschlange als nächsten Schritt – kein Fachjargon, de/en vorhanden. Kein Handlungsbedarf, nur als Bestätigung vermerkt.
2. [niedrig] `pages/inspection-form.tsx` – `lockedDelete`/`lockedNew`/`lockedPlan` lesen jetzt `useOwnEntries()` statt ungefiltert `entries`; dadurch sperrt ein fremder wartender Löscheintrag das Formular nicht mehr und zeigt keine Marke „wird gelöscht“ – genau das von der Spec geforderte, für die Imkerin sinnvolle Verhalten (sie sieht nichts von einer fremden, nicht abgeschlossenen Aktion und wird nicht grundlos blockiert).
3. [niedrig] README-Hinweis „Ohne Netz starten“ – Der im `build.md` dokumentierte Grenzfall (Tab ohne Netz gestartet arbeitet vorübergehend für das Konto aus `meta`, sendet aber nichts) ist nachvollziehbar und zum bestehenden Verhalten (`offlineMe`) konsistent; die Imkerin sieht in diesem Fall weiterhin ihre eigenen, noch nicht gesendeten Einträge statt einer verwirrenden „fremdes Konto“-Meldung direkt beim Start ohne Netz. Keine neue Textarbeit nötig, da keine neuen i18n-Schlüssel eingeführt wurden.
4. [niedrig] Browserbericht (`WT/.cache/browsercheck/20261103T155005Z/report.md`) – alle drei Abläufe (am-stand, bearbeiten-offline, behandlungen) in allen vier Projekten (Desktop/Mobil, hell/dunkel) grün, 0 Befunde; axe, Konsole, CSP, Layout ohne Probleme. Bestätigt, dass sich an Zuständen (leer/lädt/Fehler/ohne Rechte) nichts Unerwartetes geändert hat.

Keine Fachjargon-Begriffe in sichtbaren Texten, kein neuer Assistent/kein neuer Dialog nötig (Spec: „Keine neue Oberfläche“), CLI nicht betroffen. Die Änderung schließt nur bisher ungeprüfte Schreibwege (`sendAgain`, `sendOver`, `discard`, `replaceOrAdd`) für fremde Einträge – aus Nutzersicht eine Verbesserung (keine versehentliche Anzeige/Sendung fremder Daten), ohne neue Bedienschritte.

Urteil: OK
