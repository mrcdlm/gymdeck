<script lang="ts">
  import { parseCount } from './format'

  interface Props {
    label: string
    value: number
    min: number
    max: number
  }
  let { label, value = $bindable(), min, max }: Props = $props()

  function take(field: HTMLInputElement) {
    const n = parseCount(field.value)
    if (n !== null) value = Math.min(max, Math.max(min, n))
    field.value = String(value)
  }
</script>

<label>{label} <input {value} inputmode="numeric" autocomplete="off" onfocus={(e) => e.currentTarget.select()} onchange={(e) => take(e.currentTarget)} /></label>
