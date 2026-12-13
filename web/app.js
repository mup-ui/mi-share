"use strict";

const $ = (id) => document.getElementById(id);
const deviceInput = $("deviceName");
deviceInput.value = localStorage.getItem("mishare-device") || "";

function fmtSize(n) {
  if (n < 1024) return n + " B";
  const units = ["KB", "MB", "GB", "TB"];
  let u = -1;
  do { n /= 1024; u++; } while (n >= 1024 && u < units.length - 1);
  return n.toFixed(n >= 100 ? 0 : 1) + " " + units[u];
}
function esc(s) {
  return s.replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
}
function timeAgo(t) {
  const d = Math.max(0, (Date.now() - new Date(t).getTime()) / 1000);
  if (d < 60) return "just now";
  if (d < 3600) return Math.floor(d / 60) + " min ago";
  if (d < 86400) return Math.floor(d / 3600) + " h ago";
  return Math.floor(d / 86400) + " d ago";
}

/* live session list over SSE */
let sessions = [];
function renderSessions() {
  const list = $("sessionList");
  if (!sessions.length) {
    list.innerHTML = '<p class="empty">No active sessions yet.</p>';
    return;
  }
  list.innerHTML = sessions.map((s) => `
    <div class="session" data-id="${s.id}">
      <div class="pulse"></div>
      <div style="flex:1;min-width:0">
        <div class="s-title">${esc(s.title)}</div>
        <div class="s-meta">${esc(s.device)} · ${s.files.length} file${s.files.length === 1 ? "" : "s"} · ${timeAgo(s.createdAt)}</div>
      </div>
    </div>`).join("");
  list.querySelectorAll(".session").forEach((el) =>
    el.addEventListener("click", () => openSession(el.dataset.id)));
}

function connectEvents() {
  const state = $("connState");
  const es = new EventSource("/api/events");
  es.onopen = () => { state.textContent = "connected · watching for sessions"; state.className = "sub ok"; };
  es.onerror = () => {
    state.textContent = "connection lost, retrying…";
    state.className = "sub bad";
  };
  es.onmessage = (e) => {
    try {
      sessions = JSON.parse(e.data);
      renderSessions();
    } catch (_) {}
  };
}

/* session detail modal */
function openSession(id) {
  fetch("/api/sessions/" + id)
    .then((r) => (r.ok ? r.json() : Promise.reject()))
    .then((s) => {
      $("modalTitle").textContent = s.title;
      $("modalMeta").textContent = `${s.device} · created ${timeAgo(s.createdAt)} · session ${s.id.slice(0, 8)}`;
      $("modalFiles").innerHTML = s.files.length
        ? s.files.map((f) => `
            <div class="file-item">
              <div class="fi-name">${esc(f.name)}</div>
              <div class="fi-size">${fmtSize(f.size)}</div>
              <a class="dl" href="/api/sessions/${s.id}/files/${f.id}" download>Get</a>
            </div>`).join("")
        : '<p class="empty">No files in this session yet.</p>';
      $("sessionModal").classList.remove("hidden");
    })
    .catch(() => {
      sessions = sessions.filter((s) => s.id !== id);
      renderSessions();
    });
}
$("modalClose").addEventListener("click", () => $("sessionModal").classList.add("hidden"));
$("sessionModal").addEventListener("click", (e) => {
  if (e.target === $("sessionModal")) $("sessionModal").classList.add("hidden");
});

/* uploads: one streaming request per file, any size */
function addUploadRow(name) {
  const row = document.createElement("div");
  row.className = "upload-item";
  row.innerHTML = `
    <div class="fi-name" style="flex:2">${esc(name)}</div>
    <div class="progress"><div></div></div>
    <div class="fi-size status">0%</div>`;
  $("uploadList").prepend(row);
  return {
    set(p) { row.querySelector(".progress > div").style.width = p + "%"; },
    status(t) { row.querySelector(".status").textContent = t; },
    done() {
      row.querySelector(".progress > div").style.width = "100%";
      row.querySelector(".progress > div").style.background = "var(--accent2)";
      this.status("done");
    },
    fail() {
      row.querySelector(".progress > div").style.background = "#ff6b6b";
      this.status("failed");
    },
  };
}

function uploadFile(session, file) {
  return new Promise((resolve) => {
    const ui = addUploadRow(file.name);
    const xhr = new XMLHttpRequest();
    xhr.open("POST", `/api/sessions/${session.id}/files`);
    xhr.setRequestHeader("X-File-Name", encodeURIComponent(file.name));
    xhr.setRequestHeader("X-Sender", deviceInput.value || "Unknown device");
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) ui.set(Math.round((e.loaded / e.total) * 100));
    };
    xhr.onload = () => (xhr.status === 200 ? ui.done() : ui.fail());
    xhr.onerror = () => ui.fail();
    xhr.send(file);
    xhr.onloadend = resolve;
  });
}

async function sendFiles(files) {
  if (!files.length) return;
  const device = deviceInput.value.trim() || "Unknown device";
  localStorage.setItem("mishare-device", device);
  const title = $("sessionTitle").value.trim() || `From ${device}`;
  let session = sessions[0];
  // reuse your most recent session if you created it from this browser
  const mine = sessions.find((s) => s.device === device);
  if (mine) {
    session = mine;
  } else {
    const res = await fetch("/api/sessions", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ title, device }),
    });
    session = await res.json();
    sessions.unshift(session);
    renderSessions();
  }
  for (const f of files) await uploadFile(session, f);
  $("sessionTitle").value = "";
}

$("fileInput").addEventListener("change", (e) => {
  sendFiles([...e.target.files]);
  e.target.value = "";
});

const dz = $("dropZone");
["dragenter", "dragover"].forEach((ev) =>
  dz.addEventListener(ev, (e) => { e.preventDefault(); dz.classList.add("drag"); }));
["dragleave", "drop"].forEach((ev) =>
  dz.addEventListener(ev, (e) => { e.preventDefault(); dz.classList.remove("drag"); }));
dz.addEventListener("drop", (e) => sendFiles([...e.dataTransfer.files]));

connectEvents();
