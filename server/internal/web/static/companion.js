/* KidsTV Companion Controller — Touch + Near-Field Mic VAD + LAN HTTP Fallback */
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

  function el(id) {
    return document.getElementById(id);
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
    node.textContent = text;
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
    bar.textContent = text;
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
      el("comp-status").textContent = "已连接电视";
      el("comp-status").className = "comp-status ok";
    };
    ws.onmessage = function (ev) {
      try {
        var msg = JSON.parse(ev.data);
        handleMessage(msg);
      } catch (e) {}
    };
    ws.onclose = function () {
      el("comp-status").textContent = "连接已断开，重连中...";
      el("comp-status").className = "comp-status";
      setTimeout(connectWS, 2000);
    };
  }

  function handleMessage(msg) {
    if (!msg || !msg.type) return;
    var p = msg.payload || {};
    if (msg.type === "room.peers") {
      el("comp-status").textContent = (p.tv_count > 0) ? "已与电视实时联动" : "房间就绪（等待电视上线）";
      el("comp-status").className = (p.tv_count > 0) ? "comp-status ok" : "comp-status";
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
        showFeedback("🌟 " + (p.message || "太棒啦！"), false);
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
              showFeedback("🎤 听到你大声读出来啦！", false);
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
          '<div class="waiting-icon">📺</div>' +
          '<h2>电视正在选课大厅</h2>' +
          '<p>在电视上打开任意一节互动课，或点下方直接开始第 1 集。</p>' +
          '<button id="btn-start-first" class="touch-btn amber giant" type="button">▶ 开始第 1 集课程</button>' +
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
        '<div class="waiting-icon">🎬</div>' +
        '<h2>正在播放动画</h2>' +
        '<p class="panel-sub">' + escapeHTML(s.lesson_title || "") + '</p>' +
        '<div class="btn-grid">' +
          '<button id="c-play" class="touch-btn primary" type="button">▶ 播放</button>' +
          '<button id="c-pause" class="touch-btn" type="button">⏸ 暂停</button>' +
          '<button id="c-replay" class="touch-btn sky" type="button">↺ 重播</button>' +
          '<button id="c-exit" class="touch-btn" type="button">↩ 返回大厅</button>' +
        '</div>' +
        '<button id="c-skip" class="touch-btn amber giant" type="button">进入互动关卡 ➔</button>';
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
        '<div class="comp-stars">★ ★ ★</div>' +
        '<h2>太棒啦！完成本课</h2>' +
        '<p class="panel-sub">已为宝贝收好小星星</p>' +
        '<button id="c-next-ep" class="touch-btn primary giant" type="button">下一集 ➔</button>' +
        '<button id="c-back-home" class="touch-btn btn-spacer" type="button">返回选课大厅</button>';
      root.appendChild(cCard);
      el("c-next-ep").onclick = function () { sendWS("player.control", { action: "next_episode" }); };
      el("c-back-home").onclick = function () { sendWS("player.control", { action: "exit" }); };
      return;
    }

    // Activity phase
    var acts = state.manifest && state.manifest.activities ? state.manifest.activities : [];
    var act = acts[s.activity_index || 0];
    if (!act) {
      root.innerHTML = '<div class="waiting-card"><div class="waiting-icon">⏳</div><h2>正在同步关卡...</h2></div>';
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
      var img = document.createElement("img");
      img.className = "comp-card-img";
      img.src = assetURL(act.image);
      img.alt = act.word;
      card.appendChild(img);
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
    btnNormal.textContent = "🔊 示范音";
    btnNormal.onclick = function () { playLocalAudio(act.audio_normal || act.audio_slow); };

    var btnSlow = document.createElement("button");
    btnSlow.type = "button";
    btnSlow.className = "touch-btn";
    btnSlow.textContent = "🐢 慢速读";
    btnSlow.onclick = function () { playLocalAudio(act.audio_slow || act.audio_normal); };

    audioRow.appendChild(btnNormal);
    audioRow.appendChild(btnSlow);
    card.appendChild(audioRow);

    if (canUseMicVAD()) {
      var vadBox = document.createElement("div");
      vadBox.className = "vad-box";
      var vadBtn = document.createElement("button");
      vadBtn.type = "button";
      vadBtn.className = "touch-btn primary";
      vadBtn.textContent = "🎙️ 开启自动收音";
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
    btnTapSpeak.className = "touch-btn amber giant";
    btnTapSpeak.textContent = "🎤 读完啦！点我过关";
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

  function renderCompInjected(root, card) {
    var box = document.createElement("div");
    box.className = "panel-card";

    var badge = document.createElement("div");
    badge.className = "comp-injected-badge";
    badge.textContent = card.title ? ("✨ " + card.title) : "✨ 互动小卡片";
    box.appendChild(badge);

    var h = document.createElement("h2");
    h.textContent = card.prompt || "";
    box.appendChild(h);

    if (card.word || card.zh) {
      var sub = document.createElement("div");
      sub.className = "comp-phonetic";
      sub.textContent = (card.word || "") + (card.word && card.zh ? " · " : "") + (card.zh || "");
      box.appendChild(sub);
    }

    var opts = card.options || [];
    if (opts.length > 0) {
      var list = document.createElement("div");
      list.className = "pick-list";
      for (var i = 0; i < opts.length; i++) {
        (function (opt) {
          var btn = document.createElement("button");
          btn.type = "button";
          btn.className = "comp-opt-row";
          if (opt.image) {
            var img = document.createElement("img");
            img.src = opt.image;
            img.alt = opt.label;
            btn.appendChild(img);
          } else if (opt.emoji) {
            var em = document.createElement("span");
            em.className = "comp-opt-emoji";
            em.textContent = opt.emoji;
            btn.appendChild(em);
          }
          var lbl = document.createElement("div");
          lbl.className = "comp-opt-label";
          lbl.textContent = opt.label;
          btn.appendChild(lbl);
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
      doneBtn.className = "touch-btn amber giant";
      doneBtn.textContent = "我完成啦 ✓";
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
      closeBtn.className = "touch-btn btn-spacer";
      closeBtn.textContent = "继续上课";
      closeBtn.onclick = function () {
        sendWS("injected.dismiss", { card_id: card.card_id });
      };
      box.appendChild(closeBtn);
    }

    root.appendChild(box);
  }

  function renderCompPick(root, act) {
    var card = document.createElement("div");
    card.className = "panel-card";

    var h = document.createElement("h2");
    h.textContent = act.prompt_text || "听一听，点一点";
    card.appendChild(h);

    var btnListen = document.createElement("button");
    btnListen.type = "button";
    btnListen.className = "touch-btn sky btn-spacer";
    btnListen.textContent = "🔊 再听一遍问题";
    btnListen.onclick = function () { playLocalAudio(act.prompt_audio); };
    card.appendChild(btnListen);

    var opts = act.options || [];
    var useRowLayout = opts.length >= 3;
    var container = document.createElement("div");
    container.className = useRowLayout ? "pick-list" : "pick-grid";

    for (var i = 0; i < opts.length; i++) {
      (function (opt) {
        var btn = document.createElement("button");
        btn.type = "button";
        btn.className = useRowLayout ? "comp-opt-row" : "comp-opt";
        if (opt.image) {
          var img = document.createElement("img");
          img.src = assetURL(opt.image);
          img.alt = opt.label;
          btn.appendChild(img);
        }
        var lbl = document.createElement("div");
        lbl.className = "comp-opt-label";
        lbl.textContent = opt.label;
        btn.appendChild(lbl);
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
    card.appendChild(container);
    root.appendChild(card);
  }

  function renderCompInjected(root, card) {
    var box = document.createElement("div");
    box.className = "panel-card";

    var badge = document.createElement("div");
    badge.className = "comp-injected-badge";
    badge.textContent = card.title ? ("✨ " + card.title) : "✨ 互动小卡片";
    box.appendChild(badge);

    var h = document.createElement("h2");
    h.textContent = card.prompt || "";
    box.appendChild(h);

    if (card.word || card.zh) {
      var sub = document.createElement("div");
      sub.className = "comp-phonetic";
      sub.textContent = (card.word || "") + (card.word && card.zh ? " · " : "") + (card.zh || "");
      box.appendChild(sub);
    }

    var opts = card.options || [];
    if (opts.length > 0) {
      var list = document.createElement("div");
      list.className = "pick-list";
      for (var i = 0; i < opts.length; i++) {
        (function (opt) {
          var btn = document.createElement("button");
          btn.type = "button";
          btn.className = "comp-opt-row";
          if (opt.image) {
            var img = document.createElement("img");
            img.src = opt.image;
            img.alt = opt.label;
            btn.appendChild(img);
          } else if (opt.emoji) {
            var em = document.createElement("span");
            em.className = "comp-opt-emoji";
            em.textContent = opt.emoji;
            btn.appendChild(em);
          }
          var lbl = document.createElement("div");
          lbl.className = "comp-opt-label";
          lbl.textContent = opt.label;
          btn.appendChild(lbl);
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
      doneBtn.className = "touch-btn amber giant";
      doneBtn.textContent = "我完成啦 ✓";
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
      closeBtn.className = "touch-btn btn-spacer";
      closeBtn.textContent = "继续上课";
      closeBtn.onclick = function () {
        sendWS("injected.dismiss", { card_id: card.card_id });
      };
      box.appendChild(closeBtn);
    }

    root.appendChild(box);
  }

  function renderCompBook(root, act, pageIdx) {
    var pages = act.pages || [];
    var page = pages[pageIdx] || pages[0];
    if (!page) return;

    var card = document.createElement("div");
    card.className = "panel-card";

    var title = document.createElement("h2");
    title.textContent = (act.title || "点读绘本") + " · " + (pageIdx + 1) + "/" + pages.length;
    card.appendChild(title);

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
          showFeedback("✨ " + hs.word, false);
        };
        canvas.appendChild(hBtn);
      })(hotspots[i]);
    }
    card.appendChild(canvas);

    var cap = document.createElement("div");
    cap.className = "book-caption";
    cap.textContent = page.text || "";
    card.appendChild(cap);

    var row = document.createElement("div");
    row.className = "btn-grid";
    var btnPrev = document.createElement("button");
    btnPrev.type = "button";
    btnPrev.className = "touch-btn";
    btnPrev.textContent = "◀ 上一页";
    btnPrev.disabled = pageIdx <= 0;
    btnPrev.onclick = function () {
      sendWS("book.turn_page", { page_index: Math.max(0, pageIdx - 1) });
    };

    var btnNext = document.createElement("button");
    btnNext.type = "button";
    btnNext.className = "touch-btn primary";
    btnNext.textContent = pageIdx >= pages.length - 1 ? "完成拿星星 ★" : "下一页 ▶";
    btnNext.onclick = function () {
      sendWS("book.turn_page", { page_index: pageIdx + 1 });
    };

    row.appendChild(btnPrev);
    row.appendChild(btnNext);
    card.appendChild(row);

    var btnRead = document.createElement("button");
    btnRead.type = "button";
    btnRead.className = "touch-btn sky btn-spacer";
    btnRead.textContent = "🔊 朗读本页";
    btnRead.onclick = function () { playLocalAudio(page.audio); };
    card.appendChild(btnRead);

    root.appendChild(card);
  }

  function renderCompInjected(root, card) {
    var box = document.createElement("div");
    box.className = "panel-card";

    var badge = document.createElement("div");
    badge.className = "comp-injected-badge";
    badge.textContent = card.title ? ("✨ " + card.title) : "✨ 互动小卡片";
    box.appendChild(badge);

    var h = document.createElement("h2");
    h.textContent = card.prompt || "";
    box.appendChild(h);

    if (card.word || card.zh) {
      var sub = document.createElement("div");
      sub.className = "comp-phonetic";
      sub.textContent = (card.word || "") + (card.word && card.zh ? " · " : "") + (card.zh || "");
      box.appendChild(sub);
    }

    var opts = card.options || [];
    if (opts.length > 0) {
      var list = document.createElement("div");
      list.className = "pick-list";
      for (var i = 0; i < opts.length; i++) {
        (function (opt) {
          var btn = document.createElement("button");
          btn.type = "button";
          btn.className = "comp-opt-row";
          if (opt.image) {
            var img = document.createElement("img");
            img.src = opt.image;
            img.alt = opt.label;
            btn.appendChild(img);
          } else if (opt.emoji) {
            var em = document.createElement("span");
            em.className = "comp-opt-emoji";
            em.textContent = opt.emoji;
            btn.appendChild(em);
          }
          var lbl = document.createElement("div");
          lbl.className = "comp-opt-label";
          lbl.textContent = opt.label;
          btn.appendChild(lbl);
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
      doneBtn.className = "touch-btn amber giant";
      doneBtn.textContent = "我完成啦 ✓";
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
      closeBtn.className = "touch-btn btn-spacer";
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
