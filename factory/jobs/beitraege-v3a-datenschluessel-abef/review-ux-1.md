# UX-Review Runde 1
Geprüft: Texte im Diff main...HEAD (Fehlercode `data_key_changed` de/en, Supervisor-Meldung bei `install` ohne Kern, `sdk/datenschluessel.md`). Rest der Änderung ist Technik ohne Oberfläche.

## Befunde
1. [niedrig] web/app/src/locales/de.json + en.json, `data_key_changed` – Der Text sagt, was passiert ist (Schlüssel passt nicht, nichts geändert) und wer es klären muss. In kleinen Vereinen ist der Vereinsadmin oft selbst diese Person und hat dann keinen nächsten Schritt. „Datenschlüssel“ und „Kern“ sind Fachwörter → einen Satz mit der Abhilfe ergänzen, z. B. „Spiele das Backup des Kerns ein, das zum Schlüssel dieses Moduls gehört, oder wende dich an die Person, die den Server betreut.“ Mindestens auf diese Doku verweisen.
2. [niedrig] de.json `consent_required` – Der Halbsatz „die installierte Version bleibt, wie sie ist“ wurde in de entfernt, in en steht er noch. Unnötige Abweichung zwischen den Sprachen → angleichen (entweder beide kürzen oder beide behalten).
3. [niedrig] `needsCore` (core/internal/supervisor/datakey.go) – Die Meldung ist klar, nennt den Weg („Administration → Modules“) und sagt, dass nichts installiert wurde. Sie steht nur auf Englisch und nennt den Menüpunkt englisch; die deutsche Oberfläche heißt „Verwaltung → Module“. Für die CLI akzeptabel, wie die übrigen Meldungen; bei Gelegenheit gleiche Begriffe wie in der Oberfläche prüfen.
4. [niedrig] sdk/datenschluessel.md – Für Modulentwickler verständlich und vollständig (Anfordern, Dateien, Grenzen, Entfernen). Fehlt ein kurzer Hinweis, was ein Modul tun soll, wenn die Datei fehlt oder nicht 32 Byte hat (analog zur „unlesbar“-Regel bei `restored_at`) → einen Satz ergänzen (z. B. Start verweigern, klare Logmeldung).

Zustände: Fehlerfall ist als Auftragscode in der Oberfläche abgedeckt; keine neue Maske, kein Assistent betroffen.

Urteil: OK
