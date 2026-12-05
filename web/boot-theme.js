// Sets the theme before the first paint, so the shell never flashes the
// wrong background.
//
// The shell reads one key: looplite.theme.v3 holds "light", "dark" or
// "system". There is no fallback to another product's key; a missing or
// unreadable preference falls back to the light theme.
(() => {
  const KEY = 'looplite.theme.v3';
  const isPreference = value => value === 'light' || value === 'dark' || value === 'system';
  let preference = 'light';
  try {
    const saved = localStorage.getItem(KEY);
    if (isPreference(saved)) preference = saved;
  } catch (_) {
    // A blocked store still permits the default theme.
  }
  const prefersDark = window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches;
  document.documentElement.dataset.theme = preference === 'system' ? (prefersDark ? 'dark' : 'light') : preference;
})();
