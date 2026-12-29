package store.akang.kidstv;

import android.annotation.SuppressLint;
import android.app.Activity;
import android.content.Intent;
import android.content.SharedPreferences;
import android.graphics.Color;
import android.media.MediaPlayer;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.util.Log;
import android.view.Gravity;
import android.view.KeyEvent;
import android.view.View;
import android.view.ViewGroup;
import android.view.WindowManager;
import android.webkit.ConsoleMessage;
import android.webkit.JavascriptInterface;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceError;
import android.webkit.WebResourceRequest;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.Button;
import android.widget.EditText;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.TextView;
import android.widget.VideoView;

import org.json.JSONObject;

/**
 * KidsTV Android TV Leanback Activity.
 * Pure Java (no 64-bit native .so dependencies): runs natively on 32-bit armeabi-v7a
 * and 64-bit arm64-v8a Android TVs. Plays video natively via hardware MediaPlayer until
 * manifest video_cut_sec, then transitions seamlessly into the fullscreen WebView stage
 * while forwarding hardware D-Pad keys to JS without focus traps.
 */
public class MainActivity extends Activity {
    private static final String TAG = "KidsTV";
    private static final String PREFS_NAME = "kidstv_prefs";
    private static final String KEY_SERVER_URL = "server_url";
    private static final String KEY_ROOM_CODE = "room_code";

    private FrameLayout rootLayout;
    private WebView webView;
    private FrameLayout videoContainer;
    private VideoView videoView;
    private TextView videoHudText;
    private LinearLayout setupOverlay;
    private EditText serverInput;
    private EditText roomInput;

    private final Handler handler = new Handler(Looper.getMainLooper());
    private String serverUrl = "";
    private String roomCode = "1001";

    private boolean isVideoActive = false;
    private double currentCutSec = 0.0;
    private String currentLessonKey = "";
    private String currentTitle = "";
    private boolean cutReachedFired = false;

    private final Runnable pollVideoRunnable = new Runnable() {
        @Override
        public void run() {
            if (!isVideoActive) {
                return;
            }
            try {
                if (videoView != null && videoView.isPlaying()) {
                    double posSec = videoView.getCurrentPosition() / 1000.0;
                    updateVideoHud(posSec);
                    evalJS("window.onNativeVideoProgress && window.onNativeVideoProgress(" + posSec + ");");
                    if (currentCutSec > 0.0 && !cutReachedFired && posSec >= currentCutSec) {
                        cutReachedFired = true;
                        Log.i(TAG, "Cut point reached at " + posSec + "s (target " + currentCutSec + "s)");
                        stopNativeVideoInternal();
                        evalJS("window.onNativeVideoCutReached && window.onNativeVideoCutReached("
                                + JSONObject.quote(currentLessonKey) + ");");
                        return;
                    }
                }
            } catch (Exception e) {
                Log.w(TAG, "Video poll error", e);
            }
            handler.postDelayed(this, 200);
        }
    };

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        hideSystemUI();

        loadConfigFromIntentOrPrefs(getIntent());
        buildUI();

        if (serverUrl.isEmpty()) {
            showSetupOverlay("请输入 KidsTV 伴生服务地址 (例如 http://<nas-ip>:8097)");
        } else {
            loadTVStage();
        }
    }

    @Override
    protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        setIntent(intent);
        String prev = serverUrl;
        loadConfigFromIntentOrPrefs(intent);
        if (!serverUrl.isEmpty() && (!serverUrl.equals(prev) || intent.hasExtra("server_url"))) {
            hideSetupOverlay();
            stopNativeVideoInternal();
            loadTVStage();
        }
    }

    private void loadConfigFromIntentOrPrefs(Intent intent) {
        SharedPreferences prefs = getSharedPreferences(PREFS_NAME, MODE_PRIVATE);
        String defaultUrl = getString(R.string.default_server_url).trim();
        serverUrl = prefs.getString(KEY_SERVER_URL, defaultUrl).trim();
        roomCode = prefs.getString(KEY_ROOM_CODE, "1001").trim();

        if (intent != null) {
            String extraUrl = intent.getStringExtra("server_url");
            if (extraUrl != null && !extraUrl.trim().isEmpty()) {
                serverUrl = extraUrl.trim();
                prefs.edit().putString(KEY_SERVER_URL, serverUrl).apply();
            }
            String extraRoom = intent.getStringExtra("room_code");
            if (extraRoom != null && !extraRoom.trim().isEmpty()) {
                roomCode = extraRoom.trim();
                prefs.edit().putString(KEY_ROOM_CODE, roomCode).apply();
            }
        }
        while (serverUrl.endsWith("/")) {
            serverUrl = serverUrl.substring(0, serverUrl.length() - 1);
        }
    }

    @SuppressLint({"SetJavaScriptEnabled", "AddJavascriptInterface"})
    private void buildUI() {
        rootLayout = new FrameLayout(this);
        rootLayout.setBackgroundColor(Color.parseColor("#0B1120"));

        // Layer 1: Fullscreen WebView Stage
        webView = new WebView(this);
        webView.setBackgroundColor(Color.parseColor("#0B1120"));
        WebSettings ws = webView.getSettings();
        ws.setJavaScriptEnabled(true);
        ws.setDomStorageEnabled(true);
        ws.setMediaPlaybackRequiresUserGesture(false);
        ws.setCacheMode(WebSettings.LOAD_NO_CACHE);
        ws.setUseWideViewPort(true);
        ws.setLoadWithOverviewMode(true);
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.LOLLIPOP) {
            ws.setMixedContentMode(WebSettings.MIXED_CONTENT_ALWAYS_ALLOW);
        }
        webView.addJavascriptInterface(new KidsTVBridge(), "KidsTVNative");
        webView.setWebChromeClient(new WebChromeClient() {
            @Override
            public boolean onConsoleMessage(ConsoleMessage cm) {
                Log.d(TAG, "JS[" + cm.lineNumber() + "]: " + cm.message());
                return true;
            }
        });
        webView.setWebViewClient(new WebViewClient() {
            @Override
            public void onReceivedError(WebView view, WebResourceRequest request, WebResourceError error) {
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M && request != null && request.isForMainFrame()) {
                    Log.e(TAG, "WebView main frame load error: " + error.getDescription());
                    showSetupOverlay("无法连接伴生服务 (" + serverUrl + ")，请确认地址后重试");
                }
            }
        });
        rootLayout.addView(webView, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        // Layer 2: Hardware VideoView Overlay
        videoContainer = new FrameLayout(this);
        videoContainer.setBackgroundColor(Color.BLACK);
        videoContainer.setVisibility(View.GONE);

        videoView = new VideoView(this);
        FrameLayout.LayoutParams videoLp = new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT);
        videoLp.gravity = Gravity.CENTER;
        videoContainer.addView(videoView, videoLp);

        videoHudText = new TextView(this);
        videoHudText.setTextColor(Color.WHITE);
        videoHudText.setTextSize(16f);
        videoHudText.setPadding(24, 12, 24, 12);
        videoHudText.setBackgroundColor(Color.argb(175, 15, 23, 42));
        FrameLayout.LayoutParams hudLp = new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        hudLp.gravity = Gravity.TOP | Gravity.END;
        hudLp.setMargins(24, 24, 24, 24);
        videoContainer.addView(videoHudText, hudLp);

        videoView.setOnPreparedListener(new MediaPlayer.OnPreparedListener() {
            @Override
            public void onPrepared(MediaPlayer mp) {
                mp.start();
                handler.removeCallbacks(pollVideoRunnable);
                handler.postDelayed(pollVideoRunnable, 200);
            }
        });
        videoView.setOnCompletionListener(new MediaPlayer.OnCompletionListener() {
            @Override
            public void onCompletion(MediaPlayer mp) {
                stopNativeVideoInternal();
                evalJS("window.onNativeVideoEnded && window.onNativeVideoEnded("
                        + JSONObject.quote(currentLessonKey) + ");");
            }
        });
        videoView.setOnErrorListener(new MediaPlayer.OnErrorListener() {
            @Override
            public boolean onError(MediaPlayer mp, int what, int extra) {
                Log.e(TAG, "Hardware VideoView error what=" + what + " extra=" + extra);
                stopNativeVideoInternal();
                if (currentCutSec > 0.0) {
                    evalJS("window.onNativeVideoCutReached && window.onNativeVideoCutReached("
                            + JSONObject.quote(currentLessonKey) + ");");
                } else {
                    evalJS("window.onNativeDpad && window.onNativeDpad('BACK');");
                }
                return true;
            }
        });
        rootLayout.addView(videoContainer, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        // Layer 3: Setup Overlay (only shown if serverUrl missing/unreachable)
        setupOverlay = buildSetupOverlay();
        setupOverlay.setVisibility(View.GONE);
        rootLayout.addView(setupOverlay, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        setContentView(rootLayout);
    }

    private LinearLayout buildSetupOverlay() {
        LinearLayout panel = new LinearLayout(this);
        panel.setOrientation(LinearLayout.VERTICAL);
        panel.setGravity(Gravity.CENTER);
        panel.setBackgroundColor(Color.parseColor("#0F172A"));
        panel.setPadding(120, 60, 120, 60);

        TextView title = new TextView(this);
        title.setText("KidsTV 连接设置");
        title.setTextColor(Color.parseColor("#FACC15"));
        title.setTextSize(30f);
        panel.addView(title);

        serverInput = new EditText(this);
        serverInput.setHint("http://<nas-ip>:8097");
        serverInput.setTextColor(Color.WHITE);
        serverInput.setHintTextColor(Color.LTGRAY);
        serverInput.setSingleLine(true);
        panel.addView(serverInput);

        roomInput = new EditText(this);
        roomInput.setHint("房间号 (默认 1001)");
        roomInput.setTextColor(Color.WHITE);
        roomInput.setHintTextColor(Color.LTGRAY);
        roomInput.setSingleLine(true);
        panel.addView(roomInput);

        Button saveBtn = new Button(this);
        saveBtn.setText("保存并进入 KidsTV");
        saveBtn.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                String u = serverInput.getText().toString().trim();
                String r = roomInput.getText().toString().trim();
                if (!u.isEmpty()) {
                    serverUrl = u;
                    roomCode = r.isEmpty() ? "1001" : r;
                    getSharedPreferences(PREFS_NAME, MODE_PRIVATE).edit()
                            .putString(KEY_SERVER_URL, serverUrl)
                            .putString(KEY_ROOM_CODE, roomCode)
                            .apply();
                    hideSetupOverlay();
                    loadTVStage();
                }
            }
        });
        panel.addView(saveBtn);
        return panel;
    }

    private void showSetupOverlay(final String hint) {
        handler.post(new Runnable() {
            @Override
            public void run() {
                serverInput.setText(serverUrl);
                roomInput.setText(roomCode);
                if (hint != null) {
                    serverInput.setHint(hint);
                }
                setupOverlay.setVisibility(View.VISIBLE);
                serverInput.requestFocus();
            }
        });
    }

    private void hideSetupOverlay() {
        setupOverlay.setVisibility(View.GONE);
    }

    private void loadTVStage() {
        String url = serverUrl + "/tv?room=" + Uri.encode(roomCode);
        Log.i(TAG, "Loading TV stage: " + url);
        webView.loadUrl(url);
    }

    private void updateVideoHud(double posSec) {
        int cur = (int) Math.max(0, Math.floor(posSec));
        String clock = String.format("%02d:%02d", cur / 60, cur % 60);
        if (currentCutSec > 0.0) {
            int cut = (int) Math.floor(currentCutSec);
            String cutClock = String.format("%02d:%02d", cut / 60, cut % 60);
            videoHudText.setText(currentTitle + "  " + clock + " / " + cutClock + "  [→ 跳过进互动]");
        } else {
            videoHudText.setText(currentTitle + "  " + clock);
        }
    }

    private void stopNativeVideoInternal() {
        isVideoActive = false;
        handler.removeCallbacks(pollVideoRunnable);
        try {
            if (videoView != null) {
                videoView.stopPlayback();
            }
        } catch (Exception ignored) {
        }
        if (videoContainer != null) {
            videoContainer.setVisibility(View.GONE);
        }
    }

    private void evalJS(final String script) {
        handler.post(new Runnable() {
            @Override
            public void run() {
                if (webView != null) {
                    webView.evaluateJavascript(script, null);
                }
            }
        });
    }

    @Override
    public boolean dispatchKeyEvent(KeyEvent event) {
        if (setupOverlay != null && setupOverlay.getVisibility() == View.VISIBLE) {
            return super.dispatchKeyEvent(event);
        }
        int code = event.getKeyCode();
        if (event.getAction() == KeyEvent.ACTION_DOWN) {
            if (code == KeyEvent.KEYCODE_MENU) {
                stopNativeVideoInternal();
                showSetupOverlay(null);
                return true;
            }
            if (isVideoActive) {
                if (code == KeyEvent.KEYCODE_BACK) {
                    stopNativeVideoInternal();
                    evalJS("window.onNativeDpad && window.onNativeDpad('BACK');");
                    return true;
                }
                if (code == KeyEvent.KEYCODE_DPAD_CENTER || code == KeyEvent.KEYCODE_ENTER
                        || code == KeyEvent.KEYCODE_MEDIA_PLAY_PAUSE) {
                    if (videoView.isPlaying()) {
                        videoView.pause();
                    } else {
                        videoView.start();
                    }
                    return true;
                }
                if (code == KeyEvent.KEYCODE_DPAD_RIGHT && currentCutSec > 0.0) {
                    cutReachedFired = true;
                    stopNativeVideoInternal();
                    evalJS("window.onNativeVideoCutReached && window.onNativeVideoCutReached("
                            + JSONObject.quote(currentLessonKey) + ");");
                    return true;
                }
                return true;
            }

            String mapped = mapDpadKey(code);
            if (mapped != null) {
                evalJS("window.onNativeDpad && window.onNativeDpad('" + mapped + "');");
                return true;
            }
        } else if (event.getAction() == KeyEvent.ACTION_UP) {
            if (mapDpadKey(code) != null) {
                return true;
            }
        }
        return super.dispatchKeyEvent(event);
    }

    private String mapDpadKey(int keyCode) {
        switch (keyCode) {
            case KeyEvent.KEYCODE_DPAD_UP:
                return "UP";
            case KeyEvent.KEYCODE_DPAD_DOWN:
                return "DOWN";
            case KeyEvent.KEYCODE_DPAD_LEFT:
                return "LEFT";
            case KeyEvent.KEYCODE_DPAD_RIGHT:
                return "RIGHT";
            case KeyEvent.KEYCODE_DPAD_CENTER:
            case KeyEvent.KEYCODE_ENTER:
                return "CENTER";
            case KeyEvent.KEYCODE_BACK:
                return "BACK";
            case KeyEvent.KEYCODE_MEDIA_PLAY_PAUSE:
                return "PLAY_PAUSE";
            default:
                return null;
        }
    }

    private void hideSystemUI() {
        View decor = getWindow().getDecorView();
        decor.setSystemUiVisibility(
                View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY
                        | View.SYSTEM_UI_FLAG_FULLSCREEN
                        | View.SYSTEM_UI_FLAG_HIDE_NAVIGATION
                        | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN
                        | View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION
                        | View.SYSTEM_UI_FLAG_LAYOUT_STABLE);
    }

    @Override
    protected void onPause() {
        super.onPause();
        if (isVideoActive && videoView != null && videoView.isPlaying()) {
            videoView.pause();
        }
    }

    @Override
    protected void onDestroy() {
        stopNativeVideoInternal();
        if (webView != null) {
            webView.destroy();
        }
        super.onDestroy();
    }

    /**
     * JavaScript bridge exposed as window.KidsTVNative inside the TV WebView.
     */
    private final class KidsTVBridge {
        @JavascriptInterface
        public String getConfig() {
            try {
                JSONObject obj = new JSONObject();
                obj.put("server_url", serverUrl);
                obj.put("room", roomCode);
                obj.put("platform", "android-tv");
                return obj.toString();
            } catch (Exception e) {
                return "{}";
            }
        }

        @JavascriptInterface
        public void playVideo(final String streamUrl, final double cutSec, final String lessonKey, final String title) {
            handler.post(new Runnable() {
                @Override
                public void run() {
                    currentCutSec = cutSec;
                    currentLessonKey = lessonKey != null ? lessonKey : "";
                    currentTitle = title != null ? title : "";
                    cutReachedFired = false;
                    isVideoActive = true;

                    String resolved = streamUrl;
                    if (resolved != null && resolved.startsWith("/")) {
                        resolved = serverUrl + resolved;
                    }
                    Log.i(TAG, "Native playVideo url=" + resolved + " cutSec=" + cutSec);
                    updateVideoHud(0);
                    videoContainer.setVisibility(View.VISIBLE);
                    videoView.setVideoURI(Uri.parse(resolved));
                    videoView.requestFocus();
                    videoView.start();
                }
            });
        }

        @JavascriptInterface
        public void pauseVideo() {
            handler.post(new Runnable() {
                @Override
                public void run() {
                    if (isVideoActive && videoView != null && videoView.isPlaying()) {
                        videoView.pause();
                    }
                }
            });
        }

        @JavascriptInterface
        public void resumeVideo() {
            handler.post(new Runnable() {
                @Override
                public void run() {
                    if (isVideoActive && videoView != null) {
                        videoView.start();
                    }
                }
            });
        }

        @JavascriptInterface
        public void seekVideo(final double sec) {
            handler.post(new Runnable() {
                @Override
                public void run() {
                    if (isVideoActive && videoView != null) {
                        videoView.seekTo((int) Math.max(0, sec * 1000.0));
                    }
                }
            });
        }

        @JavascriptInterface
        public void stopVideo() {
            handler.post(new Runnable() {
                @Override
                public void run() {
                    stopNativeVideoInternal();
                }
            });
        }
    }
}
