/* KidsTV TV Stage Controller — Strict ES2019 / Chromium 83 Compatible */
(function () {
  "use strict";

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
    toast.textContent = text;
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
    if (tone === "praise") cls += " praise";
    else if (tone === "guide") cls += " guide";
    bar.textContent = text;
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
    badge.textContent = card.title ? ("✨ " + card.title) : "✨ 互动小卡片";
    box.appendChild(badge);

    var prompt = document.createElement("div");
    prompt.className = "injected-prompt";
    prompt.textContent = card.prompt || "";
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
          } else if (opt.emoji) {
            var em = document.createElement("div");
            em.className = "injected-opt-emoji";
            em.textContent = opt.emoji;
            btn.appendChild(em);
          }
          var lbl = document.createElement("div");
          lbl.className = "injected-opt-label";
          lbl.textContent = opt.label;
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
      btnDone.className = "stage-btn primary injected-focus-item";
      btnDone.textContent = "我完成啦 ✓";
      btnDone.onclick = function () {
        handleInjectedAnswer("done", "tv", Date.now() - state.injectedShownAt);
      };
      actsRow.appendChild(btnDone);
    }
    if (card.allow_dismiss !== false) {
      var btnClose = document.createElement("button");
      btnClose.type = "button";
      btnClose.className = "stage-btn injected-focus-item";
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
      showAgentHint("🌟 太棒啦！回答正确", "praise", 2000, "");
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
      showAgentHint("再试一次哦 ~", "guide", 2200, "");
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
    if (viewId === "view-video") {
      topBar.className = "top-bar hidden";
    } else {
      topBar.className = "top-bar";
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
      // Automatically collapse QR dock when a phone connects so child gets full uncluttered stage
      state.qrManualOverride = null;
    } else if (prevCount > 0 && state.companionCount === 0) {
      state.qrManualOverride = null;
    }

    var pill = el("room-status-pill");
    var dockLabel = el("qr-dock-label");
    var dockHint = el("qr-dock-hint");
    if (state.companionCount > 0) {
      pill.textContent = "📱 房间 " + state.roomCode + " · 已联动";
      pill.className = "pill room-status-pill connected";
      dockLabel.textContent = "手机已联动 (" + state.companionCount + ")";
      dockHint.textContent = "手机已连上点读板 · 再次点击右上角可收起二维码";
    } else {
      pill.textContent = "房间 " + state.roomCode + " · 遥控模式";
      pill.className = "pill room-status-pill";
      dockLabel.textContent = "手机扫码点读";
      dockHint.textContent = "手机扫右侧二维码即可联动点读 · 也可直接用电视遥控器学习";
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
        // Fallback: load manifest directly by lesson_key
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
        el("mode-subtitle").textContent = "等待连接课程服务";
        return;
      }
      state.libraries = data.libraries || [];
      el("mode-subtitle").textContent = data.mode === "jellyfin" ? "护眼互动英语课堂" : "互动英语演示课堂";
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
      renderEpisodes();
      updateLobbyFocus();
    });
  }

  function renderLibraries() {
    var box = el("lib-list");
    box.innerHTML = "";
    for (var i = 0; i < state.libraries.length; i++) {
      (function (idx, lib) {
        var btn = document.createElement("button");
        btn.type = "button";
        btn.className = "tab-chip" + (idx === state.selectedLibIdx ? " selected" : "");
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
        btn.className = "tab-chip" + (idx === state.selectedFolderIdx ? " selected" : "");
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

        if (ep.stars > 0) {
          var st = document.createElement("div");
          st.className = "ep-stars";
          var sTxt = "";
          for (var s = 0; s < ep.stars; s++) sTxt += "★";
          st.textContent = sTxt;
          thumb.appendChild(st);
        }

        var info = document.createElement("div");
        info.className = "ep-info";
        var title = document.createElement("div");
        title.className = "ep-title";
        title.textContent = ep.title || ep.name;

        var meta = document.createElement("div");
        meta.className = "ep-meta";
        var dot = document.createElement("span");
        dot.className = "ep-dot " + (ep.has_lesson ? "interactive" : "video-only");
        var metaText = document.createElement("span");
        if (ep.has_lesson) {
          var animMins = Math.max(1, Math.round((ep.video_cut_sec || ep.duration_sec || 60) / 60));
          metaText.textContent = "互动课 · 动画约 " + animMins + " 分钟";
        } else {
          var mins = Math.max(1, Math.round((ep.duration_sec || 60) / 60));
          metaText.textContent = "视频 · 约 " + mins + " 分钟";
        }
        meta.appendChild(dot);
        meta.appendChild(metaText);

        info.appendChild(title);
        info.appendChild(meta);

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
    var all = document.querySelectorAll("#view-lobby .focused");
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

  function renderStepDots() {
    var dots = el("stage-step-dots");
    dots.innerHTML = "";
    var acts = state.currentManifest ? state.currentManifest.activities : [];
    for (var i = 0; i < acts.length; i++) {
      var d = document.createElement("div");
      d.className = "step-dot" + (i < state.activityIdx ? " done" : i === state.activityIdx ? " active" : "");
      dots.appendChild(d);
    }
  }

  function renderCurrentActivity() {
    clearAutoTimer();
    var acts = state.currentManifest ? state.currentManifest.activities : [];
    if (state.activityIdx >= acts.length) {
      completeLessonAndCelebrate(true);
      return;
    }
    renderStepDots();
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

    var prompt = document.createElement("div");
    prompt.className = "speak-prompt";
    prompt.textContent = "跟我一起读";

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
    badge.textContent = "🎤";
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
    btnSay.className = "stage-btn primary stage-focus-item";
    btnSay.textContent = "我读完啦 ✓";
    btnSay.onclick = function () { handleSpeakSuccess("tv_dpad"); };

    var btnReplay = document.createElement("button");
    btnReplay.type = "button";
    btnReplay.className = "stage-btn stage-focus-item";
    btnReplay.textContent = "🔊 再听一遍";
    btnReplay.onclick = function () { playStageAudio(act.audio_normal || act.audio_slow); };

    var btnSlow = document.createElement("button");
    btnSlow.type = "button";
    btnSlow.className = "stage-btn stage-focus-item";
    btnSlow.textContent = "🐢 慢速读";
    btnSlow.onclick = function () { playStageAudio(act.audio_slow || act.audio_normal); };

    actions.appendChild(btnSay);
    actions.appendChild(btnReplay);
    actions.appendChild(btnSlow);

    info.appendChild(prompt);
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
    showToast("🌟 读得真棒！", true);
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
      replayBtn.textContent = "🔊 再听一遍";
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
        if (opt.image) {
          var img = document.createElement("img");
          img.src = assetURL(opt.image);
          img.alt = opt.label;
          card.appendChild(img);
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
      showToast("🎉 答对啦！", true);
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

    var img = document.createElement("img");
    img.src = assetURL(page.image);
    img.alt = page.text || ("Page " + (state.bookPageIdx + 1));
    frame.appendChild(img);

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
      frame.appendChild(ring);
    }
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
    btnPrev.className = "stage-btn" + (hasPrev ? " stage-focus-item" : "");
    btnPrev.textContent = "◀ 上一页";
    btnPrev.disabled = !hasPrev;
    btnPrev.onclick = function () {
      if (state.bookPageIdx > 0) turnBookPage(state.bookPageIdx - 1);
    };

    var btnRead = document.createElement("button");
    btnRead.type = "button";
    btnRead.className = "stage-btn stage-focus-item";
    btnRead.textContent = "🔊 朗读本页";
    btnRead.onclick = function () {
      playStageAudio(page.audio);
    };

    var btnNext = document.createElement("button");
    btnNext.type = "button";
    btnNext.className = "stage-btn primary stage-focus-item";
    btnNext.textContent = isLast ? "完成拿星星 ★" : "下一页 ➔";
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

    // Focus the primary "下一页" button by default for effortless single-key page turns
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
    showToast("✨ " + word, true);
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

  // ---- Calm Celebration & Progress Reporting ----
  function renderCelebrationStars(stars) {
    clearStarTimers();
    var box = el("celebration-stars");
    box.innerHTML = "";
    var count = Math.max(1, Math.min(5, stars || 3));
    for (var i = 0; i < count; i++) {
      var sp = document.createElement("span");
      sp.className = "cel-star";
      sp.textContent = "★";
      box.appendChild(sp);
      (function (node, delay) {
        var t = setTimeout(function () {
          node.className = "cel-star lit";
        }, delay);
        state.starTimers.push(t);
      })(sp, 80 + i * 130);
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
    el("celebration-sticker").textContent = "🏅 本课小星星贴纸已收藏";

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
        if (state.selectedEpisodeIdx >= 5) {
          state.selectedEpisodeIdx -= 5;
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
      } else if (state.lobbyZone === "episodes" && state.selectedEpisodeIdx + 5 < state.episodes.length) {
        state.selectedEpisodeIdx += 5;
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
