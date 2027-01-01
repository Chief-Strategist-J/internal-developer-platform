export type VoteChoice = "YES" | "NO" | "ABSTAIN";

export const VOTE_LABELS: Record<VoteChoice, string> = { YES: "Yes", NO: "No", ABSTAIN: "Abstain" };

export interface DecisionMember { id: string; name: string }

export interface DecisionVoter extends DecisionMember { choice?: VoteChoice; comment?: string; castAt?: string }

export interface DecisionRecordWire {
  id: string;
  versionNo: number;
  supersedesId?: string;
  title: string;
  changeClass: string;
  subjectRef?: string;
  quorum: number;
  deadline: string;
  status: "OPEN" | "ADOPTED";
  voters: DecisionVoter[];
  tally: { yes: number; no: number; abstain: number };
  votingClosed: boolean;
  viewerEligible: boolean;
  rationale?: string;
  followUpOwnerId?: string;
  adoptedAt?: string;
  version: number;
}

export interface NewDecisionInput {
  title: string;
  changeClass: string;
  subjectRef?: string;
  voterIds: string[];
  quorum: number;
  deadline: string;
  supersedesId?: string;
}

export function decisionState(record: DecisionRecordWire): "Adopted" | "Adoptable" | "Voting open" | "Quorum not met" {
  if (record.status === "ADOPTED") return "Adopted";
  if (record.tally.yes >= record.quorum) return "Adoptable";
  return record.votingClosed ? "Quorum not met" : "Voting open";
}

export function adoptSummary(record: DecisionRecordWire): string {
  const { yes, no, abstain } = record.tally;
  return `Records adopted v${record.versionNo} with the ${yes}–${no}–${abstain} vote, the dissent and the owner. Votes can't change.`;
}

/** A datetime-local value is the viewer's local time; the API takes UTC. */
export function toDeadline(local: string): string {
  const parsed = new Date(local);
  return Number.isNaN(parsed.getTime()) ? "" : parsed.toISOString();
}
