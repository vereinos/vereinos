# Approvals

With **four eyes**, a reversal in the [club treasury](/hilfe/finanzen#storno), a [year-end closing](/hilfe/finanzen-abschluss) and switching the principle off itself take effect only once a second person confirms them. Until then it is an **approval**: nothing changes yet. The principle is switched on under **Set up** ([four eyes](/hilfe/finanzen-einrichten#vier-augen)). It does not yet hold for entries and accounts.

How to get there: as soon as something is open, the **cash book** says "… approvals are waiting …" at the top, with the link **To the approvals**. An entry with an open approval is marked "Reversal waiting for approval", and instead of "Reverse" it has **To the approval**. Everyone sees the approvals they may decide and their own; sub cash boxes only reversals on their own accounts.

| Approval | Requested by whoever has … | Confirmed or declined by whoever has … |
| --- | --- | --- |
| Reversal | **Book** | **Book** or **Confirm** |
| Switch off four eyes | **Set up the treasury** | **Confirm** or **Set up the treasury** (not **Book** alone) |
| Year-end closing | **Close** | **Close** or **Confirm** |

## Requesting {#beantragen}

When the principle is on, the reversal dialog says: "A second person has to confirm the reversal within 7 days …" You enter day and reason as usual and tap **Request reversal**. The cash book then reports "Reversal of … requested" with a link to the approvals. **Tell the second person** – they get no message yet and see the request only when they open the cash book or the approvals. Per entry (per pair for a transfer) at most one request waits.

The same goes for **switching off** under Set up ("Switching off requested – waiting for approval") and for the **year-end closing** ("Closing of … requested – waiting for approval"; the year stays open until it is confirmed). Per year and for switching off at most one request waits.

## Deciding {#entscheiden}

Each card shows when it was requested and until when the approval runs. A **reversal** shows the entry (document number, account, amount, day, text), the **day of the reversal** and the **reason**. **Closing of {year}** names the number of bank statements and carry corrections; the dialog shows every amount and reason. If the page does not know an approval, it shows **Unknown approval** with its code and without "Confirm".

- **Your own request** is marked "Requested by you". Another person has to confirm it; you can only **Withdraw** it.
- **Someone else's request**: with the fitting right (table above) you tap **Confirm** or **Decline**. The dialog shows once more exactly what happens. Once confirmed it takes effect at once, in the name of the person who requested it.
- Without the right, the card says who decides. A **sub cash box** alone never decides.

If something changed in the meantime – someone else decided, the approval expired or its content no longer matches – the treasury changes nothing, reloads the list and says what happened. If the approval cannot be carried out when confirming (a reversal, say, because the day was counted; a closing because something was booked since the request), it stays open and the page names the reason. For a closing this mostly means: **withdraw the request and make it again**.

## States {#zustaende}

- **Waiting** – not decided yet.
- **Confirmed** – it happened: the reversal booked, the principle off or the year closed.
- **Declined** – a second person declined, everything stays as it was.
- **Withdrawn** – the requesting person took the request back.
- **Expired** – after **7 days** without a decision the request lapses.

In the last three cases nothing happens; a new request is possible. **Done** lists the 20 newest, **Show more** shows 20 more each time. Approvals are deleted after **1 year**; the page names no one, only "Requested by you". Reasons (of a carry correction too) are free text – do **not name anyone** in them.

## Only one person may confirm? {#eine-person}

The treasury does not check whether there is a second person. If nobody but you may confirm, the principle can no longer be switched off, and requests expire after 7 days. The module has no way around it: the **administration** gives a second account the right **Confirm** in the core, and that account confirms.
