// Login flow of the LoopLite shell.
//
// The platform route is POST /api/auth/password. The body is JSON
// {login, password}; a success answers 200 and sets the session cookie, and
// a failure answers 4xx with a JSON {error, code?} body. The route also
// limits how often one client may try, so that case is reported as a limit
// and not as a wrong password.
//
// The page text is Chinese. The server keeps its own messages in English,
// so the status decides what the reader sees and the raw body only goes to
// the console for the operator.
(() => {
  const form = document.getElementById('loginForm');
  const errorLine = document.getElementById('loginError');
  const submit = document.getElementById('loginSubmit');
  const themeButton = document.getElementById('loginTheme');
  if (!form || !errorLine || !submit) return;

  // The user name survives a reload of the page. Only the user name is
  // kept; a password never reaches storage.
  const DRAFT_KEY = 'looplite.login.draft';
  try {
    const draft = JSON.parse(sessionStorage.getItem(DRAFT_KEY) || 'null');
    if (draft && typeof draft.login === 'string') form.elements.login.value = draft.login.slice(0, 64);
  } catch (_) {
    // Storage blocked: the form starts empty.
  }
  form.elements.login.addEventListener('input', () => {
    try {
      sessionStorage.setItem(DRAFT_KEY, JSON.stringify({ login: form.elements.login.value.slice(0, 64) }));
    } catch (_) {
      // Storage blocked: the draft is lost, the form still works.
    }
  });

  function messageFor(status, payload) {
    if (payload && payload.code === 'account_disabled') return '账号已停用，请联系平台管理员';
    if (status === 429) return '尝试次数过多，请一分钟后再试';
    if (status === 401) return '用户名或密码错误';
    if (status === 403) return '登录被拒绝，请联系平台管理员';
    if (status === 400) return '登录请求不合法';
    if (status >= 500) return '服务端错误，请稍后再试';
    return '登录失败，请稍后再试';
  }

  form.addEventListener('submit', async event => {
    event.preventDefault();
    const login = form.elements.login.value.trim();
    const password = form.elements.password.value;
    errorLine.textContent = '';
    if (!login || !password) {
      errorLine.textContent = '请填写用户名和密码';
      return;
    }
    submit.disabled = true;
    try {
      const response = await fetch('/api/auth/password', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ login, password }),
      });
      const payload = await response.json().catch(() => ({}));
      if (!response.ok) {
        console.warn('looplite: login refused', response.status, payload);
        throw new Error(messageFor(response.status, payload));
      }
      location.replace('/');
    } catch (err) {
      errorLine.textContent = err instanceof Error ? err.message : '登录失败，请稍后再试';
      submit.disabled = false;
    }
  });

  // The shell reads one theme key; the toggle writes the same one.
  if (themeButton) {
    themeButton.addEventListener('click', () => {
      const next = document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark';
      document.documentElement.dataset.theme = next;
      try {
        localStorage.setItem('looplite.theme.v3', next);
      } catch (_) {
        // A blocked store keeps the current theme for this page only.
      }
    });
  }
})();
