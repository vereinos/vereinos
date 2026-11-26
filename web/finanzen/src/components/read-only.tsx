/** A value of a form that cannot change, with its label and why. */
export function ReadOnly({ label, value, hint }: { label: string; value: string; hint?: string }) {
  return (
    <div className="flex flex-col gap-1">
      <span className="text-label-large">{label}</span>
      <span className="text-body-large break-words">{value}</span>
      {hint && <span className="text-body-small text-on-surface-variant">{hint}</span>}
    </div>
  );
}
