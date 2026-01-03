<script lang="ts">
	import { page } from '$app/stores';
	import { resolve } from '$app/paths';
	import { getMarket, getEventOverview } from '$lib/api';
	import { ErrorInline, StatusBadge, RelativeTime, Skeleton } from '$lib';
	import { isParlayMarket, parseParlayTitle } from '$lib/parlay';
	import type { RichMarket, EventOverview } from '$lib/types';

	let richMarket = $state<RichMarket | null>(null);
	let eventOverview = $state<EventOverview | null>(null);
	let loading = $state(true);
	let error = $state<string | null>(null);

	$effect(() => {
		const ticker = $page.params.ticker;
		if (ticker) {
			fetchMarket(ticker);
		}
	});

	async function fetchMarket(ticker: string) {
		loading = true;
		error = null;
		eventOverview = null;
		try {
			richMarket = await getMarket(ticker);
			
			// If it's a parlay market, fetch event data for better context
			if (richMarket?.market && isParlayMarket(richMarket.market.title)) {
				try {
					eventOverview = await getEventOverview(richMarket.market.event_ticker);
				} catch (e) {
					// Event fetch is optional, don't fail the whole page
					console.warn('Failed to fetch event overview:', e);
				}
			}
		} catch (e) {
			error = e instanceof Error ? e.message : 'Failed to fetch market';
		} finally {
			loading = false;
		}
	}

	function formatPrice(cents: number): string {
		return `${cents}¢`;
	}
</script>

<div class="space-y-4">
	<!-- Back link -->
	<div>
		<a href={resolve('/markets')} class="text-xs text-zinc-500 hover:text-zinc-300 transition-colors">
			&#8592; Back to markets
		</a>
	</div>

	{#if loading}
		<div class="space-y-4">
			<section class="p-4 rounded border border-zinc-800 bg-zinc-900/30">
				<div class="flex items-start justify-between mb-3">
					<div class="space-y-2">
						<Skeleton class="h-4 w-48" />
						<Skeleton class="h-3 w-64" />
					</div>
					<Skeleton class="h-5 w-20" />
				</div>
				<div class="grid grid-cols-2 sm:grid-cols-4 gap-4 mt-4">
					<div class="space-y-1">
						<Skeleton class="h-3 w-16" />
						<Skeleton class="h-5 w-12" />
					</div>
					<div class="space-y-1">
						<Skeleton class="h-3 w-16" />
						<Skeleton class="h-5 w-20" />
					</div>
					<div class="space-y-1">
						<Skeleton class="h-3 w-16" />
						<Skeleton class="h-5 w-12" />
					</div>
					<div class="space-y-1">
						<Skeleton class="h-3 w-16" />
						<Skeleton class="h-5 w-12" />
					</div>
				</div>
			</section>
			<section class="p-4 rounded border border-zinc-800 bg-zinc-900/30">
				<Skeleton class="h-3 w-24 mb-3" />
				<div class="grid grid-cols-2 gap-4">
					<div class="space-y-2">
						<Skeleton class="h-3 w-16" />
						<Skeleton class="h-4 w-full" />
						<Skeleton class="h-4 w-full" />
					</div>
					<div class="space-y-2">
						<Skeleton class="h-3 w-16" />
						<Skeleton class="h-4 w-full" />
						<Skeleton class="h-4 w-full" />
					</div>
				</div>
			</section>
		</div>
	{:else if error}
		<div class="p-4 rounded border border-zinc-800">
			<ErrorInline message={error} onRetry={() => {
				const ticker = $page.params.ticker;
				if (ticker) fetchMarket(ticker);
			}} />
		</div>
	{:else if richMarket}
		{@const market = richMarket.market}
		{@const parlayLegs = parseParlayTitle(market.title)}
		
		<!-- Market Header -->
		<section class="p-4 rounded border border-zinc-800 bg-zinc-900/30">
			<div class="flex items-start justify-between mb-3">
				<div class="flex-1">
					<h1 class="text-sm font-medium text-zinc-200 font-mono">{market.ticker}</h1>
					
					{#if parlayLegs}
						<!-- Parlay Market Display -->
						{#if eventOverview}
							<div class="mt-2 flex items-center gap-2">
								<span class="text-xs text-zinc-400">{eventOverview.event.title}</span>
								<span
									class="inline-flex items-center px-2 py-0.5 rounded text-[10px] font-medium bg-zinc-800 text-zinc-400 border border-zinc-700"
								>
									{parlayLegs.length} legs
								</span>
							</div>
						{:else}
							<div class="mt-2">
								<span
									class="inline-flex items-center px-2 py-0.5 rounded text-[10px] font-medium bg-zinc-800 text-zinc-400 border border-zinc-700"
								>
									{parlayLegs.length}-leg parlay
								</span>
							</div>
						{/if}
						
						<div class="mt-3 space-y-1.5">
							{#each parlayLegs as leg}
								<div class="flex items-start gap-2 text-xs">
									<span
										class="inline-flex items-center px-1.5 py-0.5 rounded text-[10px] font-medium shrink-0 {leg.side ===
										'yes'
											? 'bg-emerald-900/30 text-emerald-400 border border-emerald-800/50'
											: 'bg-red-900/30 text-red-400 border border-red-800/50'}"
									>
										{leg.side.toUpperCase()}
									</span>
									<span class="text-zinc-400">
										{leg.condition}{#if leg.threshold}<span class="text-zinc-500">: {leg.threshold}</span
											>{/if}
									</span>
								</div>
							{/each}
						</div>
					{:else}
						<!-- Standard Market Display -->
						<p class="text-xs text-zinc-500 mt-1">{market.title}</p>
						{#if market.subtitle}
							<p class="text-xs text-zinc-600 mt-0.5">{market.subtitle}</p>
						{/if}
					{/if}
				</div>
				<StatusBadge status={market.status} size="md" />
			</div>

			<div class="grid grid-cols-2 sm:grid-cols-4 gap-4 text-xs mt-4">
				<div>
					<span class="text-zinc-500 block">Last Price</span>
					<span class="text-zinc-200 font-mono text-sm">{formatPrice(market.last_price)}</span>
				</div>
				<div>
					<span class="text-zinc-500 block">Yes Bid/Ask</span>
					<span class="text-zinc-200 font-mono"
						>{formatPrice(market.yes_bid)} / {formatPrice(market.yes_ask)}</span
					>
				</div>
				<div>
					<span class="text-zinc-500 block">Volume 24h</span>
					<span class="text-zinc-200">{market.volume_24h.toLocaleString()}</span>
				</div>
				<div>
					<span class="text-zinc-500 block">Open Interest</span>
					<span class="text-zinc-200">{market.open_interest.toLocaleString()}</span>
				</div>
			</div>

			<div class="text-[10px] text-zinc-600 mt-4">
				Fetched <RelativeTime timestamp={richMarket.fetched_at} />
			</div>
		</section>

		<!-- Orderbook -->
		{#if richMarket.orderbook}
			{@const yesOrders = richMarket.orderbook.yes ?? []}
			{@const noOrders = richMarket.orderbook.no ?? []}
			<section class="p-4 rounded border border-zinc-800 bg-zinc-900/30">
				<div class="flex items-center justify-between mb-3">
					<h2 class="text-xs font-medium text-zinc-500 uppercase tracking-wide">Orderbook</h2>
					<div class="text-[10px] text-zinc-600">Bids to buy each side</div>
				</div>
				<div class="grid grid-cols-2 gap-4">
					<!-- Yes Side -->
					<div>
						<div class="text-xs font-medium text-emerald-400 mb-2">Yes Bids</div>
						{#if yesOrders.length === 0}
							<div class="text-xs text-zinc-600">—</div>
						{:else}
							<table class="w-full text-xs">
								<thead>
									<tr class="text-zinc-500">
										<th class="text-left font-medium">Price</th>
										<th class="text-right font-medium">Qty</th>
									</tr>
								</thead>
								<tbody class="divide-y divide-zinc-800/30">
									{#each yesOrders.slice(0, 5) as level (level.price)}
										<tr>
											<td class="text-zinc-300 font-mono py-0.5">{formatPrice(level.price)}</td>
											<td class="text-zinc-400 text-right py-0.5">{level.quantity}</td>
										</tr>
									{/each}
								</tbody>
							</table>
						{/if}
					</div>
					<!-- No Side -->
					<div>
						<div class="text-xs font-medium text-red-400 mb-2">No Bids</div>
						{#if noOrders.length === 0}
							<div class="text-xs text-zinc-600">—</div>
						{:else}
							<table class="w-full text-xs">
								<thead>
									<tr class="text-zinc-500">
										<th class="text-left font-medium">Price</th>
										<th class="text-right font-medium">Qty</th>
									</tr>
								</thead>
								<tbody class="divide-y divide-zinc-800/30">
									{#each noOrders.slice(0, 5) as level (level.price)}
										<tr>
											<td class="text-zinc-300 font-mono py-0.5">{formatPrice(level.price)}</td>
											<td class="text-zinc-400 text-right py-0.5">{level.quantity}</td>
										</tr>
									{/each}
								</tbody>
							</table>
						{/if}
					</div>
				</div>
			</section>
		{/if}

		<!-- Recent Trades -->
		{#if richMarket.recent_trades && richMarket.recent_trades.length > 0}
			<section class="p-4 rounded border border-zinc-800 bg-zinc-900/30">
				<h2 class="text-xs font-medium text-zinc-500 uppercase tracking-wide mb-3">
					Recent Trades
				</h2>
				<table class="w-full text-xs">
					<thead>
						<tr class="text-zinc-500 border-b border-zinc-800">
							<th class="text-left font-medium pb-2">Time</th>
							<th class="text-left font-medium pb-2">Side</th>
							<th class="text-right font-medium pb-2">Price</th>
							<th class="text-right font-medium pb-2">Qty</th>
						</tr>
					</thead>
					<tbody class="divide-y divide-zinc-800/30">
						{#each richMarket.recent_trades.slice(0, 10) as trade (trade.trade_id)}
							<tr>
								<td class="text-zinc-500 py-1">
									<RelativeTime timestamp={trade.created_time} />
								</td>
								<td class="py-1">
									<span
										class={trade.taker_side === 'yes' ? 'text-emerald-400' : 'text-red-400'}
									>
										{trade.taker_side.toUpperCase()}
									</span>
								</td>
								<td class="text-zinc-300 text-right font-mono py-1">
									{formatPrice(trade.taker_side === 'yes' ? trade.yes_price : trade.no_price)}
								</td>
								<td class="text-zinc-400 text-right py-1">{trade.count}</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</section>
		{/if}
	{/if}
</div>
