<script lang="ts">
  import { memory } from '../lib/format'
  import type { Machine } from '../lib/types'

  let { machine }: { machine: Machine } = $props()

  const systems: Record<string, string> = { windows: 'Windows', darwin: 'macOS', linux: 'Linux' }
  const kinds: Record<string, string> = { amd64: '64-bit', arm64: 'ARM, 64-bit' }
</script>

<dl class="tt-facts">
  <dt>Processor</dt>
  <dd>{machine.cpu || 'Unknown'}, {machine.cores} cores</dd>
  <dt>Memory</dt>
  <dd>{memory(machine.totalMemory)}, {memory(machine.freeMemory)} free now</dd>
  <dt>System</dt>
  <dd>{systems[machine.os] ?? machine.os} ({kinds[machine.arch] ?? machine.arch})</dd>
</dl>
