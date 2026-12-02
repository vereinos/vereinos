# Linking and guided reversal

If a payment from the [ledger inbox](/hilfe/finanzen-eingangskorb) is already in the cash book, you link the suggestion with that entry instead of booking it again. If the source changed or reversed an entry that is booked already, the page of the suggestion leads step by step through reversal and new booking. Deciding needs the rights **Read** and **Book**; anyone with **Read** only sees steps and states without buttons.

## Linking {#verknuepfen}

The section **Booked already?** stands above the form “Book”. It appears for open suggestions without an open conflict. First comes an entry with the same bank line (“This bank line is booked already”), then similar entries up to three days around the day of the entry. Each card names document, account, day, amount and text and links the entry in the cash book.

Tap **Link with entry …** at the matching entry. The question first says what happens: nothing is booked, the suggestion counts as settled by this entry. If that was a mistake, you can [remove the link](#loesen) again. If nothing from the source is booked or linked yet, it reminds you that its [cutoff](/hilfe/finanzen-eingangskorb#stichtag) can only be changed until then.

The cash audit sees what was linked, and the audit log also holds every removed link.

Linking works in a closed year too, because it books nothing. If the entry no longer fits or belongs to another suggestion already, the page says so and loads the list anew. Then choose another entry, book or ignore the suggestion.

## Remove the link {#loesen}

If you linked a suggestion with the wrong entry, open it under **Linked** and tap the button in the section **Remove the link**. The question names the entry. After **Remove** the suggestion stands under **Open** again: you can book it, link it with another entry or ignore it.

Nothing is deleted: the entry stays as it is in the cash book and can be linked again, with this suggestion or another. Removing a link can also free the [cutoff](/hilfe/finanzen-eingangskorb#stichtag) of the source again: it can be changed as long as nothing from the source is booked or linked. A reversed booking still counts: then it stays fixed.

Instead of the button the page says why the link can no longer be removed. If the source has changed or reversed the entry meanwhile, a link leads to the new entry or to the reversal suggestion under **Open**. On its page steps lead on, as described below under [Changed entry](#geaendert) and [Reversal of the source](#storno).

If the fiscal year of the entry or of the booking is closed, its figures are fixed. Then correct by hand in the current year, for instance by booking a missing payment there. Before the cash audit the year can be [reopened](/hilfe/finanzen-abschluss#wiederoeffnen) with a second person.

## Searching {#suche}

If the entry is not in the list, tap **Search for another entry**. Only entries that fit the suggestion appear: same amount, matching direction, neither reversed nor a reversal, no transfer, not linked with any suggestion yet. That is why the amount is no search field.

The period from 30 days before to 60 days after the day of the entry is filled in; one year at most. In the field **Text or entry number** part of the entry text or number is enough. **Load more** shows further matches. If the search finds nothing, widen the period or book the suggestion.

## Changed entry {#geaendert}

If the source changed an entry that is booked already, the top says “The source changed a booked entry” with two steps:

1. **Reverse the entry:** the button opens the reversal of the cash book. The reason is filled in and can be changed.
2. **Book the new version:** once the reversal is booked, the form “Book” appears with the new version.

If the year of the entry is closed already, it can no longer be reversed. Then book the correction by hand in the open year and ignore the suggestion as “booked by hand already”.

## Reversal of the source {#storno}

If the source took back a booked payment, the top says “The source reversed a booked entry”. Step 1 reverses the entry as above. Then there are two reversals: the reversal in the cash book from step 1 cancels the first entry. In step 2 its card appears; link the reversal suggestion of the source with it, then it is settled – nothing is booked.

If nothing of the reversed entry is booked from the ledger inbox, there are no steps. If you booked the payment by hand, reverse it in the cash book and ignore the suggestion as “changes nothing”.

## Approval {#freigabe}

If [four eyes](/hilfe/finanzen-vier-augen) is on, the reversal is requested. Step 1 then shows “waiting for approval”. A second person with the right **Book** or **Confirm** confirms it under [Approvals](/hilfe/finanzen-freigaben) – not the one who requested it. Step 1 says whether they get a message or whether you tell them ([Who is told?](/hilfe/finanzen-freigaben#bescheid)); in the cash book “To the approvals” leads there. Then the page of the suggestion goes on with step 2.

If the approval expires or is rejected, step 1 is open again. **Later** leads back to the ledger inbox; your progress is kept, and next time the page goes on at the open step. If the suggestion does not fit at all, ignore it.
