<script lang="ts">
    import Time from "svelte-time";

    interface Props {
        timestamp: string;
    }

    let { timestamp }: Props = $props();

    // Full format for title tooltip (shown on hover)
    const fullFormat = "MMM D, YYYY h:mm:ss A";
</script>

<Time {timestamp} relative live format={fullFormat} />
