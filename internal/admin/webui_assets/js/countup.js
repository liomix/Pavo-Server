/* ==========================================================================
   countup.js — 数字入场动画
   用法：<span data-count="82460">82,460</span>
   可选：data-count-decimals="2"  data-count-duration="1400"
   元素进入视口后从 0 滚动到目标值；无 JS 时显示 HTML 中的静态值。
   ========================================================================== */

window.CountUp = (function () {
  "use strict";

  var DEFAULT_DURATION = 1200;
  var reduced = window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches;

  function format(value, decimals) {
    var parts = value.toFixed(decimals).split(".");
    parts[0] = parts[0].replace(/\B(?=(\d{3})+(?!\d))/g, ",");
    return parts.join(".");
  }

  /* easeOutExpo — 起步快、收尾稳，数字不会「跳」到最后一位 */
  function ease(t) {
    return t === 1 ? 1 : 1 - Math.pow(2, -10 * t);
  }

  function run(el) {
    if (el.dataset.counted === "1") return;
    el.dataset.counted = "1";

    var target = parseFloat(el.getAttribute("data-count"));
    if (isNaN(target)) return;

    var decimals = parseInt(el.getAttribute("data-count-decimals") || "0", 10);
    var duration = parseInt(el.getAttribute("data-count-duration") || DEFAULT_DURATION, 10);

    if (reduced) {
      el.textContent = format(target, decimals);
      return;
    }

    var start = 0;

    function frame(now) {
      if (!start) start = now;
      var progress = Math.min((now - start) / duration, 1);
      el.textContent = format(target * ease(progress), decimals);
      if (progress < 1) requestAnimationFrame(frame);
      else el.textContent = format(target, decimals);
    }

    requestAnimationFrame(frame);
  }

  function init(scope) {
    var nodes = Array.prototype.slice.call((scope || document).querySelectorAll("[data-count]"));

    nodes.forEach(function (el) {
      if (reduced) return;
      var decimals = parseInt(el.getAttribute("data-count-decimals") || "0", 10);
      /* 先压到 0，避免解析到最终值后闪一下再滚动 */
      el.textContent = format(0, decimals);
    });

    if (!("IntersectionObserver" in window)) {
      nodes.forEach(run);
      return;
    }

    var observer = new IntersectionObserver(
      function (entries) {
        entries.forEach(function (entry) {
          if (!entry.isIntersecting) return;
          run(entry.target);
          observer.unobserve(entry.target);
        });
      },
      { threshold: 0.45 }
    );

    nodes.forEach(function (el) {
      observer.observe(el);
    });
  }

  document.addEventListener("DOMContentLoaded", function () {
    init();
  });

  return { run: init };
})();
