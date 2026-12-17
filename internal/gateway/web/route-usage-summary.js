(() => {
  'use strict';

  const byID = (id) => document.getElementById(id);
  const panel = byID('route-usage-summary');
  if (!panel) return;

  const refresh = byID('route-usage-summary-refresh');
  const status = byID('route-usage-summary-status');
  const results = byID('route-usage-summary-results');
  const body = byID('route-usage-summary-rows');
  const count = (value) => (Number(value) || 0).toLocaleString('zh-CN');

  function render(targets) {
    body.replaceChildren();
    if (!targets.length) {
      const row = document.createElement('tr');
      const cell = document.createElement('td');
      cell.colSpan = 6;
      cell.className = 'route-usage-summary-empty';
      cell.textContent = '当前没有配置路由目标';
      row.append(cell);
      body.append(row);
    } else {
      targets.forEach((target) => {
        const row = document.createElement('tr');
        const values = [
          target.provider,
          target.model,
          target.upstream_model,
          count(target.requests),
          target.has_records ? target.last_called_at || '时间不可用' : '—',
          target.has_records ? '有调用记录' : '暂无调用记录',
        ];
        values.forEach((value, index) => {
          const cell = document.createElement('td');
          cell.textContent = value;
          if (index === 3) cell.className = 'route-usage-summary-number';
          if (index === 5 && !target.has_records) cell.className = 'route-usage-summary-unrecorded';
          row.append(cell);
        });
        body.append(row);
      });
    }
    results.hidden = false;
  }

  async function load() {
    refresh.disabled = true;
    panel.setAttribute('aria-busy', 'true');
    status.classList.remove('error');
    status.textContent = '正在读取路由目标请求摘要…';
    results.hidden = true;
    try {
      const response = await fetch('/dashboard/api/route-usage-summary', {
        headers: { Accept: 'application/json' },
        cache: 'no-store',
      });
      if (!response.ok) throw new Error(`路由目标请求摘要读取失败（${response.status}）`);
      const data = await response.json();
      if (!Array.isArray(data.targets)) throw new Error('路由目标请求摘要响应格式错误');
      render(data.targets);
      const recorded = data.targets.filter((target) => target.has_records).length;
      status.textContent = data.targets.length
        ? `已加载 ${count(data.targets.length)} 个配置目标，其中 ${count(recorded)} 个有调用记录。最近调用时间统一为 UTC。`
        : '当前没有配置路由目标。';
    } catch (error) {
      status.textContent = error.message || '路由目标请求摘要读取失败';
      status.classList.add('error');
    } finally {
      refresh.disabled = false;
      panel.setAttribute('aria-busy', 'false');
    }
  }

  refresh.addEventListener('click', load);
  load();
})();
