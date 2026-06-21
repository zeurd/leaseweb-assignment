const endpoints = {
  filters: "/api/v1/servers/filters",
  servers: "/api/v1/servers",
  import: "/api/v1/servers/import?mode=replace",
};

const elements = {
  datasetState: document.querySelector("#dataset-state"),
  summary: document.querySelector("#summary"),
  fileInput: document.querySelector("#csv-file"),
  reset: document.querySelector("#reset-filters"),
  storageMin: document.querySelector("#storage-min"),
  storageMax: document.querySelector("#storage-max"),
  storageMinValue: document.querySelector("#storage-min-value"),
  storageMaxValue: document.querySelector("#storage-max-value"),
  hddType: document.querySelector("#hdd-type"),
  location: document.querySelector("#location"),
  sort: document.querySelector("#sort"),
  ramOptions: document.querySelector("#ram-options"),
  pageSize: document.querySelector("#page-size"),
  rows: document.querySelector("#server-rows"),
  emptyState: document.querySelector("#empty-state"),
  requestStatus: document.querySelector("#request-status"),
  previous: document.querySelector("#previous-page"),
  next: document.querySelector("#next-page"),
  pageStatus: document.querySelector("#page-status"),
};

const state = {
  options: null,
  page: 1,
  pageSize: Number(elements.pageSize.value),
  controller: null,
  sliderTimer: null,
};

function formatSize(gb) {
  if (gb < 1000) return `${gb} GB`;
  const tb = gb / 1000;
  return `${Number.isInteger(tb) ? tb : tb.toFixed(2).replace(/\.?0+$/, "")} TB`;
}

function setStatus(message, kind = "") {
  elements.requestStatus.textContent = message;
  elements.requestStatus.dataset.state = kind;
}

async function fetchJSON(url, options = {}) {
  const response = await fetch(url, options);
  const payload = await response.json().catch(() => ({}));
  if (!response.ok) {
    throw new Error(payload.error?.message || "Request failed");
  }
  return payload;
}

function appendOption(select, value, label) {
  const option = document.createElement("option");
  option.value = value;
  option.textContent = label;
  select.append(option);
}

function renderFilterOptions(options) {
  state.options = options;
  const lastStorageIndex = Math.max(options.storage_gb.length - 1, 0);
  elements.storageMin.max = String(lastStorageIndex);
  elements.storageMax.max = String(lastStorageIndex);
  elements.storageMin.value = "0";
  elements.storageMax.value = String(lastStorageIndex);
  const hasStorage = options.storage_gb.length > 0;
  elements.storageMin.disabled = !hasStorage;
  elements.storageMax.disabled = !hasStorage;

  for (const type of options.hdd_types) appendOption(elements.hddType, type, type);
  for (const location of options.locations) {
    appendOption(elements.location, location.code, `${location.city} (${location.code})`);
  }

  const fragment = document.createDocumentFragment();
  for (const value of options.ram_gb) {
    const label = document.createElement("label");
    label.className = "ram-option";
    const input = document.createElement("input");
    input.type = "checkbox";
    input.name = "ram";
    input.value = String(value);
    input.addEventListener("change", resetAndLoad);
    const text = document.createElement("span");
    text.textContent = `${value} GB`;
    label.append(input, text);
    fragment.append(label);
  }
  elements.ramOptions.replaceChildren(fragment);
  syncStorageLabels();
}

function selectedRAM() {
  return [...elements.ramOptions.querySelectorAll("input:checked")].map((input) => input.value);
}

function syncStorageLabels() {
  if (!state.options || !state.options.storage_gb.length) {
    elements.storageMinValue.textContent = "No data";
    elements.storageMaxValue.textContent = "No data";
    return;
  }
  let min = Number(elements.storageMin.value);
  let max = Number(elements.storageMax.value);
  if (min > max) {
    if (document.activeElement === elements.storageMin) max = min;
    else min = max;
    elements.storageMin.value = String(min);
    elements.storageMax.value = String(max);
  }
  elements.storageMinValue.textContent = formatSize(state.options.storage_gb[min]);
  elements.storageMaxValue.textContent = formatSize(state.options.storage_gb[max]);
}

function requestURL() {
  const params = new URLSearchParams({
    page: String(state.page),
    page_size: String(state.pageSize),
  });
  if (state.options.storage_gb.length) {
    const storageMin = Number(elements.storageMin.value);
    const storageMax = Number(elements.storageMax.value);
    const lastStorageIndex = state.options.storage_gb.length - 1;
    if (storageMin > 0) params.set("storage_min", String(state.options.storage_gb[storageMin]));
    if (storageMax < lastStorageIndex) params.set("storage_max", String(state.options.storage_gb[storageMax]));
  }
  for (const value of selectedRAM()) params.append("ram", value);
  if (elements.hddType.value) params.set("hdd_type", elements.hddType.value);
  if (elements.location.value) params.set("location", elements.location.value);
  const [sort, order] = elements.sort.value.split(":");
  if (sort !== "id" || order !== "asc") {
    params.set("sort", sort);
    params.set("order", order);
  }
  return `${endpoints.servers}?${params}`;
}

function createCell(text, className = "") {
  const cell = document.createElement("td");
  cell.className = className;
  cell.textContent = text;
  return cell;
}

function createServerRow(server) {
  const row = document.createElement("tr");
  const model = createCell(server.model, "model-cell");
  const modelRaw = document.createElement("span");
  modelRaw.className = "cell-subtitle";
  modelRaw.textContent = `ID ${server.id}`;
  model.append(modelRaw);

  const ram = createCell(`${server.ram.size_gb} GB`);
  const ramType = document.createElement("span");
  ramType.className = "cell-subtitle";
  ramType.textContent = server.ram.type;
  ram.append(ramType);

  const storage = createCell(formatSize(server.storage.total_gb));
  const disk = createCell(`${server.storage.disk_count} x ${formatSize(server.storage.disk_size_gb)}`);
  const diskType = document.createElement("span");
  diskType.className = "cell-subtitle";
  diskType.textContent = server.storage.type;
  disk.append(diskType);

  const location = createCell(server.location.city);
  const code = document.createElement("span");
  code.className = "cell-subtitle location-code";
  code.textContent = server.location.code;
  location.append(code);

  row.append(model, ram, storage, disk, location, createCell(server.price.raw, "price-cell"));
  return row;
}

function renderServers(result) {
  const fragment = document.createDocumentFragment();
  for (const server of result.data) fragment.append(createServerRow(server));
  elements.rows.replaceChildren(fragment);
  elements.rows.setAttribute("aria-busy", "false");
  elements.emptyState.hidden = result.data.length > 0;
  elements.previous.disabled = result.pagination.page <= 1;
  elements.next.disabled = result.pagination.page >= result.pagination.total_pages;
  elements.pageStatus.textContent = result.pagination.total_pages
    ? `Page ${result.pagination.page} of ${result.pagination.total_pages}`
    : "Page 0 of 0";
  elements.summary.textContent = `${result.pagination.total.toLocaleString()} servers in catalogue`;
  elements.datasetState.textContent = result.pagination.total
    ? `${result.pagination.total.toLocaleString()} servers ready`
    : "No servers imported";
  setStatus(result.pagination.total ? "" : "Import a CSV to populate the catalogue.");
}

async function loadServers() {
  if (!state.options) return;
  state.controller?.abort();
  const controller = new AbortController();
  state.controller = controller;
  elements.rows.setAttribute("aria-busy", "true");
  setStatus("Loading servers");
  try {
    const result = await fetchJSON(requestURL(), { signal: controller.signal });
    if (controller.signal.aborted) return;
    renderServers(result);
  } catch (error) {
    if (error.name === "AbortError") return;
    elements.rows.setAttribute("aria-busy", "false");
    setStatus(error.message, "error");
  }
}

function resetAndLoad() {
  state.page = 1;
  loadServers();
}

function queueSliderLoad() {
  syncStorageLabels();
  window.clearTimeout(state.sliderTimer);
  state.sliderTimer = window.setTimeout(resetAndLoad, 140);
}

async function refreshOptions() {
  const response = await fetchJSON(endpoints.filters);
  elements.hddType.replaceChildren(new Option("Any type", ""));
  elements.location.replaceChildren(new Option("All locations", ""));
  renderFilterOptions(response.data);
}

async function importCSV(file) {
  const form = new FormData();
  form.set("file", file);
  elements.fileInput.disabled = true;
  elements.datasetState.textContent = "Importing CSV";
  setStatus("Importing CSV");
  try {
    const response = await fetchJSON(endpoints.import, { method: "POST", body: form });
    state.page = 1;
    await refreshOptions();
    await loadServers();
    setStatus(`${response.data.imported.toLocaleString()} servers imported`);
  } catch (error) {
    setStatus(error.message, "error");
    elements.datasetState.textContent = "Import failed";
  } finally {
    elements.fileInput.disabled = false;
    elements.fileInput.value = "";
  }
}

function resetFilters() {
  elements.storageMin.value = "0";
  elements.storageMax.value = String(Math.max(state.options.storage_gb.length - 1, 0));
  elements.hddType.value = "";
  elements.location.value = "";
  elements.sort.value = "id:asc";
  for (const input of elements.ramOptions.querySelectorAll("input")) input.checked = false;
  syncStorageLabels();
  resetAndLoad();
}

function bindEvents() {
  elements.storageMin.addEventListener("input", queueSliderLoad);
  elements.storageMax.addEventListener("input", queueSliderLoad);
  elements.hddType.addEventListener("change", resetAndLoad);
  elements.location.addEventListener("change", resetAndLoad);
  elements.sort.addEventListener("change", resetAndLoad);
  elements.pageSize.addEventListener("change", () => {
    state.pageSize = Number(elements.pageSize.value);
    resetAndLoad();
  });
  elements.previous.addEventListener("click", () => {
    if (state.page > 1) {
      state.page -= 1;
      loadServers();
    }
  });
  elements.next.addEventListener("click", () => {
    state.page += 1;
    loadServers();
  });
  elements.reset.addEventListener("click", resetFilters);
  elements.fileInput.addEventListener("change", () => {
    const [file] = elements.fileInput.files;
    if (file) importCSV(file);
  });
}

async function start() {
  bindEvents();
  try {
    await refreshOptions();
    await loadServers();
  } catch (error) {
    setStatus(error.message, "error");
    elements.datasetState.textContent = "Catalogue unavailable";
  }
}

start();
