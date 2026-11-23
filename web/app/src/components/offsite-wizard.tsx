import { useEffect, useRef, useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import {
  ArrowLeft,
  ArrowRight,
  CircleCheck,
  CloudOff,
  PlugZap,
  Save,
  TriangleAlert,
} from "lucide-react";
import { Button } from "@vereinos/ui/components/button";
import { ApiError } from "@/lib/auth";
import {
  loadOffsiteDraft,
  OFFSITE_KEEP_DAYS,
  OFFSITE_MAX_KEEP_DAYS,
  saveOffsite,
  saveOffsiteDraft,
  switchOffsiteOff,
  testOffsite,
  waitForOffsite,
} from "@/lib/backup";
import { helpHref } from "@/lib/help";
import { Dialog } from "./dialog";
import { HelpLink } from "./help-link";
import { ReauthCancelled } from "./reauth-dialog";
import { TextField } from "./text-field";
import { wrapButtonClass } from "./wrap-button";

type WithReauth = <T>(action: () => Promise<T>) => Promise<T>;

type Step = "target" | "access" | "test" | "save";

/** Codes of a test or a save with their own text under backup.offsite.wizard.code.<code>. */
export const WIZARD_CODES = [
  "config_invalid",
  "unreachable",
  "tls",
  "timeout",
  "auth",
  "not_found",
  "quota",
  "redirect",
  "server",
  "address_refused",
  "rate_limited",
  "pending",
  "locked",
  "exists",
  "invalid",
  "not_taken",
  "failed",
] as const;

/** The code as the assistant names it; unknown codes are "failed". */
export function wizardCode(code: string): string {
  return (WIZARD_CODES as readonly string[]).includes(code) ? code : "failed";
}

/** Where saving stands. */
type Saving =
  | { state: "idle" }
  | { state: "waiting" }
  | { state: "done" }
  | { state: "error"; code: string };

/**
 * The assistant "Set up the copy off-site" (docs/backup.md, "Kopie außer
 * Haus"): the address of the folder → user and password → the connection
 * test from the server, with the retention folded in → "Save" with a fresh
 * confirmation, then waiting until the root service of the server took it.
 * "Save" works only after a test that succeeded with the same entries. The
 * password lives only in the state of this component: "Later" keeps the
 * address, the user and the retention in this tab, never the password.
 * replace: a target exists, all entries are asked for again. onLater
 * closes it and tells whether a password had been entered; only then the
 * page says once that it is to be entered again. onNotNow is "Not now" of
 * the first step; onDone tells that the page is to load the
 * state again.
 */
export function OffsiteWizard({
  open,
  replace,
  onLater,
  onNotNow,
  onDone,
  withReauth,
}: {
  open: boolean;
  replace: boolean;
  onLater: (hadPassword: boolean) => void;
  onNotNow: () => void;
  onDone: () => void;
  withReauth: WithReauth;
}) {
  const { t } = useTranslation();
  const [step, setStep] = useState<Step>("target");
  const [url, setUrl] = useState("");
  const [user, setUser] = useState("");
  const [password, setPassword] = useState("");
  const [keepDays, setKeepDays] = useState(String(OFFSITE_KEEP_DAYS));
  const [urlError, setUrlError] = useState("");
  const [accessError, setAccessError] = useState("");
  const [keepError, setKeepError] = useState("");
  // The code of the last test, for exactly these entries; null before one.
  const [tested, setTested] = useState<{ code: string; key: string } | null>(
    null,
  );
  const [busy, setBusy] = useState(false);
  const [saving, setSaving] = useState<Saving>({ state: "idle" });
  const inFlight = useRef(false);
  const alive = useRef(true);

  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);

  // Opening starts over: a new target asks for everything again, a draft of
  // "Later" fills the address, the user and the retention.
  useEffect(() => {
    if (!open) return;
    const draft = replace ? null : loadOffsiteDraft();
    setStep("target");
    setUrl(draft?.url ?? "");
    setUser(draft?.user ?? "");
    setPassword("");
    setKeepDays(String(draft?.keepDays ?? OFFSITE_KEEP_DAYS));
    setUrlError("");
    setAccessError("");
    setKeepError("");
    setTested(null);
    setSaving({ state: "idle" });
  }, [open, replace]);

  const key = JSON.stringify([url.trim(), user, password]);
  const testOk = tested?.code === "ok" && tested.key === key;
  const keep = Number(keepDays);
  const access = { url: url.trim(), user, password };

  function close(after: () => void) {
    setPassword("");
    after();
  }

  function later() {
    if (saving.state === "waiting") return;
    if (saving.state === "done") {
      close(onDone);
      return;
    }
    if (!replace)
      saveOffsiteDraft({
        url: url.trim(),
        user,
        keepDays: Number.isInteger(keep) ? keep : OFFSITE_KEEP_DAYS,
      });
    const hadPassword = password !== "";
    close(() => onLater(hadPassword));
  }

  function nextFromTarget(e: FormEvent) {
    e.preventDefault();
    const u = url.trim();
    if (!/^https:\/\/[^/\s]+/i.test(u)) {
      setUrlError(t("backup.offsite.wizard.target.https"));
      return;
    }
    if (/^https:\/\/[^/]*@/i.test(u)) {
      setUrlError(t("backup.offsite.wizard.target.noUser"));
      return;
    }
    setUrlError("");
    setStep("access");
  }

  function nextFromAccess(e: FormEvent) {
    e.preventDefault();
    if (user === "" || password === "") {
      setAccessError(t("backup.offsite.wizard.access.missing"));
      return;
    }
    setAccessError("");
    setStep("test");
  }

  function checkKeep(): boolean {
    if (!Number.isInteger(keep) || keep < 1 || keep > OFFSITE_MAX_KEEP_DAYS) {
      setKeepError(
        t("backup.offsite.wizard.keep.invalid", { max: OFFSITE_MAX_KEEP_DAYS }),
      );
      return false;
    }
    setKeepError("");
    return true;
  }

  async function runTest() {
    if (inFlight.current) return;
    inFlight.current = true;
    setBusy(true);
    const k = key;
    try {
      const code = await testOffsite(access);
      if (alive.current) setTested({ code, key: k });
    } catch (err) {
      if (alive.current)
        setTested({
          code:
            err instanceof ApiError && err.code === "rate_limited"
              ? "rate_limited"
              : "failed",
          key: k,
        });
    } finally {
      inFlight.current = false;
      if (alive.current) setBusy(false);
    }
  }

  async function save() {
    if (!testOk || inFlight.current || !checkKeep()) return;
    inFlight.current = true;
    setBusy(true);
    setStep("save");
    setSaving({ state: "waiting" });
    let id: string;
    try {
      id = await withReauth(() => saveOffsite(access, keep, replace));
    } catch (err) {
      inFlight.current = false;
      setBusy(false);
      if (err instanceof ReauthCancelled) {
        setStep("test");
        setSaving({ state: "idle" });
        return;
      }
      const code = err instanceof ApiError ? err.code : "failed";
      if (err instanceof ApiError && err.status === 422) {
        // The second test failed: back to the test with its reason.
        setTested({ code, key });
        setStep("test");
        setSaving({ state: "idle" });
        return;
      }
      setSaving({ state: "error", code: wizardCode(code) });
      return;
    }
    // From here the server has it; the password is no longer needed.
    setPassword("");
    const res = await waitForOffsite(id);
    inFlight.current = false;
    if (!alive.current) return;
    setBusy(false);
    if (res?.setup.state === "ok") {
      saveOffsiteDraft(null);
      setSaving({ state: "done" });
    } else {
      setSaving({
        state: "error",
        code: res
          ? wizardCode(
              res.setup.state === "failed" ? res.setup.code : "not_taken",
            )
          : "not_taken",
      });
    }
  }

  const laterButton = (
    <Button
      type="button"
      variant="ghost"
      className={wrapButtonClass}
      onClick={later}
      aria-disabled={busy || undefined}
      data-offsite-later=""
    >
      {t("backup.offsite.wizard.later")}
    </Button>
  );
  const back = (to: Step) => (
    <Button
      type="button"
      variant="ghost"
      className={wrapButtonClass}
      onClick={() => setStep(to)}
      aria-disabled={busy || undefined}
    >
      <ArrowLeft aria-hidden="true" />
      {t("backup.offsite.wizard.back")}
    </Button>
  );
  const testCode = tested && tested.key === key ? tested.code : null;
  const title = t(
    `backup.offsite.wizard.title.${replace && step === "target" ? "change" : step}`,
  );

  return (
    <Dialog open={open} title={title} onClose={later} step={step}>
      {step === "target" && (
        <form
          noValidate
          onSubmit={nextFromTarget}
          className="flex flex-col gap-4"
        >
          <p className="text-body-medium">
            {t(
              replace
                ? "backup.offsite.wizard.target.changeText"
                : "backup.offsite.wizard.target.text",
            )}
          </p>
          <ul className="flex list-disc flex-col gap-1 ps-5 text-body-medium">
            <li>{t("backup.offsite.wizard.target.nextcloud")}</li>
            <li>{t("backup.offsite.wizard.target.storagebox")}</li>
            <li>{t("backup.offsite.wizard.target.nas")}</li>
          </ul>
          <TextField
            label={t("backup.offsite.wizard.target.label")}
            hint={t("backup.offsite.wizard.target.hint")}
            error={urlError || undefined}
            name="offsite-url"
            type="url"
            inputMode="url"
            autoComplete="url"
            autoCapitalize="off"
            spellCheck={false}
            placeholder="https://"
            value={url}
            onChange={(e) => setUrl(e.target.value)}
          />
          <HelpLink href={helpHref("backup-ausser-haus", "einrichten")}>
            {t("backup.offsite.wizard.help")}
          </HelpLink>
          <div className="flex flex-wrap justify-end gap-2">
            {!replace && (
              <Button
                type="button"
                variant="ghost"
                className={wrapButtonClass}
                onClick={() => close(onNotNow)}
                data-offsite-not-now=""
              >
                {t("backup.offsite.wizard.notNow")}
              </Button>
            )}
            {laterButton}
            <Button type="submit" className={wrapButtonClass}>
              {t("backup.offsite.wizard.next")}
              <ArrowRight aria-hidden="true" />
            </Button>
          </div>
        </form>
      )}

      {step === "access" && (
        <form
          noValidate
          onSubmit={nextFromAccess}
          className="flex flex-col gap-4"
        >
          <p className="text-body-medium">
            {t("backup.offsite.wizard.access.text")}
          </p>
          <TextField
            label={t("backup.offsite.wizard.access.user")}
            name="offsite-user"
            autoComplete="username"
            autoCapitalize="off"
            spellCheck={false}
            value={user}
            onChange={(e) => setUser(e.target.value)}
          />
          <TextField
            label={t("backup.offsite.wizard.access.password")}
            hint={t("backup.offsite.wizard.access.passwordHint")}
            error={accessError || undefined}
            name="offsite-password"
            type="password"
            autoComplete="new-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
          <div className="flex flex-wrap justify-end gap-2">
            {laterButton}
            {back("target")}
            <Button type="submit" className={wrapButtonClass}>
              {t("backup.offsite.wizard.next")}
              <ArrowRight aria-hidden="true" />
            </Button>
          </div>
        </form>
      )}

      {step === "test" && (
        <>
          <p className="text-body-medium">
            {t("backup.offsite.wizard.test.text")}
          </p>
          {/* Open while the retention is wrong, so its error is seen. */}
          <details
            open={keepError !== "" || undefined}
            className="rounded-medium bg-surface-container p-3 text-body-medium"
            data-offsite-keep=""
          >
            <summary className="min-h-12 cursor-pointer content-center rounded-small px-1 text-label-large text-primary focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring">
              {t("backup.offsite.wizard.keep.summary", {
                count: Number.isInteger(keep) ? keep : OFFSITE_KEEP_DAYS,
              })}
            </summary>
            <div className="mt-3 flex flex-col gap-2">
              <p>{t("backup.offsite.wizard.keep.text")}</p>
              <TextField
                label={t("backup.offsite.wizard.keep.label")}
                error={keepError || undefined}
                name="offsite-keep-days"
                type="number"
                inputMode="numeric"
                min={1}
                max={OFFSITE_MAX_KEEP_DAYS}
                value={keepDays}
                onChange={(e) => setKeepDays(e.target.value)}
              />
            </div>
          </details>
          <div
            role="status"
            aria-live="polite"
            aria-atomic="true"
            className="text-body-medium empty:hidden"
            data-offsite-test={testCode ?? undefined}
          >
            {testCode === "ok" && (
              <span className="flex items-start gap-2">
                <CircleCheck
                  aria-hidden="true"
                  className="mt-0.5 size-5 shrink-0 text-primary"
                />
                {t("backup.offsite.wizard.test.ok")}
              </span>
            )}
          </div>
          <div
            aria-live="assertive"
            aria-atomic="true"
            className="text-body-medium empty:hidden"
          >
            {testCode && testCode !== "ok" && (
              <span
                className="flex items-start gap-2 text-error"
                data-offsite-problem={wizardCode(testCode)}
              >
                <TriangleAlert
                  aria-hidden="true"
                  className="mt-0.5 size-5 shrink-0"
                />
                {t(`backup.offsite.wizard.code.${wizardCode(testCode)}`)}
              </span>
            )}
          </div>
          <div className="flex flex-wrap justify-end gap-2">
            {laterButton}
            {back("access")}
            <Button
              type="button"
              variant={testOk ? "outline" : "default"}
              className={wrapButtonClass}
              onClick={() => void runTest()}
              aria-disabled={busy || undefined}
              data-offsite-run-test=""
            >
              <PlugZap aria-hidden="true" />
              {t(
                busy
                  ? "backup.offsite.wizard.test.running"
                  : "backup.offsite.wizard.test.run",
              )}
            </Button>
            <Button
              type="button"
              variant={testOk ? "default" : "outline"}
              className={wrapButtonClass}
              onClick={() => void save()}
              aria-disabled={!testOk || busy || undefined}
              aria-describedby={testOk ? undefined : "offsite-save-why"}
              data-offsite-save=""
            >
              <Save aria-hidden="true" />
              {t("backup.offsite.wizard.save")}
            </Button>
          </div>
          {!testOk && (
            <p
              id="offsite-save-why"
              className="text-body-small text-on-surface-variant"
            >
              {t("backup.offsite.wizard.test.first")}
            </p>
          )}
        </>
      )}

      {step === "save" && (
        <>
          <div
            role="status"
            aria-live="polite"
            aria-atomic="true"
            className="text-body-medium empty:hidden"
            data-offsite-saving={saving.state}
          >
            {saving.state === "waiting" &&
              t("backup.offsite.wizard.saving.waiting")}
            {saving.state === "done" && t("backup.offsite.wizard.saving.done")}
          </div>
          {saving.state === "error" && (
            <p
              className="text-body-medium text-error"
              role="alert"
              data-offsite-problem={saving.code}
            >
              {t(`backup.offsite.wizard.code.${saving.code}`)}
            </p>
          )}
          <div className="flex flex-wrap justify-end gap-2">
            {saving.state === "done" ? (
              <Button className={wrapButtonClass} onClick={later}>
                {t("backup.offsite.wizard.finish")}
              </Button>
            ) : (
              <>
                {laterButton}
                {saving.state === "error" && back("test")}
              </>
            )}
          </div>
        </>
      )}
    </Dialog>
  );
}

/** Where switching off stands. */
type Off =
  { state: "ask" } | { state: "waiting" } | { state: "error"; code: string };

/**
 * "Switch off" with a question first: the server stops copying; what is on
 * the target stays there. A fresh confirmation, then waiting for the root
 * service like the assistant. onClose closes it, onDone reloads the page.
 */
export function OffsiteOffDialog({
  open,
  onClose,
  onDone,
  withReauth,
}: {
  open: boolean;
  onClose: () => void;
  onDone: () => void;
  withReauth: WithReauth;
}) {
  const { t } = useTranslation();
  const [off, setOff] = useState<Off>({ state: "ask" });
  const alive = useRef(true);

  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);

  useEffect(() => {
    if (open) setOff({ state: "ask" });
  }, [open]);

  async function confirm() {
    if (off.state === "waiting") return;
    setOff({ state: "waiting" });
    let id: string;
    try {
      id = await withReauth(() => switchOffsiteOff());
    } catch (err) {
      if (err instanceof ReauthCancelled) {
        setOff({ state: "ask" });
        return;
      }
      setOff({
        state: "error",
        code: wizardCode(err instanceof ApiError ? err.code : "failed"),
      });
      return;
    }
    const res = await waitForOffsite(id);
    if (!alive.current) return;
    if (res?.setup.state === "ok") {
      onDone();
      return;
    }
    setOff({
      state: "error",
      code: wizardCode(
        res?.setup.state === "failed" ? res.setup.code : "not_taken",
      ),
    });
  }

  const waiting = off.state === "waiting";
  return (
    <Dialog
      open={open}
      title={t("backup.offsite.offDialog.title")}
      onClose={() => !waiting && onClose()}
      role="alertdialog"
    >
      <p className="text-body-medium">{t("backup.offsite.offDialog.text")}</p>
      <div
        role="status"
        aria-live="polite"
        className="text-body-medium empty:hidden"
      >
        {waiting && t("backup.offsite.wizard.saving.waiting")}
      </div>
      {off.state === "error" && (
        <p
          className="text-body-medium text-error"
          role="alert"
          data-offsite-problem={off.code}
        >
          {t(`backup.offsite.wizard.code.${off.code}`)}
        </p>
      )}
      <div className="flex flex-wrap justify-end gap-2">
        <Button
          variant="ghost"
          className={wrapButtonClass}
          onClick={onClose}
          aria-disabled={waiting || undefined}
        >
          {t("backup.offsite.offDialog.cancel")}
        </Button>
        <Button
          variant="destructive"
          className={wrapButtonClass}
          onClick={() => void confirm()}
          aria-disabled={waiting || undefined}
          data-offsite-off-confirm=""
        >
          <CloudOff aria-hidden="true" />
          {t("backup.offsite.offDialog.confirm")}
        </Button>
      </div>
    </Dialog>
  );
}
