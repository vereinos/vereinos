import { type FormEvent, type ReactNode, useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { useOnline } from '@/lib/online';
import { Modal } from './modal';
import { HelpLink } from './page';
import { ChangeError } from './states';

/** A question before sending: its text and the label of the button that answers yes. */
export interface Question {
  text: string;
  confirm: string;
}

/**
 * A booking in a dialog: first the fields (if any), then one question
 * after the other (e.g. "liegt in der Zukunft", then the summary), and
 * only the yes to the last one sends, once, however often it is clicked.
 * check returns the questions, or null when a field is wrong (it shows
 * that at the field). The error of the last try stays in the dialog;
 * tone "destructive" colours the last button for a cancellation or a
 * correction.
 */
export function ActionDialog({
  title,
  next,
  tone = 'default',
  help,
  busy,
  error,
  errorContext,
  errorValues,
  disabled = false,
  check,
  onSend,
  onClose,
  children,
}: {
  title: string;
  /** Label of the button that leads from the fields to the first question. */
  next: string;
  tone?: 'default' | 'destructive';
  help?: string;
  busy: boolean;
  error: unknown;
  errorContext?: string;
  errorValues?: Record<string, unknown>;
  /** Nothing can be sent (e.g. no target): the button to the questions is off. */
  disabled?: boolean;
  check: () => Question[] | null;
  onSend: () => void;
  onClose: () => void;
  children?: ReactNode;
}) {
  const { t } = useTranslation();
  const online = useOnline();
  const id = useId();
  // Without fields the dialog starts with the questions.
  const [questions, setQuestions] = useState<Question[] | null>(() => (children ? null : check()));
  const [step, setStep] = useState(0);
  const sending = useRef(false);
  const questionRef = useRef<HTMLParagraphElement>(null);

  useEffect(() => {
    if (!busy) sending.current = false;
  }, [busy]);
  useEffect(() => {
    if (questions && children) questionRef.current?.focus();
  }, [questions, step, children]);

  const toQuestions = (e: FormEvent) => {
    e.preventDefault();
    if (disabled) return;
    const q = check();
    if (q && q.length > 0) {
      setQuestions(q);
      setStep(0);
    }
  };
  const yes = () => {
    if (!questions) return;
    if (step < questions.length - 1) {
      setStep(step + 1);
      return;
    }
    if (sending.current || busy) return;
    sending.current = true;
    onSend();
  };
  const question = questions?.[step];

  return (
    <Modal open labelledBy={`${id}-title`} onClose={onClose}>
      <div className="flex flex-col gap-4">
        <div className="flex flex-wrap items-start justify-between gap-2">
          <h2 id={`${id}-title`} className="text-headline-small">
            {title}
          </h2>
          {help && <HelpLink href={help} />}
        </div>
        {question ? (
          <>
            <p ref={questionRef} tabIndex={-1} className="text-body-large outline-none">
              {question.text}
            </p>
            <ChangeError error={error} context={errorContext} values={errorValues} />
            <div className="flex flex-wrap items-center justify-end gap-2">
              {children && (
                <Button type="button" variant="ghost" className="me-auto" onClick={() => setQuestions(null)}>
                  {t('action.back')}
                </Button>
              )}
              <Button type="button" variant="ghost" onClick={onClose} data-autofocus>
                {t('action.cancel')}
              </Button>
              <Button
                type="button"
                variant={step === (questions?.length ?? 0) - 1 ? tone : 'default'}
                onClick={yes}
                disabled={busy || !online}
              >
                {question.confirm}
              </Button>
            </div>
          </>
        ) : (
          <form noValidate onSubmit={toQuestions} className="flex flex-col gap-4">
            {children}
            <ChangeError error={error} context={errorContext} values={errorValues} />
            <div className="flex flex-wrap items-center justify-end gap-2">
              <Button type="button" variant="ghost" onClick={onClose}>
                {t('action.cancel')}
              </Button>
              <Button type="submit" disabled={disabled || busy || !online}>
                {next}
              </Button>
            </div>
          </form>
        )}
      </div>
    </Modal>
  );
}
