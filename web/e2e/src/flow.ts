import path from 'node:path';
import { fileURLToPath } from 'node:url';

/** The flow of a test file: its path below flows/ without .spec.ts (or .ts, for the set-up). */
export function flowOf(file: string): string {
  const rel = path.relative(path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'flows'), file);
  return rel.split(path.sep).join('/').replace(/(\.spec)?\.ts$/, '');
}

/**
 * The core flow that turns the details of the members off for the whole
 * club. Every other flow needs them on, so it runs after all of them, in
 * projects of its own named like the views with AFTER behind.
 */
export const LAST_FLOW = 'core/import-einschalten';
export const AFTER = '-danach';

/** The view a project shows: the name of the report and of the screenshot folders. */
export function viewOf(project: string): string {
  return project.endsWith(AFTER) ? project.slice(0, -AFTER.length) : project;
}
