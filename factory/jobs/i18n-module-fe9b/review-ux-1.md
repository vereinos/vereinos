# UX-Review Runde 1
Nicht betroffen.

Die Änderung betrifft nur die technische Infrastruktur der Übersetzungen (gemeinsame Spracherkennung in `web/ui/src/lib/languages.ts`, Nachlade-/Rückfall-Logik in `web/chat`, `web/imkerei`, `web/topbar`, Platzhalter-Dateien, Prüfskript, CONTRIBUTING-Tabelle, Architektur-Doku). Die für Menschen sichtbaren deutschen und englischen Texte bleiben inhaltlich unverändert; lediglich die Platzhalter-Syntax wechselt intern von `{x}` zu `{{x}}`, was in der angezeigten Oberfläche nicht sichtbar ist. Es gibt keinen neuen Assistenten-Schritt, keine neue CLI-Ausgabe und keine neuen Bildschirm-Zustände – Oberfläche und Abläufe für Vorstände, Kassierer und Mitglieder sind unverändert.

Urteil: OK
