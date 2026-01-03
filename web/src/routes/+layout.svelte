<script lang="ts">
	import './layout.css';
	import '@fontsource/inter/400.css';
	import '@fontsource/inter/500.css';
	import favicon from '$lib/assets/favicon.svg';
	import { auth } from '$lib/stores/auth.svelte';
	import { onMount } from 'svelte';
	import { page } from '$app/stores';
	import { resolve } from '$app/paths';
	import { OverlayScrollbarsComponent } from 'overlayscrollbars-svelte';

	let { children } = $props();

	let keyInput = $state('');
	let showSettings = $state(false);

	onMount(() => {
		// Check for key in URL query param
		const urlKey = $page.url.searchParams.get('key');
		if (urlKey) {
			auth.setKey(urlKey);
			// Clean URL
			const url = new URL(window.location.href);
			url.searchParams.delete('key');
			history.replaceState({}, '', url.pathname + url.search);
		} else {
			auth.init();
		}

		if (auth.key) {
			keyInput = auth.key;
		}
	});

	function saveKey() {
		if (keyInput.trim()) {
			auth.setKey(keyInput.trim());
			showSettings = false;
		}
	}

	function clearKey() {
		auth.clearKey();
		keyInput = '';
	}

	function copyShareLink() {
		if (auth.key) {
			const url = new URL(window.location.href);
			url.searchParams.set('key', auth.key);
			navigator.clipboard.writeText(url.toString());
		}
	}

	const navLinks = [
		{ route: '/' as const, label: 'Status' },
		{ route: '/markets' as const, label: 'Markets' },
		{ route: '/categories' as const, label: 'Categories' }
	];
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
</svelte:head>

<OverlayScrollbarsComponent
	defer
	element="div"
	options={{ scrollbars: { autoHide: 'leave', autoHideDelay: 400 } }}
	class="h-screen"
>
	<div class="min-h-full p-4 pt-12">
		<div class="mx-auto w-full max-w-2xl">
			<!-- Header -->
			<header class="flex items-center justify-between mb-4 pb-3 border-b border-zinc-800">
				<nav class="flex items-center gap-4">
					<span class="text-zinc-500 text-xs font-medium tracking-wide uppercase"
						>Kalshi Gateway</span
					>
					<div class="flex gap-3">
					{#each navLinks as link (link.route)}
						<a
							href={resolve(link.route)}
							class="text-xs hover:text-zinc-100 transition-colors {$page.url.pathname ===
							link.route
								? 'text-zinc-100'
								: 'text-zinc-500'}"
						>
							{link.label}
						</a>
					{/each}
					</div>
				</nav>
				<button
					onclick={() => (showSettings = !showSettings)}
					class="text-xs px-2 py-1 rounded border transition-colors cursor-pointer {auth.isAuthenticated
						? 'border-emerald-700/50 text-emerald-400 hover:bg-emerald-900/30'
						: 'border-zinc-700 text-zinc-500 hover:bg-zinc-800'}"
				>
					{auth.isAuthenticated ? 'Key Set' : 'Set Key'}
				</button>
			</header>

			<!-- Settings Panel -->
			{#if showSettings}
				<div class="mb-4 p-3 rounded border border-zinc-800 bg-zinc-900/50">
					<div class="flex gap-2 mb-2">
						<input
							type="password"
							bind:value={keyInput}
							placeholder="Enter API key"
							class="flex-1 px-2 py-1 text-xs rounded border border-zinc-700 bg-zinc-900 text-zinc-200 placeholder:text-zinc-600 focus:outline-none focus:border-zinc-600"
						/>
						<button
							onclick={saveKey}
							class="px-2 py-1 text-xs rounded bg-zinc-800 hover:bg-zinc-700 border border-zinc-700 transition-colors cursor-pointer"
						>
							Save
						</button>
					</div>
					<div class="flex gap-2 text-xs">
						{#if auth.isAuthenticated}
							<button
								onclick={copyShareLink}
								class="text-zinc-500 hover:text-zinc-300 transition-colors cursor-pointer"
							>
								Copy share link
							</button>
							<span class="text-zinc-700">|</span>
							<button
								onclick={clearKey}
								class="text-red-500 hover:text-red-400 transition-colors cursor-pointer"
							>
								Clear key
							</button>
						{/if}
					</div>
				</div>
			{/if}

			<!-- Content -->
			<main>
				{@render children()}
			</main>
		</div>
	</div>
</OverlayScrollbarsComponent>
