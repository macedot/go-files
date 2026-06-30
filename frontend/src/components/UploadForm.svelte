<script>
  import { initUpload, uploadChunk, finalizeUpload, formatBytes } from '../lib/api.js'

  let file = $state(null)
  let dragging = $state(false)
  let uploading = $state(false)
  let progress = $state(0)
  let error = $state('')
  let result = $state(null)
  let maxSize = 1 << 30 // 1 GiB; mirror backend default

  function onDrop(e) {
    e.preventDefault()
    dragging = false
    if (e.dataTransfer.files.length) {
      file = e.dataTransfer.files[0]
      error = ''
    }
  }

  function onFileSelect(e) {
    if (e.target.files.length) {
      file = e.target.files[0]
      error = ''
    }
  }

  async function doUpload() {
    if (!file) return
    if (file.size > maxSize) {
      error = `File is too large. Maximum size is ${formatBytes(maxSize)}.`
      return
    }
    error = ''
    uploading = true
    progress = 0

    try {
      const { session_id, chunk_size, total_chunks } = await initUpload(
        file.name,
        file.size,
        file.type || 'application/octet-stream'
      )

      for (let i = 0; i < total_chunks; i++) {
        const start = i * chunk_size
        const end = Math.min(start + chunk_size, file.size)
        const blob = file.slice(start, end)
        await uploadChunk(session_id, i, blob, (p) => {
          const base = i / total_chunks
          progress = Math.floor((base + p / total_chunks) * 100)
        })
        progress = Math.floor(((i + 1) / total_chunks) * 100)
      }

      result = await finalizeUpload(session_id)
    } catch (err) {
      error = err.message || 'Upload failed.'
    } finally {
      uploading = false
    }
  }

  function copyLink() {
    if (result?.landing_url) {
      navigator.clipboard.writeText(result.landing_url)
    }
  }
</script>

<section class="upload-card">
  {#if result}
    <div class="success">
      <h2>Upload complete</h2>
      <p>Share this link:</p>
      <div class="link-row">
        <input type="text" readonly value={result.landing_url} />
        <button onclick={copyLink}>Copy</button>
      </div>
      <p class="expires">Expires at {new Date(result.expires_at).toLocaleString()}</p>
      <a href="/" class="again">Upload another file</a>
    </div>
  {:else}
    <div
      class="dropzone"
      class:dragging
      ondragover={(e) => { e.preventDefault(); dragging = true }}
      ondragleave={() => dragging = false}
      ondrop={onDrop}
      role="button"
      tabindex="0"
    >
      {#if file}
        <p class="file-name">{file.name}</p>
        <p class="file-size">{formatBytes(file.size)}</p>
      {:else}
        <p>Drag & drop a file here, or click to browse</p>
      {/if}
      <input type="file" onchange={onFileSelect} disabled={uploading} />
    </div>

    {#if error}
      <p class="error">{error}</p>
    {/if}

    {#if uploading}
      <div class="progress-bar">
        <div class="progress" style="width: {progress}%"></div>
      </div>
      <p class="progress-text">{progress}% uploaded</p>
    {/if}

    <button class="upload-btn" onclick={doUpload} disabled={!file || uploading}>
      {uploading ? 'Uploading...' : 'Upload file'}
    </button>
  {/if}
</section>

<style>
  .upload-card {
    background: #1e293b;
    border-radius: 1rem;
    padding: 2rem;
  }
  .dropzone {
    position: relative;
    border: 2px dashed #475569;
    border-radius: 0.75rem;
    padding: 3rem 1rem;
    text-align: center;
    color: #94a3b8;
    cursor: pointer;
    transition: border-color 0.2s, background 0.2s;
  }
  .dropzone.dragging {
    border-color: #38bdf8;
    background: #0f172a;
  }
  .dropzone input[type='file'] {
    position: absolute;
    inset: 0;
    opacity: 0;
    cursor: pointer;
  }
  .file-name {
    color: #e2e8f0;
    font-weight: 600;
    margin: 0;
  }
  .file-size {
    margin: 0.25rem 0 0;
    font-size: 0.875rem;
  }
  .error {
    color: #f87171;
    margin-top: 1rem;
  }
  .progress-bar {
    margin-top: 1.5rem;
    height: 0.75rem;
    background: #334155;
    border-radius: 999px;
    overflow: hidden;
  }
  .progress {
    height: 100%;
    background: #38bdf8;
    transition: width 0.2s;
  }
  .progress-text {
    text-align: center;
    font-size: 0.875rem;
    color: #94a3b8;
    margin: 0.5rem 0 0;
  }
  .upload-btn {
    margin-top: 1.5rem;
    width: 100%;
    padding: 0.875rem;
    font-size: 1rem;
    font-weight: 600;
    color: #0f172a;
    background: #38bdf8;
    border: none;
    border-radius: 0.5rem;
    cursor: pointer;
  }
  .upload-btn:disabled {
    opacity: 0.6;
    cursor: not-allowed;
  }
  .success {
    text-align: center;
  }
  .success h2 {
    margin-top: 0;
  }
  .link-row {
    display: flex;
    gap: 0.5rem;
    margin: 1rem 0;
  }
  .link-row input {
    flex: 1;
    padding: 0.5rem;
    border-radius: 0.375rem;
    border: 1px solid #475569;
    background: #0f172a;
    color: #e2e8f0;
  }
  .link-row button {
    padding: 0.5rem 1rem;
    border-radius: 0.375rem;
    border: none;
    background: #22c55e;
    color: #0f172a;
    font-weight: 600;
    cursor: pointer;
  }
  .expires {
    color: #94a3b8;
    font-size: 0.875rem;
  }
  .again {
    display: inline-block;
    margin-top: 1rem;
    color: #38bdf8;
    text-decoration: none;
  }
</style>
