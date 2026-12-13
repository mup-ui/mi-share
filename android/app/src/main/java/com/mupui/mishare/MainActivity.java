package com.mupui.mishare;

import android.app.Activity;
import android.os.Bundle;
import android.view.View;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.Button;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.TextView;
import java.net.DatagramPacket;
import java.net.DatagramSocket;
import java.net.InetAddress;
import java.net.SocketTimeoutException;

public class MainActivity extends Activity {

    private static final int DEFAULT_PORT = 8080;
    private static final String DISCOVER_MSG = "MI-SHARE-DISCOVER";

    private WebView web;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);

        web = new WebView(this);
        web.getSettings().setJavaScriptEnabled(true);
        web.getSettings().setDomStorageEnabled(true);
        web.setWebViewClient(new WebViewClient());
        web.setBackgroundColor(0xFF0E1116);

        final String found = discover();
        if (found != null) {
            setContentView(web);
            web.loadUrl(found);
        } else {
            setContentView(manualView());
        }
    }

    /** UDP broadcast discovery of a running mi-share server on the LAN. */
    private String discover() {
        try {
            DatagramSocket socket = new DatagramSocket();
            socket.setBroadcast(true);
            socket.setSoTimeout(4000);
            byte[] msg = DISCOVER_MSG.getBytes("UTF-8");
            socket.send(new DatagramPacket(msg, msg.length,
                    InetAddress.getByName("255.255.255.255"), DEFAULT_PORT));
            byte[] buf = new byte[128];
            DatagramPacket pkt = new DatagramPacket(buf, buf.length);
            try {
                socket.receive(pkt);
                String reply = new String(pkt.getData(), 0, pkt.getLength(), "UTF-8");
                if (reply.startsWith("MI-SHARE:")) {
                    String[] p = reply.split(":");
                    socket.close();
                    return "http://" + p[1] + ":" + p[2];
                }
            } catch (SocketTimeoutException ignored) {
            }
            socket.close();
        } catch (Exception ignored) {
        }
        return null;
    }

    private View manualView() {
        LinearLayout box = new LinearLayout(this);
        box.setOrientation(LinearLayout.VERTICAL);
        box.setBackgroundColor(0xFF0E1116);
        box.setPadding(48, 120, 48, 48);

        TextView title = new TextView(this);
        title.setText("mi-share");
        title.setTextColor(0xFFE7ECF3);
        title.setTextSize(26);
        box.addView(title);

        TextView hint = new TextView(this);
        hint.setText("No mi-share server found on this network.\nOpen mi-share on your PC, then type its address, for example 192.168.1.10:8080");
        hint.setTextColor(0xFF8B96A5);
        hint.setTextSize(14);
        hint.setPadding(0, 24, 0, 24);
        box.addView(hint);

        final EditText input = new EditText(this);
        input.setHint("192.168.1.10:8080");
        input.setTextColor(0xFFE7ECF3);
        input.setHintTextColor(0xFF5B6675);
        box.addView(input);

        Button go = new Button(this);
        go.setText("Connect");
        go.setOnClickListener(new View.OnClickListener() {
            @Override public void onClick(View v) {
                String addr = input.getText().toString().trim();
                if (!addr.contains(":")) addr += ":" + DEFAULT_PORT;
                setContentView(web);
                web.loadUrl("http://" + addr);
            }
        });
        box.addView(go);
        return box;
    }

    @Override
    public void onBackPressed() {
        if (web.canGoBack()) web.goBack();
        else super.onBackPressed();
    }
}
