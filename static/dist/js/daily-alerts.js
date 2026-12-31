(() => {
  const statuses = {success: '发送成功', failed: '发送失败', muted: '已静默', firing: '触发', resolved: '恢复'};
  function add(parent, tag, classes, text) {
    const el = document.createElement(tag);
    el.className = classes;
    el.textContent = text;
    parent.append(el);
    return el;
  }

  function render(parent, record) {
    const block = add(parent, 'div', 'border-bottom py-2 text-break', '');
    const header = add(block, 'div', 'text-muted mb-1', record.Time + ' · ' + record.Channel);
    const color = record.Status === 'failed' ? 'danger' : record.Status === 'muted' ? 'secondary' : 'success';
    add(header, 'span', 'badge badge-' + color + ' ml-2', statuses[record.Status] || record.Status);
    for (const alert of record.Alerts) {
      const line = add(block, 'div', 'mt-1', '');
      add(line, 'strong', 'mr-2', alert.Name);
      add(line, 'span', 'text-muted', [statuses[alert.Status], alert.Severity, alert.Instance].filter(Boolean).join(' · '));
      if (alert.Summary) add(block, 'div', '', alert.Summary);
      if (alert.Description && alert.Description !== alert.Summary) {
        const detail = add(block, 'details', 'mt-1', '');
        add(detail, 'summary', 'text-primary', '查看描述');
        add(detail, 'div', 'py-1', alert.Description).style.whiteSpace = 'pre-wrap';
      }
    }
  }

  document.querySelectorAll('#daily-alerts [data-day]').forEach(toggle => {
    const row = document.getElementById(toggle.getAttribute('aria-controls'));
    const cell = row.cells[0];
    let offset = 0;
    async function load() {
      const next = add(cell, 'button', 'btn btn-link btn-sm', '正在加载…');
      next.type = 'button';
      next.disabled = true;
      try {
        const params = new URLSearchParams({day: toggle.dataset.day, offset});
        const response = await fetch('/record/daily?' + params);
        if (!response.ok) throw new Error();
        const data = await response.json();
        for (const record of data.records) render(cell, record);
        offset += data.records.length;
        if (!offset) add(cell, 'p', 'my-2 text-muted', '当天暂无记录');
        if (!data.more) return next.remove();
        next.textContent = '加载更多';
        cell.append(next);
      } catch {
        next.textContent = '加载失败，点击重试';
      }
      next.disabled = false;
      next.onclick = () => { next.remove(); load(); };
    }
    toggle.onclick = () => {
      row.hidden = !row.hidden;
      toggle.setAttribute('aria-expanded', String(!row.hidden));
      toggle.textContent = row.hidden ? '查看告警' : '收起明细';
      if (!row.hidden && !cell.children.length) load();
    };
  });
})();
