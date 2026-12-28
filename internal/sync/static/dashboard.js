(() => {
    const byId = id => document.getElementById(id);
    const root = document.documentElement;
    const theme = byId("theme");
    const themeKey = "adguardhome-sync.theme:" + location.pathname;
    const sync = byId("sync");
    const refresh = byId("refresh");
    const instances = byId("instances");
    const nodes = [...instances.querySelectorAll(".instance")];
    const summary = byId("summary");
    const error = byId("request-error");
    const labels = {success: "Online", danger: "Unavailable", warning: "Setup required", info: "Syncing"};
    let notificationTimer;
    let running = instances.dataset.running === "true";
    let recheck;
    let redirecting = false;

    window.syncRequest = async (path, method = "GET") => {
        if (redirecting) throw new Error();
        const response = await fetch("api/v1/" + path, {
            method, cache: "no-store", headers: {"X-Requested-With": "fetch"},
        });
        if (response.status === 401 && byId("logout") && !redirecting) {
            redirecting = true;
            location.replace("login");
        }
        if (!response.ok) throw new Error();
        return response;
    };
    window.addEventListener("pageshow", event => {
        if (event.persisted && byId("logout")) location.reload();
    });

    window.notify = message => {
        const box = byId("notification");
        clearTimeout(notificationTimer);
        box.textContent = message;
        notificationTimer = setTimeout(() => { box.textContent = ""; }, 4500);
    };

    function setTheme(value) {
        root.dataset.theme = value;
        theme.title = value === "dark" ? "Switch to light mode" : "Switch to dark mode";
        theme.setAttribute("aria-label", theme.title);
    }

    try {
        const saved = localStorage.getItem(themeKey);
        if (saved === "dark" || saved === "light") root.dataset.theme = saved;
    } catch { /* Storage is optional. */ }
    setTheme(root.dataset.theme);
    theme.addEventListener("click", () => {
        setTheme(root.dataset.theme === "dark" ? "light" : "dark");
        try {
            localStorage.setItem(themeKey, root.dataset.theme);
        } catch { /* Keep this selection for the current page. */ }
    });

    function renderNode(node, instance) {
        const state = node.querySelector(".state");
        const protection = node.querySelector(".protection");
        if (instance) {
            state.dataset.status = instance.status;
            protection.dataset.enabled = instance.protection_enabled ?? "";
            node.querySelector(".issue").textContent = instance.error || "";
        }
        state.textContent = labels[state.dataset.status] || "Unknown";
        protection.querySelector("span").textContent = protection.dataset.enabled === "true"
            ? "Protection on" : "Protection off";
    }

    function showStatus(syncing, stale = false) {
        const has = status => instances.querySelector('[data-status="' + status + '"]');
        let status = "success";
        let message = "All instances online";
        if (stale) {
            status = "warning";
            message = "Status outdated";
        } else if (syncing) {
            status = "info";
            message = "Sync in progress";
        } else if (has("danger") || has("warning")) {
            status = has("danger") ? "danger" : "warning";
            message = "Needs attention";
        } else if (instances.querySelector('.state:not([data-status="success"])')) {
            status = "";
            message = "Status unknown";
        }
        summary.dataset.status = status;
        summary.textContent = message;
        instances.dataset.running = syncing;
        sync.disabled = syncing || refresh.disabled || stale;
        sync.classList.toggle("busy", syncing && !stale);
        sync.querySelector("span").textContent = syncing && !stale ? "Syncing…" : "Sync now";
    }

    function markChecked() {
        const now = new Date();
        const checked = byId("checked");
        checked.dateTime = now.toISOString();
        checked.textContent = now.toLocaleTimeString([], {hour12: false});
        checked.title = now.toLocaleString();
    }

    async function updateStatus() {
        const response = await window.syncRequest("status");
        const status = await response.json();
        const data = [status.origin, ...(status.replicas || [])];
        if (typeof status.syncRunning !== "boolean" || data.some(item => !item?.host || !item.status)) {
            throw new Error();
        }
        // The configuration may have changed since this page was served.
        const changed = (node, i) => {
            const link = node.querySelector(".host");
            return link.querySelector("span").textContent !== data[i].host ||
                link.href !== new URL(data[i].url, document.baseURI).href;
        };
        if (nodes.length !== data.length || nodes.some(changed)) {
            location.reload();
            return;
        }
        nodes.forEach((node, i) => renderNode(node, data[i]));
        markChecked();
        running = status.syncRunning;
    }

    // A scheduled sync may already be running when the page opens.
    function followSync() {
        if (running) recheck = setTimeout(() => run(false), 5000);
    }

    async function run(manualSync) {
        if (refresh.disabled) return;
        clearTimeout(recheck);
        const focused = document.activeElement;
        error.hidden = true;
        refresh.disabled = sync.disabled = true;
        refresh.classList.toggle("busy", !manualSync);
        let message = "";
        let stale = false;
        if (manualSync) {
            showStatus(true);
            try {
                // The endpoint waits for the worker. HTTP 200 does not guarantee every replica succeeded.
                await window.syncRequest("sync", "POST");
            } catch {
                message = "Couldn’t confirm the sync request. Check the activity log before retrying.";
            }
        }
        try {
            await updateStatus();
        } catch {
            stale = true;
            message += " Couldn’t check the instances. Refresh the dashboard to try again.";
        }
        try {
            // A status probe can itself generate log entries.
            await window.activityLog.refresh();
            if (manualSync && !message && !running) {
                window.notify("Sync request finished. Check the activity log for results.");
            }
        } finally {
            error.textContent = message.trim();
            error.hidden = !message;
            refresh.disabled = false;
            refresh.classList.remove("busy");
            showStatus(running, stale);
            if (document.activeElement === document.body && (focused === refresh || focused === sync)) {
                (sync.disabled ? refresh : focused).focus({preventScroll: true});
            }
            if (!stale) followSync();
        }
    }

    refresh.addEventListener("click", () => run(false));
    sync.addEventListener("click", () => run(true));
    nodes.forEach(node => renderNode(node));
    showStatus(running);
    markChecked();
    window.activityLog.refresh();
    followSync();
})();
