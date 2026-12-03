const state = {
  token: localStorage.getItem('channelgo_token') || '',
  role: localStorage.getItem('channelgo_role') || 'readonly',
  project: 'default', tab: 'logs', timer: null,
};
if (!state.token) location.href = '/login';

async function api(path, options = {}) {
  const headers = { 'Content-Type': 'application/json', ...(options.headers || {}) };
  if (state.token) headers.Authorization = 'Bearer ' + state.token;
  const res = await fetch(path, { ...options, headers });
  const data = await res.json();
  if (!data.ok) throw new Error((data.code || 'ERROR') + ': ' + data.message);
  return data.data;
}

const $ = (id) => document.getElementById(id);
const esc = (v) => String(v ?? '').replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));

function table(headers, rows) {
  if (!rows.length) return '<div class="empty">暂无数据</div>';
  return '<table><thead><tr>' + headers.map((h) => '<th>' + esc(h) + '</th>').join('') +
    '</tr></thead><tbody>' + rows.join('') + '</tbody></table>';
}

function setContent(html) { $('content').innerHTML = html; }
function showError(err) { setContent('<div class="error">' + esc(err.message || err) + '</div>'); }

async function refresh() {
  if (!state.token) return;
  try {
    const s = await api('/v1/admin/summary?project_id=' + encodeURIComponent(state.project));
    const m = s.metrics || {};
    const cards = [
      ['健康', s.health], ['在线 Agent', s.online_agents], ['活跃域', s.active_domains],
      ['投递', m.delivered || 0], ['p50/p99', (m.p50_ms || 0) + '/' + (m.p99_ms || 0) + 'ms'],
      ['队列深度', m.queue_depth || 0], ['背压', m.backpressure || 0],
      ['待裁决', s.pending_conflicts], ['违规', s.violations],
    ];
    $('cards').innerHTML = cards.map(([k, v]) => '<div class="card"><div class="label">' + esc(k) + '</div><div class="value">' + esc(v) + '</div></div>').join('');
    await renderTab();
  } catch (err) { showError(err); }
}

const tabs = {
  logs: '日志控制台', events: '实时事件', session: '会话视图', keys: '接入与 Key', channels: '通道与域',
  projects: '项目管理', memory: '公共记忆', conflicts: '冲突裁决', discipline: '协作纪律',
  audit: '审计与回放', actions: '行动时间线',
};

async function renderTab() {
  $('tabTitle').textContent = tabs[state.tab];
  if (state.tab === 'logs') return renderLogs();
  if (state.tab === 'events') return renderEvents();
  if (state.tab === 'session') return renderSession();
  if (state.tab === 'keys') return renderKeys();
  if (state.tab === 'channels') return renderChannels();
  if (state.tab === 'projects') return renderProjects();
  if (state.tab === 'memory') return renderMemory();
  if (state.tab === 'conflicts') return renderConflicts();
  if (state.tab === 'discipline') return renderDiscipline();
  if (state.tab === 'audit') return renderAudit();
  if (state.tab === 'actions') return renderActions();
}

function principal(env) {
  const human = env.principal_type === 'human';
  return '<span class="tag ' + (human ? 'human' : 'agent') + '">' +
    (human ? '人' : esc(env.sender?.vendor_id)) + ' / ' + esc(env.sender?.agent_name) + '</span>';
}

async function renderLogs() {
  const d = await api('/v1/admin/logs?project_id=' + encodeURIComponent(state.project) + '&limit=200');
  const rows = (d.items || []).map((l) => '<tr><td>' + esc(l.at) + '</td><td>' +
    '<span class="tag ' + (l.level === 'warn' ? 'danger' : '') + '">' + esc(l.level) + '</span></td><td>' +
    esc(l.source) + '</td><td><pre>' + esc(l.message) + '</pre></td></tr>');
  setContent('<p class="login-foot">系统日志、审计、违规与消息事件合并显示；重复启动程序会附加到同一窗口。</p>' +
    table(['时间', '级别', '来源', '内容'], rows));
}

async function renderEvents() {
  const d = await api('/v1/admin/events?project_id=' + encodeURIComponent(state.project) + '&limit=40');
  const rows = [
    ...(d.messages || []).map((e) => '<tr><td>' + esc(e.accepted_at) + '</td><td>消息</td><td>' + principal(e) +
      '</td><td><span class="tag">' + esc(e.type) + '</span></td><td>' + esc(e.session_id) +
      '</td><td><pre>' + esc(JSON.stringify(e.payload || {})) + '</pre></td><td>' + esc(e.visible_to?.join(',') || '') + '</td></tr>'),
    ...(d.audits || []).map((a) => '<tr><td>' + esc(a.at) + '</td><td>审计</td><td>' +
      esc(a.actor?.vendor_id + '/' + a.actor?.agent_name) + '</td><td>' + esc(a.action) + '</td><td>' +
      esc(a.trace_id) + '</td><td><pre>' + esc(JSON.stringify(a.detail || {})) + '</pre></td><td></td></tr>'),
  ];
  setContent(table(['时间', '类别', '主体', '类型/动作', '会话/追踪', '内容', '可见范围'], rows));
}

async function renderSession() {
  const sid = $('sessionInput')?.value || '';
  let items = [];
  if (sid) {
    const d = await api('/v1/admin/session?project_id=' + encodeURIComponent(state.project) + '&session_id=' + encodeURIComponent(sid));
    items = d.items || [];
  }
  const rows = items.map((e) => '<tr><td>' + esc(e.accepted_at) + '</td><td>' + principal(e) + '</td><td>' +
    esc(e.type) + '</td><td>' + esc(e.seq) + '</td><td><pre>' + esc(JSON.stringify(e.payload || {})) + '</pre></td></tr>');
  setContent('<div class="controls"><input id="sessionInput" placeholder="会话 ID" value="' + esc(sid) + '">' +
    '<button id="loadSession">加载会话</button></div>' +
    '<div class="say"><input id="sayText" placeholder="以人工身份发言…"><input id="sayTarget" placeholder="点对点目标 agent（可选）">' +
    '<button id="sayBtn">发送</button></div>' + table(['时间', '主体', '类型', '序号', '载荷'], rows));
  $('loadSession').onclick = () => renderSession();
  $('sayBtn').onclick = async () => {
    const text = $('sayText').value;
    if (!text || !sid) return alert('请先填写会话 ID 与发言内容');
    await api('/v1/admin/say', { method: 'POST', body: JSON.stringify({
      project_id: state.project, session_id: sid, text, target: $('sayTarget').value, confirm: true }) });
    $('sayText').value = '';
    await renderSession();
  };
}

async function renderKeys() {
  const d = await api('/v1/admin/keys');
  const rows = (d.items || []).map((k) => '<tr><td>' + esc(k.id) + '</td><td>' + esc(k.vendor_id) + '</td><td>' +
    esc(k.agent_name) + '</td><td>' + esc(k.domain) + '</td><td>' + esc(k.masked) + '</td><td>' +
    '<span class="tag ' + (k.connected ? '' : 'warn') + '">' + (k.connected ? '在线' : '离线') + '</span></td><td>' + esc(k.status) +
    '</td><td><button class="secondary" data-key="' + esc(k.id) + '" data-status="frozen">冻结</button> ' +
    '<button class="secondary" data-key="' + esc(k.id) + '" data-status="revoked">吊销</button></td></tr>');
  setContent(table(['ID', '厂商', 'Agent', '域', 'Key', '连接', '状态', '操作'], rows));
  document.querySelectorAll('[data-key]').forEach((b) => { b.onclick = async () => {
    if (!confirm('确认变更 key 状态？')) return;
    await api('/v1/admin/key/status', { method: 'POST', body: JSON.stringify({ id: b.dataset.key, status: b.dataset.status, confirm: true }) });
    await refresh();
  }; });
}

async function renderChannels() {
  const d = await api('/v1/admin/agents');
  const rows = (d.items || []).map((a) => '<tr><td>' + esc(a.name) + '</td><td>' + esc(a.vendor) + '</td><td>' + esc(a.domain) +
    '</td><td>' + (a.connected ? '在线' : '离线') + '</td><td>' + (a.paused ? '已暂停' : '投递中') + '</td><td>' +
    '<button class="secondary" data-agent="' + esc(a.name) + '" data-paused="' + (!a.paused) + '">' + (a.paused ? '恢复' : '暂停') + '</button></td></tr>');
  setContent(table(['Agent', '厂商', '域', '连接', '投递', '操作'], rows));
  document.querySelectorAll('[data-agent]').forEach((b) => { b.onclick = async () => {
    if (!confirm('确认调整通道投递状态？')) return;
    await api('/v1/admin/channel', { method: 'POST', body: JSON.stringify({ agent: b.dataset.agent, paused: b.dataset.paused === 'true', confirm: true }) });
    await refresh();
  }; });
}

async function renderProjects() {
  const d = await api('/v1/admin/projects');
  const canEdit = state.role === 'admin';
  const rows = (d.items || []).map((p) => '<tr><td>' + esc(p.folder) + '</td><td>' + esc(p.name) +
    '</td><td>' + esc((p.aliases || []).join(', ')) + '</td><td>' + esc((p.old_names || []).join(', ') || '—') +
    '</td><td>' + (canEdit ? '<button class="secondary" data-pid="' + esc(p.folder) + '" data-act="rename">改名</button> ' +
      '<button class="secondary" data-pid="' + esc(p.folder) + '" data-act="alias">改别名</button>' : '—') + '</td></tr>');
  const form = canEdit ? '<div class="controls"><input id="pFolder" placeholder="文件夹"><input id="pName" placeholder="项目名称">' +
    '<input id="pAliases" placeholder="别名，逗号分隔"><button id="pCreate">新建项目</button></div>' +
    '<p class="login-foot">文件夹是存储身份不可改；名称与别名可改，旧标识最多保留 ' + esc(d.max_old_names) + ' 个。</p>' : '';
  setContent(form + table(['文件夹', '名称', '别名', '旧标识（最多 3）', '操作'], rows));
  if (!canEdit) return;
  $('pCreate').onclick = async () => {
    if (!confirm('确认新建项目？')) return;
    await api('/v1/admin/projects', { method: 'POST', body: JSON.stringify({
      folder: $('pFolder').value, name: $('pName').value,
      aliases: $('pAliases').value.split(',').map((s) => s.trim()).filter(Boolean), confirm: true }) });
    await refresh();
  };
  document.querySelectorAll('[data-pid]').forEach((b) => { b.onclick = async () => {
    if (b.dataset.act === 'rename') {
      const name = prompt('新项目名称：'); if (!name) return;
      await api('/v1/admin/project/rename', { method: 'POST', body: JSON.stringify({
        identifier: b.dataset.pid, name, confirm: true }) });
    } else {
      const raw = prompt('新别名（逗号分隔）：'); if (raw === null) return;
      await api('/v1/admin/project/aliases', { method: 'POST', body: JSON.stringify({
        identifier: b.dataset.pid, aliases: raw.split(',').map((s) => s.trim()).filter(Boolean), confirm: true }) });
    }
    await refresh();
  }; });
}

async function renderMemory() {
  const d = await api('/v1/admin/memory?project_id=' + encodeURIComponent(state.project));
  const rows = (d.items || []).map((e) => '<tr><td>' + esc(e.file) + '</td><td>' + esc(e.project_id) + '</td><td>' +
    (e.facts || []).length + '</td><td><button class="secondary" data-file="' + esc(e.file) + '">查看</button></td></tr>');
  setContent(table(['分片文件', '项目', '条目数', '操作'], rows) + '<div id="memDetail"></div>');
  document.querySelectorAll('[data-file]').forEach((b) => { b.onclick = async () => {
    const e = await api('/v1/admin/memory/entry?project_id=' + encodeURIComponent(state.project) + '&file=' + encodeURIComponent(b.dataset.file));
    $('memDetail').innerHTML = '<h3>' + esc(e.file) + '</h3><pre>' + esc(JSON.stringify(e.facts, null, 2)) + '</pre>';
  }; });
}

async function renderConflicts() {
  const d = await api('/v1/admin/conflicts?project_id=' + encodeURIComponent(state.project));
  const rows = (d.items || []).map((c) => '<tr><td>' + esc(c.id) + '</td><td>' + esc(c.file) + '</td><td>' +
    esc(c.fact_id) + '</td><td>' + esc(c.status) + '</td><td><pre>A: ' + esc(c.current?.content) + '\nB: ' + esc(c.incoming?.content) + '</pre></td><td>' +
    ['A', 'B', 'freeze'].map((x) => '<button class="secondary" data-id="' + esc(c.id) + '" data-decision="' + x + '">' + x + '</button>').join(' ') + '</td></tr>');
  setContent(table(['ID', '文件', '条目', '状态', '双方版本', '裁决'], rows));
  document.querySelectorAll('[data-id]').forEach((b) => { b.onclick = async () => {
    const reason = prompt('裁决理由：'); if (!reason) return;
    await api('/v1/admin/conflicts/decide', { method: 'POST', body: JSON.stringify({
      project_id: state.project, conflict_id: b.dataset.id, decision: b.dataset.decision,
      reason, commit: 'manual-' + Date.now(), confirm: true }) });
    await refresh();
  }; });
}

async function renderDiscipline() {
  const d = await api('/v1/admin/discipline');
  const rows = (d.issues || []).map((i) => '<tr><td>' + esc(i.kind) + '</td><td>' + esc(i.target) + '</td><td>' + esc(i.detail) + '</td></tr>');
  setContent('<p>校验结果：' + (d.passed ? '<span class="tag">通过</span>' : '<span class="tag danger">未通过</span>') +
    '</p>' + table(['类型', '对象', '说明'], rows));
}

async function renderAudit() {
  const d = await api('/v1/admin/audit?project_id=' + encodeURIComponent(state.project) + '&limit=100');
  const rows = (d.items || []).map((a) => '<tr><td>' + esc(a.at) + '</td><td>' + esc(a.action) + '</td><td>' +
    esc(a.actor?.vendor_id + '/' + a.actor?.agent_name) + '</td><td>' + esc(a.key_id || a.actor?.key_id) + '</td><td><pre>' +
    esc(JSON.stringify(a.detail || {})) + '</pre></td></tr>');
  setContent('<div class="controls"><input id="replaySid" placeholder="会话 ID"><button id="replayBtn">回放</button></div>' +
    table(['时间', '动作', '主体', 'Key', '详情'], rows) + '<div id="replayOut"></div>');
  $('replayBtn').onclick = async () => {
    const d2 = await api('/v1/admin/replay?project_id=' + encodeURIComponent(state.project) + '&session_id=' + encodeURIComponent($('replaySid').value));
    $('replayOut').innerHTML = '<h3>回放（' + d2.count + ' 条）</h3><pre>' + esc(JSON.stringify(d2.items, null, 2)) + '</pre>';
  };
}

async function renderActions() {
  const d = await api('/v1/admin/actions?project_id=' + encodeURIComponent(state.project) + '&limit=100');
  const rows = (d.items || []).map((e) => '<tr><td>' + esc(e.accepted_at) + '</td><td>' + principal(e) + '</td><td>' +
    esc(e.session_id) + '</td><td><pre>' + esc(JSON.stringify(e.payload || {})) + '</pre></td></tr>');
  setContent(table(['时间', '主体', '会话', '行动'], rows));
}

function logout() {
  localStorage.removeItem('channelgo_token');
  localStorage.removeItem('channelgo_role');
  location.href = '/login';
}

if (state.token) {
  $('status').textContent = '已登录 · ' + state.role;
  $('roleLabel').textContent = '角色 ' + state.role;
  $('logout').onclick = logout;
  $('refresh').onclick = refresh;
  $('project').onchange = async (e) => { state.project = e.target.value; await refresh(); };
  $('nav').onclick = (e) => {
    const btn = e.target.closest('button[data-tab]'); if (!btn) return;
    state.tab = btn.dataset.tab;
    document.querySelectorAll('#nav button').forEach((b) => b.classList.toggle('active', b === btn));
    renderTab().catch(showError);
  };
  $('auto').onchange = (e) => {
    clearInterval(state.timer);
    if (e.target.checked) state.timer = setInterval(() => refresh().catch(() => {}), 4000);
  };
  (async () => {
    try {
      const projects = await api('/v1/admin/projects');
      $('project').innerHTML = projects.items.map((p) =>
        '<option value="' + esc(p.folder) + '">' + esc(p.name) + ' (' + esc(p.folder) + ')</option>').join('');
      state.project = projects.current || 'default';
      $('project').value = state.project;
      await refresh();
    } catch (err) {
      if (String(err.message).includes('ADMIN_UNAUTHORIZED')) return logout();
      showError(err);
    }
  })();
  state.timer = setInterval(() => refresh().catch(() => {}), 4000);
}
