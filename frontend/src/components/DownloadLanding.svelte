<script>
  import { getFileInfo, formatBytes, timeLeft } from '../lib/api.js'

  let { id } = $props()
  let info = $state(null)
  let error = $state('')
  let loading = $state(true)
  let copied = $state('')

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
    return info?.download_url || `/api/download/${id}`
  }

  async function copyText(text, label) {
    try {
      await navigator.clipboard.writeText(text)
      copied = label
      setTimeout(() => {
        if (copied === label) copied = ''
      }, 2000)
    } catch {
      copied = ''
    }
  }

  function wgetCommand() {
    return `wget --content-disposition "${downloadUrl()}"`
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

    <div class="links">
      <div class="link-block">
        <p class="link-label">Direct file link</p>
        <div class="link-row">
          <input type="text" readonly value={downloadUrl()} />
          <button onclick={() => copyText(downloadUrl(), 'direct')}>
            {copied === 'direct' ? 'Copied' : 'Copy'}
          </button>
        </div>
        <p class="hint">Use with wget, curl, or any download tool.</p>
      </div>

      <div class="link-block">
        <p class="link-label">wget command</p>
        <div class="link-row">
          <input type="text" readonly value={wgetCommand()} />
          <button onclick={() => copyText(wgetCommand(), 'wget')}>
            {copied === 'wget' ? 'Copied' : 'Copy'}
          </button>
        </div>
      </div>

      <div class="link-block">
        <p class="link-label">Share page</p>
        <div class="link-row">
          <input type="text" readonly value={info.landing_url} />
          <button onclick={() => copyText(info.landing_url, 'landing')}>
            {copied === 'landing' ? 'Copied' : 'Copy'}
          </button>
        </div>
      </div>
    </div>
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
  .links {
    margin-top: 2rem;
    padding-top: 1.5rem;
    border-top: 1px solid #334155;
  }
  .link-block + .link-block {
    margin-top: 1.25rem;
  }
  .link-label {
    margin: 0 0 0.5rem;
    font-size: 0.875rem;
    color: #94a3b8;
  }
  .link-row {
    display: flex;
    gap: 0.5rem;
  }
  .link-row input {
    flex: 1;
    min-width: 0;
    padding: 0.5rem;
    border-radius: 0.375rem;
    border: 1px solid #475569;
    background: #0f172a;
    color: #e2e8f0;
    font-size: 0.8125rem;
  }
  .link-row button {
    padding: 0.5rem 1rem;
    border-radius: 0.375rem;
    border: none;
    background: #334155;
    color: #e2e8f0;
    font-weight: 600;
    cursor: pointer;
    white-space: nowrap;
  }
  .hint {
    margin: 0.5rem 0 0;
    font-size: 0.8125rem;
    color: #64748b;
  }
</style>