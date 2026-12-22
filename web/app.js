// Primordial Observer client (scaffold)
document.addEventListener("DOMContentLoaded", () => {
  const canvas = document.getElementById("world-canvas");
  if (!canvas) return;
  const ctx = canvas.getContext("2d");
  ctx.fillStyle = "#111";
  ctx.fillRect(0, 0, canvas.width, canvas.height);
});
