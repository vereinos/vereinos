import type { ReactElement } from 'react';
import { useTranslation } from 'react-i18next';
import { Tooltip, type TooltipProps } from '@vereinos/ui/components/tooltip';

/*
 * Which button gets a tooltip (docs/architektur.md §7, "Kurzhilfe"):
 * 1. Icon buttons without visible text: always, <Tooltip mode="label">;
 *    a sentence of their own only when the name does not say what happens.
 * 2. Buttons with consequences for others, for data or for access (delete,
 *    remove, take away, lock, disconnect, revoke, end, invite, reset,
 *    update, send to many): yes, on the button that starts it; the confirm
 *    button in the dialog gets none, the dialog explains already.
 * 3. Blocked buttons (aria-disabled) with a reason: the same reason text as
 *    a label tooltip (blocked), since aria-describedby points to it already.
 * 4. No tooltip on buttons that explain themselves (Next, Back, Cancel,
 *    Save, Later, Not now, Close with text, Copy, Download, Add, Rename,
 *    Reset filter), on menu items and on links.
 * 5. Never the only place for a consequence: touch has no hover.
 */

/** The keys below hint.* in the locales. */
export type HintName =
  | 'modules.refresh'
  | 'modules.dismiss'
  | 'accounts.invite'
  | 'accounts.newLink'
  | 'accounts.revoke'
  | 'accounts.lock'
  | 'accounts.unlock'
  | 'accounts.delete'
  | 'roles.unassign'
  | 'roles.delete'
  | 'roles.unbindGroup'
  | 'groups.releaseRole'
  | 'departments.revokeLead'
  | 'helpers.invite'
  | 'helpers.revokeInvite'
  | 'helpers.newLink'
  | 'helpers.reset'
  | 'helpers.remove'
  | 'members.erase'
  | 'members.leave'
  | 'members.cancelLeave'
  | 'departments.endMembership'
  | 'departments.removeMembership'
  | 'groups.removeMember'
  | 'inbox.enterConsent'
  | 'inbox.withdrawMember'
  | 'inbox.withdrawOwn'
  | 'security.removePasskey'
  | 'security.removeTotp'
  | 'security.signOutDevice'
  | 'security.signOutEverywhere'
  | 'security.disconnectAi'
  | 'notifications.signOff'
  | 'dataExport.delete'
  | 'calendar.renewFeed'
  | 'calendar.stopFeed'
  | 'calendar.deleteEvent'
  | 'broadcast.send'
  | 'backup.restore'
  | 'backup.discardRestore'
  | 'modules.remove'
  | 'modules.update'
  | 'modules.rollback'
  | 'modules.rollbackNoData'
  | 'modules.takeBack'
  | 'modules.endPublisher'
  | 'transport.coreUpdate'
  | 'transport.start'
  | 'terminal.stop'
  | 'mail.remove'
  | 'ai.remove';

/**
 * The tooltip of a button with consequences: one sentence from hint.<name>.
 * With blocked (the reason the button is off, already shown and referenced
 * by aria-describedby) it shows that reason instead.
 */
export function Hint({
  name,
  values,
  blocked,
  side,
  children,
}: {
  name: HintName;
  values?: Record<string, string>;
  blocked?: string | false | null;
  side?: TooltipProps['side'];
  children: TooltipProps['children'];
}): ReactElement {
  const { t } = useTranslation();
  if (blocked) {
    return (
      <Tooltip mode="label" text={blocked} side={side}>
        {children}
      </Tooltip>
    );
  }
  return (
    <Tooltip text={t(`hint.${name}`, values)} side={side}>
      {children}
    </Tooltip>
  );
}

/**
 * A button that needs no tooltip of its own (rule 4) but is blocked with a
 * reason: while blocked, the tooltip shows that reason (rule 3).
 */
export function BlockedHint({ reason, children }: { reason?: string | false | null; children: TooltipProps['children'] }): ReactElement {
  // Always the Tooltip, also without a reason: a different element here would
  // mount the button anew when the reason comes or goes, and it would lose the focus.
  return (
    <Tooltip mode="label" text={reason || ''}>
      {children}
    </Tooltip>
  );
}
