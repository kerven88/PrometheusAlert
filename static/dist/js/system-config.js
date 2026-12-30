(() => {
  const root = document.querySelector('.settings');
  const categories = root.querySelector('.settings-categories');
  const sections = root.querySelector('.settings-sections');
  const search = root.querySelector('input[type=search]');
  const missing = root.querySelector('.settings-missing');
  const panels = Array.from(root.querySelectorAll('[data-section]'));
  const groups = new Map();
  const items = new Map();

  function button(parent, text, action) {
    const el = document.createElement('button');
    el.type = 'button';
    el.textContent = text;
    el.onclick = action;
    parent.append(el);
    return el;
  }

  function show(selected) {
    const filtering = !!search.value.trim();
    categories.hidden = filtering;
    missing.hidden = !!selected;
    sections.hidden = !selected;
    for (const [name, group] of groups) {
      group.button.setAttribute('aria-pressed', String(!!selected && selected.dataset.category === name));
    }
    for (const [panel, item] of items) {
      panel.hidden = panel !== selected;
      item.button.hidden = filtering ? !item.matches : panel.dataset.category !== selected.dataset.category;
      item.button.setAttribute('aria-pressed', String(panel === selected));
    }
    if (selected) groups.get(selected.dataset.category).last = selected;
  }

  for (const panel of panels) {
    const {category, section} = panel.dataset;
    if (!groups.has(category)) {
      const group = {last: panel};
      group.button = button(categories, category, () => show(group.last));
      groups.set(category, group);
    }
    const tab = button(sections, section, () => show(panel));
    const icon = panel.querySelector('h3 i').cloneNode(false);
    icon.setAttribute('aria-hidden', 'true');
    tab.prepend(icon);
    // Index labels and field names only. Never include stored values or credentials.
    const terms = [section, category, ...Array.from(panel.querySelectorAll('label,h3,h5'), el => el.textContent),
      ...Array.from(panel.querySelectorAll('[name]'), el => el.name)];
    items.set(panel, {button: tab, terms: terms.join(' ').toLowerCase()});
  }

  search.addEventListener('input', () => {
    const query = search.value.trim().toLowerCase();
    if (!query) {
      show(panels.find(panel => !panel.hidden) || panels[0]);
      return;
    }
    let first;
    for (const [panel, item] of items) {
      item.matches = item.terms.includes(query);
      if (!first && item.matches) first = panel;
    }
    show(first);
  });
  show(panels[0]);
})();
