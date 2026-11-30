(() => {
  'use strict';

  const $ = (id) => document.getElementById(id);

  const els = {
    chat: $('chat'),
    welcome: $('welcome'),
    messages: $('messages'),
    form: $('composer'),
    input: $('input'),
    send: $('sendBtn'),
    clear: $('clearBtn'),
    modelBadge: $('modelBadge'),
    modelName: $('modelName'),
    keyBanner: $('keyBanner'),
    toast: $('toast'),
  };

  const state = {
    messages: [],
    streaming: false,
    controller: null,
    generation: 0,
  };

  const ICONS = {
    robot:
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" ' +
      'stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
      '<rect x="4" y="7" width="16" height="12" rx="4"/><path d="M12 3v4"/>' +
      '<circle cx="9" cy="13" r="1.15" fill="currentColor" stroke="none"/>' +
      '<circle cx="15" cy="13" r="1.15" fill="currentColor" stroke="none"/>' +
      '<path d="M9.5 16.5h5"/></svg>',
    copy:
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" ' +
      'stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
      '<rect x="9" y="9" width="11" height="11" rx="2"/>' +
      '<path d="M5 15V5a2 2 0 0 1 2-2h10"/></svg>',
    refresh:
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" ' +
      'stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
      '<path d="M21 12a9 9 0 1 1-2.64-6.36"/><path d="M21 3v6h-6"/></svg>',
    alert:
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" ' +
      'stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
      '<path d="M10.3 3.9 1.8 18a2 2 0 0 0 1.7 3h17a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0z"/>' +
      '<path d="M12 9v4M12 17h.01"/></svg>',
  };

  /* ---------------- 工具函数 ---------------- */

  function el(tag, className, text) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text != null) node.textContent = text;
    return node;
  }

  function renderMarkdown(text) {
    if (window.marked && window.DOMPurify) {
      try {
        const html = window.marked.parse(text, { gfm: true, breaks: true });
        return window.DOMPurify.sanitize(html, { USE_PROFILES: { html: true } });
      } catch (error) {
        console.warn('Markdown 渲染失败，回退为纯文本', error);
      }
    }
    const fallback = document.createElement('div');
    fallback.textContent = text;
    return fallback.innerHTML;
  }

  function enhanceCodeBlocks(container) {
    container.querySelectorAll('pre:not([data-enhanced])').forEach((pre) => {
      pre.dataset.enhanced = '1';
      const codeText = pre.textContent;
      const button = el('button', 'code-copy', '复制');
      button.type = 'button';
      button.addEventListener('click', () => copyText(codeText, button, '代码已复制'));
      pre.append(button);
    });
  }

  let toastTimer = null;

  function toast(message) {
    els.toast.textContent = message;
    els.toast.classList.add('show');
    window.clearTimeout(toastTimer);
    toastTimer = window.setTimeout(() => els.toast.classList.remove('show'), 2200);
  }

  async function copyText(text, button, message = '已复制到剪贴板') {
    try {
      await navigator.clipboard.writeText(text);
    } catch (error) {
      try {
        const area = el('textarea', 'clipboard-helper');
        area.value = text;
        area.setAttribute('readonly', '');
        document.body.append(area);
        area.select();
        document.execCommand('copy');
        area.remove();
      } catch (fallbackError) {
        toast('复制失败，请手动选择文本');
        return;
      }
    }

    if (button) {
      const original = button.textContent;
      button.textContent = '已复制';
      window.setTimeout(() => {
        button.textContent = original;
      }, 1400);
    }
    toast(message);
  }

  function isNearBottom() {
    const node = els.chat;
    return node.scrollHeight - node.scrollTop - node.clientHeight < 160;
  }

  function scrollToBottom(force = false) {
    if (force || isNearBottom()) {
      els.chat.scrollTop = els.chat.scrollHeight;
    }
  }

  function autoGrow() {
    els.input.style.height = 'auto';
    els.input.style.height = `${Math.min(els.input.scrollHeight, 180)}px`;
  }

  function resetComposer() {
    els.input.value = '';
    autoGrow();
  }

  function setStreamingUI(streaming) {
    els.send.classList.toggle('is-streaming', streaming);
    els.send.setAttribute('aria-label', streaming ? '停止生成' : '发送消息');
    els.send.title = streaming ? '停止生成（Esc）' : '发送（Enter）';
  }

  function updateModelName(name) {
    if (!name) return;
    els.modelName.textContent = name;
    document.title = `robotChat · ${name}`;
  }

  function formatUsage(usage) {
    if (!usage) return '';
    const total =
      usage.total_tokens ?? (usage.prompt_tokens || 0) + (usage.completion_tokens || 0);
    if (!total) return '';
    return `本次消耗 ${total.toLocaleString('zh-CN')} tokens`;
  }

  /* ---------------- 消息渲染 ---------------- */

  function addUserMessage(text) {
    const row = el('div', 'message user');
    const bubble = el('div', 'bubble');
    bubble.textContent = text;
    row.append(bubble);
    els.messages.append(row);
  }

  function createAssistantMessage() {
    const row = el('div', 'message assistant');

    const avatar = el('div', 'avatar');
    avatar.innerHTML = ICONS.robot;
    avatar.setAttribute('aria-hidden', 'true');

    const bubble = el('div', 'bubble');

    const reasoning = el('details', 'reasoning');
    reasoning.hidden = true;
    const summary = el('summary', 'reasoning-summary', '正在深度思考…');
    const reasoningBody = el('div', 'reasoning-body');
    reasoning.append(summary, reasoningBody);

    const body = el('div', 'bubble-body markdown');

    const dots = el('div', 'typing');
    dots.innerHTML = '<span></span><span></span><span></span>';
    dots.setAttribute('aria-label', '正在生成回复');

    const actions = el('div', 'message-actions');
    const meta = el('div', 'message-meta');

    bubble.append(reasoning, body, dots, actions, meta);
    row.append(avatar, bubble);
    els.messages.append(row);

    return {
      row,
      bubble,
      reasoning,
      summary,
      reasoningBody,
      body,
      dots,
      actions,
      meta,
      content: '',
      reasoningText: '',
      usage: null,
    };
  }

  function paintAssistant(ctx, streaming) {
    if (ctx.content || ctx.reasoningText) {
      ctx.dots.remove();
    }

    if (ctx.content) {
      ctx.body.innerHTML = renderMarkdown(ctx.content);
      enhanceCodeBlocks(ctx.body);
    }

    if (ctx.reasoningText) {
      ctx.reasoning.hidden = false;
      ctx.reasoningBody.textContent = ctx.reasoningText;
      ctx.summary.textContent = streaming ? '正在深度思考…' : '深度思考';
    }

    if (ctx.usage) {
      ctx.meta.textContent = formatUsage(ctx.usage);
    }

    if (streaming) {
      scrollToBottom(false);
    }
  }

  function finishAssistant(ctx, stopped) {
    paintAssistant(ctx, false);
    if (ctx.dots.isConnected) ctx.dots.remove();
    if (ctx.reasoningText) {
      ctx.reasoning.hidden = false;
      ctx.summary.textContent = '深度思考';
    }
    if (stopped) {
      ctx.row.classList.add('is-stopped');
      ctx.meta.textContent = '已停止生成';
    } else if (ctx.usage) {
      ctx.meta.textContent = formatUsage(ctx.usage);
    }
  }

  function makeAction(label, icon, onClick, extraClass = '') {
    const button = el('button', extraClass ? `action-btn ${extraClass}` : 'action-btn');
    button.type = 'button';
    button.innerHTML = icon;
    button.append(el('span', null, label));
    button.addEventListener('click', onClick);
    return button;
  }

  function resetRegenerateButtons() {
    els.messages.querySelectorAll('.regen-btn').forEach((button) => button.remove());
  }

  function addActions(ctx) {
    resetRegenerateButtons();
    ctx.actions.append(
      makeAction('复制', ICONS.copy, () => copyText(ctx.content)),
      makeAction('重新生成', ICONS.refresh, regenerate, 'regen-btn'),
    );
  }

  function showError(ctx, message) {
    if (ctx.dots.isConnected) ctx.dots.remove();
    ctx.reasoning.hidden = true;
    ctx.body.innerHTML = '';
    ctx.body.textContent = '';
    ctx.row.classList.add('is-error');

    const card = el('div', 'error-card');
    const icon = el('span', 'error-icon');
    icon.innerHTML = ICONS.alert;
    card.append(icon, el('div', 'error-text', message));

    const retry = el('button', 'retry-btn', '重试');
    retry.type = 'button';
    retry.addEventListener('click', () => {
      ctx.row.remove();
      runCompletion();
    });

    ctx.bubble.insertBefore(card, ctx.meta);
    ctx.bubble.insertBefore(retry, ctx.meta);
    ctx.meta.textContent = '生成失败';
    scrollToBottom(false);
  }

  /* ---------------- SSE 解析 ---------------- */

  function createSSEParser(onEvent) {
    let buffer = '';
    let seen = 0;
    let finished = false;
    const separator = /\r?\n\r?\n/;

    function parseBlock(block) {
      if (finished) return;
      const payload = block
        .split(/\r?\n/)
        .filter((line) => line.startsWith('data:'))
        .map((line) => line.slice(5).replace(/^ /, ''))
        .join('\n')
        .trim();
      if (!payload) return;
      if (payload === '[DONE]') {
        finished = true;
        return;
      }
      try {
        onEvent(JSON.parse(payload));
      } catch (error) {
        console.warn('忽略无法解析的 SSE 数据', error, payload);
      }
    }

    function feed(text) {
      buffer += text;
      let match;
      while (!finished && (match = separator.exec(buffer))) {
        const block = buffer.slice(0, match.index);
        buffer = buffer.slice(match.index + match[0].length);
        parseBlock(block);
      }
    }

    return {
      push(cumulativeText) {
        if (typeof cumulativeText !== 'string') return;
        if (cumulativeText.length < seen) {
          seen = 0;
          buffer = '';
        }
        if (cumulativeText.length === seen) return;
        feed(cumulativeText.slice(seen));
        seen = cumulativeText.length;
      },
      flush() {
        if (buffer.trim()) {
          parseBlock(buffer);
          buffer = '';
        }
      },
    };
  }

  function extractError(data, status) {
    if (typeof data === 'string' && data.trim()) {
      try {
        const parsed = JSON.parse(data);
        if (parsed && typeof parsed.error === 'string') return parsed.error;
      } catch (error) {
        /* 不是 JSON，继续按文本处理 */
      }
      const text = data.trim();
      if (!text.startsWith('<')) return text.slice(0, 300);
    }
    if (data && typeof data === 'object' && typeof data.error === 'string') {
      return data.error;
    }
    return status ? `请求失败（HTTP ${status}）` : '请求失败，请稍后重试。';
  }

  /* ---------------- 对话流程 ---------------- */

  async function runCompletion() {
    if (state.streaming || state.messages.length === 0) return;

    if (!window.axios) {
      toast('axios 未加载，请检查 /vendor/axios.min.js');
      return;
    }

    const generation = state.generation;
    state.streaming = true;
    state.controller = new AbortController();
    setStreamingUI(true);

    const ctx = createAssistantMessage();
    let paintTimer = null;
    let streamError = null;

    function schedulePaint() {
      if (paintTimer) return;
      paintTimer = window.setTimeout(() => {
        paintTimer = null;
        paintAssistant(ctx, true);
      }, 50);
    }

    const parser = createSSEParser((event) => {
      if (!event) return;
      if (typeof event.error === 'string') {
        streamError = new Error(event.error);
        return;
      }
      if (typeof event.model === 'string') {
        updateModelName(event.model);
        return;
      }
      if (event.usage) {
        ctx.usage = event.usage;
        schedulePaint();
        return;
      }
      if (typeof event.reasoning === 'string') {
        ctx.reasoningText += event.reasoning;
        schedulePaint();
        return;
      }
      if (typeof event.delta === 'string') {
        ctx.content += event.delta;
        schedulePaint();
      }
    });

    scrollToBottom(true);

    try {
      const response = await window.axios.post(
        '/api/chat',
        { messages: state.messages, stream: true },
        {
          responseType: 'text',
          signal: state.controller.signal,
          timeout: 300000,
          validateStatus: () => true,
          onDownloadProgress: (progressEvent) => {
            const text = progressEvent?.event?.target?.responseText;
            if (typeof text === 'string') parser.push(text);
          },
        },
      );

      parser.push(typeof response.data === 'string' ? response.data : '');
      parser.flush();
      if (paintTimer) {
        window.clearTimeout(paintTimer);
        paintTimer = null;
      }

      if (generation !== state.generation) return;

      if (response.status < 200 || response.status >= 300) {
        throw new Error(extractError(response.data, response.status));
      }
      if (streamError) throw streamError;
      if (!ctx.content.trim()) {
        throw new Error('模型返回了空内容，请重试。');
      }

      finishAssistant(ctx, false);
      addActions(ctx);
      state.messages.push({ role: 'assistant', content: ctx.content });
      scrollToBottom(false);
    } catch (error) {
      if (paintTimer) {
        window.clearTimeout(paintTimer);
        paintTimer = null;
      }
      if (generation !== state.generation) {
        ctx.row.remove();
        return;
      }

      const aborted =
        window.axios.isCancel(error) ||
        error?.name === 'CanceledError' ||
        error?.code === 'ERR_CANCELED';

      if (aborted) {
        if (ctx.content.trim()) {
          finishAssistant(ctx, true);
          addActions(ctx);
          state.messages.push({ role: 'assistant', content: ctx.content });
        } else {
          ctx.row.remove();
        }
        toast('已停止生成');
      } else {
        const message =
          streamError?.message ||
          extractError(error?.response?.data, error?.response?.status) ||
          error?.message ||
          '请求失败，请稍后重试。';
        showError(ctx, message);
      }
    } finally {
      // 清理过程中若用户已开始新一轮对话，不能把新一轮的状态重置掉。
      if (generation === state.generation) {
        state.streaming = false;
        state.controller = null;
        setStreamingUI(false);
        els.input.focus({ preventScroll: true });
      }
    }
  }

  function sendMessage(raw) {
    const content = String(raw ?? '').trim();
    if (!content || state.streaming) return;

    els.welcome.hidden = true;
    resetRegenerateButtons();
    state.messages.push({ role: 'user', content });
    addUserMessage(content);
    resetComposer();
    runCompletion();
  }

  function regenerate() {
    if (state.streaming) return;

    while (
      state.messages.length > 0 &&
      state.messages[state.messages.length - 1].role === 'assistant'
    ) {
      state.messages.pop();
    }

    const last = els.messages.lastElementChild;
    if (last && last.classList.contains('assistant')) last.remove();
    resetRegenerateButtons();

    if (state.messages.length > 0) runCompletion();
  }

  function clearChat() {
    if (!state.messages.length && !state.streaming) {
      toast('当前还没有对话');
      return;
    }

    state.generation += 1;
    state.controller?.abort();
    state.controller = null;
    state.streaming = false;
    setStreamingUI(false);

    state.messages = [];
    els.messages.innerHTML = '';
    els.welcome.hidden = false;
    resetComposer();
    els.input.focus();
    toast('已开始新的对话');
  }

  async function loadHealth() {
    try {
      const { data } = await window.axios.get('/api/health', { timeout: 8000 });
      if (data.displayName) updateModelName(data.displayName);
      const badge = els.modelBadge;
      badge.classList.toggle('is-warning', !data.keyConfigured);
      badge.title = data.keyConfigured
        ? `当前模型：${data.displayName}`
        : '服务端未配置 DEEPSEEK_API_KEY';
      els.keyBanner.hidden = Boolean(data.keyConfigured);
    } catch (error) {
      console.warn('健康检查失败', error);
      els.modelBadge.classList.add('is-warning');
    }
  }

  /* ---------------- 初始化 ---------------- */

  function init() {
    if (window.DOMPurify) {
      window.DOMPurify.addHook('afterSanitizeAttributes', (node) => {
        if (node.tagName === 'A') {
          node.setAttribute('target', '_blank');
          node.setAttribute('rel', 'noopener noreferrer');
        }
      });
    }

    els.form.addEventListener('submit', (event) => {
      event.preventDefault();
      if (state.streaming) {
        state.controller?.abort();
        return;
      }
      sendMessage(els.input.value);
    });

    els.input.addEventListener('input', autoGrow);

    els.input.addEventListener('keydown', (event) => {
      if (
        event.key === 'Enter' &&
        !event.shiftKey &&
        !event.isComposing &&
        event.keyCode !== 229
      ) {
        event.preventDefault();
        els.form.requestSubmit();
      }
    });

    document.addEventListener('keydown', (event) => {
      if (event.key === 'Escape' && state.streaming) {
        state.controller?.abort();
      }
    });

    document.querySelectorAll('.suggestion').forEach((button) => {
      button.addEventListener('click', () => {
        const prompt = button.dataset.prompt;
        if (prompt) sendMessage(prompt);
      });
    });

    els.clear.addEventListener('click', clearChat);

    autoGrow();
    loadHealth();
    els.input.focus();
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
