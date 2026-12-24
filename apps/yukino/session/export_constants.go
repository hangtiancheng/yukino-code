package session

import "regexp"

// SessionExportCSP pins the exact bytes of sessionViewerScript; the sha256
// hash must match the reference SESSION_EXPORT_CSP for the viewer to run.
const SessionExportCSP = "default-src 'none'; script-src 'sha256-y2serMhEYeLnyrXKZDp45QIn5hl5TBywKuaFmEDipzY='; script-src-attr 'none'; style-src 'unsafe-inline'; img-src data:; connect-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

const exportRedactionNotice = "Best-effort redaction only. Review free text and attachments before sharing; no data is uploaded."

const sessionViewerMaxIndent = 16

var sessionViewerFenceRe = regexp.MustCompile("^(`{3,}|~{3,})([\\w+-]{0,32})\\s*$")

var sessionViewerDiffMetaRe = regexp.MustCompile(`^(?:@@|diff |index |\*\*\*)`)

// sessionViewerScript is the only executable content in an HTML export. Its
// bytes are CSP-hashed, so it must stay byte-identical to the reference.
const sessionViewerScript = `"use strict";
(() => {
  const rows = Array.from(document.querySelectorAll("[data-tree-entry]"));
  const nodes = new Map(rows.map(row => [row.dataset.treeEntry, {
    row, parent: row.dataset.parent,
    article: document.getElementById("entry-" + row.dataset.treeEntry), folded: false
  }]));
  const branch = document.getElementById("viewer-branch");
  const origin = document.getElementById("viewer-origin");
  const kind = document.getElementById("viewer-kind");
  const search = document.getElementById("viewer-search");
  const status = document.getElementById("viewer-status");
  const update = () => {
    const path = new Set();
    let id = branch.value;
    while (id && nodes.has(id) && !path.has(id)) {
      path.add(id); id = nodes.get(id).parent;
    }
    const query = search.value.slice(0, 512).trim().toLowerCase();
    const needed = new Set();
    let count = 0;
    for (const [entryId, node] of nodes) {
      const article = node.article;
      const matches = (!branch.value || path.has(entryId)) &&
        (origin.value === "all" || article.dataset.origin === origin.value) &&
        (kind.value === "all" || article.dataset.kind === kind.value) &&
        (!query || article.textContent.toLowerCase().includes(query));
      article.hidden = !matches;
      if (matches) { needed.add(entryId); count++; }
    }
    for (let index = rows.length - 1; index >= 0; index--) {
      const node = nodes.get(rows[index].dataset.treeEntry);
      if (needed.has(rows[index].dataset.treeEntry) && node.parent) needed.add(node.parent);
    }
    const folded = new Set();
    for (const [entryId, node] of nodes) {
      const hiddenByFold = folded.has(node.parent);
      node.row.hidden = !needed.has(entryId) || (!query && hiddenByFold);
      if (hiddenByFold || node.folded) folded.add(entryId);
      const button = node.row.querySelector("button");
      if (button) {
        button.textContent = node.folded ? "Expand" : "Collapse";
        button.setAttribute("aria-expanded", String(!node.folded));
      }
    }
    status.textContent = count + " / " + rows.length + " entries shown. Search reveals matching tree paths; folding affects the tree only.";
  };
  for (const node of nodes.values()) {
    const button = node.row.querySelector("button");
    if (button) button.addEventListener("click", () => { node.folded = !node.folded; update(); });
  }
  for (const control of [branch, origin, kind]) control.addEventListener("change", update);
  search.addEventListener("input", update);
  for (const action of ["collapse", "expand"]) {
    document.getElementById("viewer-" + action).addEventListener("click", () => {
      for (const node of nodes.values()) node.folded = action === "collapse";
      update();
    });
  }
  update();
})();`

const sessionViewerStyle = `body{max-width:1100px;margin:2rem auto;padding:0 1rem;font:16px system-ui;background:#111827;color:#e5e7eb}a{color:#93c5fd}article,details{padding:1rem;margin:1rem 0;border:1px solid #374151;border-radius:8px}pre{white-space:pre-wrap;overflow-wrap:anywhere;tab-size:2;font:14px ui-monospace,monospace}summary,button{cursor:pointer}img{max-width:100%}small,.tree-row{overflow-wrap:anywhere}.controls{display:flex;flex-wrap:wrap;gap:1rem}.controls label{display:flex;flex-direction:column;gap:.4rem}input,select,button{font:inherit;color:inherit;background:#1f2937;border:1px solid #6b7280;border-radius:4px;padding:.3rem}.tree{list-style:none;padding:0}.tree-row{padding:.4rem 0;margin-left:calc(var(--depth)*1rem);border-left:2px solid #374151}.tree-row[data-current="true"]{border-color:#60a5fa}.badge{font-size:.8rem;color:#cbd5e1}.code-section{border:1px solid #4b5563;border-radius:4px;margin:1rem 0}.code-label{padding:.4rem;background:#1f2937}.code-section pre{padding:.6rem;margin:0;white-space:pre;overflow-x:auto;overflow-wrap:normal}.diff-add{color:#86efac;background:#14532d55}.diff-remove{color:#fca5a5;background:#7f1d1d55}.diff-meta{color:#93c5fd}[hidden]{display:none!important}`
