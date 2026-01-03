<script lang="ts">
	import { onMount } from 'svelte';
	import { getMarkets } from '$lib/api';
	import { ErrorInline, StatusBadge, Pagination, Skeleton } from '$lib';
	import { isParlayMarket, getParlayLegCount } from '$lib/parlay';
	import type { Market } from '$lib/types';
	import { resolve } from '$app/paths';
	import { autoColumnWidth } from '$lib/actions/autoColumnWidth';

	let markets = $state<Market[]>([]);
	let loading = $state(true);
	let error = $state<string | null>(null);
	let cursor = $state('');
	let cursorHistory = $state<string[]>([]);

	let statusFilter = $state('');
	let tickerSearch = $state('');

	async function fetchMarkets(newCursor?: string) {
		loading = true;
		error = null;
		try {
			const params: Parameters<typeof getMarkets>[0] = {
				limit: 20,
				cursor: newCursor
			};
			if (statusFilter) params.status = statusFilter;

			const result = await getMarkets(params);
			markets = result.markets;
			cursor = result.cursor;
		} catch (e) {
			error = e instanceof Error ? e.message : 'Failed to fetch markets';
		} finally {
			loading = false;
		}
	}

	onMount(() => {
		fetchMarkets();
	});

	function applyFilters() {
		cursorHistory = [];
		fetchMarkets();
	}

	function nextPage() {
		if (cursor) {
			cursorHistory = [...cursorHistory, cursor];
			fetchMarkets(cursor);
		}
	}

	function prevPage() {
		if (cursorHistory.length > 0) {
			const prev = cursorHistory[cursorHistory.length - 2];
			cursorHistory = cursorHistory.slice(0, -1);
			fetchMarkets(prev);
		}
	}

	function formatPrice(cents: number): string {
		return `${cents}¢`;
	}

	const filteredMarkets = $derived(
		tickerSearch
			? markets.filter(
					(m) =>
						m.ticker.toLowerCase().includes(tickerSearch.toLowerCase()) ||
						m.title.toLowerCase().includes(tickerSearch.toLowerCase())
				)
			: markets
	);
</script>

<div class="space-y-4">
	<!-- Filters -->
	<div class="flex gap-2 items-center">
		<input
			type="text"
			bind:value={tickerSearch}
			placeholder="Search ticker or title..."
			class="flex-1 px-2 py-1.5 text-xs rounded border border-zinc-700 bg-zinc-900 text-zinc-200 placeholder:text-zinc-600 focus:outline-none focus:border-zinc-600"
		/>
		<select
			bind:value={statusFilter}
			onchange={applyFilters}
			class="px-2 py-1.5 text-xs rounded border border-zinc-700 bg-zinc-900 text-zinc-200 focus:outline-none focus:border-zinc-600 cursor-pointer"
		>
			<option value="">All Status</option>
			<option value="open">Open</option>
			<option value="closed">Closed</option>
			<option value="settled">Settled</option>
		</select>
	</div>

	<!-- Markets Table -->
	<div class="rounded border border-zinc-800 overflow-hidden flex flex-col">
		{#if loading}
			<div class="flex w-full text-xs bg-zinc-900/50 border-b border-zinc-800">
				<div class="px-3 py-2 font-medium text-zinc-500 w-40 shrink-0 truncate">Ticker</div>
				<div class="px-3 py-2 font-medium text-zinc-500 flex-1 min-w-0 truncate">Title</div>
				<div class="px-3 py-2 font-medium text-zinc-500 w-16 shrink-0 text-center">Status</div>
				<div class="px-3 py-2 font-medium text-zinc-500 w-14 shrink-0 text-right">Last</div>
				<div class="px-3 py-2 font-medium text-zinc-500 w-20 shrink-0 text-right">Vol 24h</div>
			</div>
			<div class="divide-y divide-zinc-800/50">
				{#each Array.from({ length: 8 }, (_, i) => i) as i (i)}
					<div class="flex w-full text-xs">
						<div class="px-3 py-2 w-40 shrink-0 truncate"><Skeleton class="h-4 w-24" /></div>
						<div class="px-3 py-2 flex-1 min-w-0 truncate"><Skeleton class="h-4 w-40" /></div>
						<div class="px-3 py-2 w-16 shrink-0 text-center"><Skeleton class="h-4 w-14 mx-auto" /></div>
						<div class="px-3 py-2 w-14 shrink-0 text-right"><Skeleton class="h-4 w-10 ml-auto" /></div>
						<div class="px-3 py-2 w-20 shrink-0 text-right"><Skeleton class="h-4 w-12 ml-auto" /></div>
					</div>
				{/each}
			</div>
		{:else if error}
			<div class="p-4">
				<ErrorInline message={error} onRetry={() => fetchMarkets()} />
			</div>
		{:else if filteredMarkets.length === 0}
			<div class="p-4 text-xs text-zinc-500 text-center">No markets found</div>
		{:else}
			<div
				class="w-full"
				use:autoColumnWidth={{
					columns: [
						{ selector: '[data-col="ticker"]', minWidth: 80, shrinkPriority: 3 },
						{ selector: '[data-col="title"]', minWidth: 100, shrinkPriority: 2 },
						{ selector: '[data-col="status"]', minWidth: 50, shrinkPriority: 1 }
					],
					fixedSelector: '[data-col="fixed"]'
				}}
			>
				<div class="flex w-full text-xs bg-zinc-900/50 border-b border-zinc-800">
					<div data-col="ticker" class="px-3 py-2 font-medium text-zinc-500 truncate">Ticker</div>
					<div data-col="title" class="px-3 py-2 font-medium text-zinc-500 truncate">Title</div>
					<div data-col="status" class="px-3 py-2 font-medium text-zinc-500 text-center whitespace-nowrap">Status</div>
					<div data-col="fixed" class="px-3 py-2 font-medium text-zinc-500 w-14 shrink-0 text-right">Last</div>
					<div data-col="fixed" class="px-3 py-2 font-medium text-zinc-500 w-20 shrink-0 text-right">Vol 24h</div>
				</div>
				<div class="divide-y divide-zinc-800/50">
					{#each filteredMarkets as market (market.ticker)}
						<div data-row class="flex w-full text-xs hover:bg-zinc-900/30 transition-colors items-center">
							<div data-col="ticker" class="px-3 py-2 truncate overflow-hidden">
								<a
									href={resolve('/markets/[ticker]', { ticker: market.ticker })}
									class="text-zinc-300 hover:text-zinc-100 font-mono block truncate"
									title={market.ticker}
								>
									{market.ticker}
								</a>
							</div>
							<div data-col="title" class="px-3 py-2 truncate overflow-hidden">
								{#if isParlayMarket(market.title)}
									<div class="flex items-center gap-2 min-w-0">
										<span
											class="inline-flex items-center px-2 py-0.5 rounded text-[10px] font-medium bg-zinc-800 text-zinc-400 border border-zinc-700 shrink-0 whitespace-nowrap"
										>
											{getParlayLegCount(market.title)} legs
										</span>
										<span class="text-zinc-600 text-xs shrink-0 whitespace-nowrap">Parlay</span>
									</div>
								{:else}
									<span class="truncate block text-zinc-400" title={market.title}>
										{market.title}
									</span>
								{/if}
							</div>
							<div data-col="status" class="px-3 py-2 text-center whitespace-nowrap">
								<StatusBadge status={market.status} />
							</div>
							<div data-col="fixed" class="px-3 py-2 w-14 shrink-0 text-right text-zinc-300 font-mono whitespace-nowrap">
								{formatPrice(market.last_price)}
							</div>
							<div data-col="fixed" class="px-3 py-2 w-20 shrink-0 text-right text-zinc-400 whitespace-nowrap">
								{market.volume_24h.toLocaleString()}
							</div>
						</div>
					{/each}
				</div>
			</div>
		{/if}
	</div>

	<!-- Pagination -->
	{#if !loading && !error && (cursor || cursorHistory.length > 0)}
		<div class="flex justify-center">
			<Pagination
				{cursor}
				onNext={nextPage}
				onPrev={prevPage}
				hasPrev={cursorHistory.length > 0}
			/>
		</div>
	{/if}
</div>
