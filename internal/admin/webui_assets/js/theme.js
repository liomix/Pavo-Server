// theme.js —— 主题色相（--ui-hue）、明暗与玻璃强度。
//
// 必须在 <head> 里同步执行（不能 defer）：这些值要赶在首屏绘制之前写进 <html>，
// 否则会先闪一下默认色再跳到用户选的颜色。
//
// 三个值分开持久化：pavo.theme（light | dark | auto）、pavo.hue、pavo.glass。
// 全站彩色都从 --ui-hue 这一个数字经 oklch 派生，改它即换肤。
(function () {
  'use strict';

  var MODE_KEY = 'pavo.theme';
  var HUE_KEY = 'pavo.hue';
  var GLASS_KEY = 'pavo.glass';
  // 165 = 品牌绿（#37B880 在 oklch 里的色相），沿用旧控制台的主色
  var DEFAULT_HUE = 165;
  var DEFAULT_GLASS = 60;

  var root = document.documentElement;
  var mq = window.matchMedia ? window.matchMedia('(prefers-color-scheme: dark)') : null;

  function read(key) {
    try {
      return localStorage.getItem(key);
    } catch (e) {
      // 隐私模式禁止读取；本次会话按默认值渲染
      return null;
    }
  }

  function write(key, value) {
    try {
      localStorage.setItem(key, value);
    } catch (e) {
      /* 存不下不影响显示 */
    }
  }

  function clampInt(value, min, max, fallback) {
    var n = parseInt(String(value), 10);
    if (!isFinite(n)) return fallback;
    return Math.min(max, Math.max(min, Math.round(n)));
  }

  function resolve(mode) {
    if (mode === 'light' || mode === 'dark') return mode;
    return mq && mq.matches ? 'dark' : 'light';
  }

  var mode = read(MODE_KEY) || 'auto';
  if (mode !== 'light' && mode !== 'dark' && mode !== 'auto') mode = 'auto';
  var hue = clampInt(read(HUE_KEY), 0, 360, DEFAULT_HUE);
  var glass = clampInt(read(GLASS_KEY), 0, 100, DEFAULT_GLASS);

  root.setAttribute('data-theme', resolve(mode));
  root.style.setProperty('--ui-hue', String(hue));
  root.style.setProperty('--glass-strength', String(glass / 100));

  var Theme = {
    DEFAULT_HUE: DEFAULT_HUE,
    DEFAULT_GLASS: DEFAULT_GLASS,
    PRESETS: [0, 40, 80, 120, 165, 200, 240, 280, 320],

    getMode: function () {
      return mode;
    },

    getTheme: function () {
      return root.getAttribute('data-theme');
    },

    getHue: function () {
      return hue;
    },

    getGlass: function () {
      return glass;
    },

    setMode: function (next) {
      mode = next === 'light' || next === 'dark' || next === 'auto' ? next : 'auto';
      write(MODE_KEY, mode);
      root.setAttribute('data-theme', resolve(mode));
      Theme.emit();
      return mode;
    },

    toggle: function () {
      return Theme.setMode(Theme.getTheme() === 'dark' ? 'light' : 'dark');
    },

    // 拖动时实时预览、不落盘；松手（change）才写 localStorage
    applyHue: function (value) {
      hue = clampInt(value, 0, 360, hue);
      root.style.setProperty('--ui-hue', String(hue));
      Theme.emit();
      return hue;
    },

    setHue: function (value) {
      Theme.applyHue(value);
      write(HUE_KEY, String(hue));
      return hue;
    },

    applyGlass: function (value) {
      glass = clampInt(value, 0, 100, glass);
      root.style.setProperty('--glass-strength', String(glass / 100));
      Theme.emit();
      return glass;
    },

    setGlass: function (value) {
      Theme.applyGlass(value);
      write(GLASS_KEY, String(glass));
      return glass;
    },

    reset: function () {
      try {
        localStorage.removeItem(HUE_KEY);
        localStorage.removeItem(GLASS_KEY);
      } catch (e) {}
      Theme.applyHue(DEFAULT_HUE);
      Theme.applyGlass(DEFAULT_GLASS);
      return Theme.setMode('auto');
    },

    emit: function () {
      window.dispatchEvent(
        new CustomEvent('themechange', {
          detail: { mode: mode, theme: Theme.getTheme(), hue: hue, glass: glass }
        })
      );
    }
  };

  window.Theme = Theme;

  if (mq && mq.addEventListener) {
    mq.addEventListener('change', function () {
      if (mode !== 'auto') return;
      root.setAttribute('data-theme', resolve(mode));
      Theme.emit();
    });
  }
})();
