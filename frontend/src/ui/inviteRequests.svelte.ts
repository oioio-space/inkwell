import type { JoinRequest } from "../../bindings/github.com/oioio-space/inkwell/internal/app/models";
import { t } from "../i18n";
import { notice } from "./notice.svelte";

/** What became of a request the host answered (or that ended by itself): one line, shown where its row was. */
export interface Outcome {
  id: number;
  text: () => string;
  alert: boolean;
}

/** The host's most recent full snapshot from Go, oldest request first, and the outcomes shown in the dialog. */
class InviteRequests {
  rows = $state.raw<JoinRequest[]>([]);
  /** Outcomes of the requests answered while the share dialog is open; cleared when it closes. */
  outcomes = $state.raw<Outcome[]>([]);
  /** Whether the share dialog is open: its feedback is shown inside it, as a toast would sit under it. */
  dialogOpen = false;

  /** The card shows while a request waits or an outcome is up (an error stays under its own row). */
  get visible(): boolean {
    return this.rows.length > 0 || this.outcomes.some((o) => !o.alert);
  }

  replace(rows: JoinRequest[] | null | undefined): void {
    this.rows = (rows ?? []).map((row) => ({ ...row, words: [...row.words] }));
  }

  /**
   * Says what became of request id: where the request was when the dialog is open, else by a toast (a dialog closed
   * meanwhile must not keep it for the next opening). It follows a change of language.
   */
  say(id: number, text: () => string, alert = false): void {
    if (!this.dialogOpen) {
      notice.showLive(text, alert ? "alert" : "status");
      return;
    }
    this.outcomes = [...this.outcomes.filter((o) => o.id !== id), { id, text, alert }];
  }

  /** Forgets what was said of request id (a new attempt). */
  unsay(id: number): void {
    this.outcomes = this.outcomes.filter((o) => o.id !== id);
  }

  clearOutcomes(): void {
    this.outcomes = [];
  }

  /** A request nobody answered in time has ended: the host is told, in the dialog when it is open, else by a toast. */
  expired(request: JoinRequest): void {
    this.remove(request.id);
    this.say(request.id, () => t("share.request.expired", { name: request.name }));
  }

  remove(id: number): void {
    this.rows = this.rows.filter((row) => row.id !== id);
  }
}

export const inviteRequests = new InviteRequests();
