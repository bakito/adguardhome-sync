(() => {
    // The sign-in page and dashboard share a preference within each proxy prefix.
    const root = document.documentElement;
    const key = "adguardhome-sync.theme:" + new URL(".", location.href).pathname;
    try {
        const saved = localStorage.getItem(key);
        if (saved === "dark" || saved === "light") root.dataset.theme = saved;
    } catch { /* Keep the server theme if storage is unavailable. */ }

    document.addEventListener("DOMContentLoaded", () => {
        const button = document.getElementById("theme");
        function updateLabel() {
            button.title = root.dataset.theme === "dark" ? "Switch to light mode" : "Switch to dark mode";
            button.setAttribute("aria-label", button.title);
        }

        updateLabel();
        button.hidden = false;
        button.addEventListener("click", () => {
            root.dataset.theme = root.dataset.theme === "dark" ? "light" : "dark";
            updateLabel();
            try {
                localStorage.setItem(key, root.dataset.theme);
            } catch { /* Keep this selection for the current page. */ }
        });
    });
})();
