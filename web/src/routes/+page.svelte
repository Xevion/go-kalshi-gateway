<script lang="ts">
	import { onMount } from 'svelte';
	import { getExchangeStatus } from '$lib/api';
	import { ErrorInline, StatusBadge, RelativeTime, Skeleton } from '$lib';
	import type { ExchangeStatus } from '$lib/types';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';

	let status = $state<ExchangeStatus | null>(null);
	let loading = $state(true);
	let error = $state<string | null>(null);

	let tickerInput = $state('');

	async function fetchStatus() {
		loading = true;
		error = null;
		try {
			status = await getExchangeStatus();
		} catch (e) {
			error = e instanceof Error ? e.message : 'Failed to fetch status';
		} finally {
			loading = false;
		}
	}

	onMount(() => {
		fetchStatus();
	});

	function goToMarket() {
		if (tickerInput.trim()) {
			goto(resolve('/markets/[ticker]', { ticker: tickerInput.trim().toUpperCase() }));
		}
	}
</script>

<div class="space-y-4">
	<!-- Exchange Status -->
	<section class="p-4 rounded border border-zinc-800 bg-zinc-900/30">
		<h2 class="text-xs font-medium text-zinc-500 uppercase tracking-wide mb-3">Exchange Status</h2>

		{#if loading}
			<div class="space-y-2">
				<div class="flex items-center gap-2">
					<Skeleton class="h-3 w-16" />
					<Skeleton class="h-5 w-14" />
				</div>
				<div class="flex items-center gap-2">
					<Skeleton class="h-3 w-14" />
					<Skeleton class="h-5 w-12" />
				</div>
			</div>
		{:else if error}
			<ErrorInline message={error} onRetry={fetchStatus} />
		{:else if status}
			<div class="space-y-2 text-xs">
				<div class="flex items-center gap-2">
					<span class="text-zinc-500">Exchange:</span>
					<StatusBadge status={status.exchange_active ? 'active' : 'inactive'} />
				</div>
				<div class="flex items-center gap-2">
					<span class="text-zinc-500">Trading:</span>
					<StatusBadge status={status.trading_active ? 'open' : 'closed'} />
				</div>
				<div class="text-zinc-600 text-[10px] mt-2">
					Fetched <RelativeTime timestamp={status.fetched_at} />
				</div>
			</div>
		{/if}
	</section>

	<!-- Quick Market Lookup -->
	<section class="p-4 rounded border border-zinc-800 bg-zinc-900/30">
		<h2 class="text-xs font-medium text-zinc-500 uppercase tracking-wide mb-3">Market Lookup</h2>
		<form onsubmit={(e) => { e.preventDefault(); goToMarket(); }} class="flex gap-2">
			<input
				type="text"
				bind:value={tickerInput}
				placeholder="Enter ticker (e.g. KXBTC-..."
				class="flex-1 px-2 py-1.5 text-xs rounded border border-zinc-700 bg-zinc-900 text-zinc-200 placeholder:text-zinc-600 focus:outline-none focus:border-zinc-600"
			/>
			<button
				type="submit"
				class="px-3 py-1.5 text-xs rounded bg-zinc-800 hover:bg-zinc-700 border border-zinc-700 transition-colors cursor-pointer"
			>
				Go
			</button>
		</form>
	</section>

</div>
