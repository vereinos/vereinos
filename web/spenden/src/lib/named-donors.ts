import { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { useDonors, useMembers } from '@/api/hooks';
import type { NamedDonor } from '@/components/donor-picker';
import { donorName } from './donors';
import { usePermissions } from './rights';

/**
 * The donors with the names the lists show, by name. Member names come
 * live from the register, only with spenden.verwalten; nothing of them is
 * kept beyond the page.
 */
export function useNamedDonors() {
  const { t } = useTranslation();
  const may = usePermissions();
  const donors = useDonors();
  const members = useMembers(may.manage);
  const named = useMemo<NamedDonor[]>(
    () =>
      (donors.data ?? [])
        .map((donor) => ({ donor, name: donorName(donor, members.byId, t) }))
        .sort((a, b) => a.name.localeCompare(b.name)),
    [donors.data, members.byId, t],
  );
  const byId = useMemo(() => new Map(named.map((n) => [n.donor.id, n])), [named]);
  return { donors, members, named, byId };
}
