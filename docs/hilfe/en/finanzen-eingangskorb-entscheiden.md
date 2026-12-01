# Deciding suggestions

Every suggestion in the [ledger inbox](/hilfe/finanzen-eingangskorb) waits for a person. Deciding needs the rights **Read** and **Book**. Anyone with **Read** only sees everything, but no buttons to decide.

The list shows the **open** suggestions first. At the top you filter by source, state, year and “only open conflicts”. The filters stand in the address; reloading keeps them. **Load more** fetches the next suggestions. Tap a suggestion to open it.

The page of a suggestion shows what the source delivered: kind, day, amount, text, count, the document of the source and, for bank bookings, only the key of the bank line. Under **Suggested by the source** stands what the module recommends for the booking: account, area and category. If the treasury does not know the category, it says so.

## Booking {#buchen}

The form is already filled in with the suggestion of the source: account, booking day, text, category and area. Check them and change what does not fit. A booking is always one line over the whole amount. The booking day must not be before the day of the entry and not in the future.

**Book** creates an ordinary entry in the cash book. Afterwards the ledger inbox shows its document number.

- **Year closed:** if the day lies in a closed year, the booking day is empty. Choose a day in an open year.
- **Day in the future:** booking works from that day on.

Some suggestions the ledger inbox does not book. The page then says why and what to do:
- The bank line or the payment is booked already: [link](/hilfe/finanzen-eingangskorb-verknuepfen#verknuepfen) it under **Booked already?**, or [search](/hilfe/finanzen-eingangskorb-verknuepfen#suche) for the entry.
- An earlier state of the same entry is booked already: the page leads through reversal and new booking ([changed entry](/hilfe/finanzen-eingangskorb-verknuepfen#geaendert)).
- The suggestion is a reversal of the source: the page leads through reversal and linking ([reversal of the source](/hilfe/finanzen-eingangskorb-verknuepfen#storno)).

## Double booking {#doppelbuchung}

If there is already an entry with the same amount and direction within three days of the day of the entry, the treasury asks before booking. The dialog names document number, account, day, amount and text of each entry and links it in the cash book. If it really is something else, tap **Book anyway**. If it is the same payment, tap **Cancel** and link the suggestion with the entry under **Booked already?** above ([linking](/hilfe/finanzen-eingangskorb-verknuepfen#verknuepfen)).

## Ignoring {#ignorieren}

**Ignore** files an open suggestion away. You choose one of four fixed reasons; none is preselected, and the button works only after the choice:
- **booked by hand already**,
- **does not belong to this treasury**,
- **changes nothing**,
- **error of the source**.

There is no free text. You find ignored suggestions with the filter **Ignored**, together with every entry before the cutoff. Ignoring can be taken back (below).

## Taking back {#zuruecknehmen}

If you ignored a suggestion by mistake, open it under **Ignored** and tap **Take back the ignore**. After a question it stands under **Open** again, and you can book it. That works for one year, as long as an ignored suggestion stays listed. For an ignored conflict, the conflict is open again afterwards too.

The page tells you when it does not work: the source delivered a newer state, reversed the entry, or its day lies before the cutoff. Entries “before the cutoff” you bring back with [Changing the cutoff](/hilfe/finanzen-eingangskorb#stichtag), as long as nothing from the source is booked or linked.

## Conflict {#konflikt}

If the source delivers an entry again with other content without marking it as a new state, a **conflict** arises. The page shows only the fields that differ, for each field the stored and the newly delivered content. Until you decide, the suggestion is locked.

- **Keep the stored state:** what is stored counts; afterwards you can book or ignore the suggestion. This also works for suggestions booked already. The entry stays.
- **Ignore:** only for open suggestions. The suggestion is not booked and stands under **Ignored** with the reason “conflict ignored”.

The differing content is never booked and stays as evidence. If the source really changes something, it delivers a new state.

If a suggestion changed while you looked at it, the treasury does not decide. It reloads the page and tells you. Then check the new state and decide again.

## Before closing the year {#jahresabschluss}

A year can only be [closed](/hilfe/finanzen-abschluss#pruefliste) once no suggestion and no conflict with a day in the year is open any more. The links at the check open the list filtered to the year: once the open suggestions, once the open conflicts, also on suggestions booked already. An entry can be in both lists. If a suggestion can neither be booked nor judged, ignore it with the fitting reason. That is allowed, stays traceable and can be [taken back](#zuruecknehmen) for one year. Decide an open [conflict](#konflikt) first. The point only checks what is in the ledger inbox already. If a source is disturbed, the check shows a hint; it does not lock the closing. Then fetch first before closing (see [Disturbances](/hilfe/finanzen-eingangskorb#stoerungen)), or entries from the year may be missing.
