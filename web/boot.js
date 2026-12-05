// Sets the interface language before the first paint.
//
// The shell reads one key: looplite.theme.v3 holds "en" for the English
// interface and anything else keeps the Chinese one. boot-theme.js owns the
// theme; this file only decides the language.
(() => {
  let lang = 'zh';
  try {
    lang = localStorage.getItem('looplite.theme.v3') === 'en' ? 'en' : 'zh';
  } catch (_) {
    // A blocked store still permits the default language.
  }
  const root = document.documentElement;
  root.dataset.lang = lang;
  root.lang = lang === 'en' ? 'en' : 'zh-CN';
})();
