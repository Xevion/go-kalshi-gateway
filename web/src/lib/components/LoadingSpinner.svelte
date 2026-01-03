<script lang="ts">
	interface Props {
		size?: 'sm' | 'md';
	}

	let { size = 'md' }: Props = $props();

	const sizeClasses = {
		sm: 'h-4 w-4 border-2',
		md: 'h-6 w-6 border-2'
	};
</script>

<div
	class="animate-spin rounded-full border-zinc-600 border-t-zinc-300 {sizeClasses[size]}"
	role="status"
	aria-label="Loading"
></div>
