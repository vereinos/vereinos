# UX-Review Runde 1

## Befunde
1. [niedrig] `web/app/src/locales/de.json` `settings.admin.guests.hint` – „schalte Gäste erst ein, wenn du das nicht brauchst“ ist für ehrenamtliche Vorstände doppelt verneint und schwer zu lesen (was ist „das“?). → Klarer z. B.: „Auskunft und Löschung je Gastkonto durch die Verwaltung kommen erst später. Schalte Gäste erst ein, wenn du vorerst ohne das auskommst.“
2. [niedrig] `components/guest-access.tsx` „Passkey hinzufügen“ öffnet direkt `AddPasskeyDialog` ohne die kurze Erklärung, die der Passkey-Assistent nach „Annehmen“ zeigt (`guests.passkey.intro`). Für wiederkehrende Gäste nach Wochen ist der Grund „wofür das gut ist“ dann nicht mehr präsent. → Vor dem Dialog denselben Einleitungssatz zeigen wie im Assistenten, kostet nur eine Zeile.
3. [niedrig] `components/share-link.tsx`/`helpers.share.text.invite` – der Teilen-Text „Einladung zum Mithelfen. Tippe auf den Link und dann auf „Annehmen“.“ nennt nicht, für welchen Verein/wen das ist; bei WhatsApp-Vorschau ohne Kontext könnte der Empfänger zögern, auf einen fremden Link zu tippen. → Vereinsname oder Gastgebername in den Teilen-Text aufnehmen (z. B. „Einladung von {{host}} zum Mithelfen bei {{club}}.“), falls das API-seitig schon verfügbar ist.

Ansonsten vorbildlich für die Zielgruppe umgesetzt:
- Ablauf Gast: Link → ggf. „Im Browser öffnen“ → Name + Datenschutzhinweis (kurz, ausklappbar) → „Annehmen“ (48 px, volle Breite) → optional Passkey mit „Später“/„Jetzt nicht“ → Warteseite. Genau zwei Eingaben wie gefordert.
- Mitglied lädt Helfer: Assistent mit Erklärung → optionaler Notiz → Reauth → Link, danach „Teilen“ (System-Sheet, WhatsApp/SMS) als Hauptknopf, „Kopieren“ als Rückfall, QR für Begegnung am Tisch – genau das Signal/Nextcloud-Muster aus der Spec.
- Messenger-Browser-Hinweis (`guest-accept.tsx` `InAppCard`) ist konkret und bebildert mit Schritt 1–3, inkl. Rückfall „Link kopieren“ und „Trotzdem hier weiter“.
- Datenschutzhinweis vor „Annehmen“: Zweck, Daten inkl. Gerätename, Fristen, Weitergabe an Module, Mindestalter 16, Link zur Kurzfassung – Kurzfassung sichtbar, Rest ausklappbar, wie verlangt.
- Fehlertexte sagen durchgängig, was zu tun ist („bitte deinen Gastgeber um einen neuen Link“, „Bitte prüfe das Netz …“), keine Fachbegriffe, du-Form.
- „Zugang zurücksetzen“/„Zugang beenden“/„Gastgeber verlassen (letzter)“ erklären die Folgen vor der Bestätigung (abgemeldet, Passkeys gelöscht, Sperre + Löschung nach 7 Tagen) – Rückfrage statt versehentlichem Rückgängig ist hier richtig, weil die Aktion selbst nicht rückholbar ist.
- Zustände leer/lädt/Fehler/ohne Rechte/ohne Schalter sind an allen geprüften Stellen (Meine Helfer, Mein Gastzugang, Warteseite, Passkeys) vorhanden, mit „Erneut versuchen“ wo sinnvoll.
- Texte durchgängig über i18n (de/en), gleiche Begriffe wie in Hilfe (`docs/hilfe/{de,en}/gaeste.md`) und Kerntexten (`recover.go`, `guests.notify.passkey.text`, `gaeste.md`) – „Meine Helfer“/„Mein Gastzugang“ stimmen überall.
- CLI ist von dieser Änderung nicht betroffen (reine Oberfläche + kleine Kern-Textanpassungen).

Urteil: OK

