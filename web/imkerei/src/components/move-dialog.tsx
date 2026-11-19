// The dialog "Umsetzen" (Wanderung): one hive from its page, several
// from the page of their apiary. Not a wizard: "Abbrechen" and
// "Umsetzen", the day of today preset. Online only; the server writes the
// history and refuses a hive in an unfinished harvest (409).
import { type FormEvent, useId, useState } from "react";
import { useTranslation } from "react-i18next";
import { Alert, AlertDescription } from "@vereinos/ui/components/alert";
import { Button } from "@vereinos/ui/components/button";
import { Input } from "@vereinos/ui/components/input";
import { Textarea } from "@vereinos/ui/components/textarea";
import { useApiaries, useMoveHives, useOpenHarvestHives } from "@/api/hooks";
import { localDay } from "@/lib/format";
import { type Apiary, type Hive, type HiveMove, MAX_MOVE_NOTES } from "@/types";
import { Field, selectClass } from "./field";
import { HarvestLink, moveConflict } from "./hive-moves";
import { Modal } from "./modal";
import { useOfflineReason } from "./offline-reason";
import { MutationError } from "./states";

/**
 * The apiaries hives of apiary may move to: another one of the same
 * keeper where the person may write. For the keeper its own; for a helper
 * those of the same keeper shared with it as editor.
 */
export function moveTargets(
  apiary: Pick<Apiary, "id" | "role" | "ownerName">,
  list: readonly Apiary[],
): Apiary[] {
  return list
    .filter((a) => a.id !== apiary.id && !a.offline)
    .filter((a) =>
      apiary.role === "OWNER"
        ? a.role === "OWNER"
        : a.role === "EDITOR" &&
          a.isShared &&
          !!a.ownerName &&
          a.ownerName === apiary.ownerName,
    )
    .sort((a, b) => a.name.localeCompare(b.name));
}

export function MoveDialog({
  open,
  apiary,
  hives,
  onClose,
  onMoved,
}: {
  open: boolean;
  /** Where the hives stand now. */
  apiary: Apiary;
  /** One hive is fixed; with more the person picks. */
  hives: Hive[];
  onClose: () => void;
  onMoved?: (moves: HiveMove[]) => void;
}) {
  const { t } = useTranslation();
  const id = useId();
  return (
    <Modal open={open} labelledBy={`${id}-title`} onClose={onClose}>
      <h2 id={`${id}-title`} className="text-headline-small mb-4">
        {hives.length === 1
          ? t("move.titleOne", { name: hives[0]!.name })
          : t("move.titleMany")}
      </h2>
      <MoveForm
        apiary={apiary}
        hives={hives}
        onClose={onClose}
        onMoved={onMoved}
      />
    </Modal>
  );
}

function MoveForm({
  apiary,
  hives,
  onClose,
  onMoved,
}: {
  apiary: Apiary;
  hives: Hive[];
  onClose: () => void;
  onMoved?: (moves: HiveMove[]) => void;
}) {
  const { t } = useTranslation();
  const id = useId();
  const today = localDay(new Date().toISOString());
  const apiaries = useApiaries();
  const openHarvests = useOpenHarvestHives(apiary.id);
  const move = useMoveHives();
  const offline = useOfflineReason();
  const targets = moveTargets(apiary, apiaries.data?.apiaries ?? []);
  const [to, setTo] = useState("");
  const [day, setDay] = useState(today);
  const [notes, setNotes] = useState("");
  const [chosen, setChosen] = useState<string[]>(
    hives.length === 1 ? [hives[0]!.id] : [],
  );
  const [errors, setErrors] = useState<{
    to?: string;
    day?: string;
    hives?: string;
  }>({});
  // The first chosen hive that an unfinished harvest keeps at its apiary.
  const blockedBy = chosen
    .map((h) => openHarvests.get(h))
    .find((h) => h !== undefined);
  const conflict = moveConflict(move.error);
  const describedBy =
    [blockedBy ? `${id}-harvest` : undefined, offline.describedBy]
      .filter(Boolean)
      .join(" ") || undefined;

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const next: typeof errors = {};
    if (!to) next.to = "validation.required";
    if (!/^\d{4}-\d{2}-\d{2}$/.test(day)) next.day = "validation.date";
    else if (day > today) next.day = "move.error.future";
    if (chosen.length === 0) next.hives = "move.error.noHive";
    setErrors(next);
    if (Object.keys(next).length > 0) return;
    move.mutate(
      {
        hiveIds: chosen,
        toApiaryId: to,
        date: day,
        ...(notes.trim() ? { notes: notes.trim() } : {}),
      },
      {
        onSuccess: (moves) => {
          onMoved?.(moves);
          onClose();
        },
      },
    );
  };
  const toggle = (hive: string, on: boolean) =>
    setChosen((c) => (on ? [...c, hive] : c.filter((x) => x !== hive)));
  const fieldError = (key?: string) =>
    key ? { type: "custom", message: key } : undefined;

  return (
    <form noValidate className="flex flex-col gap-4" onSubmit={submit}>
      {hives.length > 1 && (
        <fieldset
          className="flex flex-col gap-1"
          aria-describedby={errors.hives ? `${id}-hives` : undefined}
        >
          <legend className="text-title-small mb-1">{t("move.hives")}</legend>
          {hives.map((h) => (
            <label
              key={h.id}
              className="text-body-large flex min-h-12 items-center gap-3"
            >
              <input
                type="checkbox"
                className="size-5 accent-primary"
                checked={chosen.includes(h.id)}
                onChange={(e) => toggle(h.id, e.target.checked)}
              />
              <span className="break-words">{h.name}</span>
            </label>
          ))}
          {errors.hives && (
            <p id={`${id}-hives`} className="text-body-small text-error">
              {t(errors.hives)}
            </p>
          )}
        </fieldset>
      )}
      <p className="text-body-medium text-on-surface-variant">
        {t("move.from", { name: apiary.name })}
      </p>
      {targets.length === 0 && !apiaries.isPending ? (
        <p className="text-body-large">{t("move.noTargets")}</p>
      ) : (
        <Field label={t("move.to")} error={fieldError(errors.to)}>
          <select
            className={selectClass()}
            value={to}
            onChange={(e) => setTo(e.target.value)}
            data-autofocus
          >
            <option value="">{t("move.choose")}</option>
            {targets.map((a) => (
              <option key={a.id} value={a.id}>
                {a.name}
              </option>
            ))}
          </select>
        </Field>
      )}
      <Field
        label={t("move.date")}
        hint={t("move.dateHint")}
        error={fieldError(errors.day)}
      >
        <Input
          type="date"
          max={today}
          required
          value={day}
          onChange={(e) => setDay(e.target.value)}
        />
      </Field>
      <Field label={t("move.notes")}>
        <Textarea
          rows={3}
          maxLength={MAX_MOVE_NOTES}
          value={notes}
          onChange={(e) => setNotes(e.target.value)}
        />
      </Field>
      {blockedBy && (
        <Alert role="status">
          <AlertDescription>
            <span id={`${id}-harvest`}>
              {t(
                hives.length === 1 ? "move.openHarvestOne" : "move.openHarvest",
              )}
            </span>{" "}
            <HarvestLink id={blockedBy} />
          </AlertDescription>
        </Alert>
      )}
      {conflict ? (
        <Alert role="alert" variant="destructive">
          <AlertDescription>
            {t("move.error.conflict")}{" "}
            {conflict.harvestId && <HarvestLink id={conflict.harvestId} />}
          </AlertDescription>
        </Alert>
      ) : (
        <MutationError error={move.error} />
      )}
      {offline.reason}
      <div className="flex flex-wrap justify-end gap-2">
        <Button type="button" variant="ghost" onClick={onClose}>
          {t("action.cancel")}
        </Button>
        <Button
          type="submit"
          disabled={
            move.isPending ||
            !offline.online ||
            targets.length === 0 ||
            !!blockedBy
          }
          aria-describedby={describedBy}
        >
          {t("move.submit")}
        </Button>
      </div>
    </form>
  );
}
