<script lang="ts" module>
  import arrowLeft from 'bootstrap-icons/icons/arrow-left.svg?raw'
  import arrowRepeat from 'bootstrap-icons/icons/arrow-repeat.svg?raw'
  import bookmark from 'bootstrap-icons/icons/bookmark.svg?raw'
  import boxArrow from 'bootstrap-icons/icons/box-arrow-up-right.svg?raw'
  import check from 'bootstrap-icons/icons/check2.svg?raw'
  import checkCircle from 'bootstrap-icons/icons/check-circle.svg?raw'
  import chevronDown from 'bootstrap-icons/icons/chevron-down.svg?raw'
  import chevronRight from 'bootstrap-icons/icons/chevron-right.svg?raw'
  import close from 'bootstrap-icons/icons/x-lg.svg?raw'
  import columns from 'bootstrap-icons/icons/layout-three-columns.svg?raw'
  import dots from 'bootstrap-icons/icons/three-dots.svg?raw'
  import download from 'bootstrap-icons/icons/download.svg?raw'
  import folder from 'bootstrap-icons/icons/folder2-open.svg?raw'
  import gear from 'bootstrap-icons/icons/gear.svg?raw'
  import headphones from 'bootstrap-icons/icons/headphones.svg?raw'
  import hourglass from 'bootstrap-icons/icons/hourglass-split.svg?raw'
  import info from 'bootstrap-icons/icons/info-circle.svg?raw'
  import mic from 'bootstrap-icons/icons/mic.svg?raw'
  import mute from 'bootstrap-icons/icons/volume-mute.svg?raw'
  import page from 'bootstrap-icons/icons/file-earmark-text.svg?raw'
  import pause from 'bootstrap-icons/icons/pause-fill.svg?raw'
  import pencil from 'bootstrap-icons/icons/pencil.svg?raw'
  import play from 'bootstrap-icons/icons/play-fill.svg?raw'
  import plus from 'bootstrap-icons/icons/plus-lg.svg?raw'
  import save from 'bootstrap-icons/icons/floppy.svg?raw'
  import search from 'bootstrap-icons/icons/search.svg?raw'
  import sliders from 'bootstrap-icons/icons/sliders.svg?raw'
  import speech from 'bootstrap-icons/icons/chat-quote.svg?raw'
  import square from 'bootstrap-icons/icons/stop-fill.svg?raw'
  import stop from 'bootstrap-icons/icons/slash-circle.svg?raw'
  import stopwatch from 'bootstrap-icons/icons/stopwatch.svg?raw'
  import trash from 'bootstrap-icons/icons/trash.svg?raw'
  import undo from 'bootstrap-icons/icons/arrow-counterclockwise.svg?raw'
  import volume from 'bootstrap-icons/icons/volume-up.svg?raw'
  import warning from 'bootstrap-icons/icons/exclamation-triangle.svg?raw'

  const icons = {
    arrowLeft, arrowRepeat, bookmark, boxArrow, check, checkCircle, chevronDown, chevronRight, close, columns, dots, download, folder, gear,
    headphones, hourglass, info, mic, mute, page, pause, pencil, play, plus, save, search, sliders, speech, square, stop,
    stopwatch, trash, undo, volume, warning,
  } // prettier-ignore
  export type IconName = keyof typeof icons
</script>

<script lang="ts">
  let { name, size = 16 }: { name: IconName; size?: number } = $props()
</script>

<!-- The markup comes from the bootstrap-icons package, never from data. -->
<span class="tt-icon" style:--size="{size}px" aria-hidden="true">{@html icons[name]}</span>
