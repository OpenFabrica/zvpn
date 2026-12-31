# ZVPN

English | [简体中文](README.zh-CN.md)

ZVPN is a macOS and Windows client for UniVPN gateways. It is written in Go with the native UI of [MyGo](https://github.com/egoist/mygo). ZVPN reads the SSL VPN profiles of Leagsoft UniVPN. It does the login, the TLS tunnel, and the IPv4 split routing in its own process. You do not have to start UniVPN.

The app interface is in Chinese only. This document gives the Chinese label after each English name.

![A connection through a simulated gateway](docs/proxy.png)

## Install

Download the package for your computer from [Releases](https://github.com/OpenFabrica/zvpn/releases/latest).

| Computer | Package |
| --- | --- |
| Mac with Apple silicon | `zvpn-<version>-arm64.dmg` |
| Mac with an Intel processor | `zvpn-<version>-amd64.dmg` |
| 64-bit Windows (x64) | `zvpn-setup-<version>-amd64.exe` |

Apple notarized the Mac packages. The Windows package has no code signature, so SmartScreen shows an "Unknown publisher" warning. Download ZVPN only from the address above. Compare the file with `SHA256SUMS` on the same page.

The Windows version is different in these ways:

- It reads profiles from `%APPDATA%\UniVPN\config` and keeps their GB18030 encoding when it saves them.
- It keeps passwords in Credential Manager. The settings and backups of ZVPN are in `%APPDATA%\ZVPN`.
- The shortcuts use Ctrl instead of ⌘. Ctrl+B shows or hides the sidebar.
- The status icon is in the notification area of the taskbar.
- ZVPN is installed in the folder of the current user. All programs that this user runs can change it. If you use the system tunnel, approve the administrator prompt only after you click Connect.

## Use

1. Open ZVPN. The first time, ZVPN selects the profile that UniVPN used last. After that, it selects your last choice.
2. Select a profile on the left. ZVPN scans `~/.UniVPN/config/*.ini` and does not change the files. It finds the user name and the last used profile in `~/.UniVPN/sysconfig.ini`. Press ⌘R to read the files again. Press ⌘O to open an INI file from a different folder. ZVPN keeps only the path of that file. If you remove it from the list, the file stays.
3. Make sure that the gateway and the user name are correct. Type the password and click Connect (连接 VPN). If a v1 gateway asks for a second factor, type the code in less than two minutes. ZVPN does not read `key.ini` or `ProfileInfo`, and does not import the password that UniVPN saved.
4. To save the password in the keychain, select the check box below the password. ZVPN saves it only after the login and the data channel are successful. The next time, leave the password empty. To delete the saved password, click Forget password (忘记密码). ZVPN does not save verification codes.
5. If you close the window, the connection continues. Use the shield icon in the menu bar to see the status, show the window, or disconnect. If you quit the app, ZVPN disconnects. After an interruption, log in again.

## Traffic of the current connection

After you connect, a blue banner shows the profile, the status, the gateway, and the connection time. Below the banner, select one of two layouts. ZVPN keeps your selection.

- **Route map (通路图)** shows the path from your computer through the gateway to each network. It shows the total download, the total upload, and the current rates. A faster rate makes the line thicker. A line without traffic is gray. The map shows a maximum of 7 networks. Click the last item to see the full list.
- **List (清单)** shows the current rates on a logarithmic scale. It also shows the virtual IP, the network interface or proxy address, and the networks.

ZVPN updates the numbers each second. It counts the IP packets in the tunnel, without the TLS overhead. The numbers go back to zero when you disconnect. ZVPN does not keep a traffic history.

The sidebar closes after you connect and opens again after you disconnect. To show or hide it, click the button at the top left or press ⌃⌘S.

## About and updates

Click the information icon at the bottom of the sidebar to open the About window. It shows the version, the X account of the author, the GitHub address, and the update settings.

ZVPN looks for a new version 10 seconds after it starts, and then one time each day. It shows the release notes, and you decide if you want to install the version. If you turn on automatic installation, ZVPN downloads the version in the background and installs it at the next start. If the VPN is connected, a restart for an update disconnects it first.

For an update check, ZVPN reads only the release files on GitHub. It does not send profiles or accounts. It verifies the signature of the update before the installation. If you turn off the automatic check, ZVPN does not contact GitHub.

## Edit a profile

Disconnect, select a profile, and click Edit profile (编辑配置). You can change the description, the gateway address, the port, the tunnel mode, the route override, and the SM cipher option. The name comes from the file name, and you cannot change it here. If you change the gateway, ZVPN does not use the old password or certificate fingerprint again.

![Edit a profile](docs/edit.png)

Click Save (保存配置) or press ⌘S to write the changes to the original INI file. ZVPN replaces only the changed values in `[GLOBAL]`. Other sections, comments, and unknown fields stay the same. If a different program changed the file during the edit, ZVPN stops and does not write. Press Esc to discard the changes. If the official client has the same profile open, load the profile again there.

ZVPN keeps one backup for each file, from before the last save. The backups are in `~/Library/Application Support/ZVPN/Backups/`. To put the backup values in the form, click Load last backup (载入上次备份). The file changes only after you save.

ZVPN saves the route override option for UniVPN, but the system tunnel of ZVPN always protects your local networks. ZVPN supports the reliable and adaptive tunnel modes. You can save the fast mode and the SM cipher option for the official client, but ZVPN cannot connect with them.

## Check the gateway and its certificate

Click Check gateway (检测网关) at the top right. ZVPN makes a TCP connection and a TLS handshake, and verifies the certificate. Then it sends the UniVPN discovery packet with the authentication domain. It does not send the user name, password, or code, and it does not change routes.

If the gateway refuses the default handshake, the check tries a compatible mode for old TLS 1.2 gateways. This mode permits the RSA key exchange, which has no forward secrecy. A normal login does not turn on this mode automatically.

If the certificate is unknown, get the full SHA-256 fingerprint from your administrator through a different channel. Compare the two values before you trust the certificate. ZVPN then saves the fingerprint for this profile and address, and you must type the password again. ZVPN verifies the certificate and its dates for each new TLS channel. If the certificate changes, expires, or cannot be verified, stop and contact your administrator.

## Old gateways

ZVPN selects the protocol from the verified first packet. The v1 protocol uses a binary login and two TLS channels. The old protocol uses an HTTPS password login and then one TLS channel for packets and heartbeats. If the gateway refuses the login, ZVPN does not try again or change the protocol.

**The old protocol sends the user name, password, and network card address as HTTPS request parameters.** ZVPN writes the request directly to the verified TLS connection. It does not use a browser, a system proxy, or a command line, and it does not record the address. But the gateway or its HTTP logs can record these parameters. Make sure that your organization permits this login method.

Use the official client if the gateway needs an endpoint compliance check, a second factor on the old protocol, dynamic DHCP addresses, or routes with port limits. ZVPN does not pretend to pass these checks.

## Select the access mode

| Mode | When to use it | What it does |
| --- | --- | --- |
| System tunnel (系统分流) | Your apps cannot use a proxy | The system asks for administrator approval after the login. On macOS, `zvpn-net` makes a temporary utun interface with its routes, gives it to ZVPN, and stops. On Windows, `zvpn-net` makes a temporary Wintun adapter and moves packets until you disconnect. The interface and its routes go away when you disconnect. ZVPN does not install a permanent service. |
| Local proxy (本地代理) | Local and remote addresses overlap, or you do not want to change the system network | ZVPN supplies HTTP, CONNECT, and SOCKS5 at `127.0.0.1:10808`. You can change the port. Set the proxy in each app. Other programs on the same computer can also use the port. ZVPN does not change the system proxy, routes, or DNS. |

By default, ZVPN uses the private IPv4 networks (RFC 1918) that the gateway sends. If the gateway sends none, type the permitted addresses in Advanced settings (高级设置), for example `10.20.30.40,10.50.0.0/16`. If the gateway sends networks, your addresses must be in them. ZVPN never changes the default route.

**Address conflicts.** The system tunnel skips each route that is the same as, or more specific than, a network that is directly connected to your computer. This is also true if the profile has the route override option. To reach a remote service with the same address, use the local proxy for that app. In proxy mode, you can set an internal DNS server in the permitted networks. Let the proxy resolve the names. The system tunnel uses the DNS settings of your system.

**Certificates.** ZVPN uses the system trust and the host name for the two channels. If the gateway has an IP address but the certificate has a domain name, type the confirmed name in the TLS name field (TLS 名称) of Advanced settings. You can also type a full SHA-256 fingerprint from your administrator. ZVPN has no option to skip the certificate check.

**Where ZVPN keeps your data.** The user names, file paths, access modes, and advanced settings are in `~/Library/Application Support/ZVPN/settings.json`, with permission `0600`. Passwords go only to the login keychain, in the service `app.zvpn.login`, and only if you select that option.

## Compatibility

ZVPN supports INI files in UTF-8 and GB18030 with `iConnectionType=1` and the tunnel mode values 0 and 2. It supports UniVPN v1. It also supports a part of the old protocol: HTTPS password login after a separate discovery packet, and TLS transport. If ZVPN can read a profile, this does not prove that your gateway is compatible. The result also depends on the certificate, the firmware, the login method, and the policy of your organization.

ZVPN does not support SM ciphers, client certificates, SSO, L2TP/IPsec, IPv6, outer UDP, automatic gateway selection, a second factor on the old protocol, forced password changes, or vendor compliance plugins. Use the official client for these functions.

## Build and test

Use macOS with Go 1.27.3, or let Go select the toolchain. `make app` builds the network helper, embeds it, packages the app, and signs it with your Developer ID certificate. The result is `build/darwin-<arch>/ZVPN.app`. If you have no certificate, run `make app SIGN_IDENTITY=-`. The keychain then asks for permission after each new build.

- `make run` builds the app and opens it.
- `make windows` makes the Windows installer on macOS or Linux. Install NSIS first.
- `go run .` supports only the local proxy and cannot update itself.
- `make icons` makes the icons again from the SVG files. Install librsvg first.

For a release, read the [release rules](docs/release.md) (in Chinese).

```sh
make test
ZVPN_TEST_INSTALLED="$HOME/.UniVPN/config" go test -count=1 -v ./internal/profile
ZVPN_TEST_KEYCHAIN=1 go test -count=1 -run TestKeychainRoundTrip .
```

The default tests use a local TLS gateway and a network stack in memory. They do not connect to a real gateway. The second command reads your profiles and edits only temporary copies. The third command makes, reads, and deletes a random keychain item. For the manual checks, read the [validation notes](docs/validation.md) (in Chinese).

The protocol and proxy code comes from [univpn-cli v0.2.1](https://github.com/howtomakeaname/univpn-cli/tree/v0.2.1). The [third-party notes](third_party/univpn/README.md) give the license and the changes. The Windows network driver is [Wintun](https://www.wintun.net), and the Windows icons are from [Lucide](https://lucide.dev). ZVPN is an independent project.

## License

ZVPN has the [Apache License 2.0](LICENSE). `third_party/univpn` keeps the [MIT license](third_party/univpn/LICENSE) of the original project.
