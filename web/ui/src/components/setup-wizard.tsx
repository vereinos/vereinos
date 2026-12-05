import * as React from 'react';
import { cn } from '../lib/utils';
import { Button } from './button';

/** The texts of a SetupWizard; web/ui has no i18n, the module passes them. */
export interface SetupWizardLabels {
  /** "Step 2 of 5": the position as text, not only as colour. */
  step: (step: number, steps: number) => string;
  back: string;
  next: string;
  finish: string;
  /** Keeps the state; the card stays on the desk. */
  later: string;
  /** Hides the card; the wizard stays reachable from the module overview. */
  notNow: string;
}

export interface SetupWizardProps {
  title: string;
  /** The current step, from 1. */
  step: number;
  /** All steps, at least 1. */
  steps: number;
  labels: SetupWizardLabels;
  /** The content of the step. */
  children: React.ReactNode;
  /**
   * Where the wizard is found again after "Later" or "Not now". Required:
   * the shell does not know the texts, and "Not now" must not leave
   * people without a way back.
   */
  hint: React.ReactNode;
  /** While true, every button is disabled (a step is being saved). */
  busy?: boolean;
  /** While true, only "Finish" is disabled (what it would do is not possible yet); the step says why. */
  finishDisabled?: boolean;
  /** The level of the title; h1 for a page of its own. */
  headingLevel?: 'h1' | 'h2';
  onBack: () => void;
  onNext: () => void;
  onFinish: () => void;
  onLater: () => void;
  onNotNow: () => void;
  className?: string;
}

const wrap = 'max-w-full py-2 text-center whitespace-normal';

/**
 * The shell of the setup wizard of a module (provides.setup,
 * sdk/pflicht-endpunkte.md): title, "Step n of m", the content of the
 * step, Back/Next/Finish and always "Later" and "Not now". The first step
 * has no "Back", the last "Finish" instead of "Next". After a change of
 * the step the focus goes to the title, so a screen reader reads the new
 * step.
 */
export function SetupWizard({
  title,
  step,
  steps,
  labels,
  children,
  hint,
  busy = false,
  finishDisabled = false,
  headingLevel = 'h1',
  onBack,
  onNext,
  onFinish,
  onLater,
  onNotNow,
  className,
}: SetupWizardProps) {
  const titleId = React.useId();
  const headingRef = React.useRef<HTMLHeadingElement>(null);
  const shown = React.useRef(step);
  const last = step >= steps;
  const Heading = headingLevel;

  React.useEffect(() => {
    if (shown.current === step) return;
    shown.current = step;
    headingRef.current?.focus();
  }, [step]);

  return (
    <section aria-labelledby={titleId} className={cn('flex flex-col gap-4', className)} data-setup-wizard="">
      <header className="flex flex-col gap-1">
        <p className="text-label-large text-on-surface-variant" data-setup-step="">
          {labels.step(step, steps)}
        </p>
        <Heading
          id={titleId}
          ref={headingRef}
          tabIndex={-1}
          className="text-headline-small wrap-anywhere focus:outline-hidden"
        >
          {title}
        </Heading>
      </header>
      <div className="flex flex-col gap-3">{children}</div>
      <div className="flex max-w-full flex-wrap gap-2">
        {step > 1 && (
          <Button variant="outline" className={wrap} disabled={busy} onClick={onBack} data-setup-action="back">
            {labels.back}
          </Button>
        )}
        {last ? (
          <Button className={wrap} disabled={busy || finishDisabled} onClick={onFinish} data-setup-action="finish">
            {labels.finish}
          </Button>
        ) : (
          <Button className={wrap} disabled={busy} onClick={onNext} data-setup-action="next">
            {labels.next}
          </Button>
        )}
      </div>
      <div className="flex max-w-full flex-wrap gap-2">
        <Button variant="ghost" className={wrap} disabled={busy} onClick={onLater} data-setup-action="later">
          {labels.later}
        </Button>
        <Button variant="ghost" className={wrap} disabled={busy} onClick={onNotNow} data-setup-action="notNow">
          {labels.notNow}
        </Button>
      </div>
      <p className="text-body-medium text-on-surface-variant">{hint}</p>
    </section>
  );
}
