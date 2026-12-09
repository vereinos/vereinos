# Setting up the treasury

Under **Set up** in the menu of the [club treasury](/hilfe/finanzen) you prepare the treasury – only with the right **set up the treasury**. The order: a **fiscal year**, the **accounts** with their opening balance, the **categories** and, if you like, **cost centres**. Nothing is ever deleted; what is no longer needed you deactivate after a question.

## Wizard {#assistent}

The **setup wizard** takes you through everything in five steps: fiscal year, accounts with their opening balance, categories (cost centres are optional), settings and a summary of what is still missing. You reach it under **Set up** with “Setup wizard”, in the empty cash book with “Set up the treasury” and through the card in VereinOS. It starts at the first step still missing, or at the summary once everything is done. “Later” keeps your progress, “Not now” hides the card, “Finish” completes it – even if a step is still missing. If an account already has entries in the year, it says “booked, opening balance stays”.

## Fiscal year {#geschaeftsjahr}

A fiscal year is a calendar year; entries go only into open years. For the first you choose the year from which the treasury is kept here (2000 to today), after that always the next one is added, at most up to next year. Since a year is never deleted, the treasury asks first.

## Settings {#einstellungen}

**Small business** (§ 19 UStG) means: the club shows no VAT. The treasury has no VAT fields; if in doubt, ask a tax adviser. The **role for notifications** gets the state of the books every month (monthly anchor) and a message when an approval waits; enter the identifier of a role from the role management, empty means `vorstand`. When [four eyes](/hilfe/finanzen-vier-augen#umfang) is on, another role applies only once a second person confirms it; you save the answer about the small business at once, in the wizard too.

## Four eyes {#vier-augen}

Below the settings is the card **Four eyes** (only with the right **Set up the treasury**). When on, a reversal, a year-end closing, opening or closing an event cash box, a change of an account or switching off takes effect only once another person confirms it within 7 days ([approvals](/hilfe/finanzen-freigaben)). The card shows under **Who confirms what**: a reversal whoever has **Book** or **Confirm**; a year-end closing whoever has **Close** or **Confirm**; opening and closing an event cash box whoever has **Confirm**, or **Set up the treasury** and **Book** together; changes of an account and switching off whoever has **Confirm** or **Set up the treasury**. Changes of an account are: creating, deactivating or reactivating an account, changing the cash mode, assigning the sub cash box and setting the opening balance; you still save name, area and IBAN digits at once. What else takes effect at once (entries and counts, say) is listed under [What is under four eyes?](/hilfe/finanzen-vier-augen#umfang) When something is requested, the **role for notifications** gets a notification "Approval waiting"; choose a role whose members may confirm ([Who is told?](/hilfe/finanzen-freigaben#bescheid)). If it does not get through, the treasury says: "Tell them – they get no message."

**Before you switch it on:** best set up accounts, opening balances and sub cash boxes and choose the role for notifications first – once it is on, each of these steps becomes a request for a second person ([order](/hilfe/finanzen-vier-augen#reihenfolge)). You can still switch it on at any time. Afterwards nobody can switch it off alone, not even you. So first give at least one second person the right **Confirm** – with it they can approve everything; **Book** alone is enough only for reversals. This is done by whoever manages roles in VereinOS (usually the administration): give a role the right “Confirm approvals as the second person” under **Administration → Roles** and give the role to the second person on their page under **Administration → People** (see [Roles](/hilfe/rollen)). This is on purpose: nobody can get around the control alone ([only one person](/hilfe/finanzen-vier-augen#eine-person)). **Switch on** asks first and works only once you have ticked “I understand …”; then it takes effect at once. **Request switching off** reports “Switching off requested – waiting for approval”; until then this note stands at the top of the card instead of the button. Both are written to the audit log; open approvals stay when it is switched off.

## Accounts {#konten}

An account is a **current account** or a **cash box**. The **code** (e.g. `K1`) comes before every document number and, like the kind, cannot be changed later. For a cash box you choose how it is kept: **single records** (every income on its own, the usual case) or **open till** (with many small cash sales the takings of a day follow from the count in the evening). A **bar** is a cash box with an open till; how it is counted is under [Counting the cash](/hilfe/finanzen-zaehlen#tageslosung). An **event cash box** is opened and closed with buttons of its own, change money included: see [Event cash box](/hilfe/finanzen-festkasse). For a current account the last four digits of the IBAN are enough to recognise it. The **area** is only a suggestion for booking. A deactivated account is no longer offered when booking; its entries stay.

## Opening balance {#anfangsbestand}

The opening balance is the balance on 1 January, that is the balance of the bank statement or of the count on 31 December. A current account may be below zero (`-12.50`), a cash box not. If the account has entries in the year already, the opening balance is locked. If it is wrong then, you balance the difference with a correcting entry. On a phone the field of a current account shows the full keyboard so the minus can be reached. After the [year-end closing](/hilfe/finanzen-abschluss#uebernommen) of the previous year the opening balance is carried over from there and stays; the accounts page then says “carried over from the closing”. So set the opening balance of a new year only after the count on 31 December, or let the closing carry it over: if the new year has been counted already and its opening balance differs from the closing balance, the previous year can only be closed with a [carry correction](/hilfe/finanzen-uebertragskorrektur).

## Categories {#kategorien}

Categories are the kinds of income and expense. The easiest start is a **template** (sports club, culture and music club, supporting association or empty). A template only adds what is missing; it overwrites and deletes nothing, a second one neither. Your own categories have a fixed **key** and a fixed **direction**; name, area and marks can be changed, which acts on future entries only. The marks **turnover** (§ 19 UStG) and **sports event** (§ 67a AO) exist for income only. The list shows deactivated categories only with “Show deactivated ones too”.

## Cost centres {#kostenstellen}

A cost centre is a **department** of the club or a **project** such as the summer party; it is optional when booking. The departments come from VereinOS, each has at most one cost centre. If VereinOS is not answering right now, only “none (project)” stays – saving still works. Names name projects, not persons.

## Sub cash boxes {#teilkassen}

A **sub cash box** is kept by a department, the festival or the bar itself (see [Keeping a sub cash box](/hilfe/finanzen-teilkasse)). Under **Accounts** every account shows “Sub cash box: …” with the roles assigned.

How a person gets their cash box:

1. Create a role in the role management of VereinOS (**Administration → Roles**), such as “Football cash box” (see [Create a role](/hilfe/rollen#anlegen)). The suggested role “Department treasurer” already brings the right of step 2.
2. Give the role the right **Keep assigned cash boxes only** of the club treasury.
3. Give the role to the person who keeps the cash box on their person page (**Administration → People**).
4. Here under **Accounts**, tap **Assign roles** at the account, choose the role and save.

The dialog **Assign roles** shows the way to the role management too. A new assignment takes effect within a minute. Then check with the person whether they see the cash box. Whoever holds the role keeps this account: cash book, booking, reversal and counting, no overview and no setup.

**Important:** only assign roles that themselves contain the right **Keep assigned cash boxes only** – otherwise the person does not see the cash box. Besides, a role without rights of its own can be given by anyone who manages roles, even without rights in the treasury.

An account takes at most eight roles; then the others say “Limit reached”. Deselecting all and saving ends the sub cash box. A role deleted in the club shows as “no longer exists”; deselect it, otherwise the assignment takes effect again if a role with the same ID is created anew.
