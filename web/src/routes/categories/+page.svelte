<script lang="ts">
	import { onMount } from 'svelte';
	import { resolve } from '$app/paths';
	import { getCategories, getSeriesByCategory } from '$lib/api';
	import { LoadingSpinner, ErrorInline, Skeleton } from '$lib';
	import type { CategoriesTags, Series } from '$lib/types';

	let categories = $state<CategoriesTags | null>(null);
	let loading = $state(true);
	let error = $state<string | null>(null);

	let expandedCategory = $state<string | null>(null);
	let seriesLoading = $state(false);
	let seriesError = $state<string | null>(null);
	let seriesData = $state<Series[]>([]);

	async function fetchCategories() {
		loading = true;
		error = null;
		try {
			const result = await getCategories();
			categories = result.categories;
		} catch (e) {
			error = e instanceof Error ? e.message : 'Failed to fetch categories';
		} finally {
			loading = false;
		}
	}

	async function toggleCategory(category: string) {
		if (expandedCategory === category) {
			expandedCategory = null;
			seriesData = [];
			return;
		}

		expandedCategory = category;
		seriesLoading = true;
		seriesError = null;
		seriesData = [];

		try {
			const result = await getSeriesByCategory(category);
			seriesData = result.series;
		} catch (e) {
			seriesError = e instanceof Error ? e.message : 'Failed to fetch series';
		} finally {
			seriesLoading = false;
		}
	}

	onMount(() => {
		fetchCategories();
	});
</script>

<div class="space-y-4">
	<section class="rounded border border-zinc-800 bg-zinc-900/30">
		<h2
			class="text-xs font-medium text-zinc-500 uppercase tracking-wide p-4 border-b border-zinc-800"
		>
			Categories
		</h2>

		{#if loading}
			<div class="divide-y divide-zinc-800/50">
				{#each Array.from({ length: 6 }, (_, i) => i) as i (i)}
					<div class="px-4 py-2">
						<Skeleton class="h-4 w-32" />
					</div>
				{/each}
			</div>
		{:else if error}
			<div class="p-4">
				<ErrorInline message={error} onRetry={fetchCategories} />
			</div>
		{:else if categories}
			{@const categoryNames = Object.keys(categories).sort()}
			{#if categoryNames.length === 0}
				<div class="p-4 text-xs text-zinc-500 text-center">No categories found</div>
			{:else}
				<div class="divide-y divide-zinc-800/50">
					{#each categoryNames as category (category)}
						<div>
							<button
								onclick={() => toggleCategory(category)}
								class="w-full px-4 py-2 text-left text-xs hover:bg-zinc-800/30 transition-colors flex items-center justify-between cursor-pointer"
							>
								<span class="text-zinc-200 font-medium">{category}</span>
								<span class="text-zinc-600 text-[10px]">
									{categories[category]?.length || 0} tags
								</span>
							</button>

							{#if expandedCategory === category}
								<div class="pl-4 pb-3 border-l-2 border-zinc-700 ml-4 bg-zinc-900/70">
									{#if seriesLoading}
										<div class="flex justify-center py-4">
											<LoadingSpinner size="sm" />
										</div>
									{:else if seriesError}
										<ErrorInline message={seriesError} onRetry={() => toggleCategory(category)} />
									{:else if seriesData.length === 0}
										<div class="text-xs text-zinc-600 py-2">No series found</div>
									{:else}
										<div class="space-y-1 pt-2">
											{#each seriesData as series (series.ticker)}
												{@const seriesUrl = `${resolve('/markets')}?series_ticker=${encodeURIComponent(series.ticker)}`}
												<a
													href={seriesUrl}
													class="block px-2 py-1.5 rounded hover:bg-zinc-800/50 transition-colors"
												>
													<div class="text-xs text-zinc-400 font-mono">{series.ticker}</div>
													<div class="text-[10px] text-zinc-500">{series.title}</div>
												</a>
											{/each}
										</div>
									{/if}

									<!-- Tags -->
									{#if categories[category] && categories[category].length > 0}
										<div class="mt-3 pt-3 border-t border-zinc-800/50">
											<div class="text-[10px] text-zinc-600 mb-2">Tags</div>
											<div class="flex flex-wrap gap-1">
												{#each categories[category] as tag (tag)}
													<span
														class="px-1.5 py-0.5 text-[10px] rounded bg-zinc-800 text-zinc-400 border border-zinc-700/50"
													>
														{tag}
													</span>
												{/each}
											</div>
										</div>
									{/if}
								</div>
							{/if}
						</div>
					{/each}
				</div>
			{/if}
		{/if}
	</section>
</div>
