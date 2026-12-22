import { monthName } from '#lib/dates.ts';

export type Period = {
	id: string; fiscal_year: number; month_no: number; start_date: string; end_date: string; status: 'open' | 'submitted' | 'closed'; review_step: number; drafts: number; posted: number;
	submitted_by: string | null; submitted_at: string | null; closed_by: string | null; closed_at: string | null; closing_journal_id: string | null;
};
export const periodName = (p: Period) => monthName(p.start_date.slice(0, 7));
