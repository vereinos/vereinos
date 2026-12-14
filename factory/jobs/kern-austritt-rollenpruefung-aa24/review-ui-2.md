# UI-Review Runde 2

Geprüfter Commit: 4534743 (core: no new role for an account whose member is leaving).
Oberflächen-Änderungen: je eine Zeile in `web/app/src/components/account-roles.tsx` und
`web/app/src/components/account-actions.tsx` (neue Fehlerfälle `400 principal=member_leaving`
bzw. `400 restore_roles=member_leaving`), dazu je zwei neue Schlüssel in `locales/de.json` und
`locales/en.json` sowie zugehörige Tests. Kein neues Markup, keine neue Komponente.

## Befunde

Keine. Beide neuen Fälle hängen sich in die vorhandene `failure()`-Fallunterscheidung ein und
geben wie die Nachbarfälle (`roles.error.unknownAccount`, `accounts.error.unlockLeft`, …) nur
`{ text: t(...) }` zurück. Die Anzeige läuft über den schon vorhandenen Fehlerbereich:

```
<div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
  {error?.text}
</div>
```

- **Fehlerbereich/aria-live:** unverändert wiederverwendet, keine neue DOM-Struktur, `aria-live="assertive"` greift wie bei allen anderen Fehlertexten dieser Komponenten.
- **Kein „Erneut versuchen“:** Beide neuen Zweige liefern kein `retry`, wie von der Spec gefordert (vitest prüft das in `account-roles.test.tsx` und `accounts.test.tsx` explizit über „nicht enthält ‚Erneut versuchen‘“).
- **Material 3 / Farben:** keine festen Farbwerte oder Inline-Styles; die Klasse `text-error` ist das schon bestehende Token aus dieser Datei, wird nicht neu eingeführt.
- **i18n:** beide Schlüssel (`accounts.error.unlockLeaving`, `roles.error.memberLeaving`) in de.json und en.json vorhanden, Struktur und Tonfall passen zu den Nachbarschlüsseln.
- **Responsiv/Hell-Dunkel/Lange Übersetzungen:** Der Fehlerbereich ist ein normaler fließender `div` ohne feste Breite/Höhe, wie die schon vorhandenen, teils längeren Fehlertexte in derselben Liste (z. B. `roles.error.forbidden`); die neuen Texte sind nicht länger als diese und brechen das Layout nicht anders als die bestehenden.
- **PWA:** keine externen Ressourcen, keine CDN-Schriften hinzugefügt.

Nicht Teil dieser Oberflächenprüfung (gehört zur Fachprüfung, nicht zur UI-Review): ob `member_leaving` die richtige Geschäftsregel ist oder ob die Meldung zu viel/zu wenig verrät – das deckt die Fachreview ab.

Urteil: OK
