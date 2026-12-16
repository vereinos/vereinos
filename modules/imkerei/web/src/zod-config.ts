import { z } from 'zod';

// zod 4 probes `new Function` when it builds an object schema, to compile a
// faster parser. The module's CSP forbids eval, so the probe would show up
// as a CSP violation on every page. Without JIT zod parses the same way,
// only without the generated fast path. main.tsx imports this file first,
// before any schema is built.
z.config({ jitless: true });
