<div align="center">
<a href="https://github.com/nerdyslacker/cattail"><img src="build/appicon.png" width="120"/></a>
</div>
<h1 align="center">Cattail</h1>

<div align="center">

[![License](https://img.shields.io/github/license/nerdyslacker/cattail)](https://github.com/nerdyslacker/cattail/blob/main/LICENSE)
[![GitHub release](https://img.shields.io/github/release/nerdyslacker/cattail)](https://github.com/nerdyslacker/cattail/releases)
![GitHub All Releases](https://img.shields.io/github/downloads/nerdyslacker/cattail/total)
[![GitHub stars](https://img.shields.io/github/stars/nerdyslacker/cattail)](https://github.com/nerdyslacker/cattail/stargazers)
[![GitHub forks](https://img.shields.io/github/forks/nerdyslacker/cattail)](https://github.com/nerdyslacker/cattail/fork)

<strong>Cattail is tailscale/headscale client for Linux and Windows developed using [Wails](https://wails.io) project and [Naive UI](https://www.naiveui.com) library.</strong>

</div>

> :warning: This application is an independent project and is not affiliated with the official Tailscale project. Use it at your own risk. The developers are not responsible for any issues or damages that may arise from using this application.

<picture>
    <img alt="screenshot" src="_images/screenshot.png" />
</picture>

# Features

- [x] Account switching
- [x] Peer search and online/offline filtering
- [x] Peer details with timestamps, Tailscale ID, addresses, and traffic totals
- [x] Peer tags, public keys, locations, and primary routes
- [x] Copying hostnames, DNS names, Tailscale IDs, and IP addresses
- [x] Tailscale and direct SSH sessions with saved per-peer connection settings
- [x] Taildrop sending for multiple files and directories
- [x] Taildrop receiving with an optional auto-save directory
- [x] Exit-node management with previous and recommended selection modes
- [x] Exit-node and subnet-route advertisement
- [x] Accept routes, Accept DNS, and Allow LAN access controls
- [x] Tailscale SSH server control
- [x] Tailscale connect/disconnect control
- [x] Custom Tailscale or Headscale control URL
- [x] On-demand network checks with DERP latency results
- [x] Tray controls for connection state, accounts, addresses, and exit nodes
- [x] Desktop notifications for Tailscale actions and Taildrop transfers
- [x] Light, dark, and preset themes with font and title-bar settings
- [x] Single-instance application behavior
- [x] Configurable refresh interval and minimized startup
- [x] Configurable tray visibility
- [x] Mullvad exit-node browsing by country and city
- [x] Include/exclude peer tag filters
- [x] Peer ping with latency and direct/DERP path history
- [x] Advanced Tailscale security, firewall, and management settings
- [x] Notifications when peers join or leave the tailnet
- [ ] Live traffic speed graphs
- [ ] Embedded RDP client for online peers running Windows RDP or xrdp
- [ ] Tailcat connections, TCP tunnels, and file transfer
- [ ] Consent-based Tailcat screen viewing and remote control
- [ ] Full UI internationalization

# Installation

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@latest
git clone https://github.com/nerdyslacker/cattail
cd cattail
wails3 build
```

or download the binary from [Releases](https://github.com/nerdyslacker/cattail/releases) page.




# Credits 

* [dgrr/tailscale-client](https://github.com/dgrr/tailscale-client)
* [DeedleFake/trayscale](https://github.com/DeedleFake/trayscale)
* [tiny-craft/tiny-rdm](https://github.com/tiny-craft/tiny-rdm)
* [KSurzyn](https://github.com/KSurzyn) (for logo)
