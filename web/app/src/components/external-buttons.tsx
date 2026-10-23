import { useEffect, useState } from 'react';
import { LogIn } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { listProviders, type Provider } from '@/lib/external';
import { wrapButtonClass } from './wrap-button';

/**
 * The enabled external providers. Loading errors count as none: the
 * passkey stays the way in, so a missing list needs no message.
 */
export function useProviders(): Provider[] {
  const [providers, setProviders] = useState<Provider[]>([]);
  useEffect(() => {
    let active = true;
    listProviders().then(
      (list) => active && setProviders(list),
      () => active && setProviders([]),
    );
    return () => {
      active = false;
    };
  }, []);
  return providers;
}

/**
 * One neutral text button per provider, without logos: the administration
 * can add any OIDC provider, and brand logos must not be loaded from
 * elsewhere (CSP).
 */
export function ExternalButtons({
  providers,
  label,
  busy,
  onPick,
}: {
  providers: Provider[];
  label: (name: string) => string;
  busy: boolean;
  onPick: (provider: Provider) => void;
}) {
  if (providers.length === 0) return null;
  return (
    <ul className="flex flex-col items-start gap-2">
      {providers.map((p) => (
        <li key={p.id} className="max-w-full">
          {/* aria-disabled instead of disabled: the button keeps the focus while it starts. */}
          <Button
            type="button"
            variant="outline"
            className={wrapButtonClass}
            aria-disabled={busy || undefined}
            onClick={() => onPick(p)}
          >
            <LogIn aria-hidden="true" />
            {label(p.name)}
          </Button>
        </li>
      ))}
    </ul>
  );
}
