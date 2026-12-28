// Apply the dashboard's preference before the form is painted.
try {
    const path = new URL(".", location.href).pathname;
    const theme = localStorage.getItem("adguardhome-sync.theme:" + path);
    if (theme === "light" || theme === "dark") document.documentElement.dataset.theme = theme;
} catch { /* Keep the server theme if storage is unavailable. */ }

document.addEventListener("DOMContentLoaded", () => {
    const password = document.getElementById("password");
    const toggle = document.getElementById("toggle-password");
    function reveal(visible) {
        password.type = visible ? "text" : "password";
        toggle.title = visible ? "Hide password" : "Show password";
        toggle.setAttribute("aria-label", toggle.title);
    }

    reveal(false);
    toggle.hidden = false;
    toggle.addEventListener("click", () => reveal(password.type === "password"));
    password.form.addEventListener("submit", () => reveal(false));
    window.addEventListener("pagehide", () => reveal(false));
});
