(() => {
    const byId = id => document.getElementById(id);
    const list = byId("logs");
    const search = byId("log-search");
    const level = byId("log-level");
    const empty = byId("log-empty");
    const error = byId("log-error");
    const update = byId("showLogs");
    const copy = byId("copy-logs");
    const clear = byId("clearLogs");
    const dialog = byId("log-dialog");
    let rows = [];
    let visible = [];
    let request = 0;
    let clearing;

    // Zap's console encoder writes tab-separated fields and may append a multiline stack trace.
    function parse(text) {
        const entries = [];
        for (const line of text.replace(/\r?\n$/, "").split(/\r?\n/)) {
            const [timestamp, severity, source, ...parts] = line.split("\t");
            if (/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d/.test(timestamp) && severity && source && parts.length) {
                if (/\.go:\d+$/.test(parts[0])) parts.shift();
                entries.push({raw: line, timestamp, severity, source, message: parts.shift(), context: parts.join(" ")});
            } else if (entries.at(-1)?.timestamp) {
                entries.at(-1).raw += "\n" + line;
            } else if (line) {
                entries.push({raw: line, message: line});
            }
        }
        return entries.reverse();
    }

    function summarize(context) {
        if (!context.startsWith("{")) return context;
        try {
            const fields = JSON.parse(context);
            const summary = [];
            if (fields.from && fields.to) {
                summary.push(fields.from + " → " + fields.to);
                delete fields.from;
                delete fields.to;
            }
            for (const [key, value] of Object.entries(fields)) {
                summary.push(key + "=" + (typeof value === "object" ? JSON.stringify(value) : value));
            }
            return summary.join(" · ");
        } catch {
            return context;
        }
    }

    function makeRow(entry) {
        const row = byId("log-entry").content.firstElementChild.cloneNode(true);
        const part = name => row.querySelector(".log-" + name);
        if (entry.timestamp) {
            part("time").textContent = entry.timestamp.slice(11, 19);
            part("time").title = entry.timestamp;
            part("severity").textContent = entry.severity;
            part("severity").dataset.level = entry.severity;
            part("source").textContent = entry.source;
            part("context").textContent = summarize(entry.context);
        } else {
            row.classList.add("log-plain");
        }
        part("message").textContent = entry.message;
        row.querySelector("pre").textContent = entry.raw;
        return row;
    }

    function filter() {
        const term = search.value.trim().toLowerCase();
        visible = [];
        for (const {raw, severity, row} of rows) {
            const category = ["DPANIC", "PANIC", "FATAL"].includes(severity) ? "ERROR" : severity;
            row.hidden = (level.value && level.value !== category) || !row.textContent.toLowerCase().includes(term);
            if (!row.hidden) visible.push(raw);
        }
        byId("log-count").textContent = visible.length === rows.length ? rows.length : visible.length + "/" + rows.length;
        copy.disabled = !visible.length;
        empty.hidden = visible.length > 0 || (!rows.length && !error.hidden);
        empty.textContent = rows.length ? "No logs match these filters." : "No log entries yet.";
    }

    function render(text) {
        // Keep expanded entries and keyboard focus across refreshes.
        const focused = document.activeElement;
        const previous = new Map(rows.map(({raw, row}) => [raw, row]));
        rows = parse(text);
        for (const entry of rows) {
            entry.row = previous.get(entry.raw) || makeRow(entry);
            previous.delete(entry.raw);
        }
        list.replaceChildren(...rows.map(entry => entry.row));
        if (list.contains(focused)) focused.focus({preventScroll: true});
        error.hidden = true;
        clear.disabled = !rows.length;
        filter();
    }

    async function refresh() {
        if (clearing) await clearing;
        const id = ++request;
        update.disabled = true;
        list.setAttribute("aria-busy", "true");
        try {
            const response = await fetch("api/v1/logs", {cache: "no-store"});
            if (!response.ok) throw new Error();
            const text = await response.text();
            if (id !== request) return;
            render(text);
            return true;
        } catch {
            if (id !== request) return;
            error.textContent = rows.length ? "Couldn’t refresh logs. Showing earlier entries." : "Couldn’t load logs. Try refreshing.";
            error.hidden = false;
            if (!rows.length) empty.hidden = true;
        } finally {
            if (id === request) {
                update.disabled = false;
                list.removeAttribute("aria-busy");
            }
        }
    }

    async function clearAll() {
        ++request; // Ignore any reads started before the clear.
        clear.disabled = update.disabled = true;
        try {
            const response = await fetch("api/v1/clear-logs", {method: "POST"});
            if (!response.ok) throw new Error();
            render("");
            window.notify("Activity log cleared");
        } catch {
            error.textContent = "Couldn’t clear logs. Refresh to check the latest entries.";
            error.hidden = false;
        } finally {
            clear.disabled = !rows.length;
            update.disabled = false;
            list.removeAttribute("aria-busy");
            clearing = null;
            if (document.activeElement === document.body) update.focus({preventScroll: true});
        }
    }

    async function copyVisible() {
        const text = visible.join("\n");
        try {
            if (navigator.clipboard) {
                await navigator.clipboard.writeText(text);
            } else {
                // Plain HTTP dashboards don't have access to the Clipboard API.
                const field = document.createElement("textarea");
                field.value = text;
                field.style.cssText = "position:fixed;opacity:0";
                document.body.append(field);
                try {
                    field.select();
                    if (!document.execCommand("copy")) throw new Error();
                } finally {
                    field.remove();
                    copy.focus({preventScroll: true});
                }
            }
            window.notify("Visible logs copied");
        } catch {
            window.notify("Couldn’t copy logs. Check your browser’s clipboard permissions.");
        }
    }

    search.addEventListener("input", filter);
    level.addEventListener("change", filter);
    update.addEventListener("click", async () => {
        if (await refresh()) window.notify("Logs refreshed");
        if (document.activeElement === document.body) update.focus({preventScroll: true});
    });
    copy.addEventListener("click", copyVisible);
    clear.addEventListener("click", () => dialog.showModal());
    byId("confirm-clear").addEventListener("click", () => { clearing = clearAll(); });
    window.activityLog = {refresh};
})();
