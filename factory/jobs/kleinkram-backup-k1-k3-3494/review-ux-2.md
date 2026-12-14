# UX-Review Runde 2
## Befunde
1. [niedrig] Hilfe backup-ausser-haus de/en, `address_refused` – Wer bisher über einen SSH-Tunnel auf `https://127.0.0.1:…` gesichert hat, versteht „zeigt auf den Server selbst“ meist (127.0.0.1 ist der Server), erfährt aber nicht, was stattdessen geht. → Ein Satz: „Ein Tunnel auf diesen Server (127.0.0.1) wird nicht mehr angenommen. Nimm die Adresse des Speichers im Vereinsnetz oder per VPN.“ (en analog)
2. [niedrig] Statustext `address_refused` (de/en, Zeile ~4589) – „Richte die Kopie mit der Adresse des Speichers neu ein“ passt, nennt aber nicht, dass ein bisher laufender Tunnel nach dem Update nachts scheitert. → Optional: Hinweis in den Release-Notes/Umstiegstext.
3. [niedrig] CLI-Hinweis `address_refused` – „link-local or multicast“ ist Fachjargon; Hinweis ist englisch, aber für Admins am Terminal vertretbar und nennt die Lösung (Adresse des Speichers, NAS im lokalen Netz). → Statt „link-local or multicast“ besser „a local or internal address“; Begriff „Speicher/storage“ wie in der Oberfläche beibehalten.
4. [OK] Hilfe-Text ist jetzt für Test, `setup` und Lauf richtig (nicht mehr „nur beim Test“); de/en sind inhaltsgleich.
5. [OK] Passwort-Hinweis nach „Später“ nur mit eingegebenem Passwort: weniger Verwirrung, „Später“ bleibt folgenlos.
6. [OK] Schritt Schlüssel: Satz `backup.setup.key.next` ist klar und kurz, über i18n (de+en); „gilt als gesichert“ sagt, warum die 4 Zeichen nötig sind. Discard-Text und „wegwerfen/delete … sie passen nicht mehr“ sind freundlich und ohne Jargon; „(englisch)“ beim Zitat hilft.
7. [OK] `docs/backup.md`, `docs/datenschutz/backup.md`: technisch, für Admins, passend; LXC-Hinweis ist nützlich.

Keine hohen oder mittleren Befunde.
Urteil: OK
