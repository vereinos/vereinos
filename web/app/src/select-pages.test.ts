import { describe, expect, it } from 'vitest';
import accountRoles from './components/account-roles.tsx?raw';
import clubEventDialog from './components/club-event-dialog.tsx?raw';
import importMapping from './components/club-import/mapping-step.tsx?raw';
import groupRuleEditor from './components/group-rule-editor.tsx?raw';
import memberDepartments from './components/member-departments.tsx?raw';
import memberForm from './components/member-form.tsx?raw';
import roleGroups from './components/role-groups.tsx?raw';
import ai from './pages/admin-ai.tsx?raw';
import broadcast from './pages/admin-broadcast.tsx?raw';
import inboxDeliver from './pages/admin-inbox-deliver.tsx?raw';
import mail from './pages/admin-mail.tsx?raw';

// K5-ii-c and K5-ii-e: the pages of the core use the Select of
// @vereinos/ui instead of a styled <select> of their own.
const pages = {
  'account-roles': accountRoles,
  'admin-ai': ai,
  'admin-broadcast': broadcast,
  'admin-inbox-deliver': inboxDeliver,
  'admin-mail': mail,
  'club-event-dialog': clubEventDialog,
  'club-import/mapping-step': importMapping,
  'group-rule-editor': groupRuleEditor,
  'member-departments': memberDepartments,
  'member-form': memberForm,
  'role-groups': roleGroups,
};

describe('pages on the shared Select', () => {
  for (const [file, content] of Object.entries(pages)) {
    it(`${file} has no raw <select> and no selectClass`, () => {
      expect(content).not.toContain('<select');
      expect(content).not.toContain('selectClass');
      expect(content).toContain("from '@vereinos/ui/components/select'");
    });
  }

  it('no other file of the app has a raw <select>', () => {
    const files = import.meta.glob(['./**/*.tsx', '!./**/*.test.tsx'], { query: '?raw', import: 'default', eager: true });
    const raw = Object.entries(files)
      .filter(([, content]) => (content as string).includes('<select'))
      .map(([path]) => path);
    expect(raw).toEqual([]);
  });
});
