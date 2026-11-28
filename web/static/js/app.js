(function () {
  const menu = document.getElementById("menuDropdown");
  const btn = document.getElementById("hamburgerBtn");

  if (btn && menu) {
    btn.addEventListener("click", function (event) {
      event.stopPropagation();
      menu.classList.toggle("is-open");
    });

    document.addEventListener("click", function (event) {
      if (!menu.contains(event.target) && !btn.contains(event.target)) {
        menu.classList.remove("is-open");
      }
    });

    document.addEventListener("keydown", function (event) {
      if (event.key === "Escape") {
        menu.classList.remove("is-open");
      }
    });
  }
})();