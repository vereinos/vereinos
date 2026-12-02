# Approvals

With **four eyes**, some steps take effect only once a second person confirms them – which ones is listed under [What is under four eyes?](/hilfe/finanzen-vier-augen#umfang) Until then it is an **approval**: nothing changes yet. The principle is switched on under **Set up** ([four eyes](/hilfe/finanzen-einrichten#vier-augen)). **Tip:** set up accounts and opening balances first and switch the principle on afterwards ([order](/hilfe/finanzen-vier-augen#reihenfolge)). If nobody but you may confirm, see [only one person](/hilfe/finanzen-vier-augen#eine-person).

How to get there: as soon as something is open, the **cash book** says "… approvals are waiting …" at the top, with the link **To the approvals**. An entry with an open approval is marked "Reversal waiting for approval", and instead of "Reverse" it has **To the approval**. Everyone sees the approvals they may decide and their own; sub cash boxes only reversals and counts on their own accounts.

| Approval | Requested by whoever has … | Confirmed or declined by whoever has … |
| --- | --- | --- |
| Reversal | **Book** | **Book** or **Confirm** |
| Switch off four eyes | **Set up the treasury** | **Confirm** or **Set up the treasury** (not **Book** alone) |
| Year-end closing | **Close** | **Close** or **Confirm** |
| Open an event cash box, close a cash box | **Set up the treasury** and **Book** | **Confirm**, or **Set up the treasury** and **Book** together (not **Book** alone) |
| [Change of an account](/hilfe/finanzen-vier-augen#umfang) | **Set up the treasury** | **Confirm** or **Set up the treasury** (not **Book** alone) |
| [Count with a difference](/hilfe/finanzen-vier-augen#zaehlung) | **Book**, a sub cash box too | **Book** or **Confirm** (never a sub cash box) |

## Requesting {#beantragen}

When the principle is on, the dialog says at its top that a second person has to confirm within 7 days, and the button reads "Request …":

- **Reversal:** day and reason as usual, then **Request reversal**.
- **Switching off** (under Set up) and **year-end closing:** the year stays open until it is confirmed.
- **Open event cash box** and **close cash box:** until then the new box does not exist and the old one stays open. **Request count** (a difference of a box with single entries): until then the box counts as not counted.
- **Setup → Accounts:** **Request account**, **Request deactivation**, **Request to reactivate**, **Request cash mode**, **Request roles**, **Request opening balance**. If you change name, area or IBAN digits at the same time, the treasury saves them at once and requests only the cash mode.

The treasury then reports "… requested – waiting for approval" with a link to the approvals and says who learns of it ([Who is told?](#bescheid)). Per entry (per pair for a transfer), year, code, box, account and for switching off at most one request waits.

## Who is told? {#bescheid}

The **role for notifications** (Set up → Settings, default Board) gets a notification "Approval waiting" in VereinOS when something is requested: that, and until when, something waits, for a closing the year – no names, amounts or reasons. Tapping it opens the approvals. The treasury then says: "Whoever has the role for notifications gets a message." **Tip:** choose a role whose members may confirm. Any account can switch the kind "Approval waiting" off in its settings.

If the message did not get through, the treasury says: "Tell them – they get no message." Then tell the second person yourself; they see the request as soon as they open the cash book or the approvals. If the sentence stays, usually a step after the update to 2026.11.51 is missing – for the **administration**: an update under **Administration → Modules** asks for consent to the new kind; agree. Whoever registered the module on the command line runs `vos-core oidc-client set --manifest …` again (see the README of the club treasury).

## Deciding {#entscheiden}

Each card shows when it was requested, until when the approval runs and what changes:

- **Reversal:** the entry (document number, account, amount, day, text), **day of the reversal** and **reason**.
- **Closing of {year}:** the number of bank statements and carry corrections; the dialog shows every amount and reason.
- **Open event cash box {code}:** name, area, source and amount of the change money, day. **Close cash box {code}:** target account, day of the count, balance.
- **Cash box {code}: count with a difference:** day, counted, by the cash book, difference, reason, area and category; the dialog also shows the denominations.
- **Account {code}: {field}:** "before → after" (roles with names, amounts in euro, the balance for a deactivation or reactivation).
- **Unknown approval:** only its code, no "Confirm".

Who decides:

- **Your own request** is marked "Requested by you". Another person has to confirm it; you can only **Withdraw** it.
- **Someone else's request**: with the fitting right (table above) you tap **Confirm** or **Decline**. The dialog shows once more exactly what happens. Once confirmed it takes effect at once, in the name of the person who requested it.
- Without the right, the card says who decides. A **sub cash box** alone never decides. Deciding also needs the right to view the cash book ([Who may decide](/hilfe/finanzen-vier-augen#wer-entscheidet)).

If something changed in the meantime – someone else decided, the approval expired or its content no longer matches –, the treasury changes nothing, reloads the list and says what happened. If the approval cannot be carried out (a reversal on a counted day, a closing or a change of an account after a new entry, something booked on a box or the box counted again since a count was requested), it stays open and the page names the reason. The second person **declines** or asks the requesting person to **withdraw** the request and make it again – for a closing after a look at the checklist, for a box after a new count.

## States {#zustaende}

- **Waiting** – not decided yet.
- **Confirmed** – it happened: the reversal booked, the principle off, the year closed, the box opened or closed, the account changed or the count saved.
- **Declined** – a second person declined, everything stays as it was.
- **Withdrawn** – the requesting person took the request back.
- **Expired** – after **7 days** without a decision the request lapses.

In the last three cases nothing happens; a new request is possible. **Done** lists the 20 newest, **Show more** shows 20 more each time. Approvals are deleted after **1 year**; the page names no one, only "Requested by you". Reasons (of a carry correction too) are free text – do **not name anyone** in them.
