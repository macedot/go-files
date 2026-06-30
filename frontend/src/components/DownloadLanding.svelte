<script>
  import { getFileInfo, formatBytes, timeLeft } from '../lib/api.js'

  let { id } = $props()
  let info = $state(null)
  let error = $state('')
  let loading = $state(true)

  $effect(() => {
    getFileInfo(id)
      .then((data) => {
        info = data
        loading = false
      })
      .catch((err) => {
        error = err.message || 'Could not load file info.'
        loading = false
      })
  })

  function downloadUrl() {
    return `/api/download/${id}`
  }
</script>

<section class="landing-card">
  {#if loading}
    <p class="center">Loading...</p>
  {:else if error}
    <p class="center error">{error}</p>
  {:else}
    <h2>{info.original_name}</h2>
    <ul class="meta">
      <li><span>Size</span><span>{formatBytes(info.size)}</span></li>
      <li><span>Expires in</span><span>{timeLeft(info.expires_at)}</span></li>
      {#if info.max_downloads > 0}
        <li><span>Downloads left</span><span>{info.downloads_left}</span></li>
      {:else}
        <li><span>Downloads</span><span>unlimited</span></li>
      {/if}
    </ul>
    <a class="download-btn" href={downloadUrl()}>Download file</a>
  {/if}
</section>

<style>
  .landing-card {
    background: #1e293b;
    border-radius: 1rem;
    padding: 2rem;
  }
  .center {
    text-align: center;
  }
  .error {
    color: #f87171;
  }
  h2 {
    margin-top: 0;
    word-break: break-all;
  }
  .meta {
    list-style: none;
    padding: 0;
    margin: 1.5rem 0;
  }
  .meta li {
    display: flex;
    justify-content: space-between;
    padding: 0.75rem 0;
    border-bottom: 1px solid #334155;
  }
  .meta li:last-child {
    border-bottom: none;
  }
  .meta span:first-child {
    color: #94a3b8;
  }
  .download-btn {
    display: block;
    width: 100%;
    margin-top: 1.5rem;
    padding: 0.875rem;
    text-align: center;
    font-size: 1rem;
    font-weight: 600;
    color: #0f172a;
    background: #22c55e;
    border-radius: 0.5rem;
    text-decoration: none;
  }
</style>
