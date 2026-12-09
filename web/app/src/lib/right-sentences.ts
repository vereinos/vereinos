// Rights in plain words: what a role lets someone do, as short sentences
// ("Mitglieder ändern"), grouped by the core and the modules. The ID of a
// right is never part of the text, only of the field right; pages show it
// under "Details" at most.
import { useEffect, useMemo, useState } from 'react';
import type { TFunction } from 'i18next';
import { useTranslation } from 'react-i18next';
import { CORE_GROUP, CORE_RIGHTS, listRightGroups, localText, type RightGroup } from './roles';

export interface RightSentence {
  right: string;
  text: string;
  /** 'core' or the module ID. */
  module: string;
}

export interface SentenceGroup {
  module: string;
  title: string;
  sentences: RightSentence[];
}

const isCoreRight = (right: string) => (CORE_RIGHTS as readonly string[]).includes(right);

/** The i18n keys of the sentence of a core right: its own sentence where the short title does not read as one, then the short title. */
export function coreSentenceKeys(right: string): string[] {
  const key = right.replaceAll('.', '_');
  return [`rights.sentence.${key}`, `roles.rightShort.${key}`];
}

/** The module a right belongs to by the catalogue; by its prefix for a right of a removed module. */
function moduleOf(right: string, groups: readonly RightGroup[]): string {
  const g = groups.find((x) => x.rights.some((r) => r.id === right));
  if (g) return g.module;
  if (isCoreRight(right)) return CORE_GROUP;
  return right.split('.')[0] ?? right;
}

export function makeRightSentences(groups: readonly RightGroup[], t: TFunction, lang: string) {
  function rightSentence(rightId: string): RightSentence {
    const module = moduleOf(rightId, groups);
    if (isCoreRight(rightId)) return { right: rightId, text: t(coreSentenceKeys(rightId)), module };
    const name = groups.flatMap((g) => g.rights).find((r) => r.id === rightId)?.name;
    return { right: rightId, text: localText(name, lang) ?? rightId, module };
  }

  function title(module: string): string {
    if (module === CORE_GROUP) return t('roles.functions.coreGroup');
    return localText(groups.find((g) => g.module === module)?.name, lang) ?? module;
  }

  /** The sentences of rightIds: the core first, then the modules in catalogue order (removed modules last); each right once. */
  function groupedSentences(rightIds: readonly string[]): SentenceGroup[] {
    const order = [CORE_GROUP, ...groups.map((g) => g.module).filter((m) => m !== CORE_GROUP)];
    const rank = (right: string) => {
      const g = groups.find((x) => x.rights.some((r) => r.id === right));
      return g ? g.rights.findIndex((r) => r.id === right) : Number.MAX_SAFE_INTEGER;
    };
    const byModule = new Map<string, RightSentence[]>();
    for (const right of new Set(rightIds)) {
      const s = rightSentence(right);
      byModule.set(s.module, [...(byModule.get(s.module) ?? []), s]);
    }
    const modules = [...byModule.keys()].sort((a, b) => {
      const ia = order.indexOf(a);
      const ib = order.indexOf(b);
      return (ia < 0 ? order.length : ia) - (ib < 0 ? order.length : ib) || a.localeCompare(b);
    });
    return modules.map((module) => ({
      module,
      title: title(module),
      sentences: byModule.get(module)!.sort((a, b) => rank(a.right) - rank(b.right) || a.right.localeCompare(b.right)),
    }));
  }

  return { rightSentence, groupedSentences };
}

/**
 * makeRightSentences over the catalogue (GET /api/v1/roles/rights), loaded
 * once per mount. Core rights read as sentences at once; a module right
 * shows its ID until the catalogue is there, and if it has no name.
 */
export function useRightSentences(): ReturnType<typeof makeRightSentences> {
  const { t, i18n } = useTranslation();
  const [groups, setGroups] = useState<RightGroup[]>([]);
  useEffect(() => {
    const controller = new AbortController();
    listRightGroups(controller.signal).then(
      (gs) => !controller.signal.aborted && setGroups(gs),
      () => undefined,
    );
    return () => controller.abort();
  }, []);
  return useMemo(() => makeRightSentences(groups, t, i18n.language), [groups, t, i18n.language]);
}
