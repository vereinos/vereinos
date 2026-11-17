import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ChevronRight } from 'lucide-react';
import { moduleName, type ModuleEntry } from '@vereinos/topbar/data';
import { buttonVariants } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { listGuestApps, saveLastApp } from '@/lib/guests';

export type GuestApps = { state: 'loading' } | { state: 'error' } | { state: 'ready'; apps: ModuleEntry[] };

/** The modules of the signed-in guest (GET /api/v1/topbar). */
export function useGuestApps(): GuestApps {
  const [apps, setApps] = useState<GuestApps>({ state: 'loading' });
  useEffect(() => {
    const controller = new AbortController();
    listGuestApps(controller.signal).then(
      (list) => !controller.signal.aborted && setApps({ state: 'ready', apps: list }),
      () => !controller.signal.aborted && setApps({ state: 'error' }),
    );
    return () => controller.abort();
  }, []);
  return apps;
}

/**
 * "Your apps": one link per module, sorted by name. Following a link
 * remembers the module in this browser for the waiting page.
 */
export function GuestAppList({ apps, account, labelledBy }: { apps: ModuleEntry[]; account: string; labelledBy?: string }) {
  const { i18n } = useTranslation();
  const lang = i18n.language;
  const sorted = [...apps].sort((a, b) => moduleName(a, lang).localeCompare(moduleName(b, lang), lang));
  return (
    <ul aria-labelledby={labelledBy} className="flex flex-col gap-2">
      {sorted.map((m) => (
        <li key={m.id}>
          <a
            href={m.url}
            onClick={() => account && saveLastApp(account, m.id)}
            className={cn(buttonVariants({ variant: 'outline' }), 'w-full justify-between py-2 text-left whitespace-normal wrap-anywhere')}
          >
            {moduleName(m, lang)}
            <ChevronRight aria-hidden="true" className="size-5 shrink-0" />
          </a>
        </li>
      ))}
    </ul>
  );
}
