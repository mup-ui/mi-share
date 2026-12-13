# mi-share

Local network file transfer with active sessions. Send files of any type and size between devices on the same Wi-Fi or LAN. Nothing goes through the internet.

- Works on any device with a browser: phone, tablet, PC, TV.
- Active session list updates live; other devices can join a session and grab the files.
- Files stream straight to disk, so size is only limited by free storage.
- Near-zero idle CPU and memory: event-driven server, no polling loops.
- Built-in troubleshooting page in the app.

## Downloads

Go to [Releases](../../releases) for `mi-share.exe` (Windows) and `mi-share.apk` (Android). The APK is a thin browser shell that auto-finds the mi-share server on your network.

If Releases is empty, open the Actions tab, run the "Release" workflow once, and a rolling `latest` release with both files appears. Pushing a tag like `v1.0.0` creates a proper versioned release.

You can also build them yourself:

```sh
# Windows exe (needs Go 1.22+)
go build -ldflags "-s -w" -o mi-share.exe .

# Android APK (needs JDK 17 and Android SDK, or use the GitHub Action)
cd android && gradle assembleDebug
```

## Port

Default port is 8080. To use a different one:

```sh
mi-share.exe -port 9000
# or
set MISHARE_PORT=9000 && mi-share.exe
```

The UDP discovery follows the same port, so the Android app keeps finding the server automatically.

## Usage

1. Run `mi-share.exe` on one device. It prints its address, for example `http://192.168.1.10:8080`.
2. On any other device on the same network, open that address in a browser (or open the mi-share APK, which finds it automatically).
3. Type a device name, pick or drop files. A session appears for everyone; they can connect to it and download the files.

## Notes

- Files are stored in a `mi-share-data` folder next to the exe. Sessions and their files expire after 6 hours of inactivity.
- Both devices must be on the same network. Guest and some office networks isolate devices from each other; use a normal Wi-Fi or a hotspot.
- If Windows Firewall asks on first run, allow mi-share on private networks.

## Troubleshooting

| Problem | Fix |
| --- | --- |
| Other devices can't open the page | Check both are on the same network, use the exact address from the server window, allow the app through the firewall |
| Very slow transfers | Move closer to the router, use 5 GHz Wi-Fi, or plug the PC into Ethernet |
| APK says no server found | Start mi-share on the PC first, make sure the phone is on the same Wi-Fi, then reopen the app or type the address manually |
| Upload fails halfway | Keep the screen awake during large transfers on phones; check free disk space on the server |
| Downloads blocked on iPhone | Tap and hold the file, choose Download |
| Port 8080 already in use | Run with a different port, e.g. `mi-share.exe -port 9000` |
