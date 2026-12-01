# Deciding suggestions

Every suggestion in the [ledger inbox](/hilfe/finanzen-eingangskorb) waits for a person. Whoever has the rights **Read** and **Book** may decide. With **Read** alone you see everything, but no buttons to decide.

The list shows the **open** suggestions first. At the top you filter by source, state, year and “only open conflicts”. The filters stand in the address, so reloading keeps them. **Load more** fetches the next suggestions. Tap a suggestion to open it.

The page of a suggestion shows what the source delivered: kind, day, amount, text, count, the hints on account, area and category, the document of the source and for bank entries only the key of the bank line.

## Booking {#buchen}

The form is filled in already: account, booking day, text, category and area come from the suggestion. Check them and change what does not fit. One line over the whole amount is always booked. The booking day may not lie before the day of the entry or ahead.

**Book** creates an ordinary entry in the cash book. Afterwards the ledger inbox shows its document number.

- **Year closed:** If the day lies in a closed year, the booking day is empty. Choose a day in an open year.
- **Day ahead:** Booking works from that day on.

Some suggestions the ledger inbox does not book. The page then says why and links the entry in the cash book:
- An earlier version of the same entry is booked already. Reverse that entry in the cash book first.
- The bank line is booked already.
- The suggestion is a reversal of the source.

Linking with an existing entry comes later. Until then you can ignore such suggestions.

## Double booking {#doppelbuchung}

If there is an entry with the same amount and direction up to three days around the day of the entry, the treasury asks before booking. The dialog names document number, account and day of each entry. If it really is something else, tap **Book anyway**. If it is the same payment, tap **Cancel** and ignore the suggestion as “booked by hand already”.

## Ignoring {#ignorieren}

**Ignore** files an open suggestion. You choose one of four fixed reasons:
- **booked by hand already**,
- **does not belong to this treasury**,
- **changes nothing**,
- **error of the source**.

There is no free text. You find ignored suggestions with the filter **Ignored**, there also every entry before the cutoff. Taking it back is not possible yet.

## Conflict {#konflikt}

If the source delivers an entry again later with other content under the same version, there is a **conflict**. The page shows only the fields that differ, for each field the stored and the newly delivered version. Until you decide, the suggestion is locked.

- **Keep the stored version:** What is stored applies. This works for booked suggestions too. The entry stays.
- **Ignore:** Only for open suggestions. The suggestion is filed with the reason “conflict”.

The differing version is never booked and stays as proof. If the source really changes something, it delivers a new version.

If a suggestion changed while you looked at it, the treasury does not decide. It loads the page anew and tells you. Check the new state and decide again.
