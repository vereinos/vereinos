import path from 'node:path';

/** The step name of the screenshot after a failed step. */
export const FAILURE_STEP = 'fehler';

/**
 * The file in the output directory where the reporter puts the folder of
 * every test (test id → folder), before the first test starts.
 */
export const SHOT_FOLDERS = 'shot-folders.json';

/**
 * A name as a path segment: lower case ASCII letters, digits and dashes
 * only (accents dropped, ß as ss), at most 48 characters.
 */
export function slug(name: string): string {
  return (
    name
      .toLowerCase()
      .normalize('NFKD')
      .replace(/[̀-ͯ]/g, '')
      .replace(/ß/g, 'ss')
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-|-$/g, '')
      .slice(0, 48) || 'schritt'
  );
}

/**
 * The folder names of the tests of one file, given in the order of the
 * file: the slug of each title, and for the second, third … test with the
 * same slug -2, -3 ….
 */
export function testFolders(titles: readonly string[]): string[] {
  const used = new Set<string>();
  return titles.map((title) => {
    const base = slug(title);
    let name = base;
    for (let n = 2; used.has(name); n++) name = `${base}-${n}`;
    used.add(name);
    return name;
  });
}

/** The folder of every test (by id) of the given files, each in the order of its file. */
export function folderMap(files: readonly (readonly { id: string; title: string }[])[]): Record<string, string> {
  const map: Record<string, string> = {};
  for (const tests of files) {
    const names = testFolders(tests.map((t) => t.title));
    tests.forEach((t, i) => (map[t.id] = names[i]!));
  }
  return map;
}

const FOLDER = /^[a-z0-9-]+$/;

/**
 * The folder of one test from the parsed shot-folders.json: the entry for
 * its id if it is a plain slug, else the slug of its title. The file lies in
 * the output directory, so a stale or edited one must not lead out of it.
 */
export function folderFor(folders: unknown, id: string, title: string): string {
  const name = typeof folders === 'object' && folders !== null ? (folders as Record<string, unknown>)[id] : undefined;
  return typeof name === 'string' && FOLDER.test(name) ? name : slug(title);
}

/** Whether dir lies strictly below root (both resolved). */
export function isBelow(root: string, dir: string): boolean {
  const rel = path.relative(path.resolve(root), path.resolve(dir));
  return rel !== '' && !path.isAbsolute(rel) && rel.split(path.sep)[0] !== '..';
}

/**
 * The screenshot paths of one test, relative to the output directory:
 * screenshots/<flow>/<project>/<test folder>/NN-<step>.png, numbered per
 * test from 01. The failure screenshot is the next number with the step
 * "fehler".
 */
export class Shots {
  /** The folder of the test. */
  readonly dir: string;
  private n = 0;

  constructor(flow: string, project: string, folder: string) {
    this.dir = path.posix.join('screenshots', flow, project, folder);
  }

  /** The path of the next screenshot, for the step name. */
  next(step: string): string {
    this.n++;
    return path.posix.join(this.dir, `${String(this.n).padStart(2, '0')}-${slug(step)}.png`);
  }

  /** The path of the screenshot after a failed step. */
  failure(): string {
    return this.next(FAILURE_STEP);
  }
}
