import { afterEach, describe, expect, it, vi } from 'vitest';
import main from './main.tsx?raw';

describe('zod config', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.resetModules();
  });

  it('main.tsx imports it before anything else', () => {
    const firstImport = main.split('\n').find((line) => line.startsWith('import '));
    expect(firstImport).toBe("import './zod-config';");
  });

  it('builds and parses object schemas without new Function', async () => {
    vi.resetModules();
    const probe = vi.fn(() => {
      throw new EvalError('blocked by CSP');
    });
    vi.stubGlobal('Function', probe);
    await import('./zod-config');
    const { z } = await import('zod');
    expect(z.config().jitless).toBe(true);
    const schema = z.object({ name: z.string().min(1, 'validation.required') });
    expect(schema.safeParse({ name: 'Volk 1' }).success).toBe(true);
    expect(schema.safeParse({ name: '' }).error?.issues[0]?.message).toBe('validation.required');
    expect(probe).not.toHaveBeenCalled();
  });
});
