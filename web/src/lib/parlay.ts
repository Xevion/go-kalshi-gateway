export interface ParlayLeg {
	side: 'yes' | 'no';
	condition: string;
	threshold?: string;
}

export function isParlayMarket(title: string): boolean {
	if (!title) return false;
	return /^(yes|no) /.test(title) && title.includes(',');
}

export function parseParlayTitle(title: string): ParlayLeg[] | null {
	if (!isParlayMarket(title)) {
		return null;
	}

	const parts = title.split(',').map((s) => s.trim());
	const legs: ParlayLeg[] = [];

	for (const part of parts) {
		const match = part.match(/^(yes|no)\s+(.+?)(?::\s*(.+))?$/);
		if (!match) continue;

		const [, side, condition, threshold] = match;
		legs.push({
			side: side as 'yes' | 'no',
			condition: condition.trim(),
			threshold: threshold?.trim()
		});
	}

	return legs.length > 0 ? legs : null;
}

export function getParlayLegCount(title: string): number {
	const legs = parseParlayTitle(title);
	return legs?.length ?? 0;
}

export function formatParlayLegShort(leg: ParlayLeg): string {
	if (leg.threshold) {
		return `${leg.condition}: ${leg.threshold}`;
	}
	return leg.condition;
}
