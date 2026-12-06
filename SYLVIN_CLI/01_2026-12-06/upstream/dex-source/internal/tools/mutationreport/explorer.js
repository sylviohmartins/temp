(() => {
  "use strict";
  const search = document.getElementById("search");
  const status = document.getElementById("status");
  const results = document.getElementById("results");
  const empty = document.getElementById("empty-results");
  const explorer = document.getElementById("explorer");
  const normalize = value => value.normalize("NFD").replace(/[\u0300-\u036f]/g, "").toLowerCase();
  const number = new Intl.NumberFormat("pt-BR");
  const files = Array.from(explorer.querySelectorAll(".file"), element => {
    const fileSearch = normalize(element.dataset.fileSearch);
    return {
      element,
      countLabel: element.querySelector(".match-count"),
      totalLabel: element.querySelector(".file-total"),
      countContainer: element.querySelector(".file-count"),
      mutations: Array.from(element.querySelectorAll(".mutation"), row => ({
        row,
        text: fileSearch + " " + normalize(row.dataset.mutationSearch),
        status: row.dataset.status,
        pending: row.dataset.pending === "true",
      })),
    };
  });

  function applyFilters() {
    const terms = normalize(search.value).trim().split(/\s+/).filter(Boolean);
    let visibleFiles = 0;
    let visibleMutants = 0;
    for (const file of files) {
      let count = 0;
      for (const item of file.mutations) {
        const statusMatches = status.value === "all" ||
          (status.value === "pending" ? item.pending : item.status === status.value);
        const visible = statusMatches && terms.every(term => item.text.includes(term));
        item.row.hidden = !visible;
        if (visible) count++;
      }
      file.element.hidden = count === 0;
      const allMatch = count === file.mutations.length;
      file.totalLabel.hidden = allMatch;
      file.countLabel.textContent = number.format(count) + (status.value === "pending"
        ? (count === 1 ? " pendência" : " pendências")
        : allMatch ? (count === 1 ? " mutante" : " mutantes")
          : (count === 1 ? " mutante encontrado" : " mutantes encontrados"));
      file.countContainer.classList.toggle("warn", status.value === "pending" && count > 0);
      if (count) visibleFiles++;
      visibleMutants += count;
    }
    results.textContent = number.format(visibleFiles) + (visibleFiles === 1 ? " arquivo" : " arquivos") +
      " · " + number.format(visibleMutants) + (visibleMutants === 1 ? " mutante" : " mutantes");
    empty.hidden = visibleMutants > 0 || files.length === 0;
    const noPending = !terms.length && status.value === "pending" &&
      !files.some(file => file.mutations.some(item => item.pending));
    empty.textContent = noPending
      ? "Nenhuma pendência registrada neste escopo. Consulte os demais status, se necessário."
      : "Nenhum mutante encontrado. Experimente outro termo ou status.";
  }

  search.addEventListener("input", applyFilters);
  status.addEventListener("change", applyFilters);
  document.querySelectorAll("[data-rank-path]").forEach(button => {
    button.addEventListener("click", () => {
      search.value = button.dataset.rankPath;
      status.value = "pending";
      applyFilters();
      const file = files.find(item => item.element.dataset.filePath === button.dataset.rankPath);
      if (file) file.element.open = true;
      search.focus();
      explorer.scrollIntoView({block: "start"});
    });
  });

  explorer.querySelectorAll(".copy-location").forEach(button => {
    button.hidden = false;
    button.addEventListener("click", async () => {
      const value = button.dataset.location;
      const row = button.closest(".copy-row");
      const feedback = row.querySelector(".copy-feedback");
      const previous = row.querySelector(".copy-fallback");
      if (previous) previous.remove();
      try {
        await navigator.clipboard.writeText(value);
        feedback.textContent = "Localização copiada.";
      } catch (_) {
        const input = document.createElement("input");
        input.className = "copy-fallback";
        input.readOnly = true;
        input.value = value;
        input.setAttribute("aria-label", "Localização para copiar");
        row.appendChild(input);
        input.focus();
        input.select();
        feedback.textContent = "Copie a localização selecionada.";
      }
    });
  });
  document.getElementById("filters").hidden = false;
  applyFilters();
})();
