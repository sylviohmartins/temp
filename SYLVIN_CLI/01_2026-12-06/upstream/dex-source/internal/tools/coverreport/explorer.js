(() => {
  "use strict";
  const byId = id => document.getElementById(id);
  const grouped = byId("grouped-list"), flat = byId("flat-list");
  const controls = byId("explorer-controls");
  const search = byId("search"), namespace = byId("namespace"), command = byId("command");
  const state = byId("state"), threshold = byId("threshold"), order = byId("order");
  const groupButton = byId("view-grouped"), fileButton = byId("view-files");
  const groups = [...grouped.querySelectorAll(".group")];
  const packages = groups.flatMap(group => [...group.querySelectorAll(".package")]);
  const records = packages.flatMap(pkg => [...pkg.querySelectorAll(".file")].map(file => ({
    file, pkg, group: pkg.closest(".group")
  })));
  if (!records.length) return;
  const collator = new Intl.Collator("pt-BR", {numeric: true});
  const formatNumber = n => n.toLocaleString("pt-BR");
  const normalize = value => value.normalize("NFD").replace(/\p{Diacritic}/gu, "").toLocaleLowerCase("pt-BR");
  const key = record => record.file.dataset.path;
  const label = element => element.dataset.path ||
    [element.dataset.namespace, element.dataset.command, element.dataset.capability].join("/");
  const metrics = element => {
    const total = Number(element.dataset.total), missing = Number(element.dataset.missing);
    return {total, missing, percent: total ? 100 * (total - missing) / total : Infinity};
  };
  const compare = (a, b) => {
    const x = metrics(a), y = metrics(b);
    let delta = 0;
    if (order.value === "missing") delta = y.missing - x.missing;
    else if (order.value === "percent") delta = x.percent - y.percent;
    else if (order.value === "total") delta = y.total - x.total;
    else if (order.value === "name") {
      const basename = value => value.split("/").pop();
      if (a.classList.contains("file") && b.classList.contains("file")) {
        delta = collator.compare(basename(label(a)), basename(label(b)));
      }
    }
    return delta || collator.compare(label(a), label(b));
  };
  let view = "grouped", selectedPackage = "", selectedPackageLabel = "", layoutKey = "";
  for (const record of records) {
    const {file, group} = record;
    record.search = normalize([
      key(record), group.dataset.namespace, group.dataset.command, group.dataset.capability,
      group.querySelector("summary").textContent,
      ...[...file.querySelectorAll("[data-function]")].map(row => row.dataset.function)
    ].join(" "));
  }

  function populate(select, values) {
    const previous = select.value;
    select.replaceChildren(new Option("Todos", ""));
    for (const value of [...new Set(values)].sort(collator.compare)) select.add(new Option(value, value));
    if ([...select.options].some(option => option.value === previous)) select.value = previous;
  }
  populate(namespace, groups.map(group => group.dataset.namespace));
  function updateCommands() {
    populate(command, groups.filter(group => !namespace.value || group.dataset.namespace === namespace.value)
      .map(group => group.dataset.command));
  }
  updateCommands();

  function matches(record) {
    const {file, group, pkg} = record;
    const d = file.dataset, g = group.dataset, m = metrics(file);
    return (!namespace.value || namespace.value === g.namespace)
      && (!command.value || command.value === g.command)
      && (!selectedPackage || selectedPackage === pkg.dataset.path)
      && (state.value === "all" || (state.value === "gaps" ? Number(d.gaps) > 0 : state.value === d.state))
      && (!threshold.value || (m.total > 0 && m.percent < Number(threshold.value)))
      && normalize(search.value.trim()).split(/\s+/).every(term => record.search.includes(term));
  }

  function apply(reveal = false) {
    const visible = records.filter(matches);
    const visibleSet = new Set(visible);
    const visiblePackages = new Set(visible.map(record => record.pkg));
    const visibleGroups = new Set(visible.map(record => record.group));
    for (const record of records) record.file.hidden = !visibleSet.has(record);
    for (const pkg of packages) pkg.hidden = !visiblePackages.has(pkg);
    for (const group of groups) {
      group.hidden = !visibleGroups.has(group);
      if (reveal && !group.hidden) group.open = true;
    }
    const nextLayout = view + "/" + order.value;
    if (nextLayout !== layoutKey) {
      layoutKey = nextLayout;
      if (view === "files") {
        [...records].sort((a,b) => compare(a.file,b.file)).forEach(record => flat.append(record.file));
      } else {
        for (const group of [...groups].sort(compare)) {
          grouped.append(group);
          const body = group.querySelector(".group-body");
          for (const pkg of packages.filter(item => item.closest(".group") === group).sort(compare)) {
            body.append(pkg);
            records.filter(record => record.pkg === pkg).sort((a,b) => compare(a.file,b.file))
              .forEach(record => pkg.append(record.file));
          }
        }
      }
    }
    grouped.hidden = view !== "grouped";
    flat.hidden = view !== "files" || !visible.length;
    groupButton.setAttribute("aria-pressed", String(view === "grouped"));
    fileButton.setAttribute("aria-pressed", String(view === "files"));
    byId("expand-all").hidden = view === "files";
    const empty = byId("no-results");
    empty.hidden = !!visible.length;
    empty.textContent = state.value === "gaps" && records.every(record => !Number(record.file.dataset.gaps))
      ? "Nenhum bloco não coberto neste perfil. Consulte todos os arquivos no filtro de cobertura."
      : "Nenhum arquivo corresponde aos filtros selecionados.";
    const missing = visible.reduce((sum, record) => sum + Number(record.file.dataset.missing), 0);
    byId("results-info").textContent = formatNumber(visible.length) + " de " + formatNumber(records.length)
      + " arquivos · " + formatNumber(missing) + (missing === 1 ? " instrução faltante" : " instruções faltantes");
    const packageFilter = byId("package-filter");
    packageFilter.hidden = !selectedPackage;
    byId("package-name").textContent = selectedPackageLabel;
    byId("remove-package").setAttribute("aria-label", "Remover filtro de pacote: " + selectedPackageLabel);
  }

  function clearFilters() {
    search.value = namespace.value = command.value = threshold.value = "";
    state.value = "all";
    selectedPackage = selectedPackageLabel = "";
    updateCommands();
  }

  groupButton.addEventListener("click", () => { view = "grouped"; apply(); });
  fileButton.addEventListener("click", () => { view = "files"; apply(); });
  search.addEventListener("input", () => apply(true));
  namespace.addEventListener("change", () => { updateCommands(); apply(true); });
  [command, state, threshold].forEach(select => select.addEventListener("change", () => apply(true)));
  order.addEventListener("change", () => apply());
  byId("clear-filters").addEventListener("click", () => { clearFilters(); apply(); });
  byId("remove-package").addEventListener("click", () => {
    selectedPackage = selectedPackageLabel = "";
    apply(true);
    search.focus();
  });
  byId("expand-all").addEventListener("click", () => {
    groups.filter(group => !group.hidden).forEach(group => { group.open = true; });
  });
  byId("collapse-all").addEventListener("click", () => {
    records.forEach(record => { record.file.open = false; });
    groups.forEach(group => { group.open = false; });
  });

  const packagePaths = new Set(packages.map(pkg => pkg.dataset.path));
  document.querySelectorAll(".rank").forEach(rank => {
    const path = rank.dataset.rankPath;
    if (!packagePaths.has(path)) return;
    const name = rank.querySelector(".rank-name"), button = document.createElement("button");
    button.type = "button";
    button.className = "rank-link";
    button.textContent = name.textContent;
    button.addEventListener("click", () => {
      clearFilters();
      selectedPackage = path;
      selectedPackageLabel = button.textContent;
      state.value = "gaps";
      apply(true);
      search.focus();
      byId("explorer").scrollIntoView({block: "start"});
    });
    name.replaceChildren(button);
  });

  function control(text, action, className = "control") {
    const button = document.createElement("button");
    button.type = "button";
    button.className = className;
    button.textContent = text;
    button.addEventListener("click", action);
    return button;
  }

  records.forEach(({file}, index) => {
    const panels = [...file.querySelectorAll(".detail-panel")];
    const source = file.querySelector(".source");
    const rows = [...file.querySelectorAll(".gap-row")];
    if (panels.length < 2) return;
    let copyButton = null;
    const detailHeader = document.createElement("div");
    detailHeader.className = "detail-header";
    const tablist = document.createElement("div");
    tablist.className = "detail-tabs";
    tablist.setAttribute("role", "tablist");
    tablist.setAttribute("aria-label", "Detalhes do arquivo");
    const names = {functions: "Funções", gaps: "Lacunas", source: "Código-fonte"};
    const tabs = panels.map((panel, i) => {
      panel.id = "file-" + index + "-panel-" + i;
      panel.setAttribute("role", "tabpanel");
      const title = names[panel.dataset.panel] + (panel.dataset.count === undefined ? "" : " (" + formatNumber(Number(panel.dataset.count)) + ")");
      const tab = control(title, () => activate(i));
      tab.id = panel.id + "-tab";
      tab.setAttribute("role", "tab");
      tab.setAttribute("aria-controls", panel.id);
      panel.setAttribute("aria-labelledby", tab.id);
      tablist.append(tab);
      return tab;
    });

    function materialize() {
      const template = source?.querySelector(".source-template");
      if (template) {
        source.querySelector(".source-host").append(template.content.cloneNode(true));
        template.remove();
        const descriptions = {covered: "Contém trecho coberto", uncovered: "Contém trecho não coberto", neutral: "Sem trecho medido"};
        source.querySelectorAll(".source-line").forEach(line => {
          const number = line.querySelector(".line-number");
          const description = descriptions[line.dataset.coverage];
          if (number && description) {
            number.title = description;
            number.setAttribute("aria-label", "Linha " + line.dataset.line + ": " + description.toLocaleLowerCase("pt-BR"));
          }
        });
      }
      return source?.querySelector(".source-code");
    }

    function activate(i, focus = false) {
      panels.forEach((panel, j) => {
        panel.hidden = i !== j;
        tabs[j].setAttribute("aria-selected", String(i === j));
        tabs[j].tabIndex = i === j ? 0 : -1;
      });
      if (copyButton) copyButton.hidden = panels[i] !== source;
      if (panels[i].dataset.panel === "source") materialize();
      if (focus) tabs[i].focus();
    }

    tablist.addEventListener("keydown", event => {
      const current = tabs.indexOf(event.target);
      if (current < 0) return;
      let next;
      if (event.key === "ArrowRight") next = (current + 1) % tabs.length;
      else if (event.key === "ArrowLeft") next = (current + tabs.length - 1) % tabs.length;
      else if (event.key === "Home") next = 0;
      else if (event.key === "End") next = tabs.length - 1;
      else return;
      event.preventDefault();
      activate(next, true);
    });
    detailHeader.append(tablist);
    panels[0].before(detailHeader);
    activate(0);

    if (!source) return;
    const sourceTab = panels.indexOf(source);
    let current = -1, declaration = "", declarationLine = 0;
    const toolbar = document.createElement("div");
    toolbar.className = "control-row source-toolbar";
    const previous = control("‹ Anterior", () => selectGap(previousIndex()));
    previous.setAttribute("aria-label", "Lacuna anterior");
    const next = control("Próxima ›", () => selectGap(nextIndex()));
    next.setAttribute("aria-label", "Próxima lacuna");
    const navigation = document.createElement("div");
    navigation.className = "gap-controls";
    navigation.setAttribute("role", "group");
    navigation.setAttribute("aria-label", "Navegação entre lacunas");
    navigation.append(previous, next);
    const status = document.createElement("span");
    status.className = "gap-status";
    status.setAttribute("role", "status");
    toolbar.append(status, navigation);
    source.querySelector(".legend").before(toolbar);

    const copyBar = document.createElement("div");
    copyBar.className = "copy-controls";
    copyBar.hidden = true;
    const copyStatus = document.createElement("span");
    copyStatus.className = "copy-status";
    copyStatus.setAttribute("role", "status");
    const pathField = document.createElement("input");
    pathField.className = "copy-path-field";
    pathField.readOnly = true;
    pathField.hidden = true;
    pathField.value = source.dataset.copyPath;
    pathField.setAttribute("aria-label", "Caminho relativo do arquivo");
    copyButton = control("Copiar caminho", async () => {
      copyButton.disabled = true;
      let copied = false;
      try {
        if (navigator.clipboard) {
          await navigator.clipboard.writeText(pathField.value);
          copied = true;
        }
      } catch (_) { /* Local files may not have clipboard permission. */ }
      copyBar.hidden = false;
      if (!copied) {
        pathField.hidden = false;
        pathField.focus();
        pathField.select();
        try { copied = document.execCommand("copy"); } catch (_) { /* Manual copy remains available. */ }
      }
      copyButton.disabled = false;
      if (copied) {
        pathField.hidden = true;
        if (!copyButton.hidden) copyButton.focus({preventScroll: true});
        copyStatus.textContent = "Caminho copiado.";
      } else {
        pathField.hidden = false;
        pathField.focus();
        pathField.select();
        copyStatus.textContent = "Selecione e copie o caminho manualmente.";
      }
    });
    copyButton.classList.add("copy-button");
    copyButton.hidden = true;
    const copyIcon = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    copyIcon.setAttribute("viewBox", "0 0 24 24");
    copyIcon.setAttribute("fill", "none");
    copyIcon.setAttribute("stroke", "currentColor");
    copyIcon.setAttribute("stroke-width", "1.8");
    copyIcon.setAttribute("stroke-linejoin", "round");
    copyIcon.setAttribute("aria-hidden", "true");
    const copyRect = document.createElementNS("http://www.w3.org/2000/svg", "rect");
    for (const [name, value] of Object.entries({x: "8", y: "8", width: "12", height: "12", rx: "2"})) copyRect.setAttribute(name, value);
    const copyPath = document.createElementNS("http://www.w3.org/2000/svg", "path");
    copyPath.setAttribute("d", "M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2");
    copyIcon.append(copyRect, copyPath);
    copyButton.prepend(copyIcon);
    detailHeader.append(copyButton);
    copyBar.append(copyStatus, pathField);
    toolbar.before(copyBar);

    function nextIndex() {
      if (!declarationLine) return current + 1;
      const index = rows.findIndex(row => Number(row.dataset.startLine) >= declarationLine);
      return index < 0 ? rows.length : index;
    }

    function previousIndex() {
      return declarationLine ? nextIndex() - 1 : current - 1;
    }

    function updateStatus() {
      previous.disabled = previousIndex() < 0;
      next.disabled = nextIndex() >= rows.length;
      const count = rows.length === 1 ? "1 lacuna" : formatNumber(rows.length) + " lacunas";
      status.textContent = declaration ? declaration + " · " + count : !rows.length ? "Nenhuma lacuna" : current < 0 ? count :
        "Lacuna " + formatNumber(current + 1) + " de " + formatNumber(rows.length) + " · " + rows[current].dataset.startLine + ":" +
          rows[current].dataset.startColumn + " – " + rows[current].dataset.endLine + ":" + rows[current].dataset.endColumn;
    }
    updateStatus();

    function clearSelection(code) {
      code.querySelectorAll(".selected,.selected-gap").forEach(el => el.classList.remove("selected","selected-gap"));
    }

    function navigateLine(code, number, focus) {
      const target = code.querySelector('[data-line="' + number + '"]');
      if (!target) return;
      target.classList.add("selected");
      code.scrollTop += target.getBoundingClientRect().top - code.getBoundingClientRect().top - 24;
      code.scrollLeft = 0;
      const segment = target.querySelector(".selected-gap");
      if (segment) {
        const viewport = code.getBoundingClientRect();
        const range = segment.getBoundingClientRect();
        const gutter = target.querySelector(".line-number").offsetWidth;
        if (range.right > viewport.right - 12) {
          code.scrollLeft = Math.max(0, range.left - viewport.left - gutter - 12);
        }
      }
      if (focus) code.focus({preventScroll: true});
      code.scrollIntoView({block: "nearest"});
    }

    function selectFunction(row) {
      current = -1;
      declarationLine = Number(row.dataset.line);
      declaration = row.dataset.function + " · linha " + row.dataset.line;
      activate(sourceTab);
      const code = materialize();
      clearSelection(code);
      navigateLine(code, Number(row.dataset.line), true);
      updateStatus();
    }

    function selectGap(i, focus = false) {
      if (i < 0 || i >= rows.length) return;
      current = i;
      declaration = "";
      declarationLine = 0;
      activate(sourceTab);
      const code = materialize(), data = rows[i].dataset;
      const first = Number(data.startLine), last = Number(data.endLine);
      const start = Number(data.startColumn), end = Number(data.endColumn);
      clearSelection(code);
      const encoder = new TextEncoder();
      for (const line of code.querySelectorAll(".source-line")) {
        const n = Number(line.dataset.line);
        if (n < first || n > last || (n === last && n !== first && end === 1)) continue;
        let column = 1;
        const low = n === first ? start : 1, high = n === last ? end : Infinity;
        line.classList.add("selected");
        for (const segment of line.querySelectorAll(".line-content > span")) {
          const length = encoder.encode(segment.textContent).length;
          if (column < high && column + length > low && low < high) segment.classList.add("selected-gap");
          column += length;
        }
      }
      navigateLine(code, first, focus);
      updateStatus();
    }

    const functions = [...file.querySelectorAll("tr[data-function]")];
    const table = file.querySelector(".function-table");
    if (functions.length && table) {
      const body = table.querySelector("tbody");
      const trailing = [...body.rows].filter(row => !row.hasAttribute("data-function"));
      const orderBar = document.createElement("div");
      orderBar.className = "detail-toolbar";
      const label = document.createElement("label");
      label.className = "detail-order";
      label.append("Ordenação");
      const functionOrder = document.createElement("select");
      functionOrder.add(new Option("Mais lacunas", "missing"));
      functionOrder.add(new Option("Posição no código", "source"));
      label.append(functionOrder);
      orderBar.append(label);
      if (functions.length > 1) table.before(orderBar);
      function sortFunctions() {
        const ordered = [...functions].sort((a, b) => {
          const missing = Number(b.dataset.missing) - Number(a.dataset.missing);
          return (functionOrder.value === "missing" ? missing : 0) ||
            Number(a.dataset.line) - Number(b.dataset.line);
        });
        body.append(...ordered, ...trailing);
      }
      functionOrder.addEventListener("change", sortFunctions);
      for (const row of functions) {
        const cell = row.cells[0];
        cell.replaceChildren(control(cell.textContent, () => selectFunction(row), "function-link"));
      }
      sortFunctions();
    }

    rows.forEach((row, i) => {
      const cell = row.querySelector(".gap-interval");
      cell.replaceChildren(control(cell.textContent, () => selectGap(i, true), "gap-link"));
    });
  });

  controls.hidden = false;
  apply();
})();
