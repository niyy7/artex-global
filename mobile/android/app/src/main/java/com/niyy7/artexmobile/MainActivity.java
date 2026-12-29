package com.niyy7.artexmobile;

import android.annotation.SuppressLint;
import android.content.ActivityNotFoundException;
import android.content.Intent;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.view.View;
import android.view.ViewGroup;
import android.webkit.CookieManager;
import android.webkit.SslErrorHandler;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceRequest;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.Button;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.TextView;
import android.widget.Toast;

import androidx.activity.OnBackPressedCallback;
import androidx.appcompat.app.AlertDialog;
import androidx.appcompat.app.AppCompatActivity;

public class MainActivity extends AppCompatActivity {
    private static final String SERVER_KEY = "server_url";
    private static final int PICK_FILE = 4102;

    private WebView webView;
    private ValueCallback<Uri[]> uploadCallback;
    private String serverUrl;

    private int dp(int value) {
        return (int) (value * getResources().getDisplayMetrics().density + 0.5f);
    }

    @SuppressLint("SetJavaScriptEnabled")
    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);

        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        root.setBackgroundColor(0xFF090D16);

        LinearLayout bar = new LinearLayout(this);
        bar.setGravity(android.view.Gravity.CENTER_VERTICAL);
        bar.setPadding(dp(12), 0, dp(8), 0);
        bar.setBackgroundColor(0xFF0D1728);

        TextView title = new TextView(this);
        title.setText("ARTEX");
        title.setTextColor(0xFFE6F8FF);
        title.setTextSize(17);
        title.setTypeface(null, android.graphics.Typeface.BOLD);
        bar.addView(title, new LinearLayout.LayoutParams(0, dp(48), 1));

        Button serverButton = new Button(this);
        serverButton.setText("Servidor");
        serverButton.setTextSize(12);
        serverButton.setOnClickListener(v -> showServerDialog());
        bar.addView(serverButton);

        Button reloadButton = new Button(this);
        reloadButton.setText("Atualizar");
        reloadButton.setTextSize(12);
        reloadButton.setOnClickListener(v -> {
            if (serverUrl != null) webView.loadUrl(serverUrl);
        });
        bar.addView(reloadButton);

        webView = new WebView(this);
        webView.setLayoutParams(new LinearLayout.LayoutParams(
            ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f
        ));
        root.addView(bar);
        root.addView(webView);
        setContentView(root);

        WebSettings settings = webView.getSettings();
        settings.setJavaScriptEnabled(true);
        settings.setDomStorageEnabled(true);
        settings.setDatabaseEnabled(false);
        settings.setAllowFileAccess(false);
        settings.setAllowContentAccess(true);
        settings.setJavaScriptCanOpenWindowsAutomatically(false);
        settings.setSupportMultipleWindows(false);
        settings.setMediaPlaybackRequiresUserGesture(true);
        settings.setMixedContentMode(WebSettings.MIXED_CONTENT_NEVER_ALLOW);
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) settings.setSafeBrowsingEnabled(true);

        CookieManager.getInstance().setAcceptCookie(true);
        CookieManager.getInstance().setAcceptThirdPartyCookies(webView, false);

        webView.setWebViewClient(new WebViewClient() {
            @Override
            public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) {
                Uri next = request.getUrl();
                Uri current = Uri.parse(serverUrl == null ? "" : serverUrl);
                boolean sameOrigin = current.getHost() != null
                    && current.getHost().equalsIgnoreCase(next.getHost())
                    && current.getScheme().equalsIgnoreCase(next.getScheme())
                    && effectivePort(current) == effectivePort(next);
                if (sameOrigin) return false;

                String scheme = next.getScheme();
                if ("https".equalsIgnoreCase(scheme) || "http".equalsIgnoreCase(scheme)) {
                    try {
                        startActivity(new Intent(Intent.ACTION_VIEW, next));
                    } catch (ActivityNotFoundException ignored) {
                        Toast.makeText(MainActivity.this, "Nenhum navegador disponível.", Toast.LENGTH_SHORT).show();
                    }
                }
                return true;
            }

            @Override
            public void onReceivedSslError(WebView view, SslErrorHandler handler,
                                           android.net.http.SslError error) {
                handler.cancel();
                Toast.makeText(MainActivity.this, "Certificado HTTPS inválido. Conexão bloqueada.", Toast.LENGTH_LONG).show();
            }
        });

        webView.setWebChromeClient(new WebChromeClient() {
            @Override
            public boolean onShowFileChooser(WebView view, ValueCallback<Uri[]> callback,
                                             FileChooserParams params) {
                if (uploadCallback != null) uploadCallback.onReceiveValue(null);
                uploadCallback = callback;
                Intent intent = new Intent(Intent.ACTION_GET_CONTENT);
                intent.addCategory(Intent.CATEGORY_OPENABLE);
                intent.setType("*/*");
                try {
                    startActivityForResult(Intent.createChooser(intent, "Selecionar arquivo"), PICK_FILE);
                    return true;
                } catch (ActivityNotFoundException ex) {
                    uploadCallback = null;
                    Toast.makeText(MainActivity.this, "Não foi possível abrir os arquivos.", Toast.LENGTH_SHORT).show();
                    return false;
                }
            }
        });

        getOnBackPressedDispatcher().addCallback(this, new OnBackPressedCallback(true) {
            @Override public void handleOnBackPressed() {
                if (webView.canGoBack()) webView.goBack();
                else new AlertDialog.Builder(MainActivity.this)
                    .setTitle("Sair do ARTEX?")
                    .setMessage("O servidor continuará funcionando.")
                    .setNegativeButton("Continuar", null)
                    .setPositiveButton("Sair", (dialog, which) -> finish())
                    .show();
            }
        });

        serverUrl = getPreferences(MODE_PRIVATE).getString(SERVER_KEY, null);
        if (serverUrl == null) showServerDialog();
        else webView.loadUrl(serverUrl);
    }

    private int effectivePort(Uri uri) {
        if (uri.getPort() != -1) return uri.getPort();
        return "https".equalsIgnoreCase(uri.getScheme()) ? 443 : 80;
    }

    private void showServerDialog() {
        EditText field = new EditText(this);
        field.setSingleLine(true);
        field.setHint("https://seu-servidor.example");
        field.setInputType(android.text.InputType.TYPE_CLASS_TEXT
            | android.text.InputType.TYPE_TEXT_VARIATION_URI);
        if (serverUrl != null) field.setText(serverUrl);

        LinearLayout box = new LinearLayout(this);
        box.setOrientation(LinearLayout.VERTICAL);
        int pad = dp(20);
        box.setPadding(pad, dp(8), pad, 0);
        box.addView(field);

        AlertDialog dialog = new AlertDialog.Builder(this)
            .setTitle("Conectar ao servidor ARTEX")
            .setMessage("Informe o endereço HTTPS da sua instância. HTTP só é aceito para IPs locais da sua rede.")
            .setView(box)
            .setNegativeButton(serverUrl == null ? "Cancelar" : "Fechar", null)
            .setPositiveButton("Conectar", null)
            .create();

        dialog.setOnShowListener(ignored -> dialog.getButton(AlertDialog.BUTTON_POSITIVE).setOnClickListener(v -> {
            String candidate = field.getText().toString().trim();
            if (!isAllowedServer(candidate)) {
                field.setError("Use HTTPS ou endereço HTTP local (localhost / IP privado).");
                return;
            }
            serverUrl = stripTrailingSlash(candidate);
            getPreferences(MODE_PRIVATE).edit().putString(SERVER_KEY, serverUrl).apply();
            dialog.dismiss();
            webView.loadUrl(serverUrl);
        }));
        dialog.show();
    }

    private String stripTrailingSlash(String value) {
        while (value.endsWith("/")) value = value.substring(0, value.length() - 1);
        return value;
    }

    private boolean isAllowedServer(String value) {
        Uri uri;
        try {
            uri = Uri.parse(value);
        } catch (Exception ex) {
            return false;
        }
        String scheme = uri.getScheme();
        String host = uri.getHost();
        if (host == null || uri.getUserInfo() != null || uri.getQuery() != null || uri.getFragment() != null) return false;
        if ("https".equalsIgnoreCase(scheme)) return true;
        if (!"http".equalsIgnoreCase(scheme)) return false;

        String h = host.toLowerCase();
        if (h.equals("localhost") || h.endsWith(".localhost") || h.equals("127.0.0.1")) return true;
        String[] parts = h.split("\\.");
        if (parts.length != 4) return false;
        try {
            int a = Integer.parseInt(parts[0]);
            int b = Integer.parseInt(parts[1]);
            int c = Integer.parseInt(parts[2]);
            int d = Integer.parseInt(parts[3]);
            if (a < 0 || a > 255 || b < 0 || b > 255 || c < 0 || c > 255 || d < 0 || d > 255) return false;
            return a == 10 || a == 192 && b == 168 || a == 172 && b >= 16 && b <= 31;
        } catch (NumberFormatException ex) {
            return false;
        }
    }

    @Override
    protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        if (requestCode == PICK_FILE && uploadCallback != null) {
            Uri result = resultCode == RESULT_OK && data != null ? data.getData() : null;
            uploadCallback.onReceiveValue(result == null ? null : new Uri[]{result});
            uploadCallback = null;
        }
    }

    @Override
    protected void onDestroy() {
        if (uploadCallback != null) uploadCallback.onReceiveValue(null);
        if (webView != null) {
            webView.stopLoading();
            webView.destroy();
        }
        super.onDestroy();
    }
}
