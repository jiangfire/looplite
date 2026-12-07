// LoopLite 工作台。
//
// 一个无构建步骤的单页应用：hash 路由 + fetch。四个业务视图（工单板、
// 需求池、资源仓库、人工关口）加 API 令牌页，全部读写公开的 HTTP 契约
// （docs/api/openapi.yaml）。所有动态文本经 esc() 转义后才进 DOM。
(() => {
  'use strict';

  const view = document.getElementById('view');
  const rail = document.getElementById('rail');

  // ---------- 小工具 ----------

  function esc(value) {
    return String(value ?? '').replace(/[&<>"']/g, ch => ({
      '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
    }[ch]));
  }

  function fmtTime(iso) {
    if (!iso) return '—';
    const then = new Date(iso);
    if (Number.isNaN(then.getTime())) return '—';
    let seconds = (Date.now() - then.getTime()) / 1000;
    const future = seconds < 0;
    if (future) seconds = -seconds;
    const unit = future ? '后' : '前';
    let text;
    if (seconds < 60) text = future ? '马上' : '刚刚';
    else if (seconds < 3600) text = `${Math.floor(seconds / 60)} 分钟${unit}`;
    else if (seconds < 86400) text = `${Math.floor(seconds / 3600)} 小时${unit}`;
    else if (seconds < 7 * 86400) text = `${Math.floor(seconds / 86400)} 天${unit}`;
    else text = then.toLocaleDateString('zh-CN');
    return `<span title="${esc(then.toLocaleString('zh-CN'))}">${esc(text)}</span>`;
  }

  // 自绘的 24 视窗描边图标；只随 currentColor 上色。
  const ICONS = {
    board: '<rect x="3.5" y="4" width="4.6" height="16" rx="1.4"/><rect x="9.7" y="4" width="4.6" height="11" rx="1.4"/><rect x="15.9" y="4" width="4.6" height="7.5" rx="1.4"/>',
    pool: '<path d="M4 13.5h4l1.6 2.5h4.8L16 13.5h4"/><path d="M5.2 5.5h13.6L20 13.5v3.4a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2v-3.4z"/>',
    projects: '<path d="M3.5 7a2 2 0 0 1 2-2h4.2l1.8 2.2h7a2 2 0 0 1 2 2V17a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2z"/><path d="M3.5 9.8h17"/>',
    users: '<circle cx="12" cy="8" r="3.6"/><path d="M5.5 20a6.5 6.5 0 0 1 13 0"/><path d="M4.5 11.5a2.5 2.5 0 1 1 2-4.3M19.5 11.5a2.5 2.5 0 1 0-2-4.3"/>',
    issues: '<rect x="5" y="3.5" width="14" height="17" rx="2"/><path d="M9 8h6M9 12h6M9 16h3.5"/>',
    clock: '<circle cx="12" cy="12" r="8.5"/><path d="M12 7.5V12l3 2.5"/>',
    resources: '<path d="M12 3.8 20 8l-8 4.2L4 8z"/><path d="m4 12.2 8 4.2 8-4.2"/><path d="m4 16.2 8 4.2 8-4.2"/>',
    gate: '<path d="M12 3.6 19 6v5.4c0 4.5-3 7.9-7 9-4-1.1-7-4.5-7-9V6z"/><path d="m8.8 12 2.2 2.2 4.2-4.4"/>',
    tokens: '<circle cx="8" cy="14.5" r="3.6"/><path d="M11 11.5 20 3m-3.5 3.5 2.6 2.6M14 9l2.4 2.4"/>',
    sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2.8v2.4M12 18.8v2.4M2.8 12h2.4M18.8 12h2.4M5 5l1.7 1.7M17.3 17.3 19 19M19 5l-1.7 1.7M6.7 17.3 5 19"/>',
    moon: '<path d="M20 14.2A8.2 8.2 0 0 1 9.8 4 8.4 8.4 0 1 0 20 14.2z"/>',
    refresh: '<path d="M19.5 12a7.5 7.5 0 1 1-2.2-5.3"/><path d="M19.8 3.6v4h-4"/>',
    plus: '<path d="M12 5v14M5 12h14"/>',
    copy: '<rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15H4.5A1.5 1.5 0 0 1 3 13.5v-9A1.5 1.5 0 0 1 4.5 3h9A1.5 1.5 0 0 1 15 4.5V5"/>',
    trash: '<path d="M4 7h16M9.5 7V5a1.5 1.5 0 0 1 1.5-1.5h2A1.5 1.5 0 0 1 14.5 5v2M6.5 7l.8 12a2 2 0 0 0 2 1.9h5.4a2 2 0 0 0 2-1.9l.8-12"/>',
    back: '<path d="M15 5.5 8.5 12l6.5 6.5"/>',
    bell: '<path d="M6 10a6 6 0 0 1 12 0c0 4 1.5 5.5 1.5 5.5h-15S6 14 6 10z"/><path d="M10.3 19a2 2 0 0 0 3.4 0"/>',
  };

  function icon(name, size = 18) {
    return `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor"` +
      ` stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${ICONS[name] || ''}</svg>`;
  }

  const STATUS = {
    open: ['待认领', 'neutral'],
    claimed: ['已认领', 'info'],
    in_progress: ['进行中', 'info'],
    blocked: ['已阻塞', 'warn'],
    in_review: ['待验收', 'warn'],
    done: ['已完成', 'success'],
    cancelled: ['已取消', 'muted'],
  };

  function statusBadge(status) {
    const [label, tone] = STATUS[status] || [status, 'neutral'];
    const lamp = status === 'in_progress' ? '<span class="lamp"></span>' : '';
    return `<span class="badge" data-tone="${esc(tone)}">${lamp}${esc(label)}</span>`;
  }

  const RESOURCE_TYPES = { cli_config: 'CLI 配置', skill: 'Skill', mcp_server: 'MCP 服务' };

  // ---------- API ----------

  async function api(method, path, body) {
    const options = { method, headers: {} };
    if (body !== undefined) {
      options.headers['Content-Type'] = 'application/json';
      options.body = JSON.stringify(body);
    }
    const response = await fetch(path, options);
    if (response.status === 401) {
      location.replace('/login.html');
      throw new Error('未登录');
    }
    const payload = await response.json().catch(() => ({}));
    if (!response.ok) {
      const error = new Error(payload.error || `请求失败（${response.status}）`);
      error.status = response.status;
      throw error;
    }
    return payload;
  }

  // ---------- 身份 ----------

  let me = null;

  async function loadMe() {
    const payload = await api('GET', '/api/auth/session');
    me = payload.user;
  }

  // showMe writes the identity chip; the rail must exist already.
  function showMe() {
    const chip = document.getElementById('railUser');
    if (!chip || !me) return;
    const name = me.chineseName || me.loginName || '?';
    chip.textContent = name.slice(0, 1).toUpperCase();
    chip.title = name;
  }

  // ---------- 路由 ----------

  const NAV = [
    ['board', '工单板', 'board'],
    ['pool', '需求池', 'issues'],
    ['projects', '项目', 'projects'],
    ['resources', '资源仓库', 'resources'],
    ['flow', '模板优化', 'refresh'],
    ['gate', '人工关口', 'gate'],
    ['tokens', 'API 令牌', 'tokens'],
    ['notifs', '通知', 'bell'],
  ];

  function renderRail(active) {
    // 定时规则与账号同属运营台：只有平台管理员看到入口。
    const items = (me && me.isPlatformAdmin) ? NAV.concat([['rules', '定时', 'clock'], ['users', '账号', 'users']]) : NAV;
    rail.innerHTML = items.map(([key, label, glyph]) =>
      `<a class="rail-btn" href="#/${key}" data-nav="${key}" title="${label}" aria-label="${label}"` +
      `${active === key ? ' aria-current="page"' : ''}>${icon(glyph)}${key === 'notifs' ? '<span class="rail-badge" id="notifBadge" hidden></span>' : ''}</a>`).join('') +
      `<span class="spacer"></span>` +
      `<button class="rail-btn" id="themeToggle" title="切换主题" aria-label="切换主题">${icon(document.documentElement.dataset.theme === 'dark' ? 'sun' : 'moon')}</button>` +
      `<span class="rail-user" id="railUser"></span>`;
    document.getElementById('themeToggle').addEventListener('click', () => {
      const next = document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark';
      document.documentElement.dataset.theme = next;
      try { localStorage.setItem('looplite.theme.v3', next); } catch (_) { /* 存不进去就只影响本页 */ }
      renderRail(active);
    });
    showMe();
    refreshNotifBadge();
  }

  function route() {
    const hash = location.hash || '#/board';
    const parts = hash.slice(2).split('/').filter(Boolean);
    const page = parts[0] || 'board';
    renderRail(page === 'orders' ? 'board' : page);
    const routes = {
      board: () => viewBoard(),
      pool: () => viewPool(),
      issues: () => viewIssue(parts[1]),
      projects: () => viewProjects(),
      users: () => viewUsers(),
      rules: () => viewRules(),
      orders: () => viewOrder(parts[1]),
      resources: () => parts[1] ? viewResource(parts[1], parts[2]) : viewResources(),
      flow: () => viewFlow(),
      gate: () => viewGate(),
      tokens: () => viewTokens(),
      notifs: () => viewNotifs(),
    };
    (routes[page] || routes.board)().catch(showError);
  }

  function showError(err) {
    if (err && err.message === '未登录') return;
    view.innerHTML = `<div class="view"><div class="alert-error" role="alert">${esc(err.message || err)}</div></div>`;
  }

  function pageHead(title, desc, actions = '') {
    return `<div class="page-head"><div><h1>${esc(title)}</h1><p class="desc">${esc(desc)}</p></div>` +
      `<div class="grow"></div><div class="actions">${actions}</div></div>`;
  }

  // ---------- 工单行 ----------

  function orderRow(order) {
    const who = order.claimedBy || '未认领';
    return `<div class="row" role="link" tabindex="0" data-open-order="${esc(order.id)}">
      <span class="num mono">#${esc(order.number)}</span>
      <span class="title">${esc(order.title)}</span>
      ${statusBadge(order.status)}
      <span class="meta hide-narrow">${esc(order.flowTemplateId || '无模板')}</span>
      <span class="meta">${fmtTime(order.updatedAt)}</span>
      <span class="who">${esc(who)}</span>
    </div>`;
  }

  function bindOrderRows(root) {
    root.querySelectorAll('[data-open-order]').forEach(rowEl => {
      const open = () => { location.hash = `#/orders/${rowEl.dataset.openOrder}`; };
      rowEl.addEventListener('click', open);
      rowEl.addEventListener('keydown', event => {
        if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); open(); }
      });
    });
  }

  // ---------- 工单板 ----------

  const BOARD_TABS = [
    ['', '全部'], ['open', '待认领'], ['in_progress', '进行中'],
    ['blocked', '已阻塞'], ['in_review', '待验收'], ['done', '已完成'],
  ];
  let boardTab = '';

  async function viewBoard() {
    document.title = '工单板 · LoopLite';
    const { orders } = await api('GET', '/api/work-orders');
    const counts = { '': orders.length };
    for (const order of orders) counts[order.status] = (counts[order.status] || 0) + 1;
    const shown = boardTab ? orders.filter(o => o.status === boardTab) : orders;
    view.innerHTML = `<div class="view">
      ${pageHead('工单板', '全部工单及其状态。点击一行进入详情。')}
      <div class="tabs" role="tablist">${BOARD_TABS.map(([key, label]) =>
        `<button role="tab" data-tab="${key}" aria-selected="${boardTab === key}">${label}<span class="count">${counts[key] || 0}</span></button>`).join('')}
      </div>
      <div class="panel rows">
        ${shown.length ? shown.map(orderRow).join('') :
          `<div class="empty"><div class="big">没有工单</div>需求池里新建一条，或等定时规则生成。</div>`}
      </div>
    </div>`;
    view.querySelectorAll('[data-tab]').forEach(tab => tab.addEventListener('click', () => {
      boardTab = tab.dataset.tab;
      viewBoard().catch(showError);
    }));
    bindOrderRows(view);
  }

  // ---------- 需求池 ----------

  // 需求状态与工单状态不同名：open 是「待处理」而不是「待认领」。
  const ISSUE_STATUS = {
    open: ['待处理', 'neutral'],
    in_progress: ['进行中', 'info'],
    done: ['已完成', 'success'],
    cancelled: ['已取消', 'neutral'],
  };

  function issueBadge(status) {
    const [label, tone] = ISSUE_STATUS[status] || [status, 'neutral'];
    return `<span class="badge" data-tone="${esc(tone)}">${esc(label)}</span>`;
  }

  function issueRow(issue) {
    return `<div class="row" role="link" tabindex="0" data-open-issue="${esc(issue.id)}">
      <span class="num mono">${esc(issue.projectId)}#${esc(issue.number)}</span>
      <span class="title">${esc(issue.title)}</span>
      ${issueBadge(issue.status)}
      <span class="meta hide-narrow">${esc(issue.assignee || '未指派')}</span>
      <span class="meta">${fmtTime(issue.updatedAt)}</span>
    </div>`;
  }

  function bindIssueRows(root) {
    root.querySelectorAll('[data-open-issue]').forEach(rowEl => {
      const open = () => { location.hash = `#/issues/${rowEl.dataset.openIssue}`; };
      rowEl.addEventListener('click', open);
      rowEl.addEventListener('keydown', event => {
        if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); open(); }
      });
    });
  }

  async function viewPool() {
    document.title = '需求池 · LoopLite';
    const projectAnswer = await api('GET', '/api/projects').catch(() => ({ projects: [] }));
    const projects = projectAnswer.projects || [];
    view.innerHTML = `<div class="view">
      ${pageHead('需求池', '需求条目：工单要做的事在这里立项。点一行进详情，从详情派工单。',
        `<button class="btn primary" id="issueNew">${icon('plus', 15)} 立需求</button>`)}
      <div class="panel" id="issueFormPanel" hidden>
        <div class="panel-head">立一条需求<span class="hint">需求是「为什么要做」；工单是「这次怎么做」</span></div>
        <div class="panel-body">
          <form id="issueForm">
            <div class="form-grid">
              <div class="field"><label for="iProject">项目</label><select class="input" id="iProject" required></select>
              <div class="hint">需求归属到注册表里的一个项目；没有就先去「项目」页开一个。</div></div>
              <div class="field"><label for="iTitle">标题</label><input class="input" id="iTitle" required maxlength="255"></div>
            </div>
            <div class="field"><label for="iDesc">需求说明</label><textarea class="input" id="iDesc"></textarea></div>
            <div class="field"><label for="iAssignee">负责人（可选）</label><input class="input" id="iAssignee" maxlength="128">
              <div class="hint">填登录名；也可以之后在详情里指派。</div></div>
            <p class="form-error" id="issueError" role="alert"></p>
            <div class="form-actions">
              <button class="btn" type="button" id="issueCancel">取消</button>
              <button class="btn primary" type="submit">立项</button>
            </div>
          </form>
        </div>
      </div>
      <div class="panel rows" id="issueRowsPanel"></div>
    </div>`;
    // 需求池分页（A-PAGE）：服务端一页至多 200，前端给上一页/下一页。
    const pageSize = 200;
    async function loadIssues(offset) {
      const answer = await api('GET', `/api/issues?limit=${pageSize}&offset=${offset}`);
      const issues = answer.issues || [];
      const total = answer.total || 0;
      const hasMore = !!answer.hasMore;
      const rowsPanel = document.getElementById('issueRowsPanel');
      rowsPanel.innerHTML =
        (issues.length ? issues.map(issueRow).join('') :
          `<div class="empty"><div class="big">${offset ? '这一页没有需求' : '需求池是空的'}</div>${offset ? '' : '点右上角「立需求」，把要做的事记下来。'}</div>`) +
        `<div style="display:flex;gap:10px;align-items:center;padding:10px 14px;border-top:1px solid var(--line,#e5e7eb);">
          <span class="hint">第 ${total ? offset + 1 : 0}–${offset + issues.length} 条 · 共 ${total} 条</span>
          <button class="btn" id="poolPrev" ${offset === 0 ? 'disabled' : ''}>上一页</button>
          <button class="btn" id="poolNext" ${hasMore ? '' : 'disabled'}>下一页</button>
        </div>`;
      bindIssueRows(rowsPanel);
      const prev = document.getElementById('poolPrev');
      const next = document.getElementById('poolNext');
      if (prev) prev.addEventListener('click', () => loadIssues(Math.max(0, offset - pageSize)));
      if (next) next.addEventListener('click', () => loadIssues(offset + pageSize));
    }
    await loadIssues(0);

    const projectSelect = document.getElementById('iProject');
    if (!projects.length) {
      const option = document.createElement('option');
      option.value = '';
      option.textContent = '注册表还没有项目——先去「项目」页开一个';
      projectSelect.appendChild(option);
    } else {
      for (const project of projects) {
        const option = document.createElement('option');
        option.value = project.id;
        option.textContent = `${project.name}（${project.id}）`;
        projectSelect.appendChild(option);
      }
    }

    const panel = document.getElementById('issueFormPanel');
    document.getElementById('issueNew').addEventListener('click', () => { panel.hidden = !panel.hidden; });
    document.getElementById('issueCancel').addEventListener('click', () => { panel.hidden = true; });

    document.getElementById('issueForm').addEventListener('submit', async event => {
      event.preventDefault();
      const errorLine = document.getElementById('issueError');
      errorLine.textContent = '';
      const body = {
        projectId: document.getElementById('iProject').value.trim(),
        title: document.getElementById('iTitle').value.trim(),
        description: document.getElementById('iDesc').value,
        assignee: document.getElementById('iAssignee').value.trim(),
      };
      try {
        const created = await api('POST', '/api/issues', body);
        location.hash = `#/issues/${created.issue.id}`;
      } catch (err) {
        errorLine.textContent = err.message;
      }
    });
  }

  // ---------- 需求详情 ----------

  async function viewIssue(id) {
    document.title = '需求 · LoopLite';
    if (!id) { location.hash = '#/pool'; return; }
    const [detail, projectAnswer, templateAnswer] = await Promise.all([
      api('GET', `/api/issues/${encodeURIComponent(id)}`),
      api('GET', '/api/projects').catch(() => ({ projects: [] })),
      api('GET', '/api/flow-templates').catch(() => ({ flowTemplates: [] })),
    ]);
    const issue = detail.issue;
    const projects = projectAnswer.projects || [];
    const templates = templateAnswer.flowTemplates || [];
    const related = (await api('GET', `/api/work-orders?issueId=${encodeURIComponent(issue.id)}`)).orders || [];
    const actions = issue.actions || [];
    const actionLabels = { start: '开始处理', done: '标记完成', cancel: '取消需求' };
    view.innerHTML = `<div class="view">
      ${pageHead(`${esc(issue.projectId)} #${issue.number} · ${esc(issue.title)}`, '需求详情：状态流转、讨论与派生工单。')}
      <div class="grid-2">
        <div>
          <div class="panel">
            <div class="panel-head">需求 ${issueBadge(issue.status)}<span class="hint">版本 v${issue.version}</span></div>
            <div class="panel-body">
              <div class="kv"><div class="k">说明</div><div class="v pre">${esc(issue.description || '—')}</div></div>
              <div class="kv"><div class="k">负责人</div><div class="v">${esc(issue.assignee || '未指派')}</div></div>
              <div class="kv"><div class="k">创建</div><div class="v">${fmtTime(issue.createdAt)}</div></div>
              <div class="kv"><div class="k">更新</div><div class="v">${fmtTime(issue.updatedAt)}</div></div>
            </div>
          </div>
          <div class="panel">
            <div class="panel-head">流转<span class="hint">一次只走一步；没有重开</span></div>
            <div class="panel-body actions-row">
              ${actions.map(a => `<button class="btn" data-issue-action="${esc(a)}">${actionLabels[a] || a}</button>`).join('') ||
                `<span class="hint">终态需求不再流转。</span>`}
              <button class="btn" id="issueEditToggle">改写</button>
            </div>
          </div>
          <div class="panel" id="issueEditPanel" hidden>
            <div class="panel-head">改写需求</div>
            <div class="panel-body">
              <form id="issueEditForm">
                <div class="field"><label for="eTitle">标题</label><input class="input" id="eTitle" maxlength="255"></div>
                <div class="field"><label for="eDesc">说明</label><textarea class="input" id="eDesc"></textarea></div>
                <div class="field"><label for="eAssignee">负责人（留空即清空）</label><input class="input" id="eAssignee" maxlength="128"></div>
                <p class="form-error" id="issueEditError" role="alert"></p>
                <div class="form-actions">
                  <button class="btn" type="button" id="issueEditCancel">取消</button>
                  <button class="btn primary" type="submit">保存</button>
                </div>
              </form>
            </div>
          </div>
          <div class="panel">
            <div class="panel-head">讨论</div>
            <div class="panel-body">
              <div class="comments">${detail.comments.length ? detail.comments.map(c =>
                `<div class="comment"><div class="head"><b>${esc(c.author)}</b><span class="hint">${fmtTime(c.createdAt)}</span></div><div class="body pre">${esc(c.body)}</div></div>`).join('') :
                '<div class="hint">还没有人说话。</div>'}</div>
              <form id="issueCommentForm">
                <div class="field"><textarea class="input" id="cBody" placeholder="写点想法，@登录名 可以点名" required></textarea></div>
                <div class="form-actions"><button class="btn primary" type="submit">发言</button></div>
                <p class="form-error" id="issueCommentError" role="alert"></p>
              </form>
            </div>
          </div>
        </div>
        <div>
          <div class="panel">
            <div class="panel-head">时间线</div>
            <div class="panel-body">
              ${detail.events.length ? detail.events.map(e =>
                `<div class="event"><span class="mono">${fmtTime(e.createdAt)}</span> <b>${esc(e.actor || '系统')}</b> ${esc(e.detail)}</div>`).join('') :
                '<div class="hint">还没有流转记录。</div>'}
            </div>
          </div>
          <div class="panel">
            <div class="panel-head">派生工单<span class="hint">工单从这里出发，自动带上本需求</span></div>
            <div class="panel-body">
              ${related.length ? related.map(orderRow).join('') : '<div class="hint">还没有工单认领这个需求。</div>'}
              <button class="btn primary" id="orderFromIssue">${icon('plus', 14)} 派工单</button>
            </div>
          </div>
          <div class="panel" id="orderFormPanel" hidden>
            <div class="panel-head">新建工单<span class="hint">验收条件以模板节点声明为准</span></div>
            <div class="panel-body">
              <form id="orderForm">
                <div class="form-grid">
                  <div class="field"><label for="fProject">项目</label><select class="input" id="fProject" required></select></div>
                  <div class="field"><label for="fTitle">标题</label><input class="input" id="fTitle" required maxlength="255"></div>
                </div>
                <div class="field"><label for="fRequirement">需求描述</label><textarea class="input" id="fRequirement"></textarea></div>
                <div class="field"><label for="fTemplate">流程模板（可选）</label><select class="input" id="fTemplate">
                  <option value="">不套模板，手填验收条件</option>
                </select>
                  <div class="hint">选定模板后，工单锁定模板当前版本，验收条件取各节点声明的并集。</div></div>
                <div class="field" id="fAcceptanceField"><label>验收条件（无模板时生效）</label>
                  <div id="fAcceptanceRows"></div>
                  <button class="btn sm" type="button" id="fAcceptanceAdd">${icon('plus', 13)} 加一条</button>
                </div>
                <p class="form-error" id="orderError" role="alert"></p>
                <div class="form-actions">
                  <button class="btn" type="button" id="orderCancel">取消</button>
                  <button class="btn primary" type="submit">创建</button>
                </div>
              </form>
            </div>
          </div>
        </div>
      </div>
    </div>`;
    bindOrderRows(view);

    // 按钮带的是动作名，线上要的是目标状态；一次只走一步。
    const actionTargets = { start: 'in_progress', done: 'done', cancel: 'cancelled' };
    const act = (name) => api('PATCH', `/api/issues/${encodeURIComponent(issue.id)}`,
      { expectedVersion: issue.version, status: actionTargets[name] || name })
      .then(() => viewIssue(id))
      .catch(err => showError(err));
    view.querySelectorAll('[data-issue-action]').forEach(btn =>
      btn.addEventListener('click', () => act(btn.dataset.issueAction)));

    // —— 改写 ——
    document.getElementById('issueEditToggle').addEventListener('click', () => {
      const panel = document.getElementById('issueEditPanel');
      if (panel.hidden) {
        document.getElementById('eTitle').value = issue.title;
        document.getElementById('eDesc').value = issue.description || '';
        document.getElementById('eAssignee').value = issue.assignee || '';
      }
      panel.hidden = !panel.hidden;
    });
    document.getElementById('issueEditCancel').addEventListener('click',
      () => { document.getElementById('issueEditPanel').hidden = true; });
    document.getElementById('issueEditForm').addEventListener('submit', async event => {
      event.preventDefault();
      const errorLine = document.getElementById('issueEditError');
      errorLine.textContent = '';
      try {
        await api('PATCH', `/api/issues/${encodeURIComponent(issue.id)}`, {
          expectedVersion: issue.version,
          title: document.getElementById('eTitle').value.trim(),
          description: document.getElementById('eDesc').value,
          assignee: document.getElementById('eAssignee').value.trim(),
        });
        viewIssue(id);
      } catch (err) {
        errorLine.textContent = err.message;
      }
    });

    // —— 讨论 ——
    document.getElementById('issueCommentForm').addEventListener('submit', async event => {
      event.preventDefault();
      const errorLine = document.getElementById('issueCommentError');
      errorLine.textContent = '';
      try {
        await api('POST', `/api/issues/${encodeURIComponent(issue.id)}/comments`,
          { body: document.getElementById('cBody').value });
        viewIssue(id);
      } catch (err) {
        errorLine.textContent = err.message;
      }
    });

    // —— 派工单 ——
    document.getElementById('orderFromIssue').addEventListener('click', () => {
      const panel = document.getElementById('orderFormPanel');
      if (panel.hidden) {
        const projectSelect = document.getElementById('fProject');
        for (const project of projects) {
          const option = document.createElement('option');
          option.value = project.id;
          option.textContent = `${project.name}（${project.id}）`;
          if (project.id === issue.projectId) option.selected = true;
          projectSelect.appendChild(option);
        }
        document.getElementById('fTitle').value = issue.title;
        document.getElementById('fRequirement').value = issue.description || '';
        const templateSelect = document.getElementById('fTemplate');
        for (const tpl of templates) {
          const option = document.createElement('option');
          option.value = tpl.id;
          const manual = (tpl.nodes || []).some(node => node.hasManualGate);
          option.textContent = `${tpl.name || tpl.id} · v${tpl.version}${manual ? ' · 有人工关口' : ''}`;
          templateSelect.appendChild(option);
        }
        const rows = document.getElementById('fAcceptanceRows');
        document.getElementById('fAcceptanceAdd').addEventListener('click', () => {
          const row = document.createElement('div');
          row.className = 'accept-item';
          row.innerHTML = `<span class="name"><input class="input" placeholder="验收条件标题" maxlength="255"></span>
            <label style="display:inline-flex;align-items:center;gap:4px;font-size:12.5px;color:var(--hui-text-2)">
              <input type="checkbox"> 必过</label>
            <button class="btn icon sm" type="button" title="删除" aria-label="删除">${icon('trash', 14)}</button>`;
          row.querySelector('button').addEventListener('click', () => row.remove());
          rows.appendChild(row);
        });
      }
      panel.hidden = !panel.hidden;
    });
    document.getElementById('orderCancel').addEventListener('click',
      () => { document.getElementById('orderFormPanel').hidden = true; });
    document.getElementById('orderForm').addEventListener('submit', async event => {
      event.preventDefault();
      const errorLine = document.getElementById('orderError');
      errorLine.textContent = '';
      const acceptance = [...document.getElementById('fAcceptanceRows').querySelectorAll('.accept-item')]
        .map((rowEl, index) => ({
          id: `a${index + 1}`,
          title: rowEl.querySelector('input.input').value.trim(),
          required: rowEl.querySelector('input[type=checkbox]').checked,
        }))
        .filter(item => item.title);
      const body = {
        projectId: document.getElementById('fProject').value.trim(),
        title: document.getElementById('fTitle').value.trim(),
        requirement: document.getElementById('fRequirement').value,
        issueId: issue.id,
        flowTemplateId: document.getElementById('fTemplate').value.trim(),
      };
      if (acceptance.length && !body.flowTemplateId) body.acceptance = acceptance;
      try {
        const created = await api('POST', '/api/work-orders', body);
        location.hash = `#/orders/${created.workOrder.id}`;
      } catch (err) {
        errorLine.textContent = err.message;
      }
    });
  }

  // ---------- 项目 ----------

  async function viewProjects() {
    document.title = '项目 · LoopLite';
    const { projects } = await api('GET', '/api/projects');
    const admin = !!(me && me.isPlatformAdmin);
    const descById = {};
    projects.forEach(project => { descById[project.id] = project.description || ''; });
    const rows = projects.length ? projects.map(project => `<div class="row" data-project="${esc(project.id)}">
      <span class="title">${esc(project.name)}</span>
      <span class="meta mono">${esc(project.id)}</span>
      <span class="meta hide-narrow">${esc(project.description || '—')}</span>
      <span class="meta">${fmtTime(project.createdAt)}</span>
      ${admin ? `<button class="btn sm" data-rename="${esc(project.id)}" data-name="${esc(project.name)}">改名</button>
      <button class="btn sm" data-desc="${esc(project.id)}">说明</button>` : ''}
    </div>`).join('') :
      `<div class="empty"><div class="big">注册表还没有项目</div>${admin ? '点右上角「开项目」建第一个。' : '等平台管理员来开第一个。'}</div>`;
    view.innerHTML = `<div class="view">
      ${pageHead('项目', '工单归属的交付单元；建工单时从这里选一个。', admin ? `<button class="btn primary" id="projectNew">${icon('plus', 15)} 开项目</button>` : '')}
      <div class="panel" id="projectFormPanel" hidden>
        <div class="panel-head">开项目<span class="hint">项目 ID 定下后不再改，工单按它归属</span></div>
        <div class="panel-body">
          <form id="projectForm">
            <div class="form-grid">
              <div class="field"><label for="pId">项目 ID</label><input class="input" id="pId" required maxlength="128" placeholder="如 demo"></div>
              <div class="field"><label for="pName">名称</label><input class="input" id="pName" required maxlength="255"></div>
            </div>
            <div class="field"><label for="pDesc">说明（可选）</label><input class="input" id="pDesc"></div>
            <p class="form-error" id="projectError" role="alert"></p>
            <div class="form-actions">
              <button class="btn" type="button" id="projectCancel">取消</button>
              <button class="btn primary" type="submit">开项目</button>
            </div>
          </form>
        </div>
      </div>
      <div class="panel" id="projectDescPanel" hidden>
        <div class="panel-head">编辑说明<span class="hint" id="projectDescTarget"></span></div>
        <div class="panel-body">
          <form id="projectDescForm">
            <div class="field"><label for="pDescEdit">说明</label><textarea class="input" id="pDescEdit" rows="3" placeholder="项目说明，可留空"></textarea><p class="hint">所见即所得：空着保存就是清空说明。</p></div>
            <p class="form-error" id="projectDescError" role="alert"></p>
            <div class="form-actions">
              <button class="btn" type="button" id="projectDescCancel">取消</button>
              <button class="btn primary" type="submit">保存说明</button>
            </div>
          </form>
        </div>
      </div>
      <div class="panel rows">${rows}</div>
    </div>`;
    if (!admin) return;
    const panel = document.getElementById('projectFormPanel');
    document.getElementById('projectNew').addEventListener('click', () => { panel.hidden = !panel.hidden; });
    document.getElementById('projectCancel').addEventListener('click', () => { panel.hidden = true; });
    document.getElementById('projectForm').addEventListener('submit', async event => {
      event.preventDefault();
      const errorLine = document.getElementById('projectError');
      errorLine.textContent = '';
      try {
        await api('POST', '/api/projects', {
          id: document.getElementById('pId').value.trim(),
          name: document.getElementById('pName').value.trim(),
          description: document.getElementById('pDesc').value.trim(),
        });
        viewProjects().catch(showError);
      } catch (err) {
        errorLine.textContent = err.message;
      }
    });
    view.querySelectorAll('[data-rename]').forEach(button => button.addEventListener('click', () => {
      const id = button.dataset.rename;
      const name = window.prompt(`改项目「${id}」的名称`, button.dataset.name);
      if (name === null) return;
      const trimmed = name.trim();
      if (!trimmed) { showError(new Error('项目名不能为空')); return; }
      api('PATCH', `/api/projects/${encodeURIComponent(id)}`, { name: trimmed })
        .then(() => viewProjects().catch(showError))
        .catch(showError);
    }));
    const descPanel = document.getElementById('projectDescPanel');
    const descTarget = document.getElementById('projectDescTarget');
    const descInput = document.getElementById('pDescEdit');
    let descProjectId = '';
    view.querySelectorAll('[data-desc]').forEach(button => button.addEventListener('click', () => {
      descProjectId = button.dataset.desc;
      descTarget.textContent = `项目 ${descProjectId}`;
      descInput.value = descById[descProjectId] || '';
      document.getElementById('projectDescError').textContent = '';
      descPanel.hidden = false;
      descInput.focus();
    }));
    document.getElementById('projectDescCancel').addEventListener('click', () => { descPanel.hidden = true; });
    document.getElementById('projectDescForm').addEventListener('submit', async event => {
      event.preventDefault();
      const errorLine = document.getElementById('projectDescError');
      errorLine.textContent = '';
      try {
        await api('PATCH', `/api/projects/${encodeURIComponent(descProjectId)}`, { description: descInput.value });
        viewProjects().catch(showError);
      } catch (err) {
        errorLine.textContent = err.message;
      }
    });
  }

  // ---------- 账号 ----------

  async function viewUsers() {
    document.title = '账号 · LoopLite';
    if (!me || !me.isPlatformAdmin) {
      view.innerHTML = `<div class="view">
        ${pageHead('账号', '运营台的账号管理。')}
        <div class="panel"><div class="empty"><div class="big">仅平台管理员</div>开账号、重置密码、停用账号都归运营台管。</div></div>
      </div>`;
      return;
    }
    const { users } = await api('GET', '/api/users');
    const rows = users.map(u => {
      const disabled = !!u.disabledAt;
      return `<div class="row">
        <span class="title">${esc(u.chineseName || u.loginName)}${u.isPlatformAdmin ? ' <span class="badge" data-tone="info">管理员</span>' : ''}</span>
        <span class="meta mono">${esc(u.loginName)}</span>
        <span class="meta hide-narrow">${u.staffId ? esc(String(u.staffId)) : '—'}</span>
        <span class="meta hide-narrow">${esc(u.deptName || '—')}</span>
        ${disabled ? '<span class="badge" data-tone="warn">已停用</span>' : '<span class="badge" data-tone="success">正常</span>'}
        <span class="meta">${fmtTime(u.createdAt)}</span>
        <button class="btn sm" data-reset="${u.id}" data-login="${esc(u.loginName)}">重置密码</button>
        <button class="btn sm" data-toggle-disabled="${u.id}" data-disabled="${disabled}" data-login="${esc(u.loginName)}">${disabled ? '启用' : '停用'}</button>
      </div>`;
    }).join('');
    view.innerHTML = `<div class="view">
      ${pageHead('账号', '开账号、重置密码、停用。密码走封存路径，明文不落库不落日志。', `<button class="btn primary" id="userNew">${icon('plus', 15)} 开账号</button>`)}
      <div class="panel" id="userFormPanel" hidden>
        <div class="panel-head">开账号<span class="hint">初始密码交给本人；平台没有自助注册</span></div>
        <div class="panel-body">
          <form id="userForm">
            <div class="form-grid">
              <div class="field"><label for="uLogin">登录名</label><input class="input" id="uLogin" required maxlength="128"></div>
              <div class="field"><label for="uName">中文名</label><input class="input" id="uName" required maxlength="128"></div>
              <div class="field"><label for="uStaff">工号</label><input class="input" id="uStaff" type="number" min="0"></div>
              <div class="field"><label for="uDept">部门</label><input class="input" id="uDept" maxlength="128"></div>
              <div class="field"><label for="uPass">初始密码</label><input class="input" id="uPass" required maxlength="256" autocomplete="new-password"></div>
            </div>
            <div class="field"><label style="display:inline-flex;align-items:center;gap:4px;font-size:12.5px;color:var(--hui-text-2)"><input type="checkbox" id="uAdmin"> 平台管理员</label></div>
            <p class="form-error" id="userError" role="alert"></p>
            <div class="form-actions">
              <button class="btn" type="button" id="userCancel">取消</button>
              <button class="btn primary" type="submit">开账号</button>
            </div>
          </form>
        </div>
      </div>
      <div class="panel rows">${rows || `<div class="empty"><div class="big">还没有账号</div>点右上角「开账号」建第一个。</div>`}</div>
    </div>`;
    const panel = document.getElementById('userFormPanel');
    document.getElementById('userNew').addEventListener('click', () => { panel.hidden = !panel.hidden; });
    document.getElementById('userCancel').addEventListener('click', () => { panel.hidden = true; });
    document.getElementById('userForm').addEventListener('submit', async event => {
      event.preventDefault();
      const errorLine = document.getElementById('userError');
      errorLine.textContent = '';
      try {
        await api('POST', '/api/users', {
          loginName: document.getElementById('uLogin').value.trim(),
          chineseName: document.getElementById('uName').value.trim(),
          staffId: Number(document.getElementById('uStaff').value || 0),
          deptName: document.getElementById('uDept').value.trim(),
          password: document.getElementById('uPass').value,
          platformAdmin: document.getElementById('uAdmin').checked,
        });
        viewUsers().catch(showError);
      } catch (err) {
        errorLine.textContent = err.message;
      }
    });
    view.querySelectorAll('[data-reset]').forEach(button => button.addEventListener('click', () => {
      const pass = window.prompt(`给 ${button.dataset.login} 设一个新密码`, '');
      if (pass === null) return;
      if (!pass) { showError(new Error('密码不能为空')); return; }
      api('POST', `/api/users/${button.dataset.reset}/password`, { password: pass })
        .then(() => viewUsers().catch(showError))
        .catch(showError);
    }));
    view.querySelectorAll('[data-toggle-disabled]').forEach(button => button.addEventListener('click', () => {
      const disabling = button.dataset.disabled !== 'true';
      const apply = () => api('PATCH', `/api/users/${button.dataset.toggleDisabled}`, { disabled: disabling })
        .then(() => viewUsers().catch(showError))
        .catch(showError);
      if (!disabling || button.dataset.armed) { apply(); return; }
      button.dataset.armed = '1';
      button.textContent = '确认停用？';
      setTimeout(() => {
        if (button.isConnected) { delete button.dataset.armed; button.textContent = '停用'; }
      }, 3000);
    }));
  }

  // ---------- 定时规则 ----------

  async function viewRules() {
    document.title = '定时规则 · LoopLite';
    if (!me || !me.isPlatformAdmin) {
      view.innerHTML = `<div class="view">
        ${pageHead('定时规则', '到点生成工单的规则。')}
        <div class="panel"><div class="empty"><div class="big">仅平台管理员</div>定时规则的增删改归运营台管。</div></div>
      </div>`;
      return;
    }
    const [{ projects }, templateAnswer, { scheduleRules }] = await Promise.all([
      api('GET', '/api/projects'),
      api('GET', '/api/flow-templates').catch(() => ({ flowTemplates: [] })),
      api('GET', '/api/schedule-rules'),
    ]);
    const templates = templateAnswer.flowTemplates || [];
    const rows = scheduleRules.map(rule => `<div class="row">
        <span class="title">${esc(rule.name || rule.id)}</span>
        <span class="meta mono">${esc(rule.cron || '—')}</span>
        <span class="meta hide-narrow">${esc(rule.projectId || '—')}${rule.flowTemplateId ? ' · ' + esc(rule.flowTemplateId) : ''}</span>
        ${rule.enabled ? '<span class="badge" data-tone="success">启用中</span>' : '<span class="badge">已停用</span>'}
        <span class="meta">${rule.enabled && rule.nextRun ? '下次 ' + fmtTime(rule.nextRun) : '—'}</span>
        <span class="meta hide-narrow">${rule.lastFiredAt ? '上次 ' + fmtTime(rule.lastFiredAt) : ''}</span>
        <button class="btn sm" data-toggle-rule="${esc(rule.id)}" data-enabled="${rule.enabled}">${rule.enabled ? '暂停' : '恢复'}</button>
        <button class="btn sm" data-del-rule="${esc(rule.id)}" data-name="${esc(rule.name || rule.id)}">删除</button>
      </div>`).join('');
    view.innerHTML = `<div class="view">
      ${pageHead('定时规则', '到点把需求生成进需求池：开成待认领工单，资源版本在认领时锁定。', `<button class="btn primary" id="ruleNew">${icon('plus', 15)} 建规则</button>`)}
      <div class="panel" id="ruleFormPanel" hidden>
        <div class="panel-head">建规则<span class="hint">五段 cron；启用中的规则要有项目、标题和表达式</span></div>
        <div class="panel-body">
          <form id="ruleForm">
            <div class="form-grid">
              <div class="field"><label for="rName">规则名</label><input class="input" id="rName" required maxlength="255"></div>
              <div class="field"><label for="rCron">cron 表达式</label><input class="input" id="rCron" required maxlength="128" placeholder="*/5 * * * *"></div>
              <div class="field"><label for="rProject">项目</label><select class="input" id="rProject" required></select></div>
              <div class="field"><label for="rTemplate">流程模板（可选）</label>
                <select class="input" id="rTemplate">
                  <option value="">无模板（用规则自带验收条件）</option>
                </select>
                <div class="hint">选定模板后，生成的工单锁定模板当前版本，验收条件取各节点声明的并集。</div></div>
              <div class="field"><label for="rTitle">工单标题</label><input class="input" id="rTitle" required maxlength="255"></div>
              <div class="field"><label style="display:inline-flex;align-items:center;gap:4px;font-size:12.5px;color:var(--hui-text-2)"><input type="checkbox" id="rEnabled" checked> 启用</label></div>
            </div>
            <div class="field"><label for="rRequirement">需求说明</label><textarea class="input" id="rRequirement" rows="4" placeholder="每次生成的工单带上的需求说明"></textarea></div>
            <div class="field"><label>验收条件（无模板时生效）</label>
              <div id="rAcceptanceRows"></div>
              <button class="btn sm" type="button" id="rAcceptanceAdd">${icon('plus', 13)} 加一条</button>
            </div>
            <p class="form-error" id="ruleError" role="alert"></p>
            <div class="form-actions">
              <button class="btn" type="button" id="ruleCancel">取消</button>
              <button class="btn primary" type="submit">建规则</button>
            </div>
          </form>
        </div>
      </div>
      <div class="panel rows">${rows || `<div class="empty"><div class="big">还没有定时规则</div>点右上角「建规则」让需求自己进池子。</div>`}</div>
    </div>`;

    const projectSelect = document.getElementById('rProject');
    if (!projects.length) {
      const option = document.createElement('option');
      option.value = '';
      option.textContent = '注册表还没有项目——先去「项目」页开一个';
      projectSelect.appendChild(option);
    } else {
      for (const project of projects) {
        const option = document.createElement('option');
        option.value = project.id;
        option.textContent = `${project.name}（${project.id}）`;
        projectSelect.appendChild(option);
      }
    }
    const templateSelect = document.getElementById('rTemplate');
    for (const tpl of templates) {
      const option = document.createElement('option');
      option.value = tpl.id;
      const manual = (tpl.nodes || []).some(node => node.hasManualGate);
      option.textContent = `${tpl.name || tpl.id} · v${tpl.version}${manual ? ' · 有人工关口' : ''}`;
      templateSelect.appendChild(option);
    }

    const panel = document.getElementById('ruleFormPanel');
    document.getElementById('ruleNew').addEventListener('click', () => { panel.hidden = !panel.hidden; });
    document.getElementById('ruleCancel').addEventListener('click', () => { panel.hidden = true; });

    const acceptRows = document.getElementById('rAcceptanceRows');
    const addAcceptanceRow = () => {
      const row = document.createElement('div');
      row.className = 'accept-item';
      row.innerHTML = `<span class="name"><input class="input" placeholder="验收条件标题" maxlength="255"></span>
        <label style="display:inline-flex;align-items:center;gap:4px;font-size:12.5px;color:var(--hui-text-2)">
          <input type="checkbox"> 必过</label>
        <button class="btn icon sm" type="button" title="删除" aria-label="删除">${icon('trash', 14)}</button>`;
      row.querySelector('button').addEventListener('click', () => row.remove());
      acceptRows.appendChild(row);
    };
    document.getElementById('rAcceptanceAdd').addEventListener('click', addAcceptanceRow);

    document.getElementById('ruleForm').addEventListener('submit', async event => {
      event.preventDefault();
      const errorLine = document.getElementById('ruleError');
      errorLine.textContent = '';
      const acceptance = [...acceptRows.querySelectorAll('.accept-item')]
        .map((rowEl, index) => ({
          id: `a${index + 1}`,
          title: rowEl.querySelector('input.input').value.trim(),
          required: rowEl.querySelector('input[type=checkbox]').checked,
        }))
        .filter(item => item.title);
      try {
        await api('POST', '/api/schedule-rules', {
          name: document.getElementById('rName').value.trim(),
          cron: document.getElementById('rCron').value.trim(),
          projectId: projectSelect.value,
          flowTemplateId: document.getElementById('rTemplate').value,
          title: document.getElementById('rTitle').value.trim(),
          requirement: document.getElementById('rRequirement').value,
          acceptance,
          enabled: document.getElementById('rEnabled').checked,
        });
        viewRules().catch(showError);
      } catch (err) {
        errorLine.textContent = err.message;
      }
    });

    view.querySelectorAll('[data-toggle-rule]').forEach(button => button.addEventListener('click', () => {
      api('PATCH', `/api/schedule-rules/${button.dataset.toggleRule}`, { enabled: button.dataset.enabled !== 'true' })
        .then(() => viewRules().catch(showError))
        .catch(showError);
    }));
    view.querySelectorAll('[data-del-rule]').forEach(button => button.addEventListener('click', () => {
      const apply = () => api('DELETE', `/api/schedule-rules/${button.dataset.delRule}`)
        .then(() => viewRules().catch(showError))
        .catch(showError);
      if (button.dataset.armed) { apply(); return; }
      button.dataset.armed = '1';
      button.textContent = '确认删除？';
      setTimeout(() => {
        if (button.isConnected) { delete button.dataset.armed; button.textContent = '删除'; }
      }, 3000);
    }));
  }

  // ---------- 工单详情 ----------

  const ACTION_LABELS = {
    start: '开始', progress: '进展', block: '阻塞', unblock: '解除阻塞', release: '释放',
  };

  async function viewOrder(id) {
    if (!id) { location.hash = '#/board'; return; }
    const detail = await api('GET', `/api/work-orders/${encodeURIComponent(id)}`);
    const order = detail.workOrder;
    document.title = `#${order.number} ${order.title} · LoopLite`;
    const mine = order.assignedToMe;
    const final = order.status === 'done' || order.status === 'cancelled';
    const snapshot = order.nodeSnapshot;

    const actions = [];
    if (order.status === 'open') actions.push(`<button class="btn soft" data-act="claim">认领</button>`);
    if (mine) {
      for (const action of order.actions || []) {
        if (ACTION_LABELS[action]) actions.push(`<button class="btn" data-act="${action}">${ACTION_LABELS[action]}</button>`);
      }
    }
    if (!final) actions.push(`<button class="btn" data-act="edit">编辑需求</button>`);
    actions.push(`<button class="btn" data-act="watch">${(detail.watchers || []).includes(me.loginName) ? '取消关注' : '关注'}</button>`);

    view.innerHTML = `<div class="view">
      ${pageHead(`#${order.number} ${order.title}`, `${order.projectId} · ${order.flowTemplateId ? `${order.flowTemplateId} v${order.flowTemplateVersion}` : '无模板'}`,
        `<a class="btn icon" href="#/board" title="返回" aria-label="返回">${icon('back')}</a>`)}
      <div style="display:flex;gap:8px;align-items:center;margin-bottom:16px;flex-wrap:wrap">
        ${statusBadge(order.status)}
        <span class="meta" style="color:var(--hui-text-3);font-size:12px">
          ${order.claimedBy ? `认领人 ${esc(order.claimedBy)} · ` : ''}更新于 ${fmtTime(order.updatedAt)} · v${order.version}
        </span>
        <span class="grow" style="flex:1"></span>
        ${actions.join('')}
      </div>
      <p class="form-error" id="orderError" role="alert"></p>
      <div class="detail-grid">
        <div class="stack">
          <div class="panel" id="requirementPanel">
            <div class="panel-head">需求</div>
            <div class="panel-body">
              <div id="requirementView" style="white-space:pre-wrap">${esc(order.requirement || '（没有填写需求描述）')}</div>
              <form id="requirementForm" hidden>
                <div class="field"><label>标题</label><input class="input" id="eTitle" value="${esc(order.title)}" maxlength="255"></div>
                <div class="field"><label>需求描述</label><textarea class="input" id="eRequirement">${esc(order.requirement)}</textarea></div>
                <div class="form-actions"><button class="btn" type="button" id="eCancel">取消</button>
                <button class="btn primary" type="submit">保存</button></div>
              </form>
            </div>
          </div>
          ${acceptancePanel(order, detail.acceptanceResults)}
          ${snapshot ? snapshotPanel(snapshot, order.resources) : ''}
          ${outputsPanel(order, mine)}
          ${order.status === 'in_review' ? reviewPanel(order) : ''}
          ${order.review ? `<div class="panel"><div class="panel-head">关口结论</div><div class="panel-body">
            <div style="display:flex;gap:8px;align-items:center;margin-bottom:6px">
              <span class="badge" data-tone="${order.review.decision === 'approved' ? 'success' : 'error'}">${order.review.decision === 'approved' ? '通过' : '驳回'}</span>
              <span style="color:var(--hui-text-2);font-size:13px">${esc(order.review.reviewer)} · ${fmtTime(order.review.reviewedAt)}</span>
            </div>
            ${order.review.note ? `<div style="white-space:pre-wrap;font-size:13.5px">${esc(order.review.note)}</div>` : ''}
          </div></div>` : ''}
          <div class="panel">
            <div class="panel-head">讨论<span class="hint">${detail.comments.length} 条</span></div>
            <div class="panel-body">
              <div id="commentList">${detail.comments.map(commentHTML).join('') || '<div class="empty" style="padding:16px">还没有讨论。</div>'}</div>
              <form id="commentForm" style="margin-top:12px">
                <div class="field"><textarea class="input" id="cBody" placeholder="写下问题或结论，@用户名 会提及对方" required></textarea></div>
                <div class="form-actions"><button class="btn primary" type="submit">评论</button></div>
              </form>
            </div>
          </div>
        </div>
        <div class="stack">
          ${mine && order.status === 'in_progress' ? submitPanel(order, detail.acceptanceResults) : ''}
          <div class="panel"><div class="panel-head">时间线</div><div class="panel-body">
            <ul class="timeline">${detail.events.map(event => `<li>
              <span class="mono">${esc(event.type)}</span> · ${esc(event.actor)}${event.detail ? ` — ${esc(event.detail)}` : ''}
              <span class="t">${fmtTime(event.createdAt)}</span></li>`).join('') || '<li>还没有事件。</li>'}</ul>
          </div></div>
          <div class="panel"><div class="panel-head">信息</div><div class="panel-body"><dl class="kv">
            <dt>工单号</dt><dd class="mono">#${esc(order.number)}</dd>
            <dt>项目</dt><dd>${esc(order.projectId)}</dd>
            <dt>创建</dt><dd>${fmtTime(order.createdAt)}</dd>
            ${order.sourceWorkOrderId ? `<dt>来源工单</dt><dd><a href="#/orders/${esc(order.sourceWorkOrderId)}" class="mono">${esc(order.sourceWorkOrderId)}</a></dd>` : ''}
            <dt>关注者</dt><dd>${(detail.watchers || []).map(esc).join('、') || '—'}</dd>
          </dl></div></div>
        </div>
      </div>
    </div>`;

    bindOrderActions(order, detail);
  }

  function commentHTML(comment) {
    return `<div class="comment">
      <div class="head"><span class="author">${esc(comment.author)}</span>
        <span class="kind">${comment.authorKind === 'human' ? '人' : 'agent'}</span>
        <span class="time">${fmtTime(comment.createdAt)}</span></div>
      <div class="body">${esc(comment.body)}</div>
    </div>`;
  }

  function verdictBadge(result) {
    const tone = result.verdict === 'pass' ? 'success' : 'error';
    const label = `${result.judge === 'human' ? '人' : 'agent'} ${result.verdict === 'pass' ? '通过' : '不通过'}`;
    return `<span class="badge" data-tone="${tone}" title="${esc(result.note || '')}">${label}</span>`;
  }

  function acceptancePanel(order, results) {
    const byAcceptance = {};
    for (const result of results || []) {
      (byAcceptance[result.acceptanceId] = byAcceptance[result.acceptanceId] || []).push(result);
    }
    const items = (order.acceptance || []).map(item => `<div class="accept-item">
      <span class="name">${esc(item.title)}${item.required ? '<span class="req">*</span>' : ''}
        <div class="hint mono" style="font-size:11px;color:var(--hui-text-3)">${esc(item.id)}</div></span>
      <span class="verdicts">${(byAcceptance[item.id] || []).map(verdictBadge).join('') || '<span class="hint" style="color:var(--hui-text-3);font-size:12px">未判定</span>'}</span>
    </div>`).join('');
    return `<div class="panel"><div class="panel-head">验收条件<span class="hint">必过项标 *，人工关口逐条判定</span></div>
      <div class="panel-body">${items || '<div class="empty" style="padding:16px">没有验收条件。</div>'}</div></div>`;
  }

  function snapshotPanel(snapshot, resources) {
    const gates = (snapshot.gates || []).map(gate =>
      `<div class="accept-item"><span class="name">${esc(gate.name)}<div class="hint" style="font-size:12px;color:var(--hui-text-3)">${esc((gate.commands || []).join(' && ') || gate.mode || '')}</div></span></div>`).join('');
    const remaining = (snapshot.remainingGates || []).map(gate => `<span class="chip">${esc(gate.name)}</span>`).join('');
    const locked = (resources || []).map(res => `<span class="chip mono">${esc(res.type)}/${esc(res.id)} v${esc(res.version)}</span>`).join('');
    return `<div class="panel"><div class="panel-head">节点快照<span class="hint">认领时锁定，工单期间不随模板漂移</span></div>
      <div class="panel-body">
        <dl class="kv" style="margin-bottom:10px">
          <dt>节点</dt><dd>${esc(snapshot.name)}（<span class="mono">${esc(snapshot.type)}</span>）</dd>
          ${snapshot.rolePrompt ? `<dt>角色引导</dt><dd style="white-space:pre-wrap">${esc(snapshot.rolePrompt)}</dd>` : ''}
          ${snapshot.taskPrompt ? `<dt>任务</dt><dd style="white-space:pre-wrap">${esc(snapshot.taskPrompt)}</dd>` : ''}
        </dl>
        ${locked ? `<div class="field"><label>锁定的资源版本</label><div class="chips">${locked}</div></div>` : ''}
        ${gates ? `<div class="field"><label>离开本节点的检查</label>${gates}</div>` : ''}
        ${remaining ? `<div class="field"><label>剩余关口</label><div class="chips">${remaining}</div></div>` : ''}
      </div></div>`;
  }

  function outputsPanel(order, mine) {
    const list = (order.outputs || []).map(output => `<div class="accept-item">
      <span class="name"><span class="chip">${esc(output.kind)}</span> ${esc(output.title)}</span>
      ${output.url ? `<a href="${esc(output.url)}" target="_blank" rel="noopener noreferrer" style="font-size:12.5px">打开 ↗</a>` : ''}
    </div>`).join('');
    const form = mine && order.status !== 'done' && order.status !== 'cancelled' ? `
      <form id="outputForm" style="margin-top:10px">
        <div class="form-grid" style="grid-template-columns:120px 1fr 1fr">
          <select class="input" id="oKind"><option>pr</option><option>branch</option><option>file</option><option>link</option><option>report</option></select>
          <input class="input" id="oTitle" placeholder="产出标题" required maxlength="255">
          <input class="input" id="oUrl" placeholder="链接（可选）" maxlength="1024">
        </div>
        <div class="form-actions" style="margin-top:8px"><button class="btn sm" type="submit">追加产出</button></div>
      </form>` : '';
    return `<div class="panel"><div class="panel-head">产出<span class="hint">${(order.outputs || []).length} 项</span></div>
      <div class="panel-body">${list || '<div class="empty" style="padding:12px">还没有产出。</div>'}${form}</div></div>`;
  }

  function reviewPanel(order) {
    const items = (order.acceptance || []).map(item => `<div class="accept-item" data-acceptance="${esc(item.id)}">
      <span class="name">${esc(item.title)}${item.required ? '<span class="req">*</span>' : ''}</span>
      <span class="verdict-choice">
        <label><input type="radio" name="v-${esc(item.id)}" value="pass"> 通过</label>
        <label><input type="radio" name="v-${esc(item.id)}" value="fail"> 不通过</label>
      </span>
    </div>`).join('');
    return `<div class="panel"><div class="panel-head">人工关口<span class="hint">逐条判定后通过或驳回；驳回意见会进入讨论串</span></div>
      <div class="panel-body">
        <form id="reviewForm">
          ${items || '<div class="empty" style="padding:12px">没有需要判定的条件。</div>'}
          <div class="field" style="margin-top:10px"><label>结论意见</label><textarea class="input" id="rNote" placeholder="通过或驳回的说明"></textarea></div>
          <div class="form-actions">
            <button class="btn danger-outline" type="submit" data-decision="reject">驳回</button>
            <button class="btn primary" type="submit" data-decision="approve">通过</button>
          </div>
        </form>
      </div></div>`;
  }

  function submitPanel(order, results) {
    const judged = {};
    for (const result of results || []) if (result.judge === 'agent') judged[result.acceptanceId] = result;
    const items = (order.acceptance || []).map(item => {
      const prior = judged[item.id];
      return `<div class="accept-item" data-acceptance="${esc(item.id)}">
        <span class="name">${esc(item.title)}${item.required ? '<span class="req">*</span>' : ''}</span>
        <span class="verdict-choice">
          <label><input type="radio" name="s-${esc(item.id)}" value="pass" ${prior && prior.verdict === 'pass' ? 'checked' : ''}> 通过</label>
          <label><input type="radio" name="s-${esc(item.id)}" value="fail" ${prior && prior.verdict === 'fail' ? 'checked' : ''}> 不通过</label>
        </span>
      </div>`;
    }).join('');
    return `<div class="panel"><div class="panel-head">提交验收<span class="hint">自评每条验收条件后送人工关口</span></div>
      <div class="panel-body"><form id="submitForm">
        ${items}
        <div class="form-actions" style="margin-top:10px"><button class="btn primary" type="submit">提交验收</button></div>
      </form></div></div>`;
  }

  function bindOrderActions(order, detail) {
    const errorLine = document.getElementById('orderError');
    const failWith = err => { errorLine.textContent = err.message || String(err); };
    const reload = () => viewOrder(order.id).catch(showError);

    view.querySelectorAll('[data-act]').forEach(button => button.addEventListener('click', async () => {
      errorLine.textContent = '';
      const act = button.dataset.act;
      try {
        if (act === 'claim') {
          await api('POST', `/api/work-orders/${order.id}/claim`, { expectedVersion: order.version });
        } else if (act === 'watch') {
          const watching = (detail.watchers || []).includes(me.loginName);
          await api('POST', `/api/work-orders/${order.id}/watchers`, { watch: !watching });
        } else if (act === 'edit') {
          document.getElementById('requirementView').hidden = true;
          document.getElementById('requirementForm').hidden = false;
          return;
        } else if (act === 'progress' || act === 'block') {
          askInline(act === 'progress' ? '进展说明' : '阻塞原因', async body => {
            await api('PATCH', `/api/work-orders/${order.id}`, { expectedVersion: order.version, action: act, body });
            reload();
          }, failWith);
          return;
        } else {
          await api('PATCH', `/api/work-orders/${order.id}`, { expectedVersion: order.version, action: act });
        }
        reload();
      } catch (err) { failWith(err); }
    }));

    const editForm = document.getElementById('requirementForm');
    if (editForm) {
      document.getElementById('eCancel').addEventListener('click', () => {
        document.getElementById('requirementView').hidden = false;
        editForm.hidden = true;
      });
      editForm.addEventListener('submit', async event => {
        event.preventDefault();
        try {
          await api('PATCH', `/api/work-orders/${order.id}`, {
            expectedVersion: order.version,
            title: document.getElementById('eTitle').value.trim(),
            requirement: document.getElementById('eRequirement').value,
          });
          reload();
        } catch (err) { failWith(err); }
      });
    }

    const outputForm = document.getElementById('outputForm');
    if (outputForm) outputForm.addEventListener('submit', async event => {
      event.preventDefault();
      try {
        await api('POST', `/api/work-orders/${order.id}/outputs`, {
          expectedVersion: order.version,
          outputs: [{
            kind: document.getElementById('oKind').value,
            title: document.getElementById('oTitle').value.trim(),
            url: document.getElementById('oUrl').value.trim(),
          }],
        });
        reload();
      } catch (err) { failWith(err); }
    });

    const commentForm = document.getElementById('commentForm');
    if (commentForm) commentForm.addEventListener('submit', async event => {
      event.preventDefault();
      const body = document.getElementById('cBody').value.trim();
      if (!body) return;
      // A-MENTIONS: the server parses @logins out of the body — the
      // client never declares who is mentioned.
      try {
        await api('POST', `/api/work-orders/${order.id}/comments`, { body });
        reload();
      } catch (err) { failWith(err); }
    });

    const submitForm = document.getElementById('submitForm');
    if (submitForm) submitForm.addEventListener('submit', async event => {
      event.preventDefault();
      errorLine.textContent = '';
      const results = collectVerdicts(submitForm, 's-');
      if (results === null) { errorLine.textContent = '每条必过条件都要给出自评。'; return; }
      try {
        await api('POST', `/api/work-orders/${order.id}/submit`, {
          expectedVersion: order.version, acceptanceResults: results,
        });
        reload();
      } catch (err) { failWith(err); }
    });

    const reviewForm = document.getElementById('reviewForm');
    if (reviewForm) {
      let decision = 'approve';
      reviewForm.querySelectorAll('[data-decision]').forEach(button =>
        button.addEventListener('click', () => { decision = button.dataset.decision; }));
      reviewForm.addEventListener('submit', async event => {
        event.preventDefault();
        errorLine.textContent = '';
        const results = collectVerdicts(reviewForm, 'v-', true);
        try {
          await api('POST', `/api/work-orders/${order.id}/review`, {
            expectedVersion: order.version,
            decision,
            note: document.getElementById('rNote').value.trim(),
            acceptanceResults: results,
          });
          reload();
        } catch (err) { failWith(err); }
      });
    }
  }

  // askInline 在页头错误行上方展开一个一次性的输入条，替代浏览器 prompt。
  function askInline(placeholder, onSubmit, onError) {
    const host = document.getElementById('orderError');
    const bar = document.createElement('form');
    bar.className = 'secret-once';
    bar.style.marginBottom = '10px';
    bar.innerHTML = `<input class="input" style="flex:1" required maxlength="2000" placeholder="${esc(placeholder)}">
      <button class="btn sm primary" type="submit">确定</button>
      <button class="btn sm" type="button">取消</button>`;
    host.before(bar);
    const input = bar.querySelector('input');
    input.focus();
    bar.querySelector('button[type=button]').addEventListener('click', () => bar.remove());
    bar.addEventListener('submit', async event => {
      event.preventDefault();
      try {
        await onSubmit(input.value.trim());
        bar.remove();
      } catch (err) { bar.remove(); onError(err); }
    });
  }

  // collectVerdicts 读出判定表单。strict 时漏判一条必过条件就返回 null；
  // 否则只收集已判定的条目（人工关口允许只判一部分）。
  function collectVerdicts(form, prefix, partial = false) {
    const results = [];
    for (const row of form.querySelectorAll('[data-acceptance]')) {
      const id = row.dataset.acceptance;
      const picked = form.querySelector(`input[name="${prefix}${CSS.escape(id)}"]:checked`);
      const required = row.querySelector('.req') !== null;
      if (!picked) {
        if (required && !partial) return null;
        continue;
      }
      results.push({ acceptanceId: id, verdict: picked.value });
    }
    return results;
  }

  // ---------- 模板优化 ----------

  const PROPOSAL_STATUS = {
    pending: ['待判定', 'warn'],
    auto_effective: ['自动生效', 'success'],
    adopted: ['已采纳', 'success'],
    rejected: ['已驳回', 'muted'],
  };
  const PROPOSAL_REASONS = {
    risk_high: '高风险，等人工',
    sample_insufficient: '样本不足，等人工',
    offline_eval_failed: '离线评估未过，等人工',
    frequency_limit: '冷却期内，等人工',
  };

  async function viewFlow() {
    document.title = '模板优化 · LoopLite';
    const [answer, templateAnswer] = await Promise.all([
      api('GET', '/api/workflow-template-proposals'),
      api('GET', '/api/flow-templates').catch(() => ({ flowTemplates: [] })),
    ]);
    const proposals = answer.proposals || [];
    const templates = templateAnswer.flowTemplates || [];
    view.innerHTML = `<div class="view">
      ${pageHead('模板优化', '对流程模板提出修改：平台起草并评级，低风险且样本充足才自动生效，其余等人工判定。',
        `<button class="btn primary" id="flowNew">${icon('plus', 15)} 提出优化</button>`)}
      <div class="panel" id="flowFormPanel" hidden>
        <div class="panel-head">提出优化<span class="hint">平台用 LLM 起草整份模板，规则引擎评级；判定依据全部留痕</span></div>
        <div class="panel-body">
          <form id="flowForm">
            <div class="field"><label for="pTemplate">流程模板</label>
              <select class="input" id="pTemplate" required>
                ${templates.map(tpl => `<option value="${esc(tpl.id)}">${esc(tpl.name || tpl.id)} · v${esc(tpl.version)}</option>`).join('')}
              </select>
              <div class="hint">${templates.length ? '' : '还没有流程模板。'}</div></div>
            <div class="field"><label for="pInstruction">改什么</label>
              <textarea class="input" id="pInstruction" required maxlength="2000" placeholder="例：把引导语改温和些"></textarea></div>
            <p class="form-error" id="flowError" role="alert"></p>
            <div class="form-actions">
              <button class="btn" type="button" id="flowCancel">取消</button>
              <button class="btn primary" type="submit">提出</button>
            </div>
          </form>
        </div>
      </div>
      <div class="stack">
        ${proposals.length ? proposals.map(proposalPanel).join('') :
          `<div class="empty"><div class="big">还没有提案</div>点右上角「提出优化」让平台起草一版。</div>`}
      </div>
    </div>`;

    const panel = document.getElementById('flowFormPanel');
    document.getElementById('flowNew').addEventListener('click', () => { panel.hidden = !panel.hidden; });
    document.getElementById('flowCancel').addEventListener('click', () => { panel.hidden = true; });
    document.getElementById('flowForm').addEventListener('submit', async event => {
      event.preventDefault();
      const errorLine = document.getElementById('flowError');
      errorLine.textContent = '';
      try {
        await api('POST', '/api/workflow-template-proposals', {
          templateId: document.getElementById('pTemplate').value,
          instruction: document.getElementById('pInstruction').value.trim(),
        });
        viewFlow().catch(showError);
      } catch (err) { errorLine.textContent = err.message; }
    });

    view.querySelectorAll('[data-toggle]').forEach(head => {
      const flip = () => {
        const body = document.getElementById(`pd-${head.dataset.toggle}`);
        if (body) body.hidden = !body.hidden;
      };
      head.addEventListener('click', flip);
      head.addEventListener('keydown', event => {
        if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); flip(); }
      });
    });
    view.querySelectorAll('[data-decide]').forEach(button => button.addEventListener('click', () => {
      askInline('判定说明（可空）', async note => {
        await api('PUT', `/api/workflow-template-proposals/${button.dataset.decide}`, {
          decision: button.dataset.decision, note,
        });
        viewFlow().catch(showError);
      }, showError);
    }));
    view.querySelectorAll('[data-rollback]').forEach(button => button.addEventListener('click', async () => {
      button.disabled = true;
      try {
        await api('POST', `/api/workflow-template-proposals/${button.dataset.rollback}/rollback`);
        viewFlow().catch(showError);
      } catch (err) { button.disabled = false; showError(err); }
    }));
  }

  function proposalPanel(p) {
    const [label, tone] = PROPOSAL_STATUS[p.status] || [p.status, 'neutral'];
    const risk = p.risk || {};
    const hits = (risk.hitRules || []).join('、') || '—';
    const evaluation = p.evaluation || {};
    const findings = (evaluation.findings || []).join('、');
    const baseline = p.baseline || {};
    return `<div class="panel">
      <div class="panel-head" role="button" tabindex="0" data-toggle="${esc(p.id)}" style="cursor:pointer">
        <span class="mono">${esc(p.templateId)} v${esc(p.baseVersion)}→${p.proposedVersion ? `v${esc(p.proposedVersion)}` : '—'}</span>
        <span class="badge" data-tone="${esc(tone)}">${esc(label)}</span>
        ${p.statusReason ? `<span class="hint">${esc(PROPOSAL_REASONS[p.statusReason] || p.statusReason)}</span>` : ''}
        <span class="grow" style="flex:1"></span>
        <span class="hint">${esc(p.proposedBy || '')} · ${fmtTime(p.createdAt)}</span>
      </div>
      <div class="panel-body" id="pd-${esc(p.id)}" hidden>
        <dl class="kv">
          <dt>指令</dt><dd>${esc(p.instruction)}</dd>
          <dt>风险</dt><dd>${risk.level === 'high' ? '高' : '低'} · 命中 ${esc(hits)}</dd>
          <dt>离线评估</dt><dd>${evaluation.verdict === 'pass' ? '通过' : '未过'}${findings ? ` · ${esc(findings)}` : ''}</dd>
          ${baseline.ordersInReview !== undefined ? `<dt>样本</dt><dd>近窗完成单 ${esc(baseline.ordersInReview)} · 驳回 ${esc(baseline.ordersRejected || 0)}</dd>` : ''}
          ${evaluation.note ? `<dt>评估说明</dt><dd style="white-space:pre-wrap">${esc(evaluation.note)}</dd>` : ''}
          ${p.decidedBy ? `<dt>判定</dt><dd>${esc(p.decidedBy)}${p.decisionNote ? ` · ${esc(p.decisionNote)}` : ''}</dd>` : ''}
          ${p.rollback ? `<dt>回滚</dt><dd>回到 v${esc(p.rollback.toVersion)} · ${esc(p.rollback.reason)}</dd>` : ''}
        </dl>
        ${p.status === 'pending' ? `<div class="form-actions">
          <button class="btn soft" data-decide="${esc(p.id)}" data-decision="adopt">采纳</button>
          <button class="btn" data-decide="${esc(p.id)}" data-decision="reject">驳回</button>
        </div>` : ''}
        ${p.status === 'auto_effective' ? `<div class="form-actions">
          <button class="btn" data-rollback="${esc(p.id)}">回滚到 v${esc(p.baseVersion)}</button>
        </div>` : ''}
      </div>
    </div>`;
  }

  // ---------- 人工关口 ----------

  async function viewGate() {
    document.title = '人工关口 · LoopLite';
    const { orders } = await api('GET', '/api/work-orders?status=in_review');
    view.innerHTML = `<div class="view">
      ${pageHead('人工关口', '等待人工验收的工单。点进去逐条判定，通过或驳回。')}
      <div class="panel rows">
        ${orders.length ? orders.map(orderRow).join('') :
          `<div class="empty"><div class="big">没有待验收的工单</div>agent 提交验收后会出现在这里。</div>`}
      </div>
    </div>`;
    bindOrderRows(view);
  }

  // ---------- 资源仓库 ----------

  let resourceTab = '';

  function probeBadge(resource) {
    if (!resource.probeResult) return '';
    const probe = resource.probeResult;
    return probe.ok
      ? `<span class="badge" data-tone="success">探测通过 · ${probe.toolCount || 0} 工具</span>`
      : `<span class="badge" data-tone="error" title="${esc(probe.detail || '')}">探测失败</span>`;
  }

  async function viewResources() {
    document.title = '资源仓库 · LoopLite';
    const query = resourceTab ? `?type=${resourceTab}` : '';
    const { resources } = await api('GET', `/api/resources${query}`);
    view.innerHTML = `<div class="view">
      ${pageHead('资源仓库', 'CLI 配置、Skills 与 MCP 服务定义：存储、版本化、随工单发放，平台从不安装或运行它们。',
        `<button class="btn primary" id="resNew">${icon('plus', 15)} 发布资源</button>`)}
      <div class="panel" id="resFormPanel" hidden>
        <div class="panel-head">发布资源<span class="hint">同一 (类型, ID) 的每次发布都是新版本，只有一个 current</span></div>
        <div class="panel-body"><form id="resForm">
          <div class="form-grid">
            <div class="field"><label for="rType">类型</label>
              <select class="input" id="rType">
                <option value="cli_config">CLI 配置</option><option value="skill">Skill</option><option value="mcp_server">MCP 服务</option>
              </select></div>
            <div class="field"><label for="rId">ID</label><input class="input mono" id="rId" required maxlength="64" placeholder="如 go-toolchain"></div>
          </div>
          <div class="field"><label for="rContent">内容（JSON）</label>
            <textarea class="input mono" id="rContent" required style="min-height:140px" placeholder='{"url": "http://..."} 或配置片段 / 文件树'></textarea>
            <div class="hint">MCP 服务定义带 url 时，发布前会真实探测一次握手与 tools/list。</div></div>
          <p class="form-error" id="resError" role="alert"></p>
          <div class="form-actions"><button class="btn" type="button" id="resCancel">取消</button>
          <button class="btn primary" type="submit">发布</button></div>
        </form></div>
      </div>
      <div class="tabs" role="tablist">
        <button role="tab" data-rtab="" aria-selected="${resourceTab === ''}">全部</button>
        ${Object.entries(RESOURCE_TYPES).map(([key, label]) =>
          `<button role="tab" data-rtab="${key}" aria-selected="${resourceTab === key}">${label}</button>`).join('')}
      </div>
      <div class="cards">
        ${resources.length ? resources.map(resource => `<div class="panel card" role="link" tabindex="0" data-open-resource="${esc(resource.type)}/${esc(resource.id)}">
          <div class="top"><span class="name mono">${esc(resource.id)}</span>
            <span class="badge" data-tone="accent">v${resource.version}</span></div>
          <div class="sub" style="display:flex;gap:6px;align-items:center;flex-wrap:wrap">
            <span class="chip">${esc(RESOURCE_TYPES[resource.type] || resource.type)}</span>
            ${probeBadge(resource)}
            <span style="margin-left:auto">${fmtTime(resource.publishedAt)}</span>
          </div>
        </div>`).join('') :
        `<div class="empty" style="grid-column:1/-1"><div class="big">仓库是空的</div>点右上角「发布资源」存入第一份定义。</div>`}
      </div>
    </div>`;
    view.querySelectorAll('[data-rtab]').forEach(tab => tab.addEventListener('click', () => {
      resourceTab = tab.dataset.rtab;
      viewResources().catch(showError);
    }));
    view.querySelectorAll('[data-open-resource]').forEach(card => {
      const open = () => { location.hash = `#/resources/${card.dataset.openResource}`; };
      card.addEventListener('click', open);
      card.addEventListener('keydown', event => {
        if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); open(); }
      });
    });
    const panel = document.getElementById('resFormPanel');
    document.getElementById('resNew').addEventListener('click', () => { panel.hidden = !panel.hidden; });
    document.getElementById('resCancel').addEventListener('click', () => { panel.hidden = true; });
    document.getElementById('resForm').addEventListener('submit', async event => {
      event.preventDefault();
      const errorLine = document.getElementById('resError');
      errorLine.textContent = '';
      let content;
      try {
        content = JSON.parse(document.getElementById('rContent').value);
      } catch (_) {
        errorLine.textContent = '内容不是合法的 JSON。';
        return;
      }
      try {
        await api('POST', '/api/resources', {
          type: document.getElementById('rType').value,
          id: document.getElementById('rId').value.trim(),
          content,
        });
        panel.hidden = true;
        viewResources().catch(showError);
      } catch (err) { errorLine.textContent = err.message; }
    });
  }

  async function viewResource(type, id) {
    document.title = `${id} · 资源仓库 · LoopLite`;
    const { resources: versions } = await api('GET', `/api/resources/${encodeURIComponent(type)}/${encodeURIComponent(id)}`);
    const current = versions[0];
    view.innerHTML = `<div class="view">
      ${pageHead(id, `${RESOURCE_TYPES[type] || type} · 共 ${versions.length} 个版本`,
        `<a class="btn icon" href="#/resources" title="返回" aria-label="返回">${icon('back')}</a>`)}
      <div class="detail-grid">
        <div class="panel"><div class="panel-head">内容<span class="hint mono">v${current.version}${current.current ? ' · current' : ''}</span></div>
          <div class="panel-body"><pre class="payload mono" id="resPayload"></pre></div></div>
        <div class="panel"><div class="panel-head">版本</div><div class="panel-body">
          ${versions.map(version => `<div class="accept-item">
            <span class="name"><span class="mono">v${version.version}</span>
              ${version.current ? '<span class="badge" data-tone="accent" style="margin-left:6px">current</span>' : ''}
              <div class="hint" style="font-size:12px;color:var(--hui-text-3)">${fmtTime(version.publishedAt)}</div></span>
            <button class="btn sm" data-version="${version.version}">查看</button>
          </div>`).join('')}
          ${current.probeResult ? `<div class="field" style="margin-top:10px"><label>探测结果</label>
            <div class="${current.probeResult.ok ? 'alert-ok' : 'alert-error'}">${esc(current.probeResult.detail || (current.probeResult.ok ? '探测通过' : '探测失败'))}</div></div>` : ''}
        </div></div>
      </div>
    </div>`;
    const show = version => {
      document.getElementById('resPayload').textContent = JSON.stringify(version.content ?? null, null, 2);
    };
    show(current);
    view.querySelectorAll('[data-version]').forEach(button => button.addEventListener('click', () => {
      const picked = versions.find(version => version.version === Number(button.dataset.version));
      if (picked) show(picked);
    }));
  }

  // ---------- API 令牌 ----------

  async function viewTokens() {
    document.title = 'API 令牌 · LoopLite';
    const { tokens } = await api('GET', '/api/auth/tokens');
    view.innerHTML = `<div class="view">
      ${pageHead('API 令牌', '给 agent 的个人访问令牌。明文只在创建时显示一次。',
        `<button class="btn primary" id="tokNew">${icon('plus', 15)} 新建令牌</button>`)}
      <div class="panel" id="tokFormPanel" hidden><div class="panel-body">
        <form id="tokForm" style="display:flex;gap:8px;align-items:flex-end">
          <div class="field" style="flex:1;margin:0"><label for="tName">用途备注</label>
            <input class="input" id="tName" maxlength="64" placeholder="如 ci-runner"></div>
          <button class="btn primary" type="submit">创建</button>
        </form>
        <p class="form-error" id="tokError" role="alert"></p>
        <div id="tokSecret"></div>
      </div></div>
      <div class="panel rows">
        ${tokens.length ? tokens.map(token => `<div class="row" style="cursor:default">
          <span class="title">${esc(token.name || '（无备注）')} <span class="mono" style="color:var(--hui-text-3);font-size:12px">${esc(token.prefix)}…</span></span>
          ${token.revokedAt ? '<span class="badge" data-tone="muted">已吊销</span>' : '<span class="badge" data-tone="success">有效</span>'}
          <span class="meta">创建于 ${fmtTime(token.createdAt)}</span>
          ${token.revokedAt ? '' : `<button class="btn sm danger-outline" data-revoke="${esc(token.id)}">吊销</button>`}
        </div>`).join('') :
        `<div class="empty"><div class="big">还没有令牌</div>给 agent 发一个，它就能经 MCP 或 CLI 领活。</div>`}
      </div>
    </div>`;
    const panel = document.getElementById('tokFormPanel');
    document.getElementById('tokNew').addEventListener('click', () => { panel.hidden = !panel.hidden; });
    document.getElementById('tokForm').addEventListener('submit', async event => {
      event.preventDefault();
      const errorLine = document.getElementById('tokError');
      errorLine.textContent = '';
      try {
        const minted = await api('POST', '/api/auth/tokens', { name: document.getElementById('tName').value.trim() });
        document.getElementById('tokSecret').innerHTML = `<div class="secret-once">
          <code>${esc(minted.plaintext)}</code>
          <button class="btn sm" id="tokCopy">${icon('copy', 13)} 复制</button></div>
          <p class="hint" style="margin-top:6px;font-size:12px;color:var(--hui-warn)">这串明文只显示这一次，请立即保存。</p>`;
        document.getElementById('tokCopy').addEventListener('click', () =>
          navigator.clipboard && navigator.clipboard.writeText(minted.plaintext));
      } catch (err) { errorLine.textContent = err.message; }
    });
    view.querySelectorAll('[data-revoke]').forEach(button => button.addEventListener('click', async () => {
      // 两步确认替代浏览器对话框：第一次点击变成确认态，再点一次才执行。
      if (button.dataset.armed !== '1') {
        button.dataset.armed = '1';
        button.textContent = '确认吊销？';
        setTimeout(() => { if (button.isConnected) { button.dataset.armed = ''; button.textContent = '吊销'; } }, 3000);
        return;
      }
      try {
        await api('DELETE', `/api/auth/tokens/${encodeURIComponent(button.dataset.revoke)}`);
        viewTokens().catch(showError);
      } catch (err) { showError(err); }
    }));
  }

  // ---------- 通知（A-MENTIONS） ----------

  // refreshNotifBadge keeps the count on the rail honest: it reads the
  // unread number on every navigation, and stays quiet when there is
  // nothing to show or nobody is signed in.
  async function refreshNotifBadge() {
    const badge = document.getElementById('notifBadge');
    if (!badge) return;
    try {
      const answer = await api('GET', '/api/notifications');
      const unread = answer.unread || 0;
      badge.textContent = unread > 99 ? '99+' : String(unread);
      badge.hidden = unread === 0;
    } catch (_) { badge.hidden = true; }
  }

  // viewNotifs is the inbox: one row per notification, unread ones carry
  // the mark button. Reading the list never marks anything (the card
  // ruling: the read endpoint is explicit).
  async function viewNotifs() {
    document.title = '通知 · LoopLite';
    view.innerHTML = `<div class="view">
      <div class="page-head"><div><h1>通知</h1><p class="desc">工单评论里 @ 到你登录名的消息都在这里。点一条直达那张工单。</p></div></div>
      <div class="panel rows" id="notifRows"><div class="empty">加载中…</div></div>
    </div>`;
    const rowsPanel = document.getElementById('notifRows');
    const load = async () => {
      const answer = await api('GET', '/api/notifications');
      const items = answer.notifications || [];
      if (!items.length) {
        rowsPanel.innerHTML = `<div class="empty"><div class="big">还没有通知</div>有人在工单评论里 @ 你的登录名，这里就会出现一条。</div>`;
        return;
      }
      rowsPanel.innerHTML = items.map(n => {
        const unread = !n.readAt;
        return `<div class="row" role="link" tabindex="0" data-open-order="${esc(n.workOrderId)}">
          <span class="title mono">${esc(n.workOrderId)}</span>
          ${unread ? '<span class="badge" data-tone="info">未读</span>' : '<span class="badge" data-tone="neutral">已读</span>'}
          <span class="meta">${fmtTime(n.createdAt)}</span>
          ${unread ? `<button class="btn btn-ghost" data-mark="${esc(n.id)}">标已读</button>` : ''}
        </div>`;
      }).join('');
      bindOrderRows(rowsPanel);
      rowsPanel.querySelectorAll('[data-mark]').forEach(button => button.addEventListener('click', async event => {
        event.stopPropagation();
        try {
          await api('POST', `/api/notifications/${encodeURIComponent(button.dataset.mark)}/read`);
          await load();
          refreshNotifBadge();
        } catch (err) { showError(err); }
      }));
    };
    try { await load(); } catch (err) { showError(err); }
  }

  // ---------- 启动 ----------

  window.addEventListener('hashchange', route);
  loadMe().then(route).catch(showError);
})();
