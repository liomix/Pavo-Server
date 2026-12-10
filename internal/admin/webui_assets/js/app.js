// app.js —— 控制台的交互层。
//
// 页面是服务端渲染的，所以这个文件只做「浏览器才能做」的那部分：主题面板、
// 账号菜单、弹窗、提示条的关闭与贪睡、批量选择、破坏性操作的确认。
// 没有内联脚本，CSP 才能停在 script-src 'self'。
(function () {
  'use strict';

  var SNOOZE_COOKIE = 'admin_snooze_initial_password';
  // 与 .toast.is-out 的 240ms 收尾对齐：提前移除节点会让它「消失」而不是「退场」。
  var EXIT_MS = 240;

  var root = document.documentElement;

  /* ---------------------------------------------------------------- 提示条 */

  // 跳转留在地址栏里的 ?msg=/?err= 只为渲染这一次提示。刷新会重放一条「已经
  // 发生过」的通知，所以渲染完就抹掉，什么也不丢。
  if (window.location.search) {
    var params = new URLSearchParams(window.location.search);
    if (params.has('msg') || params.has('err')) {
      params.delete('msg');
      params.delete('err');
      var rest = params.toString();
      window.history.replaceState(
        null,
        '',
        window.location.pathname + (rest ? '?' + rest : '') + window.location.hash
      );
    }
  }

  function setSnooze(minutes) {
    var maxAge = Math.max(1, Math.round(minutes * 60));
    var secure = window.location.protocol === 'https:' ? '; Secure' : '';
    document.cookie =
      SNOOZE_COOKIE + '=1; Path=/admin; Max-Age=' + maxAge + '; SameSite=Strict' + secure;
  }

  var stack = document.getElementById('toasts');
  if (stack) {
    // close(toast, byOperator)：手动关闭让「初始密码」提醒贪睡 10 分钟；自动
    // 超时也贪睡，但只对声明了 data-snooze-on-timeout 的提示——同一条提醒每翻
    // 一页弹一次，等于没人看。
    function close(toast, byOperator) {
      if (!toast || toast.classList.contains('is-out')) return;

      if (byOperator || toast.hasAttribute('data-snooze-on-timeout')) {
        var minutes = Number(toast.getAttribute('data-snooze'));
        if (minutes > 0) setSnooze(minutes);
      }

      toast.classList.add('is-out');
      window.setTimeout(function () {
        if (toast.parentNode) toast.parentNode.removeChild(toast);
      }, EXIT_MS);
    }

    window.Toast = {
      close: close
    };

    // arm 负责 data-timeout：指针或焦点在条内时暂停计时。读到一半消失比多留
    // 一会儿更烦人。
    function arm(toast) {
      var remaining = Number(toast.getAttribute('data-timeout'));
      if (!isFinite(remaining) || remaining <= 0) return;

      var timer = 0;
      var startedAt = 0;

      function start() {
        startedAt = Date.now();
        timer = window.setTimeout(function () {
          timer = 0;
          close(toast, false);
        }, remaining);
      }

      function pause() {
        if (!timer) return;
        window.clearTimeout(timer);
        timer = 0;
        remaining = Math.max(800, remaining - (Date.now() - startedAt));
      }

      function resume() {
        if (!timer && remaining > 0) start();
      }

      toast.addEventListener('pointerenter', pause);
      toast.addEventListener('pointerleave', resume);
      toast.addEventListener('focusin', pause);
      toast.addEventListener('focusout', resume);

      start();
    }

    stack.addEventListener('click', function (event) {
      if (!(event.target instanceof Element)) return;
      var button = event.target.closest('[data-dismiss]');
      if (button) close(button.closest('.toast'), true);
    });

    Array.prototype.forEach.call(stack.querySelectorAll('.toast'), arm);
  }

  /* ------------------------------------------------------------ 侧栏与抽屉 */

  // 滑动指示器：量出当前项的位置画一块底色，换页时它跟着走，而不是硬切一个
  // 背景色。侧栏折叠、旋转屏幕、字体加载完成都会改变高度，所以要重量。
  var nav = document.querySelector('.nav');
  var indicator = document.querySelector('.nav__indicator');
  var activeNav = document.querySelector('.nav__item.is-active');

  function placeIndicator() {
    if (!nav || !indicator || !activeNav) return;
    var navBox = nav.getBoundingClientRect();
    var itemBox = activeNav.getBoundingClientRect();
    indicator.style.height = itemBox.height + 'px';
    indicator.style.transform = 'translateY(' + (itemBox.top - navBox.top + nav.scrollTop) + 'px)';
    indicator.classList.add('is-ready');
  }

  if (nav && indicator && activeNav) {
    placeIndicator();
    if (window.ResizeObserver) {
      new ResizeObserver(placeIndicator).observe(activeNav);
    } else {
      window.addEventListener('resize', placeIndicator);
    }
    // 点另一项时先让指示器过去：跳转会清掉这页，返回时就不至于从旧位置跳一下。
    nav.addEventListener('click', function (event) {
      var item = event.target instanceof Element ? event.target.closest('.nav__item') : null;
      if (!item || item === activeNav) return;
      indicator.style.transform =
        'translateY(' +
        (item.getBoundingClientRect().top - nav.getBoundingClientRect().top + nav.scrollTop) +
        'px)';
    });
  }

  // 折叠只留图标，状态记在本机：同一个人的下一次进来还是折叠的。
  var collapseButton = document.querySelector('[data-nav-collapse]');
  try {
    if (localStorage.getItem('pavo.collapsed') === '1') root.classList.add('is-collapsed');
  } catch (e) {}
  if (collapseButton) {
    collapseButton.addEventListener('click', function () {
      var collapsed = root.classList.toggle('is-collapsed');
      try {
        localStorage.setItem('pavo.collapsed', collapsed ? '1' : '0');
      } catch (e) {}
      placeIndicator();
    });
  }

  // 窄屏：侧栏是抽屉，点遮罩或按 Escape 收起。
  var navToggle = document.querySelector('[data-nav-toggle]');
  if (navToggle) {
    navToggle.addEventListener('click', function () {
      root.classList.toggle('is-nav-open');
    });
  }
  Array.prototype.forEach.call(document.querySelectorAll('[data-nav-close]'), function (node) {
    node.addEventListener('click', function () {
      root.classList.remove('is-nav-open');
    });
  });

  /* ---------------------------------------------------------------- 账号菜单 */

  var userMenu = document.querySelector('[data-menu-open]');
  var menu = document.getElementById('account-menu');
  if (userMenu && menu) {
    function setMenu(open) {
      menu.classList.toggle('is-open', open);
      userMenu.setAttribute('aria-expanded', String(open));
    }
    userMenu.addEventListener('click', function (event) {
      event.stopPropagation();
      setMenu(!menu.classList.contains('is-open'));
    });
    menu.addEventListener('click', function (event) {
      // 表单里的按钮也要能点到，别顺手把菜单关掉又阻止提交
      if (event.target instanceof Element && event.target.closest('form')) return;
      event.stopPropagation();
    });
    document.addEventListener('click', function () {
      if (menu.classList.contains('is-open')) setMenu(false);
    });
    document.addEventListener('keydown', function (event) {
      if (event.key === 'Escape' && menu.classList.contains('is-open')) {
        setMenu(false);
        userMenu.focus();
      }
    });
  }

  /* ---------------------------------------------------------------- 主题面板 */

  var themeMount = document.querySelector('[data-theme-mount]');
  if (themeMount && window.Theme) {
    var themeTrigger = themeMount.querySelector('[data-theme-open]');
    var themePanel = themeMount.querySelector('.theme-panel');
    var hueSlider = themeMount.querySelector('.hue-slider:not(.glass-slider)');
    var hueValue = themeMount.querySelector('[data-hue-value]');
    var glassSlider = themeMount.querySelector('.glass-slider');
    var glassValue = themeMount.querySelector('[data-glass-value]');
    var modeButtons = themeMount.querySelectorAll('[data-mode]');
    var presetButtons = themeMount.querySelectorAll('[data-hue]');
    var resetButton = themeMount.querySelector('[data-theme-reset]');

    function syncTheme() {
      var mode = Theme.getMode();
      var hue = Theme.getHue();
      var glass = Theme.getGlass();

      Array.prototype.forEach.call(modeButtons, function (button) {
        button.classList.toggle('is-active', button.getAttribute('data-mode') === mode);
      });
      Array.prototype.forEach.call(presetButtons, function (button) {
        button.classList.toggle('is-active', Number(button.getAttribute('data-hue')) === hue);
      });

      hueSlider.value = String(hue);
      hueValue.textContent = String(hue);
      glassSlider.value = String(glass);
      glassValue.textContent = String(glass);
    }

    function setThemeOpen(open) {
      themePanel.classList.toggle('is-open', open);
      themeTrigger.classList.toggle('is-open', open);
      themeTrigger.setAttribute('aria-expanded', String(open));
    }

    syncTheme();

    themeTrigger.addEventListener('click', function (event) {
      event.stopPropagation();
      setThemeOpen(!themePanel.classList.contains('is-open'));
    });
    themePanel.addEventListener('click', function (event) {
      event.stopPropagation();
    });
    document.addEventListener('click', function () {
      if (themePanel.classList.contains('is-open')) setThemeOpen(false);
    });
    document.addEventListener('keydown', function (event) {
      if (event.key === 'Escape' && themePanel.classList.contains('is-open')) {
        setThemeOpen(false);
        themeTrigger.focus();
      }
    });

    Array.prototype.forEach.call(modeButtons, function (button) {
      button.addEventListener('click', function () {
        Theme.setMode(button.getAttribute('data-mode'));
      });
    });
    Array.prototype.forEach.call(presetButtons, function (button) {
      button.addEventListener('click', function () {
        Theme.setHue(button.getAttribute('data-hue'));
      });
    });

    hueSlider.addEventListener('input', function () {
      hueValue.textContent = String(Theme.applyHue(hueSlider.value));
    });
    hueSlider.addEventListener('change', function () {
      Theme.setHue(hueSlider.value);
    });
    glassSlider.addEventListener('input', function () {
      glassValue.textContent = String(Theme.applyGlass(glassSlider.value));
    });
    glassSlider.addEventListener('change', function () {
      Theme.setGlass(glassSlider.value);
    });
    resetButton.addEventListener('click', function () {
      Theme.reset();
    });

    window.addEventListener('themechange', syncTheme);
  }

  // 登录页右上角那枚明暗切换：图标由 CSS 按 data-theme 二选一，这里只切值。
  Array.prototype.forEach.call(document.querySelectorAll('[data-theme-toggle]'), function (button) {
    button.addEventListener('click', function () {
      if (window.Theme) window.Theme.toggle();
    });
  });

  /* -------------------------------------------------------------------- 弹窗 */

  // 模板用 div + is-open 而不是原生 <dialog>：外观完全交给模板的样式，焦点与
  // Escape 在这里补。
  function openModal(id) {
    var modal = document.getElementById(id);
    if (!modal) return;
    modal.classList.add('is-open');
    modal.setAttribute('aria-hidden', 'false');
    // 不指定的话浏览器聚焦第一个可聚焦节点——关闭按钮，回车就变成「关掉」
    // 而不是「保存」。
    var first = modal.querySelector('[data-autofocus]');
    if (first) {
      first.focus();
    } else {
      var panel = modal.querySelector('.modal__panel');
      if (panel) panel.focus();
    }
  }

  function closeModal(modal) {
    modal.classList.remove('is-open');
    modal.setAttribute('aria-hidden', 'true');
  }

  Array.prototype.forEach.call(document.querySelectorAll('[data-modal-open]'), function (trigger) {
    trigger.addEventListener('click', function () {
      if (menu) {
        menu.classList.remove('is-open');
        userMenu.setAttribute('aria-expanded', 'false');
      }
      openModal(trigger.getAttribute('data-modal-open'));
    });
  });

  Array.prototype.forEach.call(document.querySelectorAll('.modal'), function (modal) {
    modal.addEventListener('click', function (event) {
      var target = event.target;
      if (!(target instanceof Element)) return;
      if (target.hasAttribute('data-modal-close') || target.classList.contains('modal__backdrop')) {
        closeModal(modal);
        return;
      }
      // 点在面板外的留白（.modal 自身是网格容器）同样关掉
      if (target === modal) closeModal(modal);
    });
  });

  document.addEventListener('keydown', function (event) {
    if (event.key !== 'Escape') return;
    Array.prototype.forEach.call(document.querySelectorAll('.modal.is-open'), closeModal);
    if (stack) {
      var newest = stack.querySelector('.toast:not(.is-out)');
      if (newest) close(newest, true);
    }
  });

  /* ---------------------------------------------------------------- 批量选择 */

  // 每行带 data-bulk-id，提交时把勾中的 id 写成隐藏域塞进表单。用 JS 收集而
  // 不是 form="..." 属性，是为了让「已选 N 项」与真正提交的集合永远一致。
  Array.prototype.forEach.call(document.querySelectorAll('form[data-bulk]'), function (form) {
    var boxes = document.querySelectorAll('[data-bulk-id]');
    var submits = form.querySelectorAll('[data-bulk-submit]');
    var count = form.querySelector('[data-bulk-count]');
    var toggleAll = document.querySelector('[data-bulk-all="' + form.id + '"]');

    function checked() {
      var out = [];
      Array.prototype.forEach.call(boxes, function (box) {
        if (box.checked) out.push(box);
      });
      return out;
    }

    function sync() {
      var chosen = checked();
      if (count) {
        count.textContent = chosen.length === 0 ? '未选中' : '已选 ' + chosen.length + ' 项';
      }
      Array.prototype.forEach.call(submits, function (button) {
        button.disabled = chosen.length === 0;
      });
      if (toggleAll) {
        toggleAll.checked = chosen.length > 0 && chosen.length === boxes.length;
        toggleAll.indeterminate = chosen.length > 0 && chosen.length < boxes.length;
      }
      Array.prototype.forEach.call(boxes, function (box) {
        var row = box.closest('tr');
        if (row) row.classList.toggle('is-selected', box.checked);
      });
    }

    Array.prototype.forEach.call(boxes, function (box) {
      box.addEventListener('change', sync);
    });

    if (toggleAll) {
      toggleAll.addEventListener('change', function () {
        Array.prototype.forEach.call(boxes, function (box) {
          box.checked = toggleAll.checked;
        });
        sync();
      });
    }

    form.addEventListener('submit', function () {
      Array.prototype.forEach.call(form.querySelectorAll('input[name="ids"]'), function (input) {
        input.remove();
      });
      checked().forEach(function (box) {
        var hidden = document.createElement('input');
        hidden.type = 'hidden';
        hidden.name = 'ids';
        hidden.value = box.getAttribute('data-bulk-id');
        form.appendChild(hidden);
      });
    });

    sync();
  });

  /* ------------------------------------------------------------ 评论正文展开 */

  // 表格里三行截断，点一下看全文。不跳页是因为审阅最不需要的就是丢上下文。
  Array.prototype.forEach.call(document.querySelectorAll('.comment-body'), function (body) {
    body.addEventListener('click', function () {
      body.classList.toggle('is-expanded');
    });
  });

  /* -------------------------------------------------------------- 站长令牌 */

  document.addEventListener('click', function (event) {
    var target = event.target;
    if (!(target instanceof Element)) return;
    var button = target.closest('[data-generate-owner-key]');
    if (!button) return;

    var row = button.parentElement;
    var input = row ? row.querySelector('input') : null;
    if (!input || !window.crypto || !window.crypto.getRandomValues) return;

    var bytes = new Uint8Array(16);
    window.crypto.getRandomValues(bytes);
    input.value = Array.prototype.map
      .call(bytes, function (b) {
        return ('0' + b.toString(16)).slice(-2);
      })
      .join('');
  });

  /* ------------------------------------------------------------ 破坏性操作确认 */

  // 事件委托 + data-confirm，而不是内联 onsubmit：CSP 不必开 'unsafe-inline'。
  // 按钮也能带这条属性——批量条里只有删除是危险的，每次点都问一遍会把人训成
  // 「无脑确认」。
  document.addEventListener(
    'submit',
    function (event) {
      var form = event.target;
      var message = form.getAttribute('data-confirm');
      if (!message && event.submitter) {
        message = event.submitter.getAttribute('data-confirm');
      }
      if (message && !window.confirm(message)) event.preventDefault();
    },
    true
  );
})();
