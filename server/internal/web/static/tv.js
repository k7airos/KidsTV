/* KidsTV TV Stage Controller — Strict ES2019 / Chromium 83 Compatible */
(function () {
  "use strict";

  var EPISODE_COLS = 3;

  var state = {
    phase: "browsing", // browsing | playing_video | activity | celebration
    roomCode: "1001",
    companionCount: 0,
    controlMode: "autonomous",
    stateVersion: 1,
    injectedCard: null,
    injectedShownAt: 0,
    injectedFocusIdx: 0,
    activityShownAt: 0,
    qrManualOverride: null, // null = auto (hide when connected), true = show, false = hide
    libraries: [],
    folders: [],
    episodes: [],
    selectedLibIdx: 0,
    selectedFolderIdx: 0,
    selectedEpisodeIdx: 0,
    lobbyZone: "episodes", // libs | folders | episodes
    currentEpisode: null,
    currentManifest: null,
    assetBase: "",
    activityIdx: 0,
    bookPageIdx: 0,
    stageFocusIdx: 0,
    celebrationFocusIdx: 0,
    videoFocusIdx: 0,
    ws: null,
    autoTimer: null,
    toastTimer: null,
    hintTimer: null,
    starTimers: [],
    totalStars: 0,
    cutTriggered: false
  };

  /* ---- Unified Rounded Inline SVG Icon System (Zero System Emoji) ---- */
  function svgIcon(name, size, extraClass) {
    var s = size || 22;
    var cls = extraClass ? ' class="' + extraClass + '"' : "";
    var head = '<svg' + cls + ' viewBox="0 0 24 24" width="' + s + '" height="' + s + '" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">';
    if (name === "speaker") {
      return head + '<path d="M11 5L6 9H3v6h3l5 4V5z" fill="currentColor" stroke="none"/><path d="M15.5 8.5a5 5 0 0 1 0 7"/><path d="M18.8 5.8a9 9 0 0 1 0 12.4"/></svg>';
    }
    if (name === "snail") {
      return '<svg' + cls + ' viewBox="0 0 24 24" width="' + s + '" height="' + s + '" fill="none" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="10.5" cy="12.5" r="5.8" fill="#FF8A2B" stroke="#D96814" stroke-width="1.8"/><path d="M10.5 12.5c0-1.5 1.3-2.5 2.5-2.5 1.6 0 2.5 1.4 2.5 2.8 0 1.9-1.6 3.3-3.6 3.3" stroke="#FFFDF8" stroke-width="1.8"/><path d="M4.5 18.2h13.6c1.9 0 3.2-1.2 3.2-2.9v-1.6c0-1.2-.8-2-1.9-2s-1.9.8-1.9 2v1.6H15" fill="#F2EAE0" stroke="#5C534B" stroke-width="1.8"/><path d="M19.8 11.7L21.3 8.8" stroke="#5C534B" stroke-width="1.8"/><path d="M17.8 11.7L17.2 8.8" stroke="#5C534B" stroke-width="1.8"/><circle cx="21.5" cy="8.4" r="1.1" fill="#5C534B"/><circle cx="17.1" cy="8.4" r="1.1" fill="#5C534B"/></svg>';
    }
    if (name === "mic") {
      return head + '<rect x="9" y="3" width="6" height="11" rx="3" fill="currentColor" stroke="none"/><path d="M5.5 11a6.5 6.5 0 0 0 13 0"/><path d="M12 17.5V21"/><path d="M8.5 21h7"/></svg>';
    }
    if (name === "check") {
      return head + '<path d="M4.5 12.5l5 5 10-10.5" stroke-width="3"/></svg>';
    }
    if (name === "arrowLeft") {
      return head + '<path d="M15 18l-6-6 6-6" stroke-width="2.8"/></svg>';
    }
    if (name === "arrowRight") {
      return head + '<path d="M9 6l6 6-6 6" stroke-width="2.8"/></svg>';
    }
    if (name === "phone") {
      return head + '<rect x="6.5" y="2.5" width="11" height="19" rx="3"/><path d="M10.5 18h3"/><circle cx="17.5" cy="5.5" r="2.8" fill="#4CC32E" stroke="#EEF9EA" stroke-width="1.5"/></svg>';
    }
    if (name === "qr") {
      return head + '<rect x="3.5" y="3.5" width="6.5" height="6.5" rx="1.5"/><rect x="14" y="3.5" width="6.5" height="6.5" rx="1.5"/><rect x="3.5" y="14" width="6.5" height="6.5" rx="1.5"/><path d="M14.5 14.5h2v2h-2z"/><path d="M18.5 14.5h2v6h-6v-2"/></svg>';
    }
    if (name === "spark") {
      return '<svg' + cls + ' viewBox="0 0 24 24" width="' + s + '" height="' + s + '" aria-hidden="true"><path d="M12 2.2l2.3 6.2 6.2 2.3-6.2 2.3-2.3 6.2-2.3-6.2-6.2-2.3 6.2-2.3L12 2.2z" fill="#FFC800" stroke="#DF9F00" stroke-width="1.5" stroke-linejoin="round"/></svg>';
    }
    if (name === "star") {
      return '<svg' + cls + ' viewBox="0 0 24 24" width="' + s + '" height="' + s + '" aria-hidden="true"><path d="M12 2.4l2.75 5.57 6.15.9-4.45 4.34 1.05 6.12L12 16.44l-5.5 2.89 1.05-6.12L3.1 8.87l6.15-.9L12 2.4z" fill="#FFC800" stroke="#DF9F00" stroke-width="1.5" stroke-linejoin="round"/></svg>';
    }
    if (name === "starEmpty") {
      return '<svg' + cls + ' viewBox="0 0 24 24" width="' + s + '" height="' + s + '" aria-hidden="true"><path d="M12 2.4l2.75 5.57 6.15.9-4.45 4.34 1.05 6.12L12 16.44l-5.5 2.89 1.05-6.12L3.1 8.87l6.15-.9L12 2.4z" fill="#ECE4D6" stroke="#DFD5C5" stroke-width="1.4" stroke-linejoin="round"/></svg>';
    }
    if (name === "starBig") {
      return '<svg' + cls + ' viewBox="0 0 64 64" width="' + s + '" height="' + s + '" aria-hidden="true"><path d="M32 6l7.6 15.4 17 2.5-12.3 12 2.9 16.9L32 44.8l-15.2 8 2.9-16.9-12.3-12 17-2.5L32 6z" fill="#FFC800" stroke="#DF9F00" stroke-width="3.2" stroke-linejoin="round"/><path d="M32 13.5l4.6 9.3 10.2 1.5-7.4 7.2 1.7 10.1L32 36.8" fill="none" stroke="#FFE680" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round"/></svg>';
    }
    if (name === "starWhite") {
      return '<svg' + cls + ' viewBox="0 0 24 24" width="' + s + '" height="' + s + '" aria-hidden="true"><path d="M12 2.4l2.75 5.57 6.15.9-4.45 4.34 1.05 6.12L12 16.44l-5.5 2.89 1.05-6.12L3.1 8.87l6.15-.9L12 2.4z" fill="#FFFFFF" stroke="#FFFFFF" stroke-width="1.2" stroke-linejoin="round"/></svg>';
    }
    return "";
  }

  /* ---- Bespoke Storybook Illustrations for Injected Challenge Options ---- */
  function storybookOptionSVG(opt) {
    var key = String((opt && (opt.id || opt.label)) || "").toLowerCase().trim();
    var em = String((opt && opt.emoji) || "").trim();
    var kind = "";
    if (key.indexOf("moon") >= 0 || em === "\uD83C\uDF19" || em === "\uD83C\uDF1B" || em === "\uD83C\uDF1C" || em === "\uD83C\uDF15") kind = "moon";
    else if (key.indexOf("sun") >= 0 || em === "\u2600\uFE0F" || em === "\u2600" || em === "\uD83C\uDF1E") kind = "sun";
    else if (key.indexOf("star") >= 0 || em === "\u2B50" || em === "\uD83C\uDF1F" || em === "\u2728") kind = "star";
    else if (key.indexOf("cloud") >= 0 || em === "\u2601\uFE0F" || em === "\u2601") kind = "cloud";
    else if (key.indexOf("apple") >= 0 || em === "\uD83C\uDF4E") kind = "apple";
    else if (key.indexOf("heart") >= 0 || em === "\u2764\uFE0F" || em === "\u2764") kind = "heart";
    else if (key.indexOf("flower") >= 0 || em === "\uD83C\uDF38" || em === "\uD83C\uDF3B") kind = "flower";
    else if (key.indexOf("eye") >= 0 || em === "\uD83D\uDC40" || em === "\uD83D\uDC41\uFE0F") kind = "eye";
    else if (key.indexOf("mouth") >= 0 || em === "\uD83D\uDC44") kind = "mouth";
    else if (key.indexOf("red") >= 0) kind = "color_red";
    else if (key.indexOf("blue") >= 0) kind = "color_blue";
    else if (key.indexOf("yellow") >= 0) kind = "color_yellow";
    else if (key.indexOf("green") >= 0) kind = "color_green";

    if (kind === "moon") {
      return {
        bg: "#EEF1FE",
        border: "#D8DFFA",
        svg: '<svg viewBox="0 0 64 64" width="68" height="68" aria-hidden="true"><path d="M40.5 14.5A18.5 18.5 0 1 0 49.5 44a14.5 14.5 0 0 1-9-29.5z" fill="#FFC800" stroke="#DF9F00" stroke-width="2.6" stroke-linejoin="round"/><circle cx="46" cy="22" r="2.4" fill="#FFC800"/><circle cx="51" cy="30" r="1.7" fill="#A7B5F8"/></svg>'
      };
    }
    if (kind === "sun") {
      return {
        bg: "#FFF5D6",
        border: "#F9DE96",
        svg: '<svg viewBox="0 0 64 64" width="68" height="68" aria-hidden="true"><g stroke="#FF8A2B" stroke-width="4" stroke-linecap="round"><line x1="32" y1="8" x2="32" y2="14"/><line x1="32" y1="50" x2="32" y2="56"/><line x1="8" y1="32" x2="14" y2="32"/><line x1="50" y1="32" x2="56" y2="32"/><line x1="15" y1="15" x2="19.5" y2="19.5"/><line x1="44.5" y1="44.5" x2="49" y2="49"/><line x1="49" y1="15" x2="44.5" y2="19.5"/><line x1="19.5" y1="44.5" x2="15" y2="49"/></g><circle cx="32" cy="32" r="13.5" fill="#FFC800" stroke="#E59E00" stroke-width="2.6"/></svg>'
      };
    }
    if (kind === "star") {
      return {
        bg: "#FFF9DB",
        border: "#F5DC7A",
        svg: '<svg viewBox="0 0 64 64" width="68" height="68" aria-hidden="true"><path d="M32 9l6.8 13.8 15.2 2.2-11 10.7 2.6 15.1L32 43.7l-13.6 7.1 2.6-15.1-11-10.7 15.2-2.2L32 9z" fill="#FFC800" stroke="#DF9F00" stroke-width="2.8" stroke-linejoin="round"/><circle cx="27.5" cy="31" r="1.9" fill="#6E4A00"/><circle cx="36.5" cy="31" r="1.9" fill="#6E4A00"/><path d="M29 35.5c1.3 1.5 4.7 1.5 6 0" fill="none" stroke="#6E4A00" stroke-width="2" stroke-linecap="round"/></svg>'
      };
    }
    if (kind === "cloud") {
      return {
        bg: "#EAF6FE",
        border: "#C3E4FA",
        svg: '<svg viewBox="0 0 64 64" width="68" height="68" aria-hidden="true"><path d="M19 46h27a11 11 0 0 0 1.4-21.9A14 14 0 0 0 20.6 22 10 10 0 0 0 19 46z" fill="#FFFFFF" stroke="#28A7F2" stroke-width="3" stroke-linejoin="round"/></svg>'
      };
    }
    if (kind === "apple") {
      return {
        bg: "#FFF0EC",
        border: "#F8C9BE",
        svg: '<svg viewBox="0 0 64 64" width="68" height="68" aria-hidden="true"><path d="M32 20c-8-4-17 2-17 13 0 12 8 20 15 20 2 0 3-.8 2-.8s0 .8 2 .8c7 0 15-8 15-20 0-11-9-17-17-13z" fill="#FF6B57" stroke="#D94A36" stroke-width="2.6"/><path d="M32 19c1-5 5-8 9-9" fill="none" stroke="#6E4A2E" stroke-width="3" stroke-linecap="round"/><path d="M34 14c3-4 9-4 11 0-4 3-8 3-11 0z" fill="#4CC32E"/></svg>'
      };
    }
    if (kind === "heart") {
      return {
        bg: "#FFF0F2",
        border: "#F9C5CE",
        svg: '<svg viewBox="0 0 64 64" width="68" height="68" aria-hidden="true"><path d="M32 52S12 39.5 12 24.5A10.5 10.5 0 0 1 32 19a10.5 10.5 0 0 1 20 5.5C52 39.5 32 52 32 52z" fill="#FF6B7A" stroke="#DF4858" stroke-width="2.6" stroke-linejoin="round"/></svg>'
      };
    }
    if (kind === "flower") {
      return {
        bg: "#FFF2F6",
        border: "#F9C9D8",
        svg: '<svg viewBox="0 0 64 64" width="68" height="68" aria-hidden="true"><circle cx="32" cy="18" r="9" fill="#FF8FB1"/><circle cx="46" cy="28" r="9" fill="#FF8FB1"/><circle cx="40" cy="44" r="9" fill="#FF8FB1"/><circle cx="24" cy="44" r="9" fill="#FF8FB1"/><circle cx="18" cy="28" r="9" fill="#FF8FB1"/><circle cx="32" cy="32" r="9" fill="#FFC800" stroke="#DF9F00" stroke-width="2.4"/></svg>'
      };
    }
    if (kind === "eye") {
      return {
        bg: "#EAF6FE",
        border: "#C3E4FA",
        svg: '<svg viewBox="0 0 64 64" width="68" height="68" aria-hidden="true"><path d="M8 32s9-14 24-14 24 14 24 14-9 14-24 14S8 32 8 32z" fill="#FFFFFF" stroke="#231F20" stroke-width="3"/><circle cx="32" cy="32" r="9" fill="#28A7F2"/><circle cx="32" cy="32" r="4.2" fill="#231F20"/><circle cx="35" cy="29" r="2" fill="#FFFFFF"/></svg>'
      };
    }
    if (kind === "mouth") {
      return {
        bg: "#FFF0EC",
        border: "#F8C9BE",
        svg: '<svg viewBox="0 0 64 64" width="68" height="68" aria-hidden="true"><path d="M12 28c6-5 14-4 20 0 6-4 14-5 20 0-3 12-11 19-20 19S15 40 12 28z" fill="#FF6B57" stroke="#D94A36" stroke-width="2.8" stroke-linejoin="round"/><path d="M18 30h28" stroke="#FFFFFF" stroke-width="3" stroke-linecap="round"/></svg>'
      };
    }
    if (kind.indexOf("color_") === 0) {
      var cmap = {
        color_red: ["#FF6B57", "#FFF0EC", "#F8C9BE"],
        color_blue: ["#28A7F2", "#EAF6FE", "#C3E4FA"],
        color_yellow: ["#FFC800", "#FFF9DB", "#F5DC7A"],
        color_green: ["#4CC32E", "#EEF9EA", "#B8E6AA"]
      };
      var pair = cmap[kind];
      return {
        bg: pair[1],
        border: pair[2],
        svg: '<svg viewBox="0 0 64 64" width="64" height="64" aria-hidden="true"><circle cx="32" cy="32" r="20" fill="' + pair[0] + '"/></svg>'
      };
    }
    return null;
  }

  /* Strip any AI/technical wording or raw emoji from child-facing card badge */
  function friendlyChallengeBadge(card) {
    var raw = String((card && card.title) || "").replace(/[\u2728\uD83C-\uDBFF\uDC00-\uDFFF\u2600-\u27BF]/g, "").trim();
    var hasOpts = card && card.options && card.options.length > 0;
    if (!raw || /ai|agent|card_|bot|llm|mcp/i.test(raw)) {
      return hasOpts ? "来找一找" : "小挑战";
    }
    return raw;
  }

  function cleanChildText(text) {
    return String(text || "").replace(/[\u2728\uD83C-\uDBFF\uDC00-\uDFFF\u2600-\u27BF]/g, "").trim();
  }

  function el(id) {
    return document.getElementById(id);
  }

  function hasNativeBridge() {
    return typeof window.KidsTVNative === "object" && window.KidsTVNative !== null;
  }

  function parseQuery(name) {
    var qs = window.location.search ? window.location.search.substring(1) : "";
    var pairs = qs.split("&");
    for (var i = 0; i < pairs.length; i++) {
      var kv = pairs[i].split("=");
      if (decodeURIComponent(kv[0] || "") === name) {
        return decodeURIComponent(kv[1] || "");
      }
    }
    return "";
  }

  function httpJSON(url, opts, cb) {
    var options = opts || {};
    fetch(url, options)
      .then(function (r) {
        if (!r.ok) {
          throw new Error("HTTP " + r.status);
        }
        return r.json();
      })
      .then(function (data) {
        cb(null, data);
      })
      .catch(function (err) {
        cb(err, null);
      });
  }

  function playChime(kind) {
    try {
      var AudioCtx = window.AudioContext || window.webkitAudioContext;
      if (!AudioCtx) return;
      var ctx = new AudioCtx();
      var notes = kind === "wrong" ? [280, 230] : kind === "celebration" ? [523, 659, 784, 1046] : [523, 659, 784];
      var now = ctx.currentTime;
      for (var i = 0; i < notes.length; i++) {
        var osc = ctx.createOscillator();
        var gain = ctx.createGain();
        osc.type = "triangle";
        osc.frequency.setValueAtTime(notes[i], now + i * 0.1);
        gain.gain.setValueAtTime(0.12, now + i * 0.1);
        gain.gain.exponentialRampToValueAtTime(0.001, now + i * 0.1 + 0.24);
        osc.connect(gain);
        gain.connect(ctx.destination);
        osc.start(now + i * 0.1);
        osc.stop(now + i * 0.1 + 0.25);
      }
    } catch (e) {}
  }

  function playStageAudio(relPath) {
    if (!relPath) return;
    var src = relPath.indexOf("http") === 0 || relPath.indexOf("/") === 0 ? relPath : state.assetBase + relPath;
    var audio = el("stage-audio");
    try {
      audio.pause();
      audio.src = src;
      var p = audio.play();
      if (p && typeof p.catch === "function") {
        p.catch(function () {});
      }
    } catch (e) {}
  }

  function showToast(text, good) {
    var toast = el("stage-feedback-toast");
    var clean = cleanChildText(text);
    toast.innerHTML = (good ? svgIcon("starWhite", 22) : svgIcon("spark", 22)) + "<span>" + escapeHTML(clean) + "</span>";
    toast.className = "feedback-toast " + (good ? "good" : "try-again");
    if (state.toastTimer) clearTimeout(state.toastTimer);
    state.toastTimer = setTimeout(function () {
      toast.className = "feedback-toast hidden";
    }, 1500);
  }

  function showAgentHint(text, tone, durationMs, audioUrl) {
    var bar = el("agent-hint-bar");
    if (!bar || !text) return;
    var cls = "agent-hint-bar";
    var ico = svgIcon("spark", 22);
    if (tone === "praise") {
      cls += " praise";
      ico = svgIcon("starWhite", 22);
    } else if (tone === "guide") {
      cls += " guide";
      ico = svgIcon("starWhite", 20);
    }
    var clean = cleanChildText(text) || String(text);
    bar.innerHTML = ico + "<span>" + escapeHTML(clean) + "</span>";
    bar.className = cls;
    if (audioUrl && audioUrl.indexOf("/") === 0) {
      playStageAudio(audioUrl);
    }
    if (state.hintTimer) clearTimeout(state.hintTimer);
    var ms = durationMs && durationMs >= 1500 ? durationMs : 4500;
    state.hintTimer = setTimeout(function () {
      bar.className = "agent-hint-bar hidden";
    }, ms);
  }

  function renderInjectedCard(card) {
    var overlay = el("injected-overlay");
    var box = el("injected-card-box");
    if (!overlay || !box) return;
    if (!card) {
      state.injectedCard = null;
      box.innerHTML = "";
      overlay.className = "injected-overlay hidden";
      return;
    }
    state.injectedCard = card;
    state.injectedShownAt = Date.now();
    state.injectedFocusIdx = 0;
    box.innerHTML = "";

    var badge = document.createElement("div");
    badge.className = "injected-badge";
    badge.innerHTML = svgIcon("spark", 20) + "<span>" + escapeHTML(friendlyChallengeBadge(card)) + "</span>";
    box.appendChild(badge);

    var prompt = document.createElement("div");
    prompt.className = "injected-prompt";
    prompt.textContent = cleanChildText(card.prompt || "");
    box.appendChild(prompt);

    if (card.word || card.zh) {
      var wr = document.createElement("div");
      wr.className = "injected-word-row";
      if (card.word) {
        var wd = document.createElement("span");
        wd.className = "injected-word";
        wd.textContent = card.word;
        wr.appendChild(wd);
      }
      if (card.zh) {
        var zh = document.createElement("span");
        zh.className = "injected-zh";
        zh.textContent = card.zh;
        wr.appendChild(zh);
      }
      box.appendChild(wr);
    }

    var opts = card.options || [];
    if (opts.length > 0) {
      var optsRow = document.createElement("div");
      optsRow.className = "injected-options";
      for (var i = 0; i < opts.length; i++) {
        (function (opt) {
          var btn = document.createElement("button");
          btn.type = "button";
          btn.className = "injected-opt injected-focus-item";
          btn.setAttribute("data-opt-id", opt.id);
          if (opt.image) {
            var img = document.createElement("img");
            img.src = opt.image;
            img.alt = opt.label;
            btn.appendChild(img);
          } else {
            var art = storybookOptionSVG(opt);
            var med = document.createElement("div");
            med.className = "injected-medallion";
            if (art) {
              med.style.background = art.bg;
              med.style.borderColor = art.border;
              med.innerHTML = art.svg;
            } else {
              var glyph = document.createElement("span");
              glyph.className = "injected-medallion-glyph";
              glyph.textContent = (opt.label || "?").charAt(0).toUpperCase();
              glyph.style.color = "#D96814";
              glyph.style.fontWeight = "900";
              med.style.background = "#FFF3E6";
              med.style.borderColor = "#FFD8B5";
              med.appendChild(glyph);
            }
            btn.appendChild(med);
          }
          var lbl = document.createElement("div");
          lbl.className = "injected-opt-label";
          lbl.textContent = cleanChildText(opt.label) || opt.label;
          btn.appendChild(lbl);
          btn.onclick = function () {
            handleInjectedAnswer(opt.id, "tv", Date.now() - state.injectedShownAt);
          };
          optsRow.appendChild(btn);
        })(opts[i]);
      }
      box.appendChild(optsRow);
    }

    var actsRow = document.createElement("div");
    actsRow.className = "injected-actions";
    if (opts.length === 0) {
      var btnDone = document.createElement("button");
      btnDone.type = "button";
      btnDone.className = "block-btn green injected-focus-item";
      btnDone.innerHTML = svgIcon("check", 22, "btn-svg") + "<span>我完成啦</span>";
      btnDone.onclick = function () {
        handleInjectedAnswer("done", "tv", Date.now() - state.injectedShownAt);
      };
      actsRow.appendChild(btnDone);
    }
    if (card.allow_dismiss !== false) {
      var btnClose = document.createElement("button");
      btnClose.type = "button";
      btnClose.className = "block-btn neutral injected-focus-item";
      btnClose.textContent = "继续上课";
      btnClose.onclick = function () {
        dismissInjectedCard();
      };
      actsRow.appendChild(btnClose);
    }
    if (actsRow.children.length > 0) {
      box.appendChild(actsRow);
    }

    overlay.className = "injected-overlay";
    updateInjectedFocus();
    if (card.audio_url && card.audio_url.indexOf("/") === 0) {
      playStageAudio(card.audio_url);
    }
  }

  function updateInjectedFocus() {
    var items = document.querySelectorAll("#injected-card-box .injected-focus-item");
    if (items.length === 0) return;
    if (state.injectedFocusIdx < 0) state.injectedFocusIdx = 0;
    if (state.injectedFocusIdx >= items.length) state.injectedFocusIdx = items.length - 1;
    for (var i = 0; i < items.length; i++) {
      items[i].className = items[i].className.replace(/\bfocused\b/g, "").replace(/\s+/g, " ").trim();
      if (i === state.injectedFocusIdx) {
        items[i].className += " focused";
      }
    }
  }

  function handleInjectedAnswer(optionId, sourceDevice, latencyMs) {
    var card = state.injectedCard;
    if (!card) return;
    var expected = card.answer_id || "";
    var isCorrect = !expected || optionId === expected;
    var lat = typeof latencyMs === "number" && latencyMs >= 0 ? Math.round(latencyMs) : Math.max(0, Date.now() - state.injectedShownAt);

    sendWS("telemetry.card_tapped", {
      lesson_id: state.currentEpisode ? state.currentEpisode.lesson_key : "",
      activity_id: card.card_id || "injected_card",
      card_id: card.card_id || "",
      chosen_id: optionId,
      expected_id: expected,
      correct: isCorrect,
      latency_ms: lat,
      source_device: sourceDevice || "tv",
      injected: true
    });

    var cards = document.querySelectorAll("#injected-card-box .injected-opt");
    var matched = null;
    for (var i = 0; i < cards.length; i++) {
      if (cards[i].getAttribute("data-opt-id") === optionId) {
        matched = cards[i];
        break;
      }
    }

    if (isCorrect) {
      if (matched) matched.className += " correct";
      playChime("correct");
      showAgentHint("太棒啦！回答正确", "praise", 2000, "");
      sendWS("stage.feedback", {
        kind: "correct",
        activity_id: card.card_id || "",
        option_id: optionId,
        message: "太棒啦！"
      });
      var completedId = card.card_id;
      setTimeout(function () {
        if (state.injectedCard && state.injectedCard.card_id === completedId) {
          sendWS("injected.completed", { card_id: completedId, option_id: optionId });
          renderInjectedCard(null);
        }
      }, 1050);
    } else {
      if (matched) {
        matched.className += " wrong";
        setTimeout(function () {
          matched.className = matched.className.replace(/\bwrong\b/g, "").replace(/\s+/g, " ").trim();
        }, 700);
      }
      playChime("wrong");
      showAgentHint("再试一次哦", "guide", 2200, "");
      sendWS("stage.feedback", {
        kind: "wrong",
        activity_id: card.card_id || "",
        option_id: optionId,
        message: "再试一次哦"
      });
    }
  }

  function dismissInjectedCard() {
    var card = state.injectedCard;
    renderInjectedCard(null);
    sendWS("injected.dismiss", { card_id: card ? card.card_id : "" });
  }

  function clearAutoTimer() {
    if (state.autoTimer) {
      clearTimeout(state.autoTimer);
      state.autoTimer = null;
    }
  }

  function clearStarTimers() {
    for (var i = 0; i < state.starTimers.length; i++) {
      clearTimeout(state.starTimers[i]);
    }
    state.starTimers = [];
  }

  function syncQRDockVisibility() {
    var dock = el("qr-dock");
    if (!dock) return;
    if (state.phase === "playing_video") {
      dock.className = "qr-dock collapsed";
      return;
    }
    var shouldShow = state.qrManualOverride !== null
      ? state.qrManualOverride
      : (state.companionCount === 0);
    dock.className = shouldShow ? "qr-dock" : "qr-dock collapsed";
  }

  function setView(viewId) {
    var ids = ["view-lobby", "view-video", "view-stage", "view-celebration"];
    for (var i = 0; i < ids.length; i++) {
      var node = el(ids[i]);
      if (!node) continue;
      if (ids[i] === viewId) {
        if (node.className.indexOf("active") < 0) {
          node.className = node.className + " active";
        }
      } else {
        node.className = node.className.replace(/\bactive\b/g, "").replace(/\s+/g, " ").trim();
      }
    }
    var topBar = el("top-bar");
    var levelsWrap = el("top-levels-wrap");
    if (viewId === "view-video") {
      topBar.className = "top-bar hidden";
    } else {
      topBar.className = "top-bar";
      if (levelsWrap) {
        levelsWrap.className = viewId === "view-lobby" ? "top-levels-wrap" : "top-levels-wrap hidden";
      }
    }
    syncQRDockVisibility();
  }

  // ---- WebSocket Room Sync ----
  function initRoom() {
    var preferred = parseQuery("room");
    if (!preferred && hasNativeBridge() && typeof window.KidsTVNative.getConfig === "function") {
      try {
        var cfg = JSON.parse(window.KidsTVNative.getConfig());
        if (cfg && cfg.room) preferred = cfg.room;
      } catch (e) {}
    }
    httpJSON("/api/rooms", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ code: preferred })
    }, function (err, data) {
      if (err || !data) {
        state.roomCode = preferred || "1001";
      } else {
        state.roomCode = data.code;
      }
      updateQRDisplays();
      updatePeerStatus(state.companionCount);
      connectWS();
    });
  }

  function updateQRDisplays() {
    var qrUrl = "/api/rooms/" + encodeURIComponent(state.roomCode) + "/qr.svg?t=" + Date.now();
    el("qr-dock-code").textContent = state.roomCode;
    el("dock-qr-img").src = qrUrl;
  }

  function updatePeerStatus(count) {
    var prevCount = state.companionCount;
    state.companionCount = count || 0;
    if (prevCount === 0 && state.companionCount > 0) {
      state.qrManualOverride = null;
    } else if (prevCount > 0 && state.companionCount === 0) {
      state.qrManualOverride = null;
    }

    var pill = el("room-status-pill");
    var iconBox = el("room-status-icon");
    var textBox = el("room-status-text");
    var dockLabel = el("qr-dock-label");
    var dockHint = el("qr-dock-hint");

    if (state.companionCount > 0) {
      iconBox.innerHTML = svgIcon("phone", 19);
      textBox.textContent = "已联动 · " + state.roomCode;
      pill.className = "pill room-status-pill connected";
      dockLabel.textContent = "手机已联动 (" + state.companionCount + ")";
      dockHint.textContent = "手机已连上点读板 · 再次点击右上角可收起二维码";
    } else {
      iconBox.innerHTML = svgIcon("qr", 18);
      textBox.textContent = "房间 " + state.roomCode;
      pill.className = "pill room-status-pill";
      dockLabel.textContent = "手机扫码联动点读";
      dockHint.textContent = "遥控器直接选课学习，也可以用手机扫码联动点读";
    }
    syncQRDockVisibility();
  }

  function connectWS() {
    var proto = window.location.protocol === "https:" ? "wss:" : "ws:";
    var wsUrl = proto + "//" + window.location.host + "/ws/room/" + encodeURIComponent(state.roomCode) + "?role=tv";
    try {
      var ws = new WebSocket(wsUrl);
      state.ws = ws;
      ws.onopen = function () {
        broadcastState();
      };
      ws.onmessage = function (ev) {
        try {
          var msg = JSON.parse(ev.data);
          handleWSMessage(msg);
        } catch (e) {}
      };
      ws.onclose = function () {
        setTimeout(connectWS, 2500);
      };
    } catch (e) {
      setTimeout(connectWS, 3000);
    }
  }

  function sendWS(type, payload) {
    if (!state.ws || state.ws.readyState !== 1) return;
    try {
      state.ws.send(JSON.stringify({
        type: type,
        sender: "tv",
        ts: Date.now(),
        payload: payload || {}
      }));
    } catch (e) {}
  }

  function broadcastState() {
    var ep = state.currentEpisode;
    var acts = state.currentManifest ? state.currentManifest.activities : [];
    var currentAct = acts && acts[state.activityIdx] ? acts[state.activityIdx] : null;
    sendWS("state.sync", {
      phase: state.phase,
      room_code: state.roomCode,
      lesson_key: ep ? ep.lesson_key : "",
      lesson_title: ep ? ep.title : "",
      manifest_url: ep && ep.manifest_url ? ep.manifest_url : "",
      video_cut_sec: ep ? ep.video_cut_sec : 0,
      activity_index: state.activityIdx,
      activity_count: acts ? acts.length : 0,
      activity_id: currentAct ? currentAct.id : "",
      activity_type: currentAct ? currentAct.type : "",
      book_page: state.bookPageIdx,
      stars_earned: state.totalStars
    });
  }

  function handleWSMessage(msg) {
    if (!msg || !msg.type) return;
    var p = msg.payload || {};
    if (msg.type === "room.peers") {
      updatePeerStatus(p.companion_count || 0);
      if ((p.companion_count || 0) > 0) {
        broadcastState();
      }
      return;
    }
    if (msg.type === "room.control") {
      if (typeof p.state_version === "number") {
        state.stateVersion = p.state_version;
      }
      state.controlMode = p.control_mode || "autonomous";
      if (p.injected_card) {
        if (!state.injectedCard || state.injectedCard.card_id !== p.injected_card.card_id) {
          renderInjectedCard(p.injected_card);
        }
      } else if (state.injectedCard) {
        renderInjectedCard(null);
      }
      return;
    }
    if (msg.type === "agent.command") {
      handleAgentCommand(p);
      return;
    }
    if (msg.type === "injected.answer") {
      handleInjectedAnswer(p.option_id || "", p.source_device || "companion", p.latency_ms);
      return;
    }
    if (msg.type === "injected.dismiss") {
      renderInjectedCard(null);
      return;
    }
    if (msg.type === "player.control") {
      handlePlayerControl(p);
      return;
    }
    if (msg.type === "activity.speak_detected") {
      if (state.phase === "activity") {
        handleSpeakSuccess(p.source || "companion", true);
      }
      return;
    }
    if (msg.type === "activity.answer") {
      if (state.phase === "activity") {
        handlePickAnswer(p.option_id || "", "companion", p.latency_ms);
      }
      return;
    }
    if (msg.type === "activity.next") {
      if (state.phase === "activity") {
        nextActivity();
      }
      return;
    }
    if (msg.type === "book.turn_page") {
      if (state.phase === "activity") {
        turnBookPage(typeof p.page_index === "number" ? p.page_index : state.bookPageIdx + 1);
      }
      return;
    }
    if (msg.type === "book.tap_hotspot") {
      if (state.phase === "activity") {
        flashBookHotspot(p.word || "", p.audio || "");
      }
      return;
    }
  }

  function handleAgentCommand(p) {
    var cmd = p.command || "";
    if (cmd === "inject_card" && p.card) {
      renderInjectedCard(p.card);
      return;
    }
    if (cmd === "speak_hint") {
      showAgentHint(p.text || "", p.tone || "encourage", p.duration_ms || 4500, p.audio_url || "");
      return;
    }
    if (cmd === "release_control") {
      renderInjectedCard(null);
      return;
    }
    if (cmd === "start_lesson") {
      var skipVideo = !!p.skip_video;
      var targetKey = p.lesson_key || "";
      if (targetKey) {
        for (var i = 0; i < state.episodes.length; i++) {
          if (state.episodes[i].lesson_key === targetKey || state.episodes[i].id === targetKey) {
            state.selectedEpisodeIdx = i;
            startEpisode(state.episodes[i], skipVideo);
            return;
          }
        }
        httpJSON("/api/lessons/" + encodeURIComponent(targetKey) + "/manifest", null, function (err, data) {
          if (err || !data || !data.manifest) return;
          var syntheticEp = {
            id: data.jellyfin_item_id || targetKey,
            lesson_key: targetKey,
            title: data.manifest.title || targetKey,
            name: data.manifest.title || targetKey,
            has_lesson: true,
            video_cut_sec: data.manifest.media ? data.manifest.media.video_cut_sec : 0,
            duration_sec: data.manifest.media ? data.manifest.media.duration_sec : 0,
            manifest_url: "/api/lessons/" + encodeURIComponent(targetKey) + "/manifest",
            stream_url: data.manifest.media && data.manifest.media.relative_path
              ? (data.asset_base || "") + data.manifest.media.relative_path
              : ""
          };
          state.currentEpisode = syntheticEp;
          state.currentManifest = data.manifest;
          state.assetBase = data.asset_base || "";
          enterInteractiveStage();
        });
        return;
      }
      var idx = typeof p.episode_index === "number" ? p.episode_index : 0;
      if (state.episodes[idx]) {
        state.selectedEpisodeIdx = idx;
        startEpisode(state.episodes[idx], skipVideo);
      }
      return;
    }
    if (cmd === "set_stage") {
      var phase = p.phase || "";
      if (phase === "browsing") {
        exitToLobby();
      } else if (phase === "celebration") {
        completeLessonAndCelebrate(true);
      } else if (phase === "activity" && state.currentManifest) {
        stopVideoPlayback();
        state.phase = "activity";
        setView("view-stage");
        el("stage-lesson-title").textContent = state.currentManifest.title || (state.currentEpisode ? state.currentEpisode.title : "互动课堂");
        if (typeof p.activity_index === "number" && p.activity_index >= 0) {
          state.activityIdx = p.activity_index;
        }
        if (typeof p.book_page === "number" && p.book_page >= 0) {
          state.bookPageIdx = p.book_page;
        }
        renderCurrentActivity();
      }
    }
  }

  function handlePlayerControl(p) {
    var action = p.action || "";
    if (action === "skip_to_activity") {
      if (state.phase === "playing_video" && state.currentEpisode) {
        stopVideoPlayback();
        enterInteractiveStage();
      }
    } else if (action === "pause") {
      if (hasNativeBridge() && window.KidsTVNative.pauseVideo) {
        window.KidsTVNative.pauseVideo();
      } else {
        el("tv-video").pause();
      }
    } else if (action === "play") {
      if (hasNativeBridge() && window.KidsTVNative.resumeVideo) {
        window.KidsTVNative.resumeVideo();
      } else {
        var v = el("tv-video");
        var pr = v.play();
        if (pr && typeof pr.catch === "function") pr.catch(function () {});
      }
    } else if (action === "seek") {
      var targetSec = typeof p.sec === "number" ? p.sec : 0;
      if (hasNativeBridge() && window.KidsTVNative.seekVideo) {
        window.KidsTVNative.seekVideo(targetSec);
      } else {
        el("tv-video").currentTime = targetSec;
      }
    } else if (action === "replay") {
      if (state.currentEpisode) {
        startEpisode(state.currentEpisode);
      }
    } else if (action === "exit") {
      exitToLobby();
    } else if (action === "next_episode") {
      startNextEpisode();
    } else if (action === "select_episode") {
      var idx = typeof p.index === "number" ? p.index : 0;
      if (state.episodes[idx]) {
        state.selectedEpisodeIdx = idx;
        startEpisode(state.episodes[idx]);
      }
    }
  }

  // ---- Catalog & Progress Loading ----
  function loadProgress() {
    httpJSON("/api/progress", null, function (err, data) {
      if (!err && data) {
        state.totalStars = data.total_stars || 0;
        el("total-stars").textContent = String(state.totalStars);
      }
    });
  }

  function loadCatalog() {
    httpJSON("/api/catalog", null, function (err, data) {
      if (err || !data) {
        el("unit-title").textContent = "等待连接课程服务";
        return;
      }
      state.libraries = data.libraries || [];
      state.selectedLibIdx = 0;
      renderLibraries();
      if (state.libraries.length > 0) {
        loadFolders(state.libraries[0].id);
      }
    });
  }

  function loadFolders(libId) {
    httpJSON("/api/catalog/folders?parent_id=" + encodeURIComponent(libId), null, function (err, data) {
      state.folders = (!err && data && data.folders) ? data.folders : [];
      state.selectedFolderIdx = 0;
      renderFolders();
      if (state.folders.length > 0) {
        loadEpisodes(state.folders[0].id);
      } else {
        loadEpisodes(libId);
      }
    });
  }

  function loadEpisodes(folderId) {
    httpJSON("/api/catalog/episodes?parent_id=" + encodeURIComponent(folderId), null, function (err, data) {
      state.episodes = (!err && data && data.episodes) ? data.episodes : [];
      state.selectedEpisodeIdx = 0;
      state.lobbyZone = "episodes";
      updateUnitHeader();
      renderEpisodes();
      updateLobbyFocus();
    });
  }

  function updateUnitHeader() {
    var lib = state.libraries[state.selectedLibIdx];
    var folder = state.folders[state.selectedFolderIdx];
    var titleEl = el("unit-title");
    var countEl = el("unit-count-pill");
    if (titleEl) {
      if (folder && folder.name) {
        titleEl.textContent = (lib ? lib.name + " · " : "") + folder.name;
      } else if (lib && lib.name) {
        titleEl.textContent = lib.name;
      } else {
        titleEl.textContent = "精选课程";
      }
    }
    if (countEl) {
      countEl.textContent = state.episodes.length + " 节课程";
    }
  }

  function renderLibraries() {
    var box = el("lib-list");
    box.innerHTML = "";
    for (var i = 0; i < state.libraries.length; i++) {
      (function (idx, lib) {
        var btn = document.createElement("button");
        btn.type = "button";
        btn.className = "level-tab" + (idx === state.selectedLibIdx ? " selected" : "");
        btn.textContent = lib.name;
        btn.setAttribute("data-idx", String(idx));
        btn.onclick = function () {
          state.selectedLibIdx = idx;
          state.lobbyZone = "libs";
          renderLibraries();
          loadFolders(lib.id);
        };
        box.appendChild(btn);
      })(i, state.libraries[i]);
    }
  }

  function renderFolders() {
    var box = el("folder-list");
    box.innerHTML = "";
    for (var i = 0; i < state.folders.length; i++) {
      (function (idx, folder) {
        var btn = document.createElement("button");
        btn.type = "button";
        btn.className = "week-chip" + (idx === state.selectedFolderIdx ? " selected" : "");
        btn.textContent = folder.name;
        btn.setAttribute("data-idx", String(idx));
        btn.onclick = function () {
          state.selectedFolderIdx = idx;
          state.lobbyZone = "folders";
          renderFolders();
          loadEpisodes(folder.id);
        };
        box.appendChild(btn);
      })(i, state.folders[i]);
    }
  }

  function renderEpisodes() {
    var grid = el("episode-grid");
    grid.innerHTML = "";
    for (var i = 0; i < state.episodes.length; i++) {
      (function (idx, ep) {
        var card = document.createElement("div");
        card.className = "ep-card";
        card.setAttribute("data-idx", String(idx));

        var thumb = document.createElement("div");
        thumb.className = "ep-thumb";
        if (ep.image_url) {
          var img = document.createElement("img");
          img.src = ep.image_url;
          img.alt = ep.title;
          thumb.appendChild(img);
        } else {
          var fb = document.createElement("div");
          fb.className = "ep-num-fallback";
          fb.textContent = ep.name || String(idx + 1);
          thumb.appendChild(fb);
        }

        var info = document.createElement("div");
        info.className = "ep-info";
        var title = document.createElement("div");
        title.className = "ep-title";
        title.textContent = ep.title || ep.name;

        var footer = document.createElement("div");
        footer.className = "ep-footer";

        var starsRow = document.createElement("div");
        starsRow.className = "ep-stars-row";
        var earned = Math.max(0, Math.min(3, ep.stars || 0));
        var starsHTML = "";
        for (var s = 0; s < 3; s++) {
          starsHTML += svgIcon(s < earned ? "star" : "starEmpty", 20, "ep-star-svg");
        }
        starsRow.innerHTML = starsHTML;

        var meta = document.createElement("div");
        meta.className = "ep-meta";
        var dot = document.createElement("span");
        dot.className = "ep-dot " + (ep.has_lesson ? "interactive" : "video-only");
        var metaText = document.createElement("span");
        if (ep.has_lesson) {
          var animMins = Math.max(1, Math.round((ep.video_cut_sec || ep.duration_sec || 60) / 60));
          metaText.textContent = "互动课 · " + animMins + " 分钟";
        } else {
          var mins = Math.max(1, Math.round((ep.duration_sec || 60) / 60));
          metaText.textContent = "动画 · " + mins + " 分钟";
        }
        meta.appendChild(dot);
        meta.appendChild(metaText);

        footer.appendChild(starsRow);
        footer.appendChild(meta);

        info.appendChild(title);
        info.appendChild(footer);

        card.appendChild(thumb);
        card.appendChild(info);
        card.onclick = function () {
          state.selectedEpisodeIdx = idx;
          startEpisode(ep);
        };
        grid.appendChild(card);
      })(i, state.episodes[i]);
    }
  }

  function updateLobbyFocus() {
    var all = document.querySelectorAll("#top-bar .focused, #view-lobby .focused");
    for (var i = 0; i < all.length; i++) {
      all[i].className = all[i].className.replace(/\bfocused\b/g, "").replace(/\s+/g, " ").trim();
    }
    var target = null;
    if (state.lobbyZone === "libs") {
      target = el("lib-list").children[state.selectedLibIdx];
    } else if (state.lobbyZone === "folders") {
      target = el("folder-list").children[state.selectedFolderIdx];
    } else {
      target = el("episode-grid").children[state.selectedEpisodeIdx];
    }
    if (target) {
      target.className += " focused";
      if (typeof target.scrollIntoView === "function") {
        try {
          target.scrollIntoView({ block: "nearest", inline: "nearest" });
        } catch (e) {}
      }
    }
  }

  function formatClock(sec) {
    var total = Math.max(0, Math.floor(sec || 0));
    var m = Math.floor(total / 60);
    var s = total % 60;
    return (m < 10 ? "0" : "") + m + ":" + (s < 10 ? "0" : "") + s;
  }

  // ---- Episode & Video Lifecycle ----
  function startEpisode(ep, skipVideo) {
    clearAutoTimer();
    clearStarTimers();
    state.currentEpisode = ep;
    state.currentManifest = null;
    state.assetBase = "";
    state.activityIdx = 0;
    state.bookPageIdx = 0;
    state.cutTriggered = false;

    sendWS("lesson.started", {
      lesson_id: ep.lesson_key || ep.id,
      title: ep.title || ep.name,
      has_lesson: !!ep.has_lesson,
      video_cut_sec: ep.video_cut_sec || 0
    });

    if (ep.has_lesson && ep.manifest_url) {
      httpJSON(ep.manifest_url, null, function (err, data) {
        if (!err && data && data.manifest) {
          state.currentManifest = data.manifest;
          state.assetBase = data.asset_base || "";
        }
        if (skipVideo && state.currentManifest) {
          enterInteractiveStage();
        } else {
          beginVideoPhase(ep);
        }
      });
    } else {
      beginVideoPhase(ep);
    }
  }

  function beginVideoPhase(ep) {
    state.phase = "playing_video";
    state.videoFocusIdx = 0;
    setView("view-video");
    el("video-title").textContent = ep.title || ep.name;
    el("video-time").textContent = "00:00" + (ep.has_lesson && ep.video_cut_sec > 0 ? " / " + formatClock(ep.video_cut_sec) : "");
    el("btn-skip-activity").className = ep.has_lesson ? "hud-btn focusable focused" : "hud-btn hidden";
    el("btn-exit-video").className = ep.has_lesson ? "hud-btn secondary focusable" : "hud-btn secondary focusable focused";
    broadcastState();

    var cutSec = ep.has_lesson ? (ep.video_cut_sec || 0) : 0;
    if (hasNativeBridge() && typeof window.KidsTVNative.playVideo === "function") {
      el("tv-video").className = "hidden";
      el("native-video-banner").className = "native-banner";
      el("native-banner-text").textContent = "正在播放：" + (ep.title || ep.name);
      window.KidsTVNative.playVideo(ep.stream_url, cutSec, ep.lesson_key, ep.title || ep.name);
      return;
    }

    el("tv-video").className = "";
    el("native-video-banner").className = "native-banner hidden";
    var vid = el("tv-video");
    vid.src = ep.stream_url;
    vid.currentTime = 0;
    vid.ontimeupdate = function () {
      var cur = vid.currentTime || 0;
      el("video-time").textContent = formatClock(cur) + (cutSec > 0 ? " / " + formatClock(cutSec) : "");
      if (cutSec > 0 && !state.cutTriggered && cur >= cutSec) {
        state.cutTriggered = true;
        vid.pause();
        sendWS("video.cut_reached", {
          lesson_id: ep.lesson_key || ep.id,
          video_cut_sec: cutSec
        });
        enterInteractiveStage();
      }
    };
    vid.onended = function () {
      if (ep.has_lesson && state.currentManifest && !state.cutTriggered) {
        state.cutTriggered = true;
        enterInteractiveStage();
      } else {
        completeLessonAndCelebrate(false);
      }
    };
    var p = vid.play();
    if (p && typeof p.catch === "function") {
      p.catch(function () {});
    }
  }

  function stopVideoPlayback() {
    if (hasNativeBridge() && typeof window.KidsTVNative.stopVideo === "function") {
      try {
        window.KidsTVNative.stopVideo();
      } catch (e) {}
    }
    var vid = el("tv-video");
    try {
      vid.pause();
      vid.removeAttribute("src");
      vid.load();
    } catch (e) {}
  }

  // Native Android TV hooks
  window.onNativeVideoCutReached = function () {
    if (state.phase === "playing_video" && !state.cutTriggered) {
      state.cutTriggered = true;
      if (state.currentEpisode) {
        sendWS("video.cut_reached", {
          lesson_id: state.currentEpisode.lesson_key || state.currentEpisode.id,
          video_cut_sec: state.currentEpisode.video_cut_sec || 0
        });
      }
      enterInteractiveStage();
    }
  };

  window.onNativeVideoEnded = function () {
    if (state.phase === "playing_video") {
      if (state.currentEpisode && state.currentEpisode.has_lesson && state.currentManifest && !state.cutTriggered) {
        state.cutTriggered = true;
        enterInteractiveStage();
      } else {
        completeLessonAndCelebrate(false);
      }
    }
  };

  window.onNativeVideoProgress = function (posSec) {
    if (state.phase === "playing_video" && state.currentEpisode) {
      var cutSec = state.currentEpisode.has_lesson ? state.currentEpisode.video_cut_sec : 0;
      el("video-time").textContent = formatClock(posSec) + (cutSec > 0 ? " / " + formatClock(cutSec) : "");
    }
  };

  // ---- Interactive Stage ----
  function enterInteractiveStage() {
    if (!state.currentManifest || !state.currentManifest.activities || state.currentManifest.activities.length === 0) {
      completeLessonAndCelebrate(true);
      return;
    }
    state.phase = "activity";
    state.activityIdx = 0;
    state.bookPageIdx = 0;
    setView("view-stage");
    el("stage-lesson-title").textContent = state.currentManifest.title || state.currentEpisode.title;
    renderCurrentActivity();
  }

  function renderStageProgress() {
    var acts = state.currentManifest ? state.currentManifest.activities : [];
    var total = acts.length || 1;
    var cur = Math.min(total, state.activityIdx + 1);
    var pct = Math.max(12, Math.round((cur / total) * 100));
    var fill = el("stage-progress-fill");
    var txt = el("stage-progress-text");
    if (fill) fill.style.width = pct + "%";
    if (txt) txt.textContent = cur + " / " + total;
  }

  function renderCurrentActivity() {
    clearAutoTimer();
    var acts = state.currentManifest ? state.currentManifest.activities : [];
    if (state.activityIdx >= acts.length) {
      completeLessonAndCelebrate(true);
      return;
    }
    renderStageProgress();
    var act = acts[state.activityIdx];
    state.stageFocusIdx = 0;
    state.activityShownAt = Date.now();
    var body = el("stage-body");
    body.innerHTML = "";

    if (act.type === "speak_card") {
      renderSpeakCard(body, act);
    } else if (act.type === "listen_pick") {
      renderListenPick(body, act);
    } else if (act.type === "picture_book") {
      renderPictureBook(body, act);
    }
    broadcastState();
    updateStageFocus();
  }

  function assetURL(rel) {
    if (!rel) return "";
    return rel.indexOf("http") === 0 || rel.indexOf("/") === 0 ? rel : state.assetBase + rel;
  }

  function renderSpeakCard(container, act) {
    var wrap = document.createElement("div");
    wrap.className = "speak-card-wrap";

    var media = document.createElement("div");
    media.className = "speak-card-media";
    if (act.image) {
      var img = document.createElement("img");
      img.src = assetURL(act.image);
      img.alt = act.word;
      media.appendChild(img);
    }

    var info = document.createElement("div");
    info.className = "speak-card-info";

    var tag = document.createElement("div");
    tag.className = "speak-tag";
    tag.innerHTML = svgIcon("speaker", 19) + "<span>跟我一起读</span>";

    var word = document.createElement("div");
    word.className = "speak-word";
    word.textContent = act.word;

    var subLine = document.createElement("div");
    subLine.className = "speak-sub-line";
    if (act.zh) {
      var zh = document.createElement("span");
      zh.className = "speak-zh";
      zh.textContent = act.zh;
      subLine.appendChild(zh);
    }
    if (act.phonetic) {
      var phonetic = document.createElement("span");
      phonetic.className = "speak-phonetic";
      phonetic.textContent = act.phonetic;
      subLine.appendChild(phonetic);
    }

    var micBar = document.createElement("div");
    micBar.className = "speak-mic-bar";
    var badge = document.createElement("div");
    badge.className = "mic-badge";
    badge.innerHTML = svgIcon("mic", 22);
    var hint = document.createElement("div");
    hint.className = "speak-hint";
    hint.textContent = state.companionCount > 0
      ? "对着手机大声说出 " + act.word
      : "大声说出 " + act.word + "，按确认键继续";
    micBar.appendChild(badge);
    micBar.appendChild(hint);

    var actions = document.createElement("div");
    actions.className = "stage-actions";

    var btnSay = document.createElement("button");
    btnSay.type = "button";
    btnSay.className = "block-btn green stage-focus-item";
    btnSay.innerHTML = svgIcon("check", 22, "btn-svg") + "<span>读完啦</span>";
    btnSay.onclick = function () { handleSpeakSuccess("tv_dpad"); };

    var btnReplay = document.createElement("button");
    btnReplay.type = "button";
    btnReplay.className = "block-btn sky stage-focus-item";
    btnReplay.innerHTML = svgIcon("speaker", 22, "btn-svg") + "<span>听一遍</span>";
    btnReplay.onclick = function () { playStageAudio(act.audio_normal || act.audio_slow); };

    var btnSlow = document.createElement("button");
    btnSlow.type = "button";
    btnSlow.className = "block-btn neutral stage-focus-item";
    btnSlow.innerHTML = svgIcon("snail", 22, "btn-svg") + "<span>慢速听</span>";
    btnSlow.onclick = function () { playStageAudio(act.audio_slow || act.audio_normal); };

    actions.appendChild(btnSay);
    actions.appendChild(btnReplay);
    actions.appendChild(btnSlow);

    info.appendChild(tag);
    info.appendChild(word);
    if (act.zh || act.phonetic) info.appendChild(subLine);
    info.appendChild(micBar);
    info.appendChild(actions);

    wrap.appendChild(media);
    wrap.appendChild(info);
    container.appendChild(wrap);

    playStageAudio(act.audio_normal || act.audio_slow);

    // Elder-friendly auto-advance when no companion is paired
    var autoSec = act.auto_advance_sec || 0;
    if (autoSec > 0 && state.companionCount === 0) {
      state.autoTimer = setTimeout(function () {
        if (state.phase === "activity") {
          handleSpeakSuccess("auto_pace");
        }
      }, autoSec * 1000);
    }
  }

  function handleSpeakSuccess(source, fromCompanion) {
    clearAutoTimer();
    var act = state.currentManifest && state.currentManifest.activities[state.activityIdx];
    if (!fromCompanion) {
      sendWS("activity.speak_detected", {
        lesson_id: state.currentEpisode ? state.currentEpisode.lesson_key : "",
        activity_id: act ? act.id : "",
        duration_ms: Math.max(0, Date.now() - state.activityShownAt),
        source: source || "tv_dpad",
        source_device: "tv"
      });
    }
    playChime("correct");
    showToast("读得真棒！", true);
    sendWS("stage.feedback", {
      kind: "praise",
      activity_id: act ? act.id : "",
      source: source,
      message: "读得真棒！"
    });
    setTimeout(function () {
      if (state.phase === "activity") {
        nextActivity();
      }
    }, 1250);
  }

  function renderListenPick(container, act) {
    var wrap = document.createElement("div");
    wrap.className = "pick-wrap";

    var promptRow = document.createElement("div");
    promptRow.className = "pick-prompt-row";

    var prompt = document.createElement("div");
    prompt.className = "pick-prompt";
    prompt.textContent = act.prompt_text || "听一听，选一选";
    promptRow.appendChild(prompt);

    if (act.prompt_audio) {
      var replayBtn = document.createElement("button");
      replayBtn.type = "button";
      replayBtn.className = "pick-replay-btn";
      replayBtn.innerHTML = svgIcon("speaker", 20) + "<span>再听一遍</span>";
      replayBtn.onclick = function () {
        playStageAudio(act.prompt_audio);
      };
      promptRow.appendChild(replayBtn);
    }
    wrap.appendChild(promptRow);

    var optsBox = document.createElement("div");
    optsBox.className = "pick-options";
    var options = act.options || [];
    for (var i = 0; i < options.length; i++) {
      (function (opt) {
        var card = document.createElement("div");
        card.className = "pick-card stage-focus-item";
        card.setAttribute("data-opt-id", opt.id);

        var checkBadge = document.createElement("div");
        checkBadge.className = "pick-check-badge";
        checkBadge.innerHTML = svgIcon("check", 24);
        card.appendChild(checkBadge);

        if (opt.image) {
          var imgWrap = document.createElement("div");
          imgWrap.className = "pick-card-img-wrap";
          var img = document.createElement("img");
          img.src = assetURL(opt.image);
          img.alt = opt.label;
          imgWrap.appendChild(img);
          card.appendChild(imgWrap);
        }
        var lbl = document.createElement("div");
        lbl.className = "pick-label";
        lbl.textContent = opt.label;
        card.appendChild(lbl);
        card.onclick = function () {
          handlePickAnswer(opt.id, "tv", Date.now() - state.activityShownAt);
        };
        optsBox.appendChild(card);
      })(options[i]);
    }
    wrap.appendChild(optsBox);
    container.appendChild(wrap);

    playStageAudio(act.prompt_audio);
  }

  function handlePickAnswer(optionId, sourceDevice, latencyMs) {
    var act = state.currentManifest && state.currentManifest.activities[state.activityIdx];
    if (!act || act.type !== "listen_pick") return;
    var cards = document.querySelectorAll(".pick-card");
    var matchedCard = null;
    for (var i = 0; i < cards.length; i++) {
      if (cards[i].getAttribute("data-opt-id") === optionId) {
        matchedCard = cards[i];
        break;
      }
    }
    var isCorrect = optionId === act.answer_id;
    var lat = typeof latencyMs === "number" && latencyMs >= 0 ? Math.round(latencyMs) : Math.max(0, Date.now() - state.activityShownAt);
    sendWS("telemetry.card_tapped", {
      lesson_id: state.currentEpisode ? state.currentEpisode.lesson_key : "",
      activity_id: act.id,
      chosen_id: optionId,
      expected_id: act.answer_id || "",
      correct: isCorrect,
      latency_ms: lat,
      source_device: sourceDevice || "tv",
      injected: false
    });
    if (isCorrect) {
      if (matchedCard) matchedCard.className += " correct";
      playChime("correct");
      showToast("答对啦！", true);
      sendWS("stage.feedback", {
        kind: "correct",
        activity_id: act.id,
        option_id: optionId,
        message: "答对啦！"
      });
      setTimeout(function () {
        if (state.phase === "activity") {
          nextActivity();
        }
      }, 1300);
    } else {
      if (matchedCard) {
        matchedCard.className += " wrong";
        setTimeout(function () {
          matchedCard.className = matchedCard.className.replace(/\bwrong\b/g, "").replace(/\s+/g, " ").trim();
        }, 700);
      }
      playChime("wrong");
      showToast("再听一次试试哦", false);
      sendWS("stage.feedback", {
        kind: "wrong",
        activity_id: act.id,
        option_id: optionId,
        message: "再听一次试试哦"
      });
      playStageAudio(act.prompt_audio);
    }
  }

  function renderPictureBook(container, act) {
    var pages = act.pages || [];
    if (state.bookPageIdx < 0) state.bookPageIdx = 0;
    if (state.bookPageIdx >= pages.length) {
      nextActivity();
      return;
    }
    var page = pages[state.bookPageIdx];

    var wrap = document.createElement("div");
    wrap.className = "book-wrap";

    var imgBox = document.createElement("div");
    imgBox.className = "book-image-box";

    var frame = document.createElement("div");
    frame.className = "book-page-frame";

    var inner = document.createElement("div");
    inner.className = "book-page-inner";

    var img = document.createElement("img");
    img.src = assetURL(page.image);
    img.alt = page.text || ("Page " + (state.bookPageIdx + 1));
    inner.appendChild(img);

    var hotspots = page.hotspots || [];
    for (var i = 0; i < hotspots.length; i++) {
      var hs = hotspots[i];
      var ring = document.createElement("div");
      ring.className = "hotspot-ring";
      ring.setAttribute("data-word", hs.word);
      ring.style.left = Math.round(hs.x * 100) + "%";
      ring.style.top = Math.round(hs.y * 100) + "%";
      ring.style.width = Math.round(hs.w * 100) + "%";
      ring.style.height = Math.round(hs.h * 100) + "%";
      inner.appendChild(ring);
    }
    frame.appendChild(inner);
    imgBox.appendChild(frame);

    var side = document.createElement("div");
    side.className = "book-side";

    var pageNum = document.createElement("div");
    pageNum.className = "book-page-num";
    pageNum.textContent = (act.title || "绘本时间") + " · 第 " + (state.bookPageIdx + 1) + " / " + pages.length + " 页";

    var txt = document.createElement("div");
    txt.className = "book-text";
    txt.textContent = page.text || "";

    var actions = document.createElement("div");
    actions.className = "stage-actions book-actions";

    var hasPrev = state.bookPageIdx > 0;
    var isLast = state.bookPageIdx >= pages.length - 1;

    var btnPrev = document.createElement("button");
    btnPrev.type = "button";
    btnPrev.className = "block-btn neutral" + (hasPrev ? " stage-focus-item" : "");
    btnPrev.innerHTML = svgIcon("arrowLeft", 20, "btn-svg") + "<span>上一页</span>";
    btnPrev.disabled = !hasPrev;
    btnPrev.onclick = function () {
      if (state.bookPageIdx > 0) turnBookPage(state.bookPageIdx - 1);
    };

    var btnRead = document.createElement("button");
    btnRead.type = "button";
    btnRead.className = "block-btn sky stage-focus-item";
    btnRead.innerHTML = svgIcon("speaker", 22, "btn-svg") + "<span>朗读本页</span>";
    btnRead.onclick = function () {
      playStageAudio(page.audio);
    };

    var btnNext = document.createElement("button");
    btnNext.type = "button";
    btnNext.className = "block-btn " + (isLast ? "green" : "orange") + " stage-focus-item";
    btnNext.innerHTML = isLast
      ? "<span>完成拿星星</span>" + svgIcon("starWhite", 20, "btn-svg btn-svg-right")
      : "<span>下一页</span>" + svgIcon("arrowRight", 20, "btn-svg btn-svg-right");
    btnNext.onclick = function () {
      turnBookPage(state.bookPageIdx + 1);
    };

    actions.appendChild(btnPrev);
    actions.appendChild(btnRead);
    actions.appendChild(btnNext);

    side.appendChild(pageNum);
    side.appendChild(txt);
    side.appendChild(actions);

    wrap.appendChild(imgBox);
    wrap.appendChild(side);
    container.appendChild(wrap);

    // Default focus on Next Page for effortless single-key turns
    state.stageFocusIdx = hasPrev ? 2 : 1;

    playStageAudio(page.audio);
  }

  function turnBookPage(nextPageIdx) {
    var act = state.currentManifest && state.currentManifest.activities[state.activityIdx];
    if (!act || act.type !== "picture_book") return;
    var pages = act.pages || [];
    if (nextPageIdx < 0) nextPageIdx = 0;
    if (nextPageIdx >= pages.length) {
      nextActivity();
      return;
    }
    state.bookPageIdx = nextPageIdx;
    renderCurrentActivity();
  }

  function flashBookHotspot(word, audioPath) {
    if (audioPath) playStageAudio(audioPath);
    showToast(word, true);
    var rings = document.querySelectorAll(".hotspot-ring");
    for (var i = 0; i < rings.length; i++) {
      if (rings[i].getAttribute("data-word") === word) {
        rings[i].className = "hotspot-ring flash";
        (function (r) {
          setTimeout(function () { r.className = "hotspot-ring"; }, 900);
        })(rings[i]);
      }
    }
  }

  function nextActivity() {
    clearAutoTimer();
    state.activityIdx += 1;
    state.bookPageIdx = 0;
    renderCurrentActivity();
  }

  function updateStageFocus() {
    var items = document.querySelectorAll("#stage-body .stage-focus-item");
    if (items.length === 0) return;
    if (state.stageFocusIdx < 0) state.stageFocusIdx = 0;
    if (state.stageFocusIdx >= items.length) state.stageFocusIdx = items.length - 1;
    for (var i = 0; i < items.length; i++) {
      items[i].className = items[i].className.replace(/\bfocused\b/g, "").replace(/\s+/g, " ").trim();
      if (i === state.stageFocusIdx) {
        items[i].className += " focused";
      }
    }
  }

  // ---- Joyful Warm Celebration & Progress Reporting ----
  function renderCelebrationStars(stars) {
    clearStarTimers();
    var box = el("celebration-stars");
    box.innerHTML = "";
    var count = Math.max(1, Math.min(5, stars || 3));
    var isCompact = window.innerWidth <= 1440 || window.innerHeight <= 820;
    var starSize = isCompact ? 68 : 84;
    for (var i = 0; i < count; i++) {
      var sp = document.createElement("span");
      var isCenter = count === 3 && i === 1;
      sp.className = "cel-star" + (isCenter ? " center-star" : "");
      sp.innerHTML = svgIcon("starBig", isCenter ? starSize + 10 : starSize);
      box.appendChild(sp);
      (function (node, delay, centerCls) {
        var t = setTimeout(function () {
          node.className = "cel-star" + centerCls + " lit";
        }, delay);
        state.starTimers.push(t);
      })(sp, 70 + i * 110, isCenter ? " center-star" : "");
    }
  }

  function completeLessonAndCelebrate(showScreen) {
    clearAutoTimer();
    stopVideoPlayback();
    var ep = state.currentEpisode;
    var reward = (state.currentManifest && state.currentManifest.reward) ? state.currentManifest.reward : { stars: 3, sticker_id: "kidstv_star" };
    var stars = reward.stars || 3;

    if (ep) {
      httpJSON("/api/progress/complete", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          lesson_key: ep.lesson_key,
          jellyfin_item_id: ep.id,
          room_code: state.roomCode,
          title: ep.title || ep.name,
          stars: stars,
          sticker_id: reward.sticker_id || "",
          duration_sec: ep.duration_sec || 0
        })
      }, function (err, data) {
        if (!err && data && data.progress) {
          state.totalStars = data.progress.total_stars || state.totalStars;
          el("total-stars").textContent = String(state.totalStars);
          ep.stars = Math.max(ep.stars || 0, stars);
          ep.played = true;
          renderEpisodes();
        }
      });
    }

    if (!showScreen) {
      exitToLobby();
      return;
    }

    state.phase = "celebration";
    state.celebrationFocusIdx = 0;
    setView("view-celebration");

    renderCelebrationStars(stars);
    el("celebration-sub").textContent = "完成了《" + (ep ? (ep.title || ep.name) : "本节课程") + "》，获得 " + stars + " 颗小星星";
    el("celebration-sticker-text").textContent = "本课小星星贴纸已收藏";

    playChime("celebration");
    updateCelebrationFocus();
    broadcastState();
    sendWS("stage.feedback", {
      kind: "celebration",
      stars: stars,
      sticker_id: reward.sticker_id || "",
      message: "通关成功！"
    });
  }

  function updateCelebrationFocus() {
    var btns = [el("btn-next-episode"), el("btn-back-lobby")];
    for (var i = 0; i < btns.length; i++) {
      btns[i].className = btns[i].className.replace(/\bfocused\b/g, "").replace(/\s+/g, " ").trim();
      if (i === state.celebrationFocusIdx) btns[i].className += " focused";
    }
  }

  function startNextEpisode() {
    clearStarTimers();
    var nextIdx = state.selectedEpisodeIdx + 1;
    if (nextIdx < state.episodes.length) {
      state.selectedEpisodeIdx = nextIdx;
      startEpisode(state.episodes[nextIdx]);
    } else {
      exitToLobby();
    }
  }

  function exitToLobby() {
    clearAutoTimer();
    clearStarTimers();
    stopVideoPlayback();
    state.phase = "browsing";
    state.currentEpisode = null;
    state.currentManifest = null;
    setView("view-lobby");
    updateLobbyFocus();
    broadcastState();
  }

  function escapeHTML(str) {
    return String(str)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");
  }

  // ---- D-Pad Navigation Engine ----
  function handleDpad(key) {
    if (state.injectedCard) {
      handleInjectedDpad(key);
      return;
    }
    if (state.phase === "browsing") {
      handleLobbyDpad(key);
    } else if (state.phase === "playing_video") {
      handleVideoDpad(key);
    } else if (state.phase === "activity") {
      handleStageDpad(key);
    } else if (state.phase === "celebration") {
      handleCelebrationDpad(key);
    }
  }

  function handleInjectedDpad(key) {
    var items = document.querySelectorAll("#injected-card-box .injected-focus-item");
    if (key === "BACK") {
      if (state.injectedCard && state.injectedCard.allow_dismiss !== false) {
        dismissInjectedCard();
      }
      return;
    }
    if (key === "LEFT" && state.injectedFocusIdx > 0) {
      state.injectedFocusIdx--;
      updateInjectedFocus();
    } else if (key === "RIGHT" && state.injectedFocusIdx < items.length - 1) {
      state.injectedFocusIdx++;
      updateInjectedFocus();
    } else if (key === "CENTER") {
      if (items[state.injectedFocusIdx]) {
        items[state.injectedFocusIdx].click();
      }
    }
  }

  function handleLobbyDpad(key) {
    if (key === "UP") {
      if (state.lobbyZone === "episodes") {
        if (state.selectedEpisodeIdx >= EPISODE_COLS) {
          state.selectedEpisodeIdx -= EPISODE_COLS;
        } else {
          state.lobbyZone = state.folders.length > 0 ? "folders" : "libs";
        }
      } else if (state.lobbyZone === "folders") {
        state.lobbyZone = "libs";
      }
    } else if (key === "DOWN") {
      if (state.lobbyZone === "libs") {
        state.lobbyZone = state.folders.length > 0 ? "folders" : "episodes";
      } else if (state.lobbyZone === "folders") {
        state.lobbyZone = "episodes";
      } else if (state.lobbyZone === "episodes" && state.episodes.length > 0) {
        var curRow = Math.floor(state.selectedEpisodeIdx / EPISODE_COLS);
        var maxRow = Math.floor((state.episodes.length - 1) / EPISODE_COLS);
        if (curRow < maxRow) {
          state.selectedEpisodeIdx = Math.min(state.episodes.length - 1, state.selectedEpisodeIdx + EPISODE_COLS);
        }
      }
    } else if (key === "LEFT") {
      if (state.lobbyZone === "libs" && state.selectedLibIdx > 0) {
        state.selectedLibIdx--;
      } else if (state.lobbyZone === "folders" && state.selectedFolderIdx > 0) {
        state.selectedFolderIdx--;
      } else if (state.lobbyZone === "episodes" && state.selectedEpisodeIdx > 0) {
        state.selectedEpisodeIdx--;
      }
    } else if (key === "RIGHT") {
      if (state.lobbyZone === "libs" && state.selectedLibIdx < state.libraries.length - 1) {
        state.selectedLibIdx++;
      } else if (state.lobbyZone === "folders" && state.selectedFolderIdx < state.folders.length - 1) {
        state.selectedFolderIdx++;
      } else if (state.lobbyZone === "episodes" && state.selectedEpisodeIdx < state.episodes.length - 1) {
        state.selectedEpisodeIdx++;
      }
    } else if (key === "CENTER") {
      if (state.lobbyZone === "libs" && state.libraries[state.selectedLibIdx]) {
        renderLibraries();
        loadFolders(state.libraries[state.selectedLibIdx].id);
        return;
      }
      if (state.lobbyZone === "folders" && state.folders[state.selectedFolderIdx]) {
        renderFolders();
        loadEpisodes(state.folders[state.selectedFolderIdx].id);
        return;
      }
      if (state.lobbyZone === "episodes" && state.episodes[state.selectedEpisodeIdx]) {
        startEpisode(state.episodes[state.selectedEpisodeIdx]);
        return;
      }
    }
    updateLobbyFocus();
  }

  function handleVideoDpad(key) {
    if (key === "BACK") {
      exitToLobby();
    } else if (key === "RIGHT" || key === "LEFT") {
      state.videoFocusIdx = state.videoFocusIdx === 0 ? 1 : 0;
      el("btn-skip-activity").className = "hud-btn focusable" + (state.videoFocusIdx === 0 ? " focused" : "");
      el("btn-exit-video").className = "hud-btn secondary focusable" + (state.videoFocusIdx === 1 ? " focused" : "");
    } else if (key === "CENTER") {
      if (state.videoFocusIdx === 0 && state.currentEpisode && state.currentEpisode.has_lesson) {
        stopVideoPlayback();
        enterInteractiveStage();
      } else {
        exitToLobby();
      }
    } else if (key === "PLAY_PAUSE") {
      var v = el("tv-video");
      if (v.paused) {
        var pr = v.play();
        if (pr && typeof pr.catch === "function") pr.catch(function () {});
      } else {
        v.pause();
      }
    }
  }

  function handleStageDpad(key) {
    var items = document.querySelectorAll("#stage-body .stage-focus-item");
    if (key === "BACK") {
      exitToLobby();
      return;
    }
    if (key === "LEFT" && state.stageFocusIdx > 0) {
      state.stageFocusIdx--;
      updateStageFocus();
    } else if (key === "RIGHT" && state.stageFocusIdx < items.length - 1) {
      state.stageFocusIdx++;
      updateStageFocus();
    } else if (key === "CENTER") {
      if (items[state.stageFocusIdx]) {
        items[state.stageFocusIdx].click();
      }
    }
  }

  function handleCelebrationDpad(key) {
    if (key === "BACK") {
      exitToLobby();
    } else if (key === "LEFT" || key === "RIGHT") {
      state.celebrationFocusIdx = state.celebrationFocusIdx === 0 ? 1 : 0;
      updateCelebrationFocus();
    } else if (key === "CENTER") {
      if (state.celebrationFocusIdx === 0) {
        startNextEpisode();
      } else {
        exitToLobby();
      }
    }
  }

  // Native TV bridge calls this directly on hardware D-Pad key events
  window.onNativeDpad = function (key) {
    handleDpad(key);
  };

  document.addEventListener("keydown", function (e) {
    var map = {
      ArrowUp: "UP",
      ArrowDown: "DOWN",
      ArrowLeft: "LEFT",
      ArrowRight: "RIGHT",
      Enter: "CENTER",
      " ": "CENTER",
      Escape: "BACK",
      Backspace: "BACK"
    };
    var mapped = map[e.key];
    if (mapped) {
      e.preventDefault();
      handleDpad(mapped);
    }
  });

  // Button click handlers
  el("btn-skip-activity").onclick = function () {
    stopVideoPlayback();
    enterInteractiveStage();
  };
  el("btn-exit-video").onclick = exitToLobby;
  el("btn-stage-back").onclick = exitToLobby;
  el("btn-next-episode").onclick = startNextEpisode;
  el("btn-back-lobby").onclick = exitToLobby;
  el("room-status-pill").onclick = function () {
    var dock = el("qr-dock");
    var isHidden = dock.className.indexOf("collapsed") >= 0;
    state.qrManualOverride = isHidden;
    syncQRDockVisibility();
  };

  // Boot
  loadProgress();
  initRoom();
  loadCatalog();
})();
