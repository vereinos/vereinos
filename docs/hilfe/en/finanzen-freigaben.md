# Approvals

With **four eyes**, a reversal in the [club treasury](/hilfe/finanzen#storno), a [year-end closing](/hilfe/finanzen-abschluss), opening and closing an [event cash box](/hilfe/finanzen-festkasse), five changes of accounts and switching the principle off itself take effect only once a second person confirms them. Until then it is an **approval**: nothing changes yet. The principle is switched on under **Set up** ([four eyes](/hilfe/finanzen-einrichten#vier-augen)). What exactly is covered and what is not is listed under [What is under four eyes?](#umfang)

How to get there: as soon as something is open, the **cash book** says "… approvals are waiting …" at the top, with the link **To the approvals**. An entry with an open approval is marked "Reversal waiting for approval", and instead of "Reverse" it has **To the approval**. Everyone sees the approvals they may decide and their own; sub cash boxes only reversals on their own accounts.

| Approval | Requested by whoever has … | Confirmed or declined by whoever has … |
| --- | --- | --- |
| Reversal | **Book** | **Book** or **Confirm** |
| Switch off four eyes | **Set up the treasury** | **Confirm** or **Set up the treasury** (not **Book** alone) |
| Year-end closing | **Close** | **Close** or **Confirm** |
| Open an event cash box, close a cash box | **Set up the treasury** and **Book** | **Confirm**, or **Set up the treasury** and **Book** together (not **Book** alone) |
| Change of an account (see below) | **Set up the treasury** | **Confirm** or **Set up the treasury** (not **Book** alone) |

## What is under four eyes? {#umfang}

- **Needs a second person:** reversal, year-end closing, opening an event cash box and closing a cash box, switching the principle off, and these five changes of accounts: creating an account (bank account or cash box), deactivating an account, changing the cash mode, assigning roles of a sub cash box and setting the opening balance by hand.
- **Takes effect at once, without a second person:** entries, counts including a cash difference, name, area and IBAN digits of an account, reactivating an account, categories, cost centres, the budget and the other settings – the role for notifications too.

## Requesting {#beantragen}

When the principle is on, the reversal dialog says: "A second person has to confirm the reversal within 7 days …" You enter day and reason as usual and tap **Request reversal**. The cash book then reports "Reversal of … requested" with a link to the approvals and says who learns of it ([Who is told?](#bescheid)). Per entry (per pair for a transfer) at most one request waits.

The same goes for **switching off** under Set up ("Switching off requested – waiting for approval") and for the **year-end closing** ("Closing of … requested – waiting for approval"; the year stays open until it is confirmed). Likewise **open event cash box** and **close cash box** ("… requested – waiting for approval"; until then the new box does not exist and the old one stays open). Under **Setup → Accounts** the buttons are then called **Request account**, **Request deactivation**, **Request cash mode**, **Request roles** and **Request opening balance**; if you change name, area or IBAN digits at the same time, the treasury saves them at once and requests only the cash mode. Per year, code, box, account and for switching off at most one request waits.

## Who is told? {#bescheid}

The **role for notifications** (Set up → Settings, default Board) gets a notification "Approval waiting" in VereinOS when something is requested: that, and until when, something waits, for a closing the year – no names, amounts or reasons. Tapping it opens the approvals. The treasury then says: "Whoever has the role for notifications gets a message." **Tip:** choose a role whose members may confirm. Any account can switch the kind "Approval waiting" off in its settings.

If the message did not get through, the treasury says: "Tell them – they get no message." Then tell the second person yourself; they see the request as soon as they open the cash book or the approvals. If the sentence stays, usually a step after the update to 2026.11.51 is missing – for the **administration**: an update under **Administration → Modules** asks for consent to the new kind; agree. Whoever registered the module on the command line runs `vos-core oidc-client set --manifest …` again (see the README of the club treasury).

## Deciding {#entscheiden}

Each card shows when it was requested and until when the approval runs. A **reversal** shows the entry (document number, account, amount, day, text), the **day of the reversal** and the **reason**. **Closing of {year}** names the number of bank statements and carry corrections; the dialog shows every amount and reason. **Open event cash box {code}** names name, area, source and amount of the change money and the day, **Close cash box {code}** the target account, the day of the count and the balance. **Account {code}: {field}** shows "before → after" (roles with names, amounts in euro, the balance for a deactivation). If the page does not know an approval, it shows **Unknown approval** with its code and without "Confirm".

- **Your own request** is marked "Requested by you". Another person has to confirm it; you can only **Withdraw** it.
- **Someone else's request**: with the fitting right (table above) you tap **Confirm** or **Decline**. The dialog shows once more exactly what happens. Once confirmed it takes effect at once, in the name of the person who requested it.
- Without the right, the card says who decides. A **sub cash box** alone never decides.

If something changed in the meantime – someone else decided, the approval expired or its content no longer matches – the treasury changes nothing, reloads the list and says what happened. If the approval cannot be carried out when confirming (a reversal, say, because the day was counted; a closing because something was booked since the request), it stays open and the page names the reason. For a closing this mostly means: the second person **declines** and tells the requesting person, who checks the checklist and **makes a new request**. If a box was counted again or booked on after the request to close it, **the second person declines** or asks the requesting person to **withdraw the request, count again and request again**. If an account changed since the request (a new entry before deactivating, say), the same applies: decline or ask for a new request. If the requesting person notices a change themselves, they withdraw the request and make it again.

## States {#zustaende}

- **Waiting** – not decided yet.
- **Confirmed** – it happened: the reversal booked, the principle off, the year closed, the box opened or closed or the account changed.
- **Declined** – a second person declined, everything stays as it was.
- **Withdrawn** – the requesting person took the request back.
- **Expired** – after **7 days** without a decision the request lapses.

In the last three cases nothing happens; a new request is possible. **Done** lists the 20 newest, **Show more** shows 20 more each time. Approvals are deleted after **1 year**; the page names no one, only "Requested by you". Reasons (of a carry correction too) are free text – do **not name anyone** in them.

## Only one person may confirm? {#eine-person}

The treasury does not check whether there is a second person. If nobody but you may confirm, you cannot switch the principle off alone, and your requests expire after 7 days. This is on purpose: nobody can get around the control alone. The way: whoever manages roles in VereinOS (usually the administration) gives a role the right “Confirm approvals as the second person” (**Confirm** for short) under **Administration → Roles** and assigns it to a second account under **Administration → Accounts** ([Roles](/hilfe/rollen)). Then you request switching off, and the person with the second account confirms it under **Approvals**.
