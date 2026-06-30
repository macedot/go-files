<script>
  import UploadForm from './components/UploadForm.svelte'
  import DownloadLanding from './components/DownloadLanding.svelte'

  function parseRoute() {
    const path = window.location.pathname
    if (path.startsWith('/d/')) {
      return { page: 'download', id: path.slice(3) }
    }
    return { page: 'upload' }
  }

  let route = $state(parseRoute())
</script>

<main>
  <header>
    <h1><a href="/">go-share</a></h1>
    <p>Single-file sharing, no accounts, no encryption.</p>
  </header>

  {#if route.page === 'download'}
    <DownloadLanding id={route.id} />
  {:else}
    <UploadForm />
  {/if}
</main>

<style>
  :global(*) {
    box-sizing: border-box;
  }
  :global(body) {
    margin: 0;
    font-family: system-ui, -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif;
    background: #0f172a;
    color: #e2e8f0;
  }
  main {
    max-width: 720px;
    margin: 0 auto;
    padding: 2rem 1rem;
  }
  header {
    text-align: center;
    margin-bottom: 2rem;
  }
  header h1 {
    margin: 0;
    font-size: 2rem;
  }
  header a {
    color: #38bdf8;
    text-decoration: none;
  }
  header p {
    margin: 0.5rem 0 0;
    color: #94a3b8;
  }
</style>
