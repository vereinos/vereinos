# Transporting the club structure

Besides modules and roles, a [transport](/hilfe/transport) can bring the **club structure** of the test installation: [groups](/hilfe/gruppen), their rules and which role is linked to which group, and on request [departments](/hilfe/abteilungen) and fee types. For this you also need “View groups” (`core.groups.read`) and, depending on the step, “Manage groups” or “Manage departments”.

## Bringing departments {#abteilungen}

In the step **Review the plan** there is the switch **Bring departments and fee types**. It is off, as many clubs maintain departments in production. When you turn it, VereinOS plans again at once. Without it, a rule names only departments that exist here already; if one is missing, it says so under “Notes”.

## The steps {#schritte}

The section **Club structure** shows the steps in the order VereinOS applies them:
- new departments and fee types, new names of existing ones,
- new groups (by hand or by rule) and changed names or rules,
- roles that are linked to a group.

Names come from the file; the page shows invisible control characters as `\uXXXX`. All steps apply together with the roles at once or not at all.

## Notes {#hinweise}

What a transport does not change is under **Notes**, each with a suggestion:
- A department lies elsewhere in the file: only you can move it, by hand.
- A group is by hand here and by rule in the file (or the other way round): the kind never changes.
- A rule lacks a department or fee type: turn on the switch or create it here.
- A role is linked to a group only here: a transport never removes a link.
- `admin` and built-in roles never come through a group.
- A role of the link exists neither here nor in the file.

When this installation refuses a step (name taken, step not allowed, too many steps in the web terminal), the [error list](/hilfe/system#fehlerliste) under **Administration → System** shows it with its time. You need no access to the server for that.

## Confirming the reach {#reichweite}

Every step that hands out roles through a group has a checkbox **Affects N people – confirmed**. VereinOS counts the number itself: active accounts that get the role through it. If the role gets a sensitive right such as “Manage roles”, a warning comes with it. **Start transport** works only when every box is ticked.

If the number changes before you start, for example because someone joins, the page shows the new plan with empty boxes: nothing has changed, you confirm again.

In the web terminal (**Administration → Terminal**), `vos stand apply` starts the same transport (`--with-departments` for departments). You confirm it in the browser next to it, with the same checkboxes.

## What is never transported {#nie}

Members, accounts, who is in a group by hand and who holds which role directly always stay in production. A transport deletes nothing: no department, no group, no link.
