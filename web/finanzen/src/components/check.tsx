/** A checkbox with its label, a target of 48 px. */
export function Check({ label, checked, onChange }: { label: string; checked: boolean; onChange: (v: boolean) => void }) {
  return (
    <label className="text-body-large flex min-h-12 items-center gap-3">
      <input type="checkbox" className="accent-primary size-5 shrink-0" checked={checked} onChange={(e) => onChange(e.target.checked)} />
      {label}
    </label>
  );
}
