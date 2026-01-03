/**
 * Svelte action that dynamically sizes flexible columns based on content.
 * Measures natural content width and distributes available space proportionally.
 */

export interface ColumnConfig {
	/** CSS selector for cells in this column */
	selector: string;
	/** Minimum width in pixels */
	minWidth?: number;
	/** Maximum width in pixels */
	maxWidth?: number;
	/** Whether this column can shrink (default: true) */
	shrink?: boolean;
	/** Shrink priority - higher means shrinks first (default: 1) */
	shrinkPriority?: number;
}

export interface AutoColumnWidthOptions {
	/** Column configurations for flexible columns */
	columns: ColumnConfig[];
	/** Selector for fixed-width columns to exclude from calculations */
	fixedSelector?: string;
}

export function autoColumnWidth(node: HTMLElement, options: AutoColumnWidthOptions) {
	let resizeObserver: ResizeObserver | null = null;

	function calculateWidths() {
		const containerWidth = node.offsetWidth;
		if (containerWidth === 0) return;

		// Get all rows (skip header)
		const rows = Array.from(node.querySelectorAll('[data-row]')) as HTMLElement[];
		if (rows.length === 0) return;

		// Calculate fixed columns total width
		let fixedWidth = 0;
		if (options.fixedSelector) {
			const fixedCells = node.querySelectorAll(options.fixedSelector);
			fixedCells.forEach((cell) => {
				if (cell instanceof HTMLElement) {
					fixedWidth += cell.offsetWidth;
				}
			});
			// Divide by number of rows to get per-row fixed width
			fixedWidth = fixedWidth / Math.max(rows.length, 1);
		}

		// Measure natural content width for each flexible column
		const columnWidths: Map<string, number[]> = new Map();
		
		options.columns.forEach((col) => {
			columnWidths.set(col.selector, []);
		});

		// Temporarily remove truncation to measure natural width
		const cells: { el: HTMLElement; originalStyles: string }[] = [];
		options.columns.forEach((col) => {
			node.querySelectorAll(col.selector).forEach((cell) => {
				if (cell instanceof HTMLElement) {
					cells.push({ el: cell, originalStyles: cell.style.cssText });
					cell.style.width = 'auto';
					cell.style.maxWidth = 'none';
					cell.style.overflow = 'visible';
					cell.style.textOverflow = 'clip';
					cell.style.whiteSpace = 'nowrap';
				}
			});
		});

		// Force reflow
		void node.offsetHeight;

		// Measure natural widths
		options.columns.forEach((col) => {
			const widths = columnWidths.get(col.selector)!;
			node.querySelectorAll(col.selector).forEach((cell) => {
				if (cell instanceof HTMLElement) {
					widths.push(cell.scrollWidth);
				}
			});
		});

		// Restore original styles
		cells.forEach(({ el, originalStyles }) => {
			el.style.cssText = originalStyles;
		});

		// Calculate max natural width for each column
		const maxWidths: Map<string, number> = new Map();
		options.columns.forEach((col) => {
			const widths = columnWidths.get(col.selector)!;
			const maxNatural = Math.max(...widths, 0);
			const min = col.minWidth ?? 50;
			const max = col.maxWidth ?? Infinity;
			maxWidths.set(col.selector, Math.min(Math.max(maxNatural, min), max));
		});

		// Calculate total desired width
		let totalDesired = 0;
		maxWidths.forEach((width) => {
			totalDesired += width;
		});

		const availableForFlex = containerWidth - fixedWidth;

		// If content fits, use natural widths; otherwise, distribute proportionally
		if (totalDesired <= availableForFlex) {
			// Content fits - use natural widths, give extra to lowest priority
			const extra = availableForFlex - totalDesired;
			const lowestPriority = options.columns.reduce((min, col) => 
				Math.min(min, col.shrinkPriority ?? 1), Infinity);
			const lowestPriorityCol = options.columns.find(
				(col) => (col.shrinkPriority ?? 1) === lowestPriority
			);
			
			options.columns.forEach((col) => {
				const width = maxWidths.get(col.selector)!;
				const finalWidth = col === lowestPriorityCol ? width + extra : width;
				node.querySelectorAll(col.selector).forEach((cell) => {
					if (cell instanceof HTMLElement) {
						cell.style.width = `${finalWidth}px`;
						cell.style.minWidth = `${col.minWidth ?? 50}px`;
						cell.style.maxWidth = `${finalWidth}px`;
					}
				});
			});
		} else {
			// Content doesn't fit - shrink proportionally based on priority
			const overflow = totalDesired - availableForFlex;
			
			// Sort by shrink priority (higher shrinks first)
			const sortedCols = [...options.columns]
				.filter((col) => col.shrink !== false)
				.sort((a, b) => (b.shrinkPriority ?? 1) - (a.shrinkPriority ?? 1));

			let remainingOverflow = overflow;
			const finalWidths: Map<string, number> = new Map(maxWidths);

			for (const col of sortedCols) {
				if (remainingOverflow <= 0) break;
				
				const currentWidth = finalWidths.get(col.selector)!;
				const minWidth = col.minWidth ?? 50;
				const canShrink = currentWidth - minWidth;
				const shrinkAmount = Math.min(canShrink, remainingOverflow);
				
				finalWidths.set(col.selector, currentWidth - shrinkAmount);
				remainingOverflow -= shrinkAmount;
			}

			options.columns.forEach((col) => {
				const width = finalWidths.get(col.selector)!;
				node.querySelectorAll(col.selector).forEach((cell) => {
					if (cell instanceof HTMLElement) {
						cell.style.width = `${width}px`;
						cell.style.minWidth = `${col.minWidth ?? 50}px`;
						cell.style.maxWidth = `${width}px`;
					}
				});
			});
		}
	}

	function setup() {
		// Initial calculation after render
		requestAnimationFrame(() => {
			calculateWidths();
		});

		// Observe container resize
		resizeObserver = new ResizeObserver(() => {
			calculateWidths();
		});
		resizeObserver.observe(node);
	}

	setup();

	return {
		update(newOptions: AutoColumnWidthOptions) {
			options = newOptions;
			calculateWidths();
		},
		destroy() {
			resizeObserver?.disconnect();
		}
	};
}
