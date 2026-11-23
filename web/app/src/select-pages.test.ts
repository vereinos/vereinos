import { describe, expect, it } from 'vitest';
import ai from './pages/admin-ai.tsx?raw';
import broadcast from './pages/admin-broadcast.tsx?raw';
import mail from './pages/admin-mail.tsx?raw';

// K5-ii-c: these pages use the Select of @vereinos/ui instead of a styled
// <select> of their own. The other pages follow later (K5-ii-d).
describe('pages on the shared Select', () => {
  for (const [file, content] of Object.entries({ 'admin-ai': ai, 'admin-broadcast': broadcast, 'admin-mail': mail })) {
    it(`${file} has no raw <select> and no selectClass`, () => {
      expect(content).not.toContain('<select');
      expect(content).not.toContain('selectClass');
      expect(content).toContain("from '@vereinos/ui/components/select'");
    });
  }
});
