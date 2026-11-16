import { useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import { ArrowRight } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { AuthLayout } from '@/components/auth-layout';
import { wrapButtonClass } from '@/components/wrap-button';
import { claimContinue } from '@/lib/continue-guard';
import { goTo } from '@/lib/reload';

/**
 * The sign-in page for a module while there is already a session: a full
 * navigation from the core's own page, so the strict session cookie goes
 * along to the authorize endpoint. If the core sends the browser straight
 * back, the person continues by hand instead of a loop.
 */
export function ContinueToModule({ to }: { to: string }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [stuck, setStuck] = useState(false);
  const started = useRef(false);

  useEffect(() => {
    // Once per page load, also under StrictMode's second effect run.
    if (started.current) return;
    started.current = true;
    if (claimContinue(to)) goTo(to);
    else setStuck(true);
  }, [to]);

  return (
    <AuthLayout title={t('auth.continue.title')}>
      <p role="status" className="text-body-large">
        {stuck ? t('auth.continue.stuck') : t('auth.continue.leaving')}
      </p>
      {stuck && (
        <div className="flex flex-wrap gap-2">
          <Button className={wrapButtonClass} onClick={() => goTo(to)}>
            <ArrowRight aria-hidden="true" />
            {t('auth.continue.submit')}
          </Button>
          <Button variant="outline" className={wrapButtonClass} onClick={() => void navigate('/', { replace: true })}>
            {t('auth.continue.home')}
          </Button>
        </div>
      )}
    </AuthLayout>
  );
}
