/* Mycotrak Recipes – PR2 API integration (hardened list render + validation)
 */

let API_MODE = true;
const BASE_URL = "http://localhost:9000/api/mycotrak";

const $ = (sel, el = document) => el.querySelector(sel);
const $$ = (sel, el = document) => Array.from(el.querySelectorAll(sel));
const LS_KEY = "mycotrak:recipes:v1";

const state = { recipes: [], filter: "", route: { name: "list", id: null } };

async function apiGet(path) {
  const r = await fetch(`${BASE_URL}${path}`, { credentials: "omit" });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}
async function apiSend(method, path, body) {
  const r = await fetch(`${BASE_URL}${path}`, {
    method,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
    credentials: "omit"
  });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

function lsLoad() { try { state.recipes = JSON.parse(localStorage.getItem(LS_KEY)) || []; } catch { state.recipes = []; } }
function lsSave() { localStorage.setItem(LS_KEY, JSON.stringify(state.recipes)); }
function uid() { return Math.random().toString(36).slice(2, 10); }

function routeFromHash() {
  const h = location.hash.replace(/^#/, "");
  if (h.startsWith("/new")) return { name: "new" };
  if (h.startsWith("/edit/")) return { name: "edit", id: h.split("/")[2] };
  return { name: "list" };
}
function navigate(name, id=null) {
  if (name === "list") location.hash = "/list";
  if (name === "new") location.hash = "/new";
  if (name === "edit") location.hash = `/edit/${id}`;
}

function render() {
  const listView = $("#list-view");
  const formView = $("#form-view");
  const title = $("#form-title");
  const btnDelete = $("#btn-delete");

  if (state.route.name === "list") {
    listView.classList.remove("hidden");
    formView.classList.add("hidden");
    renderList();
    return;
  }

  listView.classList.add("hidden");
  formView.classList.remove("hidden");
  const isEdit = state.route.name === "edit";
  title.textContent = isEdit ? "Edit Recipe" : "New Recipe";
  btnDelete.classList.toggle("hidden", !isEdit);

  if (isEdit) {
    const rec = state.recipes.find(r => String(r.id) === String(state.route.id));
    if (!rec) { navigate("list"); return; }
    $("#recipe-id").value = rec.id ?? "";
    $("#recipe-name").value = rec.name ?? "";
    $("#recipe-category").value = rec.category ?? "substrate";
    $("#recipe-notes").value = rec.notes || "";
    $("#version-tag").value = rec.version?.tag || "v1";
    $("#moisture").value = (rec.version?.moisture ?? "") || "";
    $("#version-notes").value = rec.version?.notes ?? "";
    renderIngredients(Array.isArray(rec.ingredients) ? rec.ingredients : []);
  } else {
    $("#recipe-id").value = "";
    $("#recipe-name").value = "";
    $("#recipe-category").value = "substrate";
    $("#recipe-notes").value = "";
    $("#version-tag").value = "v1";
    $("#moisture").value = "";
    $("#version-notes").value = "";
    renderIngredients([]);
  }
}

function renderList() {
  const q = state.filter.toLowerCase().trim();
  const box = $("#recipes-list");
  box.innerHTML = "";

  const matches = state.recipes.filter(r => {
    const ings = Array.isArray(r?.ingredients) ? r.ingredients : [];
    const hay = [r?.name ?? "", r?.category ?? "", ings.map(i=>i?.name ?? "").join(" ")].join(" ").toLowerCase();
    return hay.includes(q);
  });

  $("#match-count").textContent = `${matches.length} recipe${matches.length===1?"":"s"}`;

  if (matches.length === 0) {
    const empty = document.createElement("div");
    empty.className = "hint";
    empty.textContent = q ? "No recipes match your search." : "No recipes yet. Click “New Recipe” to add one.";
    box.appendChild(empty);
    return;
  }

  for (const r of matches) {
    try {
      const card = $("#tpl-recipe-card").content.cloneNode(true);
      card.querySelector(".recipe-card").dataset.id = r.id ?? "";
      card.querySelector(".rc-name").textContent = r?.name ?? "(unnamed)";
      card.querySelector(".rc-cat").textContent = r?.category ?? "other";

      const chips = card.querySelector(".rc-ingredients");
      const ings = Array.isArray(r?.ingredients) ? r.ingredients : [];
      ings.slice(0,6).forEach(i => {
        const s = document.createElement("span");
        s.className = "chip";
        const qty = (i?.qty ?? "") === "" ? "" : ` ${i.qty}`;
        s.textContent = `${i?.name ?? "?"}${qty} ${i?.unit ?? ""}`.trim();
        chips.appendChild(s);
      });

      card.querySelector("[data-action=edit]").addEventListener("click", () => navigate("edit", r.id));
      card.querySelector("[data-action=attach]").addEventListener("click", () => attachToGrow(r));
      box.appendChild(card);
    } catch (e) {
      console.error("Failed to render recipe card", r, e);
    }
  }
}

function renderIngredients(items) {
  const box = $("#ingredients");
  box.innerHTML = "";
  for (const i of items) addIngredientRow(i);
  if (items.length === 0) addIngredientRow({ name:"", kind:"component", qty:"", unit:"g" });
}

function addIngredientRow(i={name:"", kind:"component", qty:"", unit:"g"}) {
  const row = document.createElement("div");
  row.className = "ingredient-row";
  row.innerHTML = `
    <input class="i-name" placeholder="Coco Coir" value="${i.name||""}">
    <select class="i-kind">
      <option ${i.kind==="component"?"selected":""} value="component">component</option>
      <option ${i.kind==="additive"?"selected":""} value="additive">additive</option>
      <option ${i.kind==="supplement"?"selected":""} value="supplement">supplement</option>
    </select>
    <input class="i-qty" type="number" required min="0" step="0.01" placeholder="650.0" value="${i.qty ?? ""}">
    <select class="i-unit">
      <option ${i.unit==="g"?"selected":""} value="g">g</option>
      <option ${i.unit==="kg"?"selected":""} value="kg">kg</option>
      <option ${i.unit==="mL"?"selected":""} value="mL">mL</option>
      <option ${i.unit==="L"?"selected":""} value="L">L</option>
    </select>
    <button type="button" class="kill">×</button>
  `;
  row.querySelector(".kill").addEventListener("click", () => row.remove());
  $("#ingredients").appendChild(row);
}

function collectForm() {
  const id = $("#recipe-id").value;
  const ings = $$(".ingredient-row").map(row => ({
    name: $(".i-name", row).value.trim(),
    kind: $(".i-kind", row).value,
    qty: $(".i-qty", row).value === "" ? null : Number($(".i-qty", row).value),
    unit: $(".i-unit", row).value
  })).filter(i => i.name);

  for (const ing of ings) {
    if (ing.qty === null || Number.isNaN(ing.qty)) {
      alert(`Quantity is required for ingredient "${ing.name}".`);
      throw new Error("ingredient qty missing");
    }
  }

  return {
    id: id || undefined,
    name: $("#recipe-name").value.trim(),
    category: $("#recipe-category").value,
    notes: $("#recipe-notes").value.trim(),
    version: {
      tag: $("#version-tag").value.trim() || "v1",
      moisture: $("#moisture").value ? Number($("#moisture").value) : null,
      notes: $("#version-notes").value.trim()
    },
    ingredients: ings
  };
}

async function saveRecipe() {
  let rec;
  try { rec = collectForm(); }
  catch { return; }

  try {
    if (API_MODE) {
      if (rec.id) await apiSend("PUT", `/recipes/${rec.id}`, rec);
      else {
        const out = await apiSend("POST", `/recipes`, rec);
        rec.id = out.id;
      }
      await refreshFromAPI();
    } else {
      const idx = state.recipes.findIndex(r => String(r.id) === String(rec.id));
      if (idx >= 0) state.recipes[idx] = rec; else { rec.id = rec.id || uid(); state.recipes.push(rec); }
      lsSave();
    }
    navigate("list"); render();
  } catch (e) {
    alert("Save failed: " + e);
  }
}

async function deleteRecipe() {
  const id = $("#recipe-id").value;
  if (!id) return;
  try {
    if (API_MODE) {
      await apiSend("DELETE", `/recipes/${id}`, {});
      await refreshFromAPI();
    } else {
      state.recipes = state.recipes.filter(r => String(r.id) !== String(id));
      lsSave();
    }
    navigate("list"); render();
  } catch (e) {
    alert("Delete failed: " + e);
  }
}

function attachToGrow(rec) { alert(`(Placeholder) Will attach recipe “${rec.name}” to a Grow in the next PR.`); }

/* Events */
window.addEventListener("hashchange", () => { state.route = routeFromHash(); render(); });
$("#btn-new").addEventListener("click", () => navigate("new"));
$("#btn-cancel").addEventListener("click", () => navigate("list"));
$("#btn-save").addEventListener("click", (e) => { e.preventDefault(); saveRecipe(); });
$("#btn-delete").addEventListener("click", (e) => { e.preventDefault(); deleteRecipe(); });
$("#btn-add-ingredient").addEventListener("click", () => addIngredientRow());
$("#q").addEventListener("input", (e) => { state.filter = e.target.value; renderList(); });
$("#recipe-form").addEventListener("submit", (e) => { e.preventDefault(); saveRecipe(); });

async function refreshFromAPI() {
  if (!API_MODE) return;
  try {
    const list = await apiGet(`/recipes`);
    // Normalize ingredients to arrays to avoid render crashes
    state.recipes = (Array.isArray(list) ? list : []).map(r => ({
      ...r,
      ingredients: Array.isArray(r?.ingredients) ? r.ingredients : []
    }));
  } catch (e) {
    console.warn("API unavailable, falling back to localStorage", e);
    API_MODE = false;
    lsLoad();
  }
}

(async function init() {
  state.route = routeFromHash();
  if (API_MODE) await refreshFromAPI();
  else {
    lsLoad();
    if (!state.recipes.length) {
      state.recipes.push({
        id: uid(),
        name: "CVG Base",
        category: "substrate",
        notes: "Coco/Vermiculite/Gypsum base",
        version: { tag: "v1", moisture: 60.0, notes: "Standard field capacity" },
        ingredients: [
          { name: "Coco Coir", kind: "component", qty: 650.0, unit: "g" },
          { name: "Vermiculite", kind: "component", qty: 250.0, unit: "g" },
          { name: "Gypsum", kind: "additive", qty: 50.0, unit: "g" },
          { name: "Water", kind: "component", qty: 1200.0, unit: "mL" }
        ]
      });
      lsSave();
    }
  }
  render();
})();

