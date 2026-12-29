/* KidsTV Companion Controller — Touch-First Tactile Block UI, Strict ES2019 Safe */
(function () {
  "use strict";

  var state = {
    roomCode: "1001",
    ws: null,
    tvState: null,
    injectedCard: null,
    stageShownAt: 0,
    manifestKey: "",
    manifest: null,
    assetBase: "",
    micActive: false,
    micStream: null,
    micCtx: null,
    micRaf: null,
    feedbackTimer: null,
    hintTimer: null
  };

  /* ---- Unified Rounded Inline SVG Icons (Zero System Emoji) ---- */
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
    if (name === "play") {
      return head + '<polygon points="7,4.5 20,12 7,19.5" fill="currentColor" stroke="currentColor" stroke-width="2" stroke-linejoin="round"/></svg>';
    }
    if (name === "pause") {
      return head + '<rect x="6" y="4.5" width="4" height="15" rx="1.5" fill="currentColor" stroke="none"/><rect x="14" y="4.5" width="4" height="15" rx="1.5" fill="currentColor" stroke="none"/></svg>';
    }
    if (name === "replay") {
      return head + '<path d="M3.5 12a8.5 8.5 0 1 0 2.5-6"/><path d="M3.5 4.5v5h5"/></svg>';
    }
    if (name === "home") {
      return head + '<path d="M4 11.5L12 4.5l8 7"/><path d="M6.5 10.5V19.5h11V10.5"/></svg>';
    }
    if (name === "arrowLeft") {
      return head + '<path d="M15 18l-6-6 6-6" stroke-width="2.8"/></svg>';
    }
    if (name === "arrowRight") {
      return head + '<path d="M9 6l6 6-6 6" stroke-width="2.8"/></svg>';
    }
    if (name === "spark") {
      return '<svg' + cls + ' viewBox="0 0 24 24" width="' + s + '" height="' + s + '" aria-hidden="true"><path d="M12 2.2l2.3 6.2 6.2 2.3-6.2 2.3-2.3 6.2-2.3-6.2-6.2-2.3 6.2-2.3L12 2.2z" fill="#FFC800" stroke="#DF9F00" stroke-width="1.5" stroke-linejoin="round"/></svg>';
    }
    if (name === "starWhite") {
      return '<svg' + cls + ' viewBox="0 0 24 24" width="' + s + '" height="' + s + '" aria-hidden="true"><path d="M12 2.4l2.75 5.57 6.15.9-4.45 4.34 1.05 6.12L12 16.44l-5.5 2.89 1.05-6.12L3.1 8.87l6.15-.9L12 2.4z" fill="#FFFFFF" stroke="#FFFFFF" stroke-width="1.2" stroke-linejoin="round"/></svg>';
    }
    if (name === "starBig") {
      return '<svg' + cls + ' viewBox="0 0 64 64" width="' + s + '" height="' + s + '" aria-hidden="true"><path d="M32 6l7.6 15.4 17 2.5-12.3 12 2.9 16.9L32 44.8l-15.2 8 2.9-16.9-12.3-12 17-2.5L32 6z" fill="#FFC800" stroke="#DF9F00" stroke-width="3.2" stroke-linejoin="round"/><path d="M32 13.5l4.6 9.3 10.2 1.5-7.4 7.2 1.7 10.1L32 36.8" fill="none" stroke="#FFE680" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round"/></svg>';
    }
    if (name === "medal") {
      return '<svg' + cls + ' viewBox="0 0 24 24" width="' + s + '" height="' + s + '" fill="none" stroke="#C87E00" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="9.5" r="5.5" fill="#FFC800" stroke="#DF9F00"/><path d="M8.5 14.2L7 21l5-2.5L17 21l-1.5-6.8" fill="#FF8A2B" stroke="#D96814"/></svg>';
    }
    if (name === "tvBuddy") {
      return '<svg viewBox="0 0 64 64" width="' + s + '" height="' + s + '" aria-hidden="true"><path d="M23 16L17 9" stroke="#FF8A2B" stroke-width="3.6" stroke-linecap="round"/><circle cx="16.5" cy="8.5" r="3" fill="#FFC800"/><path d="M41 16L47 9" stroke="#FF8A2B" stroke-width="3.6" stroke-linecap="round"/><circle cx="47.5" cy="8.5" r="3" fill="#4CC32E"/><rect x="8" y="16" width="48" height="40" rx="14" fill="#D96814"/><rect x="8" y="14" width="48" height="37" rx="14" fill="#FF8A2B"/><rect x="14.5" y="20" width="35" height="25" rx="8" fill="#FFFDF8"/><circle cx="25.5" cy="30.5" r="2.8" fill="#231F20"/><circle cx="38.5" cy="30.5" r="2.8" fill="#231F20"/><path d="M28 36c1.8 2.2 6.2 2.2 8 0" fill="none" stroke="#231F20" stroke-width="2.6" stroke-linecap="round"/></svg>';
    }
    if (name === "videoPlay") {
      return '<svg viewBox="0 0 64 64" width="' + s + '" height="' + s + '" aria-hidden="true"><rect x="8" y="14" width="48" height="36" rx="12" fill="#28A7F2" stroke="#1784C7" stroke-width="3"/><polygon points="27,23 44,32 27,41" fill="#FFFFFF" stroke="#FFFFFF" stroke-width="2" stroke-linejoin="round"/></svg>';
    }
    return "";
  }

  function storybookOptionSVG(opt) {
    var key = String((opt && (opt.id || opt.label)) || "").toLowerCase().trim();
    var em = String((opt && opt.emoji) || "").trim();
    if (key.indexOf("moon") >= 0 || em === "\uD83C\uDF19" || em === "\uD83C\uDF1B" || em === "\uD83C\uDF1C") {
      return {
        bg: "#EEF1FE",
        border: "#D8DFFA",
        svg: '<svg viewBox="0 0 64 64" width="42" height="42" aria-hidden="true"><path d="M40.5 14.5A18.5 18.5 0 1 0 49.5 44a14.5 14.5 0 0 1-9-29.5z" fill="#FFC800" stroke="#DF9F00" stroke-width="2.8" stroke-linejoin="round"/><circle cx="46" cy="22" r="2.4" fill="#FFC800"/></svg>'
      };
    }
    if (key.indexOf("sun") >= 0 || em === "\u2600\uFE0F" || em === "\u2600") {
      return {
        bg: "#FFF5D6",
        border: "#F9DE96",
        svg: '<svg viewBox="0 0 64 64" width="42" height="42" aria-hidden="true"><g stroke="#FF8A2B" stroke-width="4.2" stroke-linecap="round"><line x1="32" y1="8" x2="32" y2="14"/><line x1="32" y1="50" x2="32" y2="56"/><line x1="8" y1="32" x2="14" y2="32"/><line x1="50" y1="32" x2="56" y2="32"/><line x1="15" y1="15" x2="19.5" y2="19.5"/><line x1="44.5" y1="44.5" x2="49" y2="49"/><line x1="49" y1="15" x2="44.5" y2="19.5"/><line x1="19.5" y1="44.5" x2="15" y2="49"/></g><circle cx="32" cy="32" r="13.5" fill="#FFC800" stroke="#E59E00" stroke-width="2.6"/></svg>'
      };
    }
    if (key.indexOf("star") >= 0 || em === "\u2B50" || em === "\uD83C\uDF1F") {
      return {
        bg: "#FFF9DB",
        border: "#F5DC7A",
        svg: '<svg viewBox="0 0 64 64" width="42" height="42" aria-hidden="true"><path d="M32 9l6.8 13.8 15.2 2.2-11 10.7 2.6 15.1L32 43.7l-13.6 7.1 2.6-15.1-11-10.7 15.2-2.2L32 9z" fill="#FFC800" stroke="#DF9F00" stroke-width="2.8" stroke-linejoin="round"/></svg>'
      };
    }
    return null;
  }

  function cleanChildText(text) {
    return String(text || "").replace(/[\u2728\uD83C-\uDBFF\uDC00-\uDFFF\u2600-\u27BF]/g, "").trim();
  }

  function friendlyChallengeBadge(card) {
    var raw = cleanChildText(card && card.title);
    var hasOpts = card && card.options && card.options.length > 0;
    if (!raw || /ai|agent|card_|bot|llm|mcp/i.test(raw)) {
      return hasOpts ? "来找一找" : "小挑战";
    }
    return raw;
  }

  function el(id) {
    return document.getElementById(id);
  }

  function setStatus(text, ok) {
    var box = el("comp-status");
    var txt = el("comp-status-text");
    if (txt) txt.textContent = text;
    if (box) box.className = ok ? "comp-status ok" : "comp-status";
  }

  function extractRoomCode() {
    var parts = window.location.pathname.split("/");
    for (var i = parts.length - 1; i >= 0; i--) {
      if (parts[i]) return parts[i];
    }
    return "1001";
  }

  function playLocalAudio(rel) {
    if (!rel) return;
    var src = rel.indexOf("http") === 0 || rel.indexOf("/") === 0 ? rel : state.assetBase + rel;
    var audio = el("comp-audio");
    try {
      audio.pause();
      audio.src = src;
      var p = audio.play();
      if (p && typeof p.catch === "function") p.catch(function () {});
    } catch (e) {}
  }

  function assetURL(rel) {
    if (!rel) return "";
    return rel.indexOf("http") === 0 || rel.indexOf("/") === 0 ? rel : state.assetBase + rel;
  }

  function showFeedback(text, isWarn) {
    var node = el("comp-feedback");
    var clean = cleanChildText(text) || String(text);
    node.innerHTML = svgIcon(isWarn ? "spark" : "starWhite", 18) + "<span>" + escapeHTML(clean) + "</span>";
    node.className = "comp-feedback" + (isWarn ? " warn" : "");
    if (state.feedbackTimer) clearTimeout(state.feedbackTimer);
    state.feedbackTimer = setTimeout(function () {
      node.className = "comp-feedback hidden";
    }, 1500);
  }

  function showCompHint(text, tone, durationMs, audioUrl) {
    var bar = el("comp-hint-bar");
    if (!bar || !text) return;
    var cls = "comp-hint-bar";
    if (tone === "praise") cls += " praise";
    else if (tone === "guide") cls += " guide";
    bar.innerHTML = svgIcon("spark", 18) + "<span>" + escapeHTML(cleanChildText(text) || text) + "</span>";
    bar.className = cls;
    if (audioUrl && audioUrl.indexOf("/") === 0) {
      playLocalAudio(audioUrl);
    }
    if (state.hintTimer) clearTimeout(state.hintTimer);
    var ms = durationMs && durationMs >= 1500 ? durationMs : 4500;
    state.hintTimer = setTimeout(function () {
      bar.className = "comp-hint-bar hidden";
    }, ms);
  }

  function sendWS(type, payload) {
    if (!state.ws || state.ws.readyState !== 1) return;
    state.ws.send(JSON.stringify({
      type: type,
      sender: "companion",
      ts: Date.now(),
      payload: payload || {}
    }));
  }

  function connectWS() {
    var proto = window.location.protocol === "https:" ? "wss:" : "ws:";
    var url = proto + "//" + window.location.host + "/ws/room/" + encodeURIComponent(state.roomCode) + "?role=companion";
    var ws = new WebSocket(url);
    state.ws = ws;
    ws.onopen = function () {
      setStatus("已连接电视", true);
    };
    ws.onmessage = function (ev) {
      try {
        var msg = JSON.parse(ev.data);
        handleMessage(msg);
      } catch (e) {}
    };
    ws.onclose = function () {
      setStatus("连接已断开，重连中...", false);
      setTimeout(connectWS, 2000);
    };
  }

  function handleMessage(msg) {
    if (!msg || !msg.type) return;
    var p = msg.payload || {};
    if (msg.type === "room.peers") {
      if (p.tv_count > 0) {
        setStatus("已与电视实时联动", true);
      } else {
        setStatus("房间就绪，等待电视上线", false);
      }
      return;
    }
    if (msg.type === "room.control") {
      state.injectedCard = p.injected_card || null;
      renderStage();
      return;
    }
    if (msg.type === "agent.command") {
      if (p.command === "speak_hint") {
        showCompHint(p.text || "", p.tone || "encourage", p.duration_ms || 4500, p.audio_url || "");
      } else if (p.command === "inject_card" && p.card) {
        state.injectedCard = p.card;
        renderStage();
      } else if (p.command === "release_control") {
        state.injectedCard = null;
        renderStage();
      }
      return;
    }
    if (msg.type === "state.sync") {
      state.tvState = p;
      if (p.manifest_url && p.lesson_key && p.lesson_key !== state.manifestKey) {
        fetch(p.manifest_url)
          .then(function (r) { return r.json(); })
          .then(function (data) {
            state.manifestKey = p.lesson_key;
            state.manifest = data.manifest || null;
            state.assetBase = data.asset_base || "";
            renderStage();
          })
          .catch(function () { renderStage(); });
      } else {
        renderStage();
      }
      return;
    }
    if (msg.type === "stage.feedback") {
      if (p.kind === "wrong") {
        showFeedback(p.message || "再听一次试试哦", true);
      } else {
        showFeedback(p.message || "太棒啦！", false);
      }
    }
  }

  function stopMic() {
    state.micActive = false;
    if (state.micRaf) {
      window.cancelAnimationFrame(state.micRaf);
      state.micRaf = null;
    }
    if (state.micStream) {
      var tracks = state.micStream.getTracks();
      for (var i = 0; i < tracks.length; i++) tracks[i].stop();
      state.micStream = null;
    }
    if (state.micCtx) {
      try { state.micCtx.close(); } catch (e) {}
      state.micCtx = null;
    }
  }

  function canUseMicVAD() {
    return !!(navigator.mediaDevices && typeof navigator.mediaDevices.getUserMedia === "function" && window.isSecureContext);
  }

  function startMicVAD(activityId, meterEl) {
    stopMic();
    if (!canUseMicVAD()) {
      showFeedback("请直接点下方大按钮完成跟读", true);
      return;
    }
    navigator.mediaDevices.getUserMedia({ audio: true })
      .then(function (stream) {
        state.micStream = stream;
        state.micActive = true;
        var AudioCtx = window.AudioContext || window.webkitAudioContext;
        var ctx = new AudioCtx();
        state.micCtx = ctx;
        var src = ctx.createMediaStreamSource(stream);
        var analyser = ctx.createAnalyser();
        analyser.fftSize = 512;
        src.connect(analyser);
        var buf = new Uint8Array(analyser.fftSize);
        var loudFrames = 0;

        function sample() {
          if (!state.micActive) return;
          analyser.getByteTimeDomainData(buf);
          var sum = 0;
          for (var i = 0; i < buf.length; i++) {
            var v = (buf[i] - 128) / 128;
            sum += v * v;
          }
          var rms = Math.sqrt(sum / buf.length);
          var pct = Math.min(100, Math.round(rms * 350));
          if (meterEl) meterEl.style.width = pct + "%";
          if (rms > 0.08) {
            loudFrames++;
            if (loudFrames >= 8) {
              stopMic();
              sendWS("activity.speak_detected", {
                activity_id: activityId,
                level: Number(rms.toFixed(3)),
                source: "mic_vad"
              });
              showFeedback("听到你大声读出来啦！", false);
              return;
            }
          } else {
            loudFrames = Math.max(0, loudFrames - 1);
          }
          state.micRaf = window.requestAnimationFrame(sample);
        }
        sample();
      })
      .catch(function () {
        showFeedback("麦克风未授权，请用下方按钮触发", true);
      });
  }

  function renderStage() {
    stopMic();
    state.stageShownAt = Date.now();
    var root = el("comp-stage");
    root.innerHTML = "";
    if (state.injectedCard) {
      renderCompInjected(root, state.injectedCard);
      return;
    }
    var s = state.tvState;
    if (!s || s.phase === "browsing") {
      root.innerHTML =
        '<div class="waiting-card">' +
          '<div class="hero-medallion">' + svgIcon("tvBuddy", 60) + '</div>' +
          '<h2>电视正在选课大厅</h2>' +
          '<p>在电视上打开任意一节互动课，或点下方直接开始第 1 集。</p>' +
          '<button id="btn-start-first" class="touch-btn orange giant" type="button">' +
            svgIcon("play", 22, "btn-svg") + '<span>开始第 1 集课程</span>' +
          '</button>' +
        '</div>';
      var b = el("btn-start-first");
      if (b) {
        b.onclick = function () {
          sendWS("player.control", { action: "select_episode", index: 0 });
        };
      }
      return;
    }

    if (s.phase === "playing_video") {
      var card = document.createElement("div");
      card.className = "panel-card";
      card.innerHTML =
        '<div class="hero-medallion sky-bg">' + svgIcon("videoPlay", 56) + '</div>' +
        '<h2>正在播放动画</h2>' +
        '<p class="panel-sub">' + escapeHTML(s.lesson_title || "") + '</p>' +
        '<div class="btn-grid">' +
          '<button id="c-play" class="touch-btn green" type="button">' + svgIcon("play", 20, "btn-svg") + '<span>播放</span></button>' +
          '<button id="c-pause" class="touch-btn neutral" type="button">' + svgIcon("pause", 20, "btn-svg") + '<span>暂停</span></button>' +
          '<button id="c-replay" class="touch-btn sky" type="button">' + svgIcon("replay", 20, "btn-svg") + '<span>重播</span></button>' +
          '<button id="c-exit" class="touch-btn neutral" type="button">' + svgIcon("home", 20, "btn-svg") + '<span>返回选课</span></button>' +
        '</div>' +
        '<button id="c-skip" class="touch-btn orange giant" type="button"><span>进入互动关卡</span>' + svgIcon("arrowRight", 22, "btn-svg btn-svg-right") + '</button>';
      root.appendChild(card);
      el("c-play").onclick = function () { sendWS("player.control", { action: "play" }); };
      el("c-pause").onclick = function () { sendWS("player.control", { action: "pause" }); };
      el("c-replay").onclick = function () { sendWS("player.control", { action: "replay" }); };
      el("c-exit").onclick = function () { sendWS("player.control", { action: "exit" }); };
      el("c-skip").onclick = function () { sendWS("player.control", { action: "skip_to_activity" }); };
      return;
    }

    if (s.phase === "celebration") {
      var cCard = document.createElement("div");
      cCard.className = "panel-card";
      cCard.innerHTML =
        '<div class="comp-stars-row">' +
          '<span class="comp-star-item">' + svgIcon("starBig", 52) + '</span>' +
          '<span class="comp-star-item center">' + svgIcon("starBig", 62) + '</span>' +
          '<span class="comp-star-item">' + svgIcon("starBig", 52) + '</span>' +
        '</div>' +
        '<h2>太棒啦！完成本课</h2>' +
        '<p class="panel-sub">已为宝贝收好 3 颗小星星</p>' +
        '<div class="comp-sticker-pill">' + svgIcon("medal", 18) + '<span>本课小星星贴纸已收藏</span></div>' +
        '<button id="c-next-ep" class="touch-btn green giant" type="button"><span>下一集</span>' + svgIcon("arrowRight", 22, "btn-svg btn-svg-right") + '</button>' +
        '<button id="c-back-home" class="touch-btn neutral btn-spacer" type="button">返回选课大厅</button>';
      root.appendChild(cCard);
      el("c-next-ep").onclick = function () { sendWS("player.control", { action: "next_episode" }); };
      el("c-back-home").onclick = function () { sendWS("player.control", { action: "exit" }); };
      return;
    }

    // Activity phase
    var acts = state.manifest && state.manifest.activities ? state.manifest.activities : [];
    var act = acts[s.activity_index || 0];
    if (!act) {
      root.innerHTML = '<div class="waiting-card"><div class="hero-medallion">' + svgIcon("spark", 46) + '</div><h2>正在同步关卡...</h2></div>';
      return;
    }

    if (act.type === "speak_card") {
      renderCompSpeak(root, act);
    } else if (act.type === "listen_pick") {
      renderCompPick(root, act);
    } else if (act.type === "picture_book") {
      renderCompBook(root, act, s.book_page || 0);
    }
  }

  function renderCompSpeak(root, act) {
    var card = document.createElement("div");
    card.className = "panel-card";

    if (act.image) {
      var imgFrame = document.createElement("div");
      imgFrame.className = "comp-card-frame";
      var img = document.createElement("img");
      img.className = "comp-card-img";
      img.src = assetURL(act.image);
      img.alt = act.word;
      imgFrame.appendChild(img);
      card.appendChild(imgFrame);
    }

    var w = document.createElement("div");
    w.className = "comp-word";
    w.textContent = act.word;
    card.appendChild(w);

    if (act.zh || act.phonetic) {
      var ph = document.createElement("div");
      ph.className = "comp-phonetic";
      ph.textContent = (act.zh || "") + (act.zh && act.phonetic ? " · " : "") + (act.phonetic || "");
      card.appendChild(ph);
    }

    var audioRow = document.createElement("div");
    audioRow.className = "btn-grid";

    var btnNormal = document.createElement("button");
    btnNormal.type = "button";
    btnNormal.className = "touch-btn sky";
    btnNormal.innerHTML = svgIcon("speaker", 20, "btn-svg") + "<span>听一遍</span>";
    btnNormal.onclick = function () { playLocalAudio(act.audio_normal || act.audio_slow); };

    var btnSlow = document.createElement("button");
    btnSlow.type = "button";
    btnSlow.className = "touch-btn neutral";
    btnSlow.innerHTML = svgIcon("snail", 20, "btn-svg") + "<span>慢速听</span>";
    btnSlow.onclick = function () { playLocalAudio(act.audio_slow || act.audio_normal); };

    audioRow.appendChild(btnNormal);
    audioRow.appendChild(btnSlow);
    card.appendChild(audioRow);

    if (canUseMicVAD()) {
      var vadBox = document.createElement("div");
      vadBox.className = "vad-box";
      var vadBtn = document.createElement("button");
      vadBtn.type = "button";
      vadBtn.className = "touch-btn green";
      vadBtn.innerHTML = svgIcon("mic", 20, "btn-svg") + "<span>开启自动收音</span>";
      var meterBg = document.createElement("div");
      meterBg.className = "vad-meter-bg";
      var meterFill = document.createElement("div");
      meterFill.className = "vad-meter-fill";
      meterBg.appendChild(meterFill);
      vadBtn.onclick = function () { startMicVAD(act.id, meterFill); };
      vadBox.appendChild(vadBtn);
      vadBox.appendChild(meterBg);
      card.appendChild(vadBox);
    }

    var btnTapSpeak = document.createElement("button");
    btnTapSpeak.type = "button";
    btnTapSpeak.className = "touch-btn green giant";
    btnTapSpeak.innerHTML = svgIcon("check", 24, "btn-svg") + "<span>读完啦！点我过关</span>";
    btnTapSpeak.onclick = function () {
      sendWS("activity.speak_detected", {
        activity_id: act.id,
        level: 0.95,
        source: "tap_button"
      });
    };
    card.appendChild(btnTapSpeak);
    root.appendChild(card);
  }

  function renderCompPick(root, act) {
    var shell = document.createElement("div");
    shell.className = "pick-stage-shell";

    var headerCard = document.createElement("div");
    headerCard.className = "pick-header-card";

    var h = document.createElement("h2");
    h.textContent = act.prompt_text || "听一听，点一点";
    headerCard.appendChild(h);

    var btnListen = document.createElement("button");
    btnListen.type = "button";
    btnListen.className = "touch-btn sky";
    btnListen.innerHTML = svgIcon("speaker", 20, "btn-svg") + "<span>再听一遍问题</span>";
    btnListen.onclick = function () { playLocalAudio(act.prompt_audio); };
    headerCard.appendChild(btnListen);
    shell.appendChild(headerCard);

    var opts = act.options || [];
    var useRowLayout = opts.length >= 3;
    var container = document.createElement("div");
    container.className = useRowLayout ? "pick-list" : "pick-grid";

    for (var i = 0; i < opts.length; i++) {
      (function (opt) {
        var btn = document.createElement("button");
        btn.type = "button";
        btn.className = useRowLayout ? "comp-opt-row" : "comp-opt";
        if (useRowLayout) {
          var left = document.createElement("div");
          left.className = "comp-opt-row-left";
          if (opt.image) {
            var img = document.createElement("img");
            img.src = assetURL(opt.image);
            img.alt = opt.label;
            left.appendChild(img);
          }
          var lbl = document.createElement("div");
          lbl.className = "comp-opt-label";
          lbl.textContent = opt.label;
          left.appendChild(lbl);
          btn.appendChild(left);

          var chev = document.createElement("span");
          chev.className = "comp-opt-chevron";
          chev.innerHTML = svgIcon("arrowRight", 22);
          btn.appendChild(chev);
        } else {
          if (opt.image) {
            var gImg = document.createElement("img");
            gImg.src = assetURL(opt.image);
            gImg.alt = opt.label;
            btn.appendChild(gImg);
          }
          var gLbl = document.createElement("div");
          gLbl.className = "comp-opt-label";
          gLbl.textContent = opt.label;
          btn.appendChild(gLbl);
        }
        btn.onclick = function () {
          sendWS("activity.answer", {
            lesson_id: state.tvState ? state.tvState.lesson_key : "",
            activity_id: act.id,
            option_id: opt.id,
            latency_ms: Math.max(0, Date.now() - state.stageShownAt)
          });
        };
        container.appendChild(btn);
      })(opts[i]);
    }
    shell.appendChild(container);
    root.appendChild(shell);
  }

  function renderCompBook(root, act, pageIdx) {
    var pages = act.pages || [];
    var page = pages[pageIdx] || pages[0];
    if (!page) return;

    var card = document.createElement("div");
    card.className = "panel-card book-card";

    var topBar = document.createElement("div");
    topBar.className = "book-top-bar";
    var title = document.createElement("div");
    title.className = "book-top-title";
    title.textContent = act.title || "点读绘本";
    var pagePill = document.createElement("div");
    pagePill.className = "book-page-pill";
    pagePill.textContent = "第 " + (pageIdx + 1) + " / " + pages.length + " 页";
    topBar.appendChild(title);
    topBar.appendChild(pagePill);
    card.appendChild(topBar);

    var canvasWrap = document.createElement("div");
    canvasWrap.className = "book-canvas-wrap";

    var canvas = document.createElement("div");
    canvas.className = "book-canvas";
    var img = document.createElement("img");
    img.src = assetURL(page.image);
    img.alt = page.text || "Page";
    canvas.appendChild(img);

    var hotspots = page.hotspots || [];
    for (var i = 0; i < hotspots.length; i++) {
      (function (hs) {
        var hBtn = document.createElement("button");
        hBtn.type = "button";
        hBtn.className = "book-hotspot-btn";
        hBtn.title = hs.word;
        hBtn.style.left = Math.round(hs.x * 100) + "%";
        hBtn.style.top = Math.round(hs.y * 100) + "%";
        hBtn.style.width = Math.round(hs.w * 100) + "%";
        hBtn.style.height = Math.round(hs.h * 100) + "%";
        hBtn.onclick = function () {
          playLocalAudio(hs.audio);
          sendWS("book.tap_hotspot", {
            lesson_id: state.tvState ? state.tvState.lesson_key : "",
            activity_id: act.id,
            page_index: pageIdx,
            word: hs.word,
            audio: hs.audio || "",
            latency_ms: Math.max(0, Date.now() - state.stageShownAt)
          });
          showFeedback(hs.word, false);
        };
        canvas.appendChild(hBtn);
      })(hotspots[i]);
    }
    canvasWrap.appendChild(canvas);
    card.appendChild(canvasWrap);

    var cap = document.createElement("div");
    cap.className = "book-caption";
    cap.textContent = page.text || "";
    card.appendChild(cap);

    var isLast = pageIdx >= pages.length - 1;
    var row = document.createElement("div");
    row.className = "btn-grid";

    var btnPrev = document.createElement("button");
    btnPrev.type = "button";
    btnPrev.className = "touch-btn neutral";
    btnPrev.innerHTML = svgIcon("arrowLeft", 20, "btn-svg") + "<span>上一页</span>";
    btnPrev.disabled = pageIdx <= 0;
    btnPrev.onclick = function () {
      sendWS("book.turn_page", { page_index: Math.max(0, pageIdx - 1) });
    };

    var btnNext = document.createElement("button");
    btnNext.type = "button";
    btnNext.className = "touch-btn " + (isLast ? "green" : "orange");
    btnNext.innerHTML = isLast
      ? "<span>完成拿星星</span>" + svgIcon("starWhite", 20, "btn-svg btn-svg-right")
      : "<span>下一页</span>" + svgIcon("arrowRight", 20, "btn-svg btn-svg-right");
    btnNext.onclick = function () {
      sendWS("book.turn_page", { page_index: pageIdx + 1 });
    };

    row.appendChild(btnPrev);
    row.appendChild(btnNext);
    card.appendChild(row);

    var btnRead = document.createElement("button");
    btnRead.type = "button";
    btnRead.className = "touch-btn sky btn-spacer";
    btnRead.innerHTML = svgIcon("speaker", 20, "btn-svg") + "<span>朗读本页</span>";
    btnRead.onclick = function () { playLocalAudio(page.audio); };
    card.appendChild(btnRead);

    root.appendChild(card);
  }

  function renderCompInjected(root, card) {
    var box = document.createElement("div");
    box.className = "panel-card";

    var badge = document.createElement("div");
    badge.className = "comp-injected-badge";
    badge.innerHTML = svgIcon("spark", 16) + "<span>" + escapeHTML(friendlyChallengeBadge(card)) + "</span>";
    box.appendChild(badge);

    var h = document.createElement("h2");
    h.textContent = cleanChildText(card.prompt || "");
    box.appendChild(h);

    if (card.word || card.zh) {
      var sub = document.createElement("div");
      sub.className = "comp-injected-word-pill";
      if (card.word) {
        var wd = document.createElement("span");
        wd.className = "comp-injected-word";
        wd.textContent = card.word;
        sub.appendChild(wd);
      }
      if (card.zh) {
        var zh = document.createElement("span");
        zh.className = "comp-injected-zh";
        zh.textContent = card.zh;
        sub.appendChild(zh);
      }
      box.appendChild(sub);
    }

    var opts = card.options || [];
    if (opts.length > 0) {
      var list = document.createElement("div");
      list.className = "pick-list btn-spacer";
      for (var i = 0; i < opts.length; i++) {
        (function (opt) {
          var btn = document.createElement("button");
          btn.type = "button";
          btn.className = "comp-opt-row";
          var left = document.createElement("div");
          left.className = "comp-opt-row-left";
          if (opt.image) {
            var img = document.createElement("img");
            img.src = opt.image;
            img.alt = opt.label;
            left.appendChild(img);
          } else {
            var art = storybookOptionSVG(opt);
            var med = document.createElement("div");
            med.className = "comp-medallion";
            if (art) {
              med.style.background = art.bg;
              med.style.borderColor = art.border;
              med.innerHTML = art.svg;
            } else {
              med.textContent = (opt.label || "?").charAt(0).toUpperCase();
              med.style.color = "#D96814";
              med.style.fontWeight = "900";
              med.style.fontSize = "28px";
            }
            left.appendChild(med);
          }
          var lbl = document.createElement("div");
          lbl.className = "comp-opt-label";
          lbl.textContent = cleanChildText(opt.label) || opt.label;
          left.appendChild(lbl);
          btn.appendChild(left);

          var chev = document.createElement("span");
          chev.className = "comp-opt-chevron";
          chev.innerHTML = svgIcon("arrowRight", 22);
          btn.appendChild(chev);

          btn.onclick = function () {
            sendWS("injected.answer", {
              card_id: card.card_id,
              option_id: opt.id,
              source_device: "companion",
              latency_ms: Math.max(0, Date.now() - state.stageShownAt)
            });
          };
          list.appendChild(btn);
        })(opts[i]);
      }
      box.appendChild(list);
    } else {
      var doneBtn = document.createElement("button");
      doneBtn.type = "button";
      doneBtn.className = "touch-btn green giant";
      doneBtn.innerHTML = svgIcon("check", 22, "btn-svg") + "<span>我完成啦</span>";
      doneBtn.onclick = function () {
        sendWS("injected.answer", {
          card_id: card.card_id,
          option_id: "done",
          source_device: "companion",
          latency_ms: Math.max(0, Date.now() - state.stageShownAt)
        });
      };
      box.appendChild(doneBtn);
    }

    if (card.allow_dismiss !== false) {
      var closeBtn = document.createElement("button");
      closeBtn.type = "button";
      closeBtn.className = "touch-btn neutral btn-spacer";
      closeBtn.textContent = "继续上课";
      closeBtn.onclick = function () {
        sendWS("injected.dismiss", { card_id: card.card_id });
      };
      box.appendChild(closeBtn);
    }

    root.appendChild(box);
  }

  function escapeHTML(str) {
    return String(str)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");
  }

  state.roomCode = extractRoomCode();
  el("comp-room-chip").textContent = "房间 " + state.roomCode;
  connectWS();
})();
