# Push: Fassung der Einwilligung je Gerät, erneute Zustimmung bei alter Fassung

## Ziel
Seit der Entscheidung vom 2026-11-04 stützt sich Push über Apple und Mozilla auf die ausdrückliche Einwilligung (Art. 49 Abs. 1 lit. a DSGVO). Geräte, die vorher eingeschaltet wurden, haben diesen Text nie gesehen, und der Kern kann nicht belegen, welcher Fassung ein Gerät wann zugestimmt hat (Art. 7 Abs. 1). Danach speichert der Kern Fassung und Zeitpunkt je Gerät, sendet nur an Geräte mit aktueller Fassung, und die App fragt bei älterer Fassung mit dem überarbeiteten Dialog erneut.

## Umfang
**Gewählte Variante: Fassung serverseitig speichern und Versand sperren, App zeigt den Dialog erneut.** Begründung: Abos löschen würde Push still abschalten. Bei erteilter Browser-Erlaubnis (`granted`) erscheint `PushHint` nicht, die Person würde also nie neu gefragt. Außerdem müsste jede künftige Textänderung eine eigene Lösch-Migration bekommen. Eine Fassungsnummer deckt auch künftige Änderungen ab (Konstante erhöhen). Weil der Kern den Versand sperrt, geht ohne gültige Einwilligung nichts an einen Dienst, auch wenn die App nie wieder geöffnet wird.

- **Migration `core/internal/store/migrations/0031_push_consent.sql`:** `push_subscriptions` erhält `consent_version INTEGER NOT NULL DEFAULT 0 CHECK (consent_version >= 0)` und `consent_at TEXT NOT NULL` (RFC 3339, gleicher GLOB wie die anderen Zeitspalten). Bestehende Zeilen bekommen Fassung 0 („vor der ausdrücklichen Einwilligung“) und `consent_at = created_at`. In SQLite geht das je nach Bedarf über `ALTER TABLE … ADD COLUMN` mit Default und ein anschließendes `UPDATE`. Ist für `consent_at` ein `NOT NULL` ohne Default nötig, wird die Tabelle neu aufgebaut, mit Fremdschlüssel, Index und `push_queue`-Bezug wie in 0025.
- **`core/internal/push`:**
  - Neue Konstante `ConsentVersion = 1`, die Fassung des Dialogtexts dieses Jobs. Der Kommentar verweist auf die i18n-Schlüssel, die sie abdeckt.
  - `Subscription` erhält `ConsentVersion int`. `Subscribe` (POST `devices` ohne `replaces`) verlangt `consentVersion == ConsentVersion`, sonst `ValidationError{"consentVersion": "outdated"}` → 400. Bei Neuanlage, Kontowechsel und erneutem POST desselben Endpunkts setzt es `consent_version` und `consent_at = now`.
  - `Renew` (pushsubscriptionchange) und `Confirm` übernehmen die gespeicherte Fassung unverändert.
  - `Confirm` (PUT `devices/{id}`) bei `consent_version < ConsentVersion`: keine Änderung, auch nicht an `last_seen_at`. Rückgabe ist der neue Fehler `ErrConsentOutdated` → **409** `{"error":"consent_outdated"}`. Das Gerät bleibt bestehen, und die tägliche Bereinigung löscht es nach 180 Tagen, wenn nie neu zugestimmt wird.
  - Der Versand (`sender.go`, Einreihen über `push_subscriptions WHERE account_id = ?`) reiht nur Geräte mit `consent_version = ConsentVersion` ein. Ebenso verwirft `next`/Zustellung Einträge für Geräte mit veralteter Fassung, falls noch welche warten.
  - `GET devices`: je Gerät `consentAt` und `consentCurrent` (bool), damit die Liste „Zustimmung nötig“ zeigen kann.
  - Auskunft `core/push.json` (`export.go`): Fassung und Zeitpunkt der Einwilligung je Gerät.
- **`core/internal/records`:** Die Datenart „Gerät“ des Kerns nennt zusätzlich „Fassung und Zeitpunkt der Einwilligung (Nachweis nach Art. 7 Abs. 1)“. Die Frist ist dieselbe wie beim Gerät. Annahme: Mit dem Gerät geht auch der Nachweis, eine Aufbewahrung über den Widerruf hinaus erfolgt nicht (Datensparsamkeit, Verarbeitung endet damit).
- **`web/app/src/lib/push.ts`:** Neue Konstante `PUSH_CONSENT_VERSION = 1`, die `report` als `consentVersion` mitsendet. `syncPush` gibt `'consent'` zurück, wenn PUT mit 409 antwortet, und lässt Browser-Abo und `DEVICE_KEY` dann bestehen. Neue Funktion `declineConsent()` meldet das Gerät am Kern ab (DELETE) und kündigt das Browser-Abo.
- **`web/app/src/components/push.tsx`:**
  - `usePushSync` öffnet bei `'consent'` einmal je App-Start den `PushConsentDialog` (in `app-shell.tsx` gerendert) mit Variante `renew`. Diese hat einen zusätzlichen Einleitungssatz („Wir haben den Hinweis zu Mitteilungen ergänzt. Bitte stimme erneut zu, sonst bekommt dieses Gerät keine Mitteilungen mehr.“).
  - „Erlauben“ ruft wie bisher `enablePush` auf. Bei erteilter Erlaubnis kommt keine Browser-Nachfrage, aber ein POST mit neuer Fassung.
  - „Jetzt nicht“ ruft `declineConsent()` auf und merkt sich `notNow`. „Später“ (Schließen, Esc) ändert nichts, der Dialog kommt beim nächsten Start wieder, und bis dahin sendet der Kern nicht.
  - `PushDevices` zeigt bei Geräten mit `consentCurrent=false` den Hinweis „Zustimmung nötig“. Beim eigenen Gerät gibt es dazu den Knopf „Zustimmen“, der den Dialog öffnet.
- **Dialogtexte (i18n de + en, `web/app/src/locales/*.json`):**
  - `notifications.push.dialog.service` wird ergänzt, z. B. de: „… Für Apple und Mozilla hat die EU dort kein gleichwertiges Datenschutzniveau festgestellt, und es gibt auch keine anderen Garantien, etwa Verträge. Der Dienst sieht eine Kennung deines Geräts und wann eine Mitteilung kommt; US-Behörden können darauf zugreifen. Den Inhalt kann er nicht lesen: Er ist Ende-zu-Ende verschlüsselt.“
  - Der Einwilligungssatz wird zum eigenen Schlüssel `dialog.consent`: „Mit „{{button}}“ willigst du in diese Übermittlung ein.“ `{{button}}` ist die Beschriftung des Hauptknopfs, also „Erlauben“ oder „Noch einmal versuchen“. Dasselbe gilt für `dialog.browser` („Nach „{{button}}“ fragt …“).
  - Neu sind außerdem `dialog.renewIntro`, `push.consentNeeded` und `push.consentAgain`.
- **Doku:** `docs/datenschutz/push.md` bekommt Datenart, Fassung/Nachweis, Versandsperre, erneute Zustimmung und den neuen Dialoginhalt. Ein Satz in `docs/benachrichtigungen.md#push` beschreibt die erneute Zustimmung.

## Nicht im Umfang
- Kein Prüfprotokoll-Eintrag für Zustimmung oder Ablehnung (bleibt persönliche Einstellung, wie bisher).
- Keine Speicherung des Dialogtexts selbst in der Datenbank: Die Fassungsnummer verweist auf den Text im Repository (Git-Historie).
- Keine Unterscheidung nach Push-Dienst. Die Sperre gilt für alle Hosts, weil die Einwilligung nach Art. 6 Abs. 1 lit. a ohnehin je Gerät gilt.
- Keine Änderung an `PushHint`.

## Akzeptanzkriterien
1. Migration 0031 läuft auf einer Datenbank mit bestehenden Geräten. Danach haben alle `consent_version = 0` und `consent_at = created_at`. Der Test steht in `store`/`push`.
2. POST `devices` mit `consentVersion: 1` speichert Fassung 1 und `consent_at` gleich der Testuhr. Ohne `consentVersion` oder mit `0` folgt 400 mit `fields.consentVersion = "outdated"` (tabellengetriebener Test).
3. PUT `devices/{id}` für ein Gerät mit Fassung 0 ergibt 409 `consent_outdated`, und `last_seen_at` bleibt unverändert. Für Fassung 1 kommt wie bisher 204.
4. Eine Benachrichtigung für ein Konto mit einem Gerät der Fassung 0 und einem der Fassung 1 reiht nur das Gerät der Fassung 1 ein (Test in `sender_test.go`).
5. Ein Renew mit `replaces` behält die gespeicherte Fassung und den gespeicherten Zeitpunkt.
6. `GET devices` liefert `consentAt` und `consentCurrent`. `core/push.json` enthält Fassung und Zeitpunkt. Der Endpunkt erscheint weiterhin nirgends.
7. vitest: Antwortet PUT beim App-Start mit 409, erscheint `PushConsentDialog` mit `renewIntro`. „Erlauben“ sendet POST mit `consentVersion: 1`. „Jetzt nicht“ ruft DELETE auf und kündigt das Browser-Abo. Schließen ruft keine API auf.
8. vitest: Im Zustand `denied`/`error` lautet der Einwilligungssatz „Mit „Noch einmal versuchen“ …“, sonst „Mit „Erlauben“ …“.
9. Die i18n-Tests sind grün (alle neuen Schlüssel in de und en). `records`-Test: Die Datenart nennt Fassung und Zeitpunkt.
10. `./scripts/check` ist grün. `./scripts/browsercheck --core` zeigt den Dialog ohne axe-Befund bei 360 px.

## Sicherheit & Datenschutz
- Neue Daten sind nur Fassungsnummer und Zeitpunkt je Gerät. Sie hängen am Gerät, haben die gleiche Frist und werden mit dem Konto gelöscht (CASCADE). Sie stehen nicht in Logs.
- Ohne aktuelle Fassung erfolgt keine Übermittlung an einen Push-Dienst. Die Sperre liegt im Kern, nicht nur in der App.
- `consentVersion` vom Client ist kein Nachweis für sich: Der Kern akzeptiert nur die eigene aktuelle Fassung, sodass ein veraltetes App-Bundle keine neue Fassung bestätigen kann.
- Rechte: unverändert, nur das eigene Konto (Session, gleiche Herkunft).

## Bedienung
- Ein Dialog statt eines Assistenten: „Erlauben“ ist der Hauptknopf, „Jetzt nicht“ meldet das Gerät ab, und Schließen oder Esc entspricht „Später“ (erneute Frage beim nächsten Start).
- Die Texte sind kurz und laienverständlich, über i18n (de + en), ohne Paragrafen. Der Hinweis bleibt per `aria-describedby` am Hauptknopf.

## Später
- Fassung 0 bei Geräten, die seit 2026-11-04 schon den Art.-49-Text gesehen haben, gesondert anerkennen. Das geschieht bewusst nicht, weil der Text jetzt ohnehin erweitert wird.
