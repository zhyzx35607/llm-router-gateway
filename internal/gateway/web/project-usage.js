(() => {
  'use strict';

  const byID = (id) => document.getElementById(id);
  const form = byID('project-usage-filters');
  if (!form) return;

  const fromInput = byID('project-usage-from');
  const toInput = byID('project-usage-to');
  const projectInput = byID('project-usage-project');
  const status = byID('project-usage-status');
  const results = byID('project-usage-results');
  let loadID = 0;

  const count = (value) => (Number(value) || 0).toLocaleString('zh-CN');
  const todayUTC = () => new Date().toISOString().slice(0, 10);
  const dateOffset = (date, days) => {
    const result = new Date(`${date}T00:00:00Z`);
    result.setUTCDate(result.getUTCDate() + days);
    return result.toISOString().slice(0, 10);
  };

  async function getJSON(url) {
    const response = await fetch(url, { headers: { Accept: 'application/json' } });
    if (!response.ok) {
      let message = `读取失败（${response.status}）`;
      try { message = (await response.json()).error || message; } catch { /* Keep the HTTP status. */ }
      throw new Error(message);
    }
    return response.json();
  }

  function query() {
    const params = new URLSearchParams({ from: fromInput.value, to: toInput.value });
    if (projectInput.value) params.set('project', projectInput.value);
    return params;
  }

  function fillProjects(projects) {
    const selected = projectInput.value;
    const names = [...new Set(['未分类', ...(Array.isArray(projects) ? projects : [])])]
      .filter(Boolean)
      .sort((a, b) => a.localeCompare(b, 'zh-CN'));
    projectInput.replaceChildren(new Option('全部项目', ''), ...names.map((name) => new Option(name, name)));
    if (selected && !names.includes(selected)) projectInput.add(new Option(selected, selected));
    projectInput.value = selected || '';
  }

  function setMetric(id, value) {
    byID(id).textContent = count(value);
  }

  function formatTokens(totalTokens, unknownTotalRequests, unreportedRequests) {
    if (totalTokens !== null && totalTokens !== undefined) return count(totalTokens);
    if (Number(unknownTotalRequests) > 0 && Number(unreportedRequests) > 0) return '用量不完整/未报告';
    if (Number(unknownTotalRequests) > 0) return '用量不完整';
    return '未报告';
  }

  function render(data) {
    fillProjects(data.projects);
    const summary = data.summary || {};
    setMetric('project-usage-requests', summary.requests);
    byID('project-usage-tokens').textContent = Number(summary.requests) > 0
      ? formatTokens(summary.total_tokens, summary.unknown_total_requests, summary.unreported_requests)
      : '—';
    setMetric('project-usage-reported', summary.reported_requests);
    setMetric('project-usage-unknown-total', summary.unknown_total_requests);
    setMetric('project-usage-unreported', summary.unreported_requests);

    const rows = Array.isArray(data.daily) ? [...data.daily] : [];
    rows.sort((a, b) => b.date.localeCompare(a.date)
      || a.project.localeCompare(b.project, 'zh-CN')
      || a.model.localeCompare(b.model, 'zh-CN'));
    const body = byID('project-usage-rows');
    body.replaceChildren();
    if (!rows.length) {
      const row = document.createElement('tr');
      const cell = document.createElement('td');
      cell.colSpan = 8;
      cell.className = 'project-usage-empty';
      cell.textContent = '所选范围没有项目请求记录';
      row.append(cell);
      body.append(row);
    } else {
      rows.forEach((item) => {
        const row = document.createElement('tr');
        const values = [
          item.date,
          item.project || '未分类',
          item.model || '未知模型',
          count(item.requests),
          count(item.reported_requests),
          count(item.unknown_total_requests),
          count(item.unreported_requests),
          formatTokens(item.total_tokens, item.unknown_total_requests, item.unreported_requests),
        ];
        values.forEach((value, index) => {
          const cell = document.createElement('td');
          cell.textContent = value;
          if (index >= 3) cell.className = 'project-usage-number';
          if (index === 7 && value !== count(item.total_tokens)) cell.className = 'project-usage-unknown';
          row.append(cell);
        });
        body.append(row);
      });
    }
    results.hidden = false;
  }

  async function load() {
    const id = ++loadID;
    status.classList.remove('error');
    status.textContent = '正在读取项目用量…';
    results.hidden = true;
    try {
      const data = await getJSON(`/dashboard/api/project-usage?${query()}`);
      if (id !== loadID) return;
      render(data);
      const summary = data.summary || {};
      if (summary.requests) {
        const missingTotals = Number(summary.unknown_total_requests) || 0;
        const unreported = Number(summary.unreported_requests) || 0;
        status.textContent = `已加载 ${count(summary.requests)} 次请求；缺少 total_tokens ${count(missingTotals)} 次，未报告 usage ${count(unreported)} 次。日期按网关记录的 UTC 日期统计。`;
      } else {
        status.textContent = '所选范围没有请求记录。';
      }
    } catch (error) {
      if (id !== loadID) return;
      status.textContent = error.message || '项目用量读取失败';
      status.classList.add('error');
    }
  }

  form.addEventListener('submit', (event) => {
    event.preventDefault();
    load();
  });

  const today = todayUTC();
  fromInput.value = dateOffset(today, -29);
  toInput.value = today;
  load();
})();
