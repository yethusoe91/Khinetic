window.khineticFailed = msg => {
  document.body.classList.add("failed");
  document.getElementById("title").textContent = "Khinetic couldn't start";
  document.getElementById("sub").textContent = "Here is what went wrong:";
  document.getElementById("detail").textContent = msg;
};
